// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Role checks for the extension: "is this chat name a subscriber or the owner of the channel?". The extension still
// reads the badges in the chat page first and asks only when they are not enough, so an answer can only add rights.
// What each platform can say:
//   Rumble   owner and subscribers, from the Live Stream API.
//   Twitch   owner (the account that logged in) and subscribers (Helix, scope channel:read:subscriptions).
//   YouTube  owner (the channel title of the account that logged in). Members need a scope this login does not ask for.
//   Kick     owner (the account that logged in). Kick's public API has no list of subscribers.
// Every answer is kept for a few minutes so a busy chat does not use up the platform's limits.

import (
	"context"
	"net/url"
	"strings"
	"time"
)

const roleKeep = 5 * time.Minute

type roleHit struct {
	at   time.Time
	sub  bool
	text string
}

// roleOf answers for any platform. known is false when the platform could not be asked.
func (c *connections) roleOf(ctx context.Context, platform, user string) (known, subscriber, owner bool) {
	switch strings.ToLower(platform) {
	case "rumble":
		return c.rumbleRole(ctx, user)
	case "twitch":
		return c.twitchRole(ctx, user)
	case "youtube":
		return c.ytRole(ctx, user)
	case "kick":
		return c.kickRole(user)
	}
	return false, false, false
}

func (c *connections) roleGet(key string) (roleHit, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	h, ok := c.roles[key]
	return h, ok && c.now().Sub(h.at) < roleKeep
}

func (c *connections) rolePut(key string, h roleHit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.roles == nil || len(c.roles) > 500 {
		c.roles = map[string]roleHit{}
	}
	h.at = c.now()
	c.roles[key] = h
}

func (c *connections) twitchRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	c.mu.Lock()
	k := c.keys.Twitch
	c.mu.Unlock()
	if u == "" || k.UserID == "" {
		return false, false, false
	}
	if u == nameKey(k.Login) {
		return true, false, true
	}
	if h, ok := c.roleGet("twitch|" + u); ok {
		return true, h.sub, false
	}
	k, err := c.twitchToken(ctx)
	if err != nil {
		return false, false, false
	}
	hdr := map[string]string{"Authorization": "Bearer " + k.Access, "Client-Id": k.ClientID}
	var who struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if code, err := c.getJSON(ctx, c.ep.TwitchAPI+"/users?login="+url.QueryEscape(u), hdr, &who); err != nil || code != 200 {
		return false, false, false
	}
	if len(who.Data) == 0 {
		c.rolePut("twitch|"+u, roleHit{})
		return true, false, false
	}
	var subs struct {
		Data []struct {
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	code, err := c.getJSON(ctx, c.ep.TwitchAPI+"/subscriptions?broadcaster_id="+url.QueryEscape(k.UserID)+"&user_id="+url.QueryEscape(who.Data[0].ID), hdr, &subs)
	if err != nil || (code != 200 && code != 404) {
		return false, false, false
	}
	sub := code == 200 && len(subs.Data) > 0
	c.rolePut("twitch|"+u, roleHit{sub: sub})
	return true, sub, false
}

func (c *connections) ytRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	c.mu.Lock()
	k := c.keys.YouTube
	c.mu.Unlock()
	if u == "" || k.Refresh == "" {
		return false, false, false
	}
	title := nameKey(k.Channel)
	if title == "" { // the login was made before the title was kept, or YouTube did not say: ask once
		tk, err := c.ytToken(ctx)
		if err != nil {
			return false, false, false
		}
		t := c.ytChannelTitle(ctx, tk.Access)
		if t == "" {
			return false, false, false
		}
		c.mu.Lock()
		c.keys.YouTube.Channel = t
		c.saveLocked()
		c.mu.Unlock()
		title = nameKey(t)
	}
	return true, false, u == title
}

func (c *connections) kickRole(user string) (known, subscriber, owner bool) {
	u := nameKey(user)
	c.mu.Lock()
	login := c.keys.Kick.Login
	c.mu.Unlock()
	if u == "" || login == "" {
		return false, false, false
	}
	return true, false, u == nameKey(login)
}
