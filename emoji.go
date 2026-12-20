// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Emoji overlay. The extension reads the chats and tells the relay which emojis were written and by what kind of
// viewer; the relay passes that on to the emoji pages, which decide what is shown and how it moves. The relay keeps
// only the look of each emoji address.
//
//	OBS (read-only, only an ID):  /emoji/emoji.html?id=ID, /emoji/look?id=ID
//	extension (signed):           POST /v1/emoji/add {items:[...]}
//	                              POST /v1/emoji/look {id, style|null}
//	                              POST /v1/emoji/do {action:"clear"|"test", items:[...]}
//
// The page gets the event "emoji" (poll.go): {items:[...]} or {do:"clear"|"reload"}.
// This file is the same in SimpleVoice OBS and in the VoiceStudio OBS Connector Relay; the files of the page
// (emojipage/) are copies of extension/emoji/* and extension/lib/emoji.js.

import (
	"bytes"
	"embed"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed emojipage/emoji.html emojipage/emoji.js emojipage/rules.js
var emojiPage embed.FS

const (
	emojiMaxLooks = 4
	emojiMaxLook  = 512 * 1024 // a look holds the user's own pictures
	emojiMaxItems = 60
)

type emotePart struct {
	C string `json:"c,omitempty"` // an emoji character
	U string `json:"u,omitempty"` // a platform's picture (https)
	N string `json:"n,omitempty"` // its name
}

type emojiItem struct {
	Platform string      `json:"platform"`
	User     string      `json:"user"`
	Roles    []string    `json:"roles,omitempty"`
	Kind     string      `json:"kind,omitempty"` // "", tip, gift, sub, follow
	Cmd      string      `json:"cmd,omitempty"`
	Words    []string    `json:"words,omitempty"` // :name: words, for the user's own pictures
	Emotes   []emotePart `json:"emotes,omitempty"`
}

func cleanEmojiItem(in emojiItem) emojiItem {
	out := emojiItem{Platform: cut(in.Platform, 20), User: creditName(in.User), Kind: in.Kind, Cmd: cut(in.Cmd, 20)}
	switch out.Kind {
	case "", "tip", "gift", "sub", "follow":
	default:
		out.Kind = ""
	}
	for i := 0; i < len(in.Roles) && i < 8; i++ {
		out.Roles = append(out.Roles, cut(in.Roles[i], 20))
	}
	for i := 0; i < len(in.Words) && i < 20; i++ {
		out.Words = append(out.Words, cut(in.Words[i], 24))
	}
	for i := 0; i < len(in.Emotes) && i < 40; i++ {
		e := in.Emotes[i]
		p := emotePart{C: cut(e.C, 32), N: cut(e.N, 40)}
		if strings.HasPrefix(e.U, "https://") && len(e.U) <= 300 {
			p.U = e.U
		}
		if p.C != "" || p.U != "" || p.N != "" {
			out.Emotes = append(out.Emotes, p)
		}
	}
	return out
}

type emojiStore struct {
	mu    sync.Mutex
	path  string
	looks map[string]json.RawMessage
}

func newEmojiStore(path string) *emojiStore {
	s := &emojiStore{path: path, looks: map[string]json.RawMessage{}}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &s.looks)
		}
		if s.looks == nil {
			s.looks = map[string]json.RawMessage{}
		}
	}
	return s
}

func (s *emojiStore) saveLocked() {
	if s.path == "" {
		return
	}
	b, err := json.Marshal(s.looks)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(s.path), 0o755)
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path)
	}
}

func (s *emojiStore) look(id string) (json.RawMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.looks[id]
	return l, ok
}

func (s *emojiStore) ids() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for id := range s.looks {
		out = append(out, id)
	}
	return out
}

// emojiSend passes something to every emoji page.
func (r *relay) emojiSend(v interface{}) int {
	if r.emoji == nil {
		return 0
	}
	b, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	n := 0
	for _, id := range r.emoji.ids() {
		n += r.hub.broadcast(id, "event: emoji\ndata: "+string(b)+"\n\n")
	}
	return n
}

