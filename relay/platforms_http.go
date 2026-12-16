// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
)

// platformPanel: /api/platform (the panel; changes need the panel header and a local client).
func (r *relay) platformPanel(w http.ResponseWriter, req *http.Request) {
	c := r.conns
	if c == nil {
		fail(w, 503, "platforms not available")
		return
	}
	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/api/platform":
		st := c.states()
		logins := map[string]map[string]string{}
		c.mu.Lock()
		for p, f := range c.logins {
			if f.userCode != "" {
				logins[p] = map[string]string{"code": f.userCode, "url": f.url}
			}
		}
		have := map[string]bool{"rumble": c.keys.Rumble.Key != "", "twitch": c.keys.Twitch.Refresh != "", "youtube": c.keys.YouTube.Refresh != "", "kick": c.keys.Kick.Refresh != ""}
		clients := map[string]string{"twitch": c.keys.Twitch.ClientID, "youtube": c.keys.YouTube.ClientID, "kick": c.keys.Kick.ClientID}
		c.mu.Unlock()
		writeJSONNoCORS(w, 200, map[string]interface{}{"state": st, "logins": logins, "connected": have, "clients": clients})
	case req.Method == http.MethodPost && req.URL.Path == "/api/platform/connect":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Platform, Key, ClientID, Secret string
		}
		if json.NewDecoder(io.LimitReader(req.Body, 16<<10)).Decode(&b) != nil {
			speechError(w, 400, "Bad request.")
			return
		}
		ctx := req.Context()
		switch b.Platform {
		case "rumble":
			if err := c.connectRumble(ctx, b.Key); err != nil {
				speechError(w, 400, err.Error())
				return
			}
			writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true})
		case "twitch":
			f, err := c.startTwitch(c.ctx, b.ClientID)
			if err != nil {
				speechError(w, 400, err.Error())
				return
			}
			writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "code": f.userCode, "url": f.url})
		case "youtube":
			f, err := c.startYouTube(c.ctx, b.ClientID, b.Secret)
			if err != nil {
				speechError(w, 400, err.Error())
				return
			}
			writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "code": f.userCode, "url": f.url})
		case "kick":
			u, err := c.startKick(b.ClientID, b.Secret, "http://"+req.Host+"/kick/callback")
			if err != nil {
				speechError(w, 400, err.Error())
				return
			}
			writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "open": u})
		default:
			speechError(w, 400, "Unknown platform.")
		}
	case req.Method == http.MethodPost && req.URL.Path == "/api/platform/disconnect":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ Platform string }
		json.NewDecoder(io.LimitReader(req.Body, 1<<10)).Decode(&b)
		if _, ok := alertPlatformKinds[b.Platform]; !ok {
			speechError(w, 400, "Unknown platform.")
			return
		}
		c.disconnect(b.Platform)
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true})
	default:
		fail(w, 404, "not found")
	}
}

// kickCallback is where Kick sends the browser back after the user allowed access. Only this computer may use it.
func (r *relay) kickCallback(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	msg := "Kick is connected. You can close this page."
	if r.conns == nil || !isLocalClient(req.RemoteAddr) || !hostOK(req.Host) {
		w.WriteHeader(403)
		msg = "Not allowed."
	} else if err := r.conns.finishKick(req.Context(), req.URL.Query().Get("code"), req.URL.Query().Get("state")); err != nil {
		w.WriteHeader(400)
		msg = err.Error()
	}
	io.WriteString(w, "<!doctype html><meta charset=utf-8><title>SimpleVoice</title><body style=\"font:16px system-ui;padding:2em\">"+html.EscapeString(msg))
}

// rolesCheck: POST /v1/roles/check (signed). Body {"platform":"rumble|twitch|youtube|kick","user":"name"}. The extension still reads the
// badges in the chat; when those are not enough it asks whether a chat name is a subscriber or the channel owner.
func (r *relay) rolesCheck(w http.ResponseWriter, req *http.Request) {
	var b struct{ Platform, User string }
	if json.NewDecoder(io.LimitReader(req.Body, 4<<10)).Decode(&b) != nil || len(b.User) == 0 || len(b.User) > 80 {
		speechError(w, 400, "Bad request.")
		return
	}
	known, sub, owner := false, false, false
	if r.conns != nil {
		known, sub, owner = r.conns.roleOf(req.Context(), b.Platform, b.User)
	}
	writeJSONNoCORS(w, 200, map[string]interface{}{"known": known, "subscriber": sub, "owner": owner})
}
