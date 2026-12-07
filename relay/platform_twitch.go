// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Twitch: EventSub over a WebSocket, with a login the user allows once (device code flow, a public client:
// no secret is needed, only the Client ID of an application the user registered on dev.twitch.tv).

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type twitchKeys struct {
	ClientID string `json:"clientId"`
	Access   string `json:"access"`
	Refresh  string `json:"refresh"`
	Expires  int64  `json:"expires"` // unix seconds
	UserID   string `json:"userId"`
	Login    string `json:"login"`
}

const twitchScopes = "moderator:read:followers channel:read:subscriptions bits:read"

var reTwitchClient = regexp.MustCompile(`^[a-z0-9]{20,40}$`)

// startTwitch begins the login. The answer tells the user which page to open and which code to type.
func (c *connections) startTwitch(ctx context.Context, clientID string) (*loginFlow, error) {
	clientID = strings.ToLower(strings.TrimSpace(clientID))
	if !reTwitchClient.MatchString(clientID) {
		return nil, errors.New("The Client ID looks wrong. It is about 30 letters and digits, from your application on dev.twitch.tv.")
	}
	dc, err := c.deviceStart(ctx, c.ep.TwitchID+"/device", url.Values{"client_id": {clientID}, "scopes": {twitchScopes}})
	if err != nil {
		return nil, err
	}
	return c.beginLogin("twitch", dc, func(lctx context.Context) error {
		t, err := c.devicePoll(lctx, c.ep.TwitchID+"/token", url.Values{"client_id": {clientID}, "scopes": {twitchScopes}, "device_code": {dc.DeviceCode},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, dc)
		if err != nil {
			return err
		}
		var v struct {
			UserID string `json:"user_id"`
			Login  string `json:"login"`
		}
		code, err := c.getJSON(lctx, c.ep.TwitchID+"/validate", map[string]string{"Authorization": "OAuth " + t.AccessToken}, &v)
		if err != nil || code != 200 || v.UserID == "" {
			return errors.New("Twitch did not confirm the login.")
		}
		c.mu.Lock()
		c.keys.Twitch = twitchKeys{ClientID: clientID, Access: t.AccessToken, Refresh: t.RefreshToken, Expires: c.now().Unix() + t.ExpiresIn, UserID: v.UserID, Login: v.Login}
		c.saveLocked()
		c.mu.Unlock()
		c.run("twitch", c.runTwitch)
		return nil
	}), nil
}

// beginLogin runs the waiting part in the background and remembers it for the panel.
func (c *connections) beginLogin(p string, dc *deviceCode, wait func(context.Context) error) *loginFlow {
	c.mu.Lock()
	if old := c.logins[p]; old != nil && old.cancel != nil {
		old.cancel()
	}
	lctx, cancel := context.WithCancel(c.ctx)
	f := &loginFlow{userCode: dc.UserCode, url: dc.VerificationURI, expires: c.now().Add(time.Duration(dc.ExpiresIn) * time.Second), cancel: cancel}
	c.logins[p] = f
	c.mu.Unlock()
	go func() {
		err := wait(lctx)
		c.mu.Lock()
		if c.logins[p] == f {
			delete(c.logins, p)
		}
		c.mu.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) {
			c.setState(p, apiState{State: "error", Detail: err.Error()})
		}
	}()
	return f
}

func (c *connections) twitchToken(ctx context.Context) (twitchKeys, error) {
	c.mu.Lock()
	k := c.keys.Twitch
	c.mu.Unlock()
	if k.Access != "" && k.Expires-c.now().Unix() > 300 {
		return k, nil
	}
	t, err := c.refresh(ctx, c.ep.TwitchID+"/token", url.Values{"client_id": {k.ClientID}, "grant_type": {"refresh_token"}, "refresh_token": {k.Refresh}})
	if err != nil {
		return k, err
	}
	c.mu.Lock()
	c.keys.Twitch.Access = t.AccessToken
	if t.RefreshToken != "" {
		c.keys.Twitch.Refresh = t.RefreshToken
	}
	c.keys.Twitch.Expires = c.now().Unix() + t.ExpiresIn
	c.saveLocked()
	k = c.keys.Twitch
	c.mu.Unlock()
	return k, nil
}

type twitchSub struct {
	typ, ver string
	cond     func(uid string) map[string]string
}

var twitchSubs = []twitchSub{
	{"channel.follow", "2", func(u string) map[string]string {
		return map[string]string{"broadcaster_user_id": u, "moderator_user_id": u}
	}},
	{"channel.subscribe", "1", func(u string) map[string]string { return map[string]string{"broadcaster_user_id": u} }},
	{"channel.subscription.gift", "1", func(u string) map[string]string { return map[string]string{"broadcaster_user_id": u} }},
	{"channel.subscription.message", "1", func(u string) map[string]string { return map[string]string{"broadcaster_user_id": u} }},
	{"channel.cheer", "1", func(u string) map[string]string { return map[string]string{"broadcaster_user_id": u} }},
	{"channel.raid", "1", func(u string) map[string]string { return map[string]string{"to_broadcaster_user_id": u} }},
}