// emojiPublic serves what OBS loads. It returns true if it handled the request.
func (r *relay) emojiPublic(w http.ResponseWriter, req *http.Request, path string) bool {
	file, ctype := "", "application/javascript; charset=utf-8"
	switch path {
	case "/emoji/emoji.html":
		file, ctype = "emojipage/emoji.html", "text/html; charset=utf-8"
	case "/emoji/emoji.js":
		file = "emojipage/emoji.js"
	case "/lib/emoji.js":
		file = "emojipage/rules.js"
	case "/emoji/look":
		if req.Method != http.MethodGet || r.emoji == nil {
			return false
		}
		l, ok := r.emoji.look(req.URL.Query().Get("id"))
		cors(w)
		w.Header().Set("Cache-Control", "no-store")
		if !ok {
			writeJSON(w, 200, map[string]interface{}{"ok": false})
			return true
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "style": l})
		return true
	default:
		return false
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	b, err := emojiPage.ReadFile(file)
	if err != nil {
		fail(w, 404, "not found")
		return true
	}
	cors(w)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
	return true
}

// emojiCall is the extension's side. The caller has already passed the signature check.
func (r *relay) emojiCall(w http.ResponseWriter, req *http.Request) {
	if r.emoji == nil {
		chatV1JSON(w, 503, map[string]interface{}{"ok": false, "error": "emoji overlay not available"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, emojiMaxLook+1024))
	if err != nil || len(body) > emojiMaxLook+512 {
		chatV1JSON(w, 413, map[string]interface{}{"ok": false, "error": "too large: use smaller pictures"})
		return
	}
	bad := func() { chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "invalid payload"}) }
	var in struct {
		ID     string          `json:"id"`
		Style  json.RawMessage `json:"style"`
		Action string          `json:"action"`
		Items  []emojiItem     `json:"items"`
	}
	if json.Unmarshal(body, &in) != nil {
		bad()
		return
	}
	var items []emojiItem
	for i := 0; i < len(in.Items) && i < emojiMaxItems; i++ {
		items = append(items, cleanEmojiItem(in.Items[i]))
	}
	switch req.URL.Path {
	case "/v1/emoji/add":
		chatV1JSON(w, 200, map[string]interface{}{"ok": true, "listeners": r.emojiSend(map[string]interface{}{"items": items})})
	case "/v1/emoji/look":
		if !idRe.MatchString(in.ID) {
			bad()
			return
		}
		s := r.emoji
		style := strings.TrimSpace(string(in.Style))
		var buf bytes.Buffer
		if style != "" && style != "null" {
			var probe map[string]interface{}
			if json.Unmarshal(in.Style, &probe) != nil || json.Compact(&buf, in.Style) != nil {
				bad()
				return
			}
		}
		s.mu.Lock()
		if buf.Len() == 0 {
			delete(s.looks, in.ID)
		} else {
			if _, ok := s.looks[in.ID]; !ok && len(s.looks) >= emojiMaxLooks {
				s.looks = map[string]json.RawMessage{} // old addresses: only the ones in use matter
			}
			s.looks[in.ID] = json.RawMessage(buf.Bytes())
		}
		s.saveLocked()
		s.mu.Unlock()
		r.emojiSend(map[string]interface{}{"do": "reload"})
		chatV1JSON(w, 200, map[string]interface{}{"ok": true})
	case "/v1/emoji/do":
		switch in.Action {
		case "clear":
			chatV1JSON(w, 200, map[string]interface{}{"ok": true, "listeners": r.emojiSend(map[string]interface{}{"do": "clear"})})
		case "test":
			chatV1JSON(w, 200, map[string]interface{}{"ok": true, "listeners": r.emojiSend(map[string]interface{}{"items": items})})
		default:
			bad()
		}
	default:
		chatV1JSON(w, 404, map[string]interface{}{"ok": false, "error": "not found"})
	}
}
