// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Kick (last, and the least verified): Kick sends events as webhooks to a PUBLIC address, so the user must make the
// relay reachable (for example with a tunnel) and enter that address in their Kick developer app. Every delivery
// is checked against Kick's public key (RSA, SHA-256 over "messageID.timestamp.body", as described by community
// libraries; not checked against a live Kick account here). Unsigned or wrongly signed deliveries are dropped.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type kickKeys struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Access       string `json:"access"`
	Refresh      string `json:"refresh"`
	Expires      int64  `json:"expires"`
	UserID       int64  `json:"userId"`
	Login        string `json:"login"`
}

type kickRuntime struct {
	mu   sync.Mutex
	pub  *rsa.PublicKey
	seen seenSet
}

const kickScopes = "user:read events:subscribe"

var reKickID = regexp.MustCompile(`^[A-Za-z0-9._-]{8,120}$`)

func pkce() (verifier, challenge string) {
	b := make([]byte, 48)
	rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(h[:])
}

// startKick returns the address the user opens to allow access. redirect is the relay's own /kick/callback address.
func (c *connections) startKick(clientID, secret, redirect string) (string, error) {
	clientID, secret = strings.TrimSpace(clientID), strings.TrimSpace(secret)
	if !reKickID.MatchString(clientID) || !reKickID.MatchString(secret) {
		return "", errors.New("The Client ID or the secret looks wrong. Both come from your app on Kick's developer page.")
	}
	ver, ch := pkce()
	sb := make([]byte, 16)
	rand.Read(sb)
	state := base64.RawURLEncoding.EncodeToString(sb)
	c.mu.Lock()
	c.keys.Kick.ClientID, c.keys.Kick.ClientSecret = clientID, secret
	c.logins["kick"] = &loginFlow{state: state, verifier: ver, redirect: redirect, expires: c.now().Add(10 * time.Minute)}
	c.mu.Unlock()
	q := url.Values{"client_id": {clientID}, "response_type": {"code"}, "redirect_uri": {redirect}, "scope": {kickScopes}, "code_challenge": {ch}, "code_challenge_method": {"S256"}, "state": {state}}
	return c.ep.KickID + "/oauth/authorize?" + q.Encode(), nil
}

// finishKick is called by the redirect page with the code.
func (c *connections) finishKick(ctx context.Context, code, state string) error {
	c.mu.Lock()
	f := c.logins["kick"]
	k := c.keys.Kick
	c.mu.Unlock()
	if f == nil || f.state == "" || state != f.state || c.now().After(f.expires) {
		return errors.New("This login is not valid any more. Start it again in SimpleVoice.")
	}
	var t tokenResp
	st, err := c.postForm(ctx, c.ep.KickID+"/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {k.ClientID}, "client_secret": {k.ClientSecret},
		"redirect_uri": {f.redirect}, "code_verifier": {f.verifier}, "code": {code}}, nil, &t)
	if err != nil || st != 200 || t.AccessToken == "" {
		return errors.New("Kick did not accept the login.")
	}
	var me struct {
		Data []struct {
			UserID int64  `json:"user_id"`
			Name   string `json:"name"`
		} `json:"data"`
	}
	st, err = c.getJSON(ctx, c.ep.KickAPI+"/users", map[string]string{"Authorization": "Bearer " + t.AccessToken}, &me)
	if err != nil || st != 200 || len(me.Data) == 0 {
		return errors.New("Kick did not say who you are.")
	}
	c.mu.Lock()
	delete(c.logins, "kick")
	c.keys.Kick.Access, c.keys.Kick.Refresh, c.keys.Kick.Expires = t.AccessToken, t.RefreshToken, c.now().Unix()+t.ExpiresIn
	c.keys.Kick.UserID, c.keys.Kick.Login = me.Data[0].UserID, me.Data[0].Name
	c.saveLocked()
	c.mu.Unlock()
	c.run("kick", c.runKick)
	return nil
}