// twitchEvent maps a notification to an alert. Gifted subscriptions are announced once as a gift, not again for
// every person who received one.
func twitchEvent(typ string, raw json.RawMessage) (alertEvent, bool) {
	var e struct {
		UserName  string      `json:"user_name"`
		Tier      string      `json:"tier"`
		IsGift    bool        `json:"is_gift"`
		Total     int64       `json:"total"`
		Anonymous bool        `json:"is_anonymous"`
		Bits      int64       `json:"bits"`
		Message   interface{} `json:"message"`
		Viewers   int64       `json:"viewers"`
		FromName  string      `json:"from_broadcaster_user_name"`
		Months    int64       `json:"cumulative_months"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return alertEvent{}, false
	}
	name := e.UserName
	if e.Anonymous && name == "" {
		name = "Anonymous"
	}
	msg := ""
	switch m := e.Message.(type) {
	case string:
		msg = m
	case map[string]interface{}:
		msg, _ = m["text"].(string)
	}
	switch typ {
	case "channel.follow":
		return alertEvent{Kind: "follow", Name: name}, true
	case "channel.subscribe":
		if e.IsGift {
			return alertEvent{}, false
		}
		return alertEvent{Kind: "sub", Name: name}, true
	case "channel.subscription.message":
		return alertEvent{Kind: "sub", Name: name, Message: msg, Amount: float64(e.Months)}, true
	case "channel.subscription.gift":
		return alertEvent{Kind: "gift", Name: name, Amount: float64(e.Total)}, true
	case "channel.cheer":
		return alertEvent{Kind: "tip", Name: name, Amount: float64(e.Bits), Currency: "bits", Message: msg}, true
	case "channel.raid":
		return alertEvent{Kind: "raid", Name: e.FromName, Amount: float64(e.Viewers)}, true
	}
	return alertEvent{}, false
}

func (c *connections) runTwitch(ctx context.Context) {
	wsURL := ""
	fails := 0
	for ctx.Err() == nil {
		err := c.twitchSession(ctx, &wsURL)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errLoginGone) {
			c.setState("twitch", apiState{State: "error", Detail: err.Error()})
			return
		}
		fails++
		if err != nil {
			c.setState("twitch", apiState{State: "error", Account: c.keys.Twitch.Login, Detail: err.Error()})
		}
		if !c.sleep(ctx, time.Duration(minInt(fails, 6))*5*time.Second) {
			return
		}
	}
}

// twitchSession is one connection of the event feed, until it ends. wsURL carries a "reconnect" address to the next call.
func (c *connections) twitchSession(ctx context.Context, wsURL *string) error {
	k, err := c.twitchToken(ctx)
	if err != nil {
		return err
	}
	addr := c.ep.TwitchWS
	if *wsURL != "" {
		addr, *wsURL = *wsURL, ""
	}
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	ws, err := wsDial(dctx, addr)
	cancel()
	if err != nil {
		return errors.New("Cannot reach Twitch's event feed.")
	}
	defer ws.close()
	go func() { <-ctx.Done(); ws.c.Close() }()
	keepalive := 30 * time.Second
	welcomed := false
	seen := &seenSet{}
	for {
		raw, err := ws.readMessage(keepalive + 15*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return errors.New("The connection to Twitch's event feed was lost.")
		}
		var m struct {
			Metadata struct {
				ID   string `json:"message_id"`
				Type string `json:"message_type"`
				Sub  string `json:"subscription_type"`
			} `json:"metadata"`
			Payload struct {
				Session struct {
					ID        string `json:"id"`
					KeepAlive int    `json:"keepalive_timeout_seconds"`
					Reconnect string `json:"reconnect_url"`
				} `json:"session"`
				Event        json.RawMessage `json:"event"`
				Subscription struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"subscription"`
			} `json:"payload"`
		}
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		switch m.Metadata.Type {
		case "session_welcome":
			if m.Payload.Session.KeepAlive > 0 && m.Payload.Session.KeepAlive < 300 {
				keepalive = time.Duration(m.Payload.Session.KeepAlive) * time.Second
			}
			if !welcomed && addr == c.ep.TwitchWS {
				missing := c.twitchSubscribe(ctx, k, m.Payload.Session.ID)
				if missing != "" {
					c.setState("twitch", apiState{State: "ok", Account: k.Login, Detail: missing})
				} else {
					c.setState("twitch", apiState{State: "ok", Account: k.Login})
				}
			} else if !welcomed {
				c.setState("twitch", apiState{State: "ok", Account: k.Login})
			}
			welcomed = true
		case "session_reconnect":
			*wsURL = m.Payload.Session.Reconnect
			return nil
		case "notification":
			if !seen.add(m.Metadata.ID) {
				continue
			}
			if e, ok := twitchEvent(m.Metadata.Sub, m.Payload.Event); ok {
				e.Platform, e.ID = "twitch", m.Metadata.ID
				c.emit(e)
			}
		case "revocation":
			c.setState("twitch", apiState{State: "error", Account: k.Login, Detail: "Twitch ended a subscription (" + plainText(m.Payload.Subscription.Type, 40) + "). Connect again."})
		}
	}
}

// twitchSubscribe asks for every event. It returns a short note for the ones that were refused.
func (c *connections) twitchSubscribe(ctx context.Context, k twitchKeys, session string) string {
	var bad []string
	hdr := map[string]string{"Authorization": "Bearer " + k.Access, "Client-Id": k.ClientID}
	for _, s := range twitchSubs {
		body := map[string]interface{}{"type": s.typ, "version": s.ver, "condition": s.cond(k.UserID), "transport": map[string]string{"method": "websocket", "session_id": session}}
		code, err := c.postJSON(ctx, c.ep.TwitchAPI+"/eventsub/subscriptions", body, hdr, nil)
		if err != nil || (code != 200 && code != 202) {
			bad = append(bad, strings.TrimPrefix(s.typ, "channel."))
		}
	}
	if len(bad) == 0 {
		return ""
	}
	return "Not available: " + strings.Join(bad, ", ") + " (the account may lack the right, for example a Twitch Affiliate is needed for subscriptions and bits)."
}
