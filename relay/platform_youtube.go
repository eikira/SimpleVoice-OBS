// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// YouTube: the live chat of the running broadcast is read through the YouTube Data API (liveChatMessages). Super
// Chats, Super Stickers, new members, member milestones and gifted memberships become alerts. The login is the
// "device" login with the user's own Google Cloud OAuth client (Client ID and secret; YouTube's rules require both).
// Polling costs quota (a normal project has 10,000 units a day): the relay asks no more often than every 10 seconds.

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type ytKeys struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Access       string `json:"access"`
	Refresh      string `json:"refresh"`
	Expires      int64  `json:"expires"`
	Channel      string `json:"channel"`
}

const ytScope = "https://www.googleapis.com/auth/youtube.readonly"

var reGoogleClient = regexp.MustCompile(`^[A-Za-z0-9._-]{20,120}$`)

func (c *connections) startYouTube(ctx context.Context, clientID, secret string) (*loginFlow, error) {
	clientID, secret = strings.TrimSpace(clientID), strings.TrimSpace(secret)
	if !reGoogleClient.MatchString(clientID) || !regexp.MustCompile(`^[A-Za-z0-9._-]{10,120}$`).MatchString(secret) {
		return nil, errors.New("The Client ID or the secret looks wrong. Both come from the OAuth client in your Google Cloud project.")
	}
	dc, err := c.deviceStart(ctx, c.ep.GoogleAuth+"/device/code", url.Values{"client_id": {clientID}, "scope": {ytScope}, "client_secret": {secret}})
	if err != nil {
		return nil, err
	}
	return c.beginLogin("youtube", dc, func(lctx context.Context) error {
		t, err := c.devicePoll(lctx, c.ep.GoogleAuth+"/token", url.Values{"client_id": {clientID}, "client_secret": {secret}, "device_code": {dc.DeviceCode},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, dc)
		if err != nil {
			return err
		}
		if t.RefreshToken == "" {
			return errors.New("Google gave no long-lasting login. Start again.")
		}
		title := c.ytChannelTitle(lctx, t.AccessToken)
		c.mu.Lock()
		c.keys.YouTube = ytKeys{ClientID: clientID, ClientSecret: secret, Access: t.AccessToken, Refresh: t.RefreshToken, Expires: c.now().Unix() + t.ExpiresIn, Channel: title}
		c.saveLocked()
		c.mu.Unlock()
		c.run("youtube", c.runYouTube)
		return nil
	}), nil
}

// ytChannelTitle is the name of the channel that logged in ("" if YouTube does not say).
func (c *connections) ytChannelTitle(ctx context.Context, access string) string {
	var ch struct {
		Items []struct {
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	code, err := c.getJSON(ctx, c.ep.GoogleAPI+"/channels?part=snippet&mine=true", map[string]string{"Authorization": "Bearer " + access}, &ch)
	if err != nil || code != 200 || len(ch.Items) == 0 {
		return ""
	}
	return ch.Items[0].Snippet.Title
}

func (c *connections) ytToken(ctx context.Context) (ytKeys, error) {
	c.mu.Lock()
	k := c.keys.YouTube
	c.mu.Unlock()
	if k.Access != "" && k.Expires-c.now().Unix() > 120 {
		return k, nil
	}
	t, err := c.refresh(ctx, c.ep.GoogleAuth+"/token", url.Values{"client_id": {k.ClientID}, "client_secret": {k.ClientSecret}, "grant_type": {"refresh_token"}, "refresh_token": {k.Refresh}})
	if err != nil {
		return k, err
	}
	c.mu.Lock()
	c.keys.YouTube.Access = t.AccessToken
	c.keys.YouTube.Expires = c.now().Unix() + t.ExpiresIn
	c.saveLocked()
	k = c.keys.YouTube
	c.mu.Unlock()
	return k, nil
}

type ytMessage struct {
	ID      string `json:"id"`
	Snippet struct {
		Type    string `json:"type"`
		Display string `json:"displayMessage"`
		Super   struct {
			Micros  string `json:"amountMicros"`
			Cur     string `json:"currency"`
			Comment string `json:"userComment"`
		} `json:"superChatDetails"`
		Sticker struct {
			Micros string `json:"amountMicros"`
			Cur    string `json:"currency"`
		} `json:"superStickerDetails"`
		Milestone struct {
			Comment string `json:"userComment"`
			Months  int64  `json:"memberMonth"`
		} `json:"memberMilestoneChatDetails"`
		Gifting struct {
			Count int64 `json:"giftMembershipsCount"`
		} `json:"membershipGiftingDetails"`
	} `json:"snippet"`
	Author struct {
		Name string `json:"displayName"`
	} `json:"authorDetails"`
}

func micros(s string) float64 {
	n, _ := strconv.ParseFloat(s, 64)
	return n / 1e6
}

func ytEvent(m ytMessage) (alertEvent, bool) {
	e := alertEvent{Name: m.Author.Name, ID: m.ID}
	switch m.Snippet.Type {
	case "superChatEvent":
		e.Kind, e.Amount, e.Currency, e.Message = "tip", micros(m.Snippet.Super.Micros), m.Snippet.Super.Cur, m.Snippet.Super.Comment
	case "superStickerEvent":
		e.Kind, e.Amount, e.Currency = "sticker", micros(m.Snippet.Sticker.Micros), m.Snippet.Sticker.Cur
	case "newSponsorEvent":
		e.Kind = "sub"
	case "memberMilestoneChatEvent":
		e.Kind, e.Amount, e.Message = "milestone", float64(m.Snippet.Milestone.Months), m.Snippet.Milestone.Comment
	case "membershipGiftingEvent":
		e.Kind, e.Amount = "gift", float64(m.Snippet.Gifting.Count)
	default:
		return alertEvent{}, false
	}
	e.Platform = "youtube"
	return e, true
}

const ytMinPoll = 10 * time.Second

// ytSubs finds new channel subscribers: YouTube has no chat event for them, only the list of recent subscribers,
// newest first, which holds those who made their subscriptions public. Asked once a minute; the first look only notes
// who is there already.
type ytSubs struct {
	seen  seenSet
	at    time.Time
	ready bool
}

const ytSubsEvery = time.Minute

func (c *connections) ytNewSubscribers(ctx context.Context, hdr map[string]string, s *ytSubs) {
	if !s.at.IsZero() && c.now().Sub(s.at) < ytSubsEvery {
		return
	}
	s.at = c.now()
	var r struct {
		Items []struct {
			Sub struct {
				ChannelID string `json:"channelId"`
				Title     string `json:"title"`
			} `json:"subscriberSnippet"`
		} `json:"items"`
	}
	code, err := c.getJSON(ctx, c.ep.GoogleAPI+"/subscriptions?part=subscriberSnippet&myRecentSubscribers=true&maxResults=50", hdr, &r)
	if err != nil || code != 200 {
		return // the chat alerts go on; the next look is a minute later
	}
	for i := len(r.Items) - 1; i >= 0; i-- { // oldest first, so several new ones come in order
		sub := r.Items[i].Sub
		if sub.ChannelID != "" && s.seen.add(sub.ChannelID) && s.ready && sub.Title != "" {
			c.emit(alertEvent{Platform: "youtube", Kind: "follow", Name: sub.Title, ID: "ytsub-" + sub.ChannelID})
		}
	}
	s.ready = true
}

func (c *connections) runYouTube(ctx context.Context) {
	fails := 0
	subs := &ytSubs{}
	for ctx.Err() == nil {
		wait, err := c.ytRound(ctx, subs)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errLoginGone):
			c.setState("youtube", apiState{State: "error", Detail: err.Error()})
			return
		case err != nil:
			fails++
			c.setState("youtube", apiState{State: "error", Account: c.keys.YouTube.Channel, Detail: err.Error()})
			wait = time.Duration(minInt(fails, 6)) * 15 * time.Second
		default:
			fails = 0
		}
		if !c.sleep(ctx, wait) {
			return
		}
	}
}

// ytRound looks for the running broadcast and reads its chat until it ends. It returns how long to wait before the next round.
func (c *connections) ytRound(ctx context.Context, subs *ytSubs) (time.Duration, error) {
	k, err := c.ytToken(ctx)
	if err != nil {
		return 0, err
	}
	hdr := map[string]string{"Authorization": "Bearer " + k.Access}
	c.ytNewSubscribers(ctx, hdr, subs)
	var lb struct {
		Items []struct {
			Snippet struct {
				LiveChatID string `json:"liveChatId"`
				Title      string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	// YouTube takes exactly one filter (broadcastStatus, id or mine): "active" alone, with this login, is the channel's
	// running broadcast. broadcastStatus and mine together are refused with 400 (incompatibleParameters).
	code, err := c.getJSON(ctx, c.ep.GoogleAPI+"/liveBroadcasts?part=snippet&broadcastStatus=active", hdr, &lb)
	if err != nil {
		return 0, err
	}
	if code == 403 || code == 401 {
		return 0, errors.New("YouTube refused the request (answer " + strconv.Itoa(code) + "). Is the YouTube Data API switched on in the Google Cloud project, and is the daily quota left?")
	}
	if code != 200 {
		return 0, errors.New("YouTube answered " + strconv.Itoa(code) + ".")
	}
	if len(lb.Items) == 0 || lb.Items[0].Snippet.LiveChatID == "" {
		c.setState("youtube", apiState{State: "ok", Detail: "Connected. No live broadcast is running right now."})
		return 30 * time.Second, nil
	}
	chat := lb.Items[0].Snippet.LiveChatID
	c.setState("youtube", apiState{State: "ok", Detail: "Reading the chat of the running broadcast."})
	page := ""
	first := true
	seen := &seenSet{}
	for ctx.Err() == nil {
		u := c.ep.GoogleAPI + "/liveChat/messages?liveChatId=" + url.QueryEscape(chat) + "&part=snippet,authorDetails&maxResults=200"
		if page != "" {
			u += "&pageToken=" + url.QueryEscape(page)
		}
		var lm struct {
			Next  string      `json:"nextPageToken"`
			Poll  int64       `json:"pollingIntervalMillis"`
			Items []ytMessage `json:"items"`
			Error struct {
				Errors []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		code, err := c.getJSON(ctx, u, hdr, &lm)
		if err != nil {
			return 0, err
		}
		if code != 200 {
			reason := ""
			if len(lm.Error.Errors) > 0 {
				reason = lm.Error.Errors[0].Reason
			}
			switch {
			case reason == "liveChatEnded" || reason == "liveChatNotFound" || code == 404:
				return 15 * time.Second, nil
			case reason == "quotaExceeded" || reason == "rateLimitExceeded":
				c.setState("youtube", apiState{State: "error", Detail: "The daily YouTube quota is used up. It comes back at midnight Pacific Time."})
				return 15 * time.Minute, nil
			}
			return 0, errors.New("YouTube answered " + strconv.Itoa(code) + " for the chat.")
		}
		for _, m := range lm.Items {
			if !seen.add(m.ID) || first {
				continue
			}
			if e, ok := ytEvent(m); ok {
				c.emit(e)
			}
		}
		first = false
		page = lm.Next
		c.ytNewSubscribers(ctx, hdr, subs)
		wait := time.Duration(lm.Poll) * time.Millisecond
		if wait < ytMinPoll {
			wait = ytMinPoll
		}
		if !c.sleep(ctx, wait) {
			return 0, nil
		}
	}
	return 0, nil
}