func (c *connections) kickToken(ctx context.Context) (kickKeys, error) {
	c.mu.Lock()
	k := c.keys.Kick
	c.mu.Unlock()
	if k.Access != "" && k.Expires-c.now().Unix() > 120 {
		return k, nil
	}
	t, err := c.refresh(ctx, c.ep.KickID+"/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {k.ClientID}, "client_secret": {k.ClientSecret}, "refresh_token": {k.Refresh}})
	if err != nil {
		return k, err
	}
	c.mu.Lock()
	c.keys.Kick.Access = t.AccessToken
	if t.RefreshToken != "" {
		c.keys.Kick.Refresh = t.RefreshToken
	}
	c.keys.Kick.Expires = c.now().Unix() + t.ExpiresIn
	c.saveLocked()
	k = c.keys.Kick
	c.mu.Unlock()
	return k, nil
}

// runKick subscribes to the events once and renews the login from time to time. The events come in through webhook().
func (c *connections) runKick(ctx context.Context) {
	for ctx.Err() == nil {
		k, err := c.kickToken(ctx)
		if err != nil {
			c.setState("kick", apiState{State: "error", Detail: err.Error()})
			if errors.Is(err, errLoginGone) {
				return
			}
			if !c.sleep(ctx, time.Minute) {
				return
			}
			continue
		}
		evs := []map[string]interface{}{{"name": "channel.followed", "version": 1}, {"name": "channel.subscription.new", "version": 1},
			{"name": "channel.subscription.renewal", "version": 1}, {"name": "channel.subscription.gifts", "version": 1}, {"name": "kicks.gifted", "version": 1}}
		st, err := c.postJSON(ctx, c.ep.KickAPI+"/events/subscriptions", map[string]interface{}{"broadcaster_user_id": k.UserID, "events": evs, "method": "webhook"},
			map[string]string{"Authorization": "Bearer " + k.Access}, nil)
		switch {
		case err != nil || (st != 200 && st != 201):
			c.setState("kick", apiState{State: "error", Account: k.Login, Detail: "Kick refused the event subscription. In your Kick app, switch on webhooks and enter the public address of this relay."})
		default:
			c.setState("kick", apiState{State: "ok", Account: k.Login, Detail: "Waiting for Kick's webhooks. This part is not tested against a live Kick account."})
		}
		if !c.sleep(ctx, 30*time.Minute) {
			return
		}
	}
}

func (c *connections) kickKey(ctx context.Context) (*rsa.PublicKey, error) {
	c.kick.mu.Lock()
	defer c.kick.mu.Unlock()
	if c.kick.pub != nil {
		return c.kick.pub, nil
	}
	var r struct {
		Data struct {
			Key string `json:"public_key"`
		} `json:"data"`
	}
	st, err := c.getJSON(ctx, c.ep.KickAPI+"/public-key", nil, &r)
	if err != nil || st != 200 {
		return nil, errors.New("no public key")
	}
	blk, _ := pem.Decode([]byte(r.Data.Key))
	if blk == nil {
		return nil, errors.New("bad public key")
	}
	pk, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	rk, ok := pk.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("unexpected key type")
	}
	c.kick.pub = rk
	return rk, nil
}

// kickEvent maps a delivery to an alert.
func kickEvent(typ string, body []byte) (alertEvent, bool) {
	var e struct {
		Follower struct {
			Name string `json:"username"`
		} `json:"follower"`
		Subscriber struct {
			Name string `json:"username"`
		} `json:"subscriber"`
		Gifter struct {
			Name string `json:"username"`
		} `json:"gifter"`
		Giftees []json.RawMessage `json:"giftees"`
		Sender  struct {
			Name string `json:"username"`
		} `json:"sender"`
		Gift struct {
			Amount  int64  `json:"amount"`
			Message string `json:"message"`
		} `json:"gift"`
	}
	if json.Unmarshal(body, &e) != nil {
		return alertEvent{}, false
	}
	switch typ {
	case "channel.followed":
		return alertEvent{Kind: "follow", Name: e.Follower.Name}, true
	case "channel.subscription.new", "channel.subscription.renewal":
		return alertEvent{Kind: "sub", Name: e.Subscriber.Name}, true
	case "channel.subscription.gifts":
		return alertEvent{Kind: "gift", Name: e.Gifter.Name, Amount: float64(len(e.Giftees))}, true
	case "kicks.gifted":
		return alertEvent{Kind: "tip", Name: e.Sender.Name, Amount: float64(e.Gift.Amount), Currency: "kicks", Message: e.Gift.Message}, true
	}
	return alertEvent{}, false
}

// webhook handles one delivery. It answers 200 only for deliveries that carry a valid signature.
func (c *connections) webhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", 405)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		http.Error(w, "too large", 413)
		return
	}
	id, ts, sig := r.Header.Get("Kick-Event-Message-Id"), r.Header.Get("Kick-Event-Message-Timestamp"), r.Header.Get("Kick-Event-Signature")
	raw, err := base64.StdEncoding.DecodeString(sig)
	t, terr := time.Parse(time.RFC3339, ts)
	if id == "" || err != nil || terr != nil || c.now().Sub(t) > 10*time.Minute || t.Sub(c.now()) > 10*time.Minute {
		http.Error(w, "bad", 400)
		return
	}
	pub, err := c.kickKey(r.Context())
	if err != nil {
		http.Error(w, "no key", 503)
		return
	}
	h := sha256.Sum256([]byte(id + "." + ts + "." + string(body)))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], raw) != nil {
		http.Error(w, "bad signature", 400)
		return
	}
	c.kick.mu.Lock()
	fresh := c.kick.seen.add(id)
	c.kick.mu.Unlock()
	if fresh {
		if e, ok := kickEvent(r.Header.Get("Kick-Event-Type"), body); ok {
			e.Platform, e.ID = "kick", id
			c.emit(e)
		}
	}
	w.WriteHeader(200)
}
