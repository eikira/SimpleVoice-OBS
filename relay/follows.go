// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Follows for the browser extension. A follow never shows in a chat, so the extension's "Shout-outs" (a line of the
// streamer's own in the chat for every new follower) learn about it here: every follow a platform connection of
// this program reports gets a number, and the extension asks for the ones after the last number it saw
// (GET /v1/follows?since=N, signed). Only names are kept, the last 100, in memory: after a restart the numbers
// start again and the extension starts over from the newest one.

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const followLogSize = 100

type followItem struct {
	Seq      int64  `json:"seq"`
	Platform string `json:"platform"`
	Name     string `json:"name"`
}

type followLog struct {
	mu    sync.Mutex
	seq   int64
	items []followItem
}

// add notes a follow. The same name on the same platform is noted once while it is in the list, so a viewer who
// follows, unfollows and follows again is not greeted twice.
func (l *followLog) add(platform, name string) {
	name = strings.TrimSpace(name)
	if platform == "" || name == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, it := range l.items {
		if it.Platform == platform && strings.EqualFold(it.Name, name) {
			return
		}
	}
	l.seq++
	l.items = append(l.items, followItem{Seq: l.seq, Platform: platform, Name: name})
	if len(l.items) > followLogSize {
		l.items = append([]followItem(nil), l.items[len(l.items)-followLogSize:]...)
	}
}

// since gives the newest number and the follows after n.
func (l *followLog) since(n int64) (int64, []followItem) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []followItem{}
	for _, it := range l.items {
		if it.Seq > n {
			out = append(out, it)
		}
	}
	return l.seq, out
}

// followsV1: GET /v1/follows?since=N (signed). The caller has already passed the signature check.
func (r *relay) followsV1(w http.ResponseWriter, req *http.Request) {
	n, _ := strconv.ParseInt(req.URL.Query().Get("since"), 10, 64)
	seq, items := r.follows.since(n)
	writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "seq": seq, "items": items})
}
