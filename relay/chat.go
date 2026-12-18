// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Chat lines (protocol 6). The extension reads the chat of Twitch, YouTube, Rumble and Kick and sends every line
// here as a "chatline" message. The relay only passes it on: to the ID it was sent to and to every ID in "to"
// (so one line can appear on the chat address of all platforms, on the address of one platform, and on the global
// address). A line goes out as the event "chat", never as a plain message, so the speech page ignores it.
// The look of the chat (the style) is kept per ID, so an address needs no style in its URL: the chat page asks
// GET /chat/style?id=. The style is set by the extension with the signed call POST /v1/chat/style.
//
//	OBS (read-only, only an ID):  /chat/chat.html?id=ID   (also /chat?id=ID; the global overlay shows it too when its ID has a style)
//	                              /chat/style?id=ID       (the style of that ID, or null)
//	control page (this network):  /chat/control.html?id=ID&k=KEY, POST /chat/control {act:"pin"|"unpin"|"delete", lid, id, k}
//	                              (the KEY is made by the extension and set with the style; only this computer or a device in the relay's own network may use it)
//	extension (signed):           POST /send?id=ID  {kind:"chatline", text, user, platform, to:[ID...]}
//	                              POST /v1/chat/style  {ids:[ID...], style:{...}|null}
//
// This file is the same in SimpleVoice OBS and in the VoiceStudio OBS Connector Relay; the files of the chat page
// (chatpage/) are copies of extension/chat/*, extension/lib/chatmaker.js and extension/lib/link.js.

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed chatpage/chat.html chatpage/chat.css chatpage/chat.js chatpage/chatmaker.js chatpage/link.js chatpage/control.html chatpage/control.js
var chatPage embed.FS

const (
	chatMaxStyle  = 32 * 1024 // one style, as text (each own sound is about 9 KB, there can be two)
	chatStyleCap  = 40 * 1024 // the body of POST /v1/chat/style
	chatMaxIDs    = 64        // IDs that keep a style
	chatMaxTo     = 8         // extra IDs one line may be sent to
	chatMaxPerReq = 16        // IDs one style call may set
)

// chatStyles keeps the style of each chat ID (as JSON text) and saves them to one small file.
type chatStyles struct {
	mu    sync.Mutex
	path  string
	byID  map[string]string
	order []string          // oldest first, so the oldest goes when there are too many
	keys  map[string]string // the control key of each chat ID (see chatControl)
}

func newChatStyles(path string) *chatStyles {
	c := &chatStyles{path: path, byID: map[string]string{}, keys: map[string]string{}}
	if path == "" {
		return c
	}
	if b, err := os.ReadFile(path); err == nil {
		var f struct {
			Styles map[string]json.RawMessage `json:"styles"`
			Order  []string                   `json:"order"`
			Keys   map[string]string          `json:"keys"`
		}
		if json.Unmarshal(b, &f) == nil {
			for id, k := range f.Keys {
				if idRe.MatchString(id) && chatKeyRe.MatchString(k) {
					c.keys[id] = k
				}
			}
			for _, id := range f.Order {
				if s, ok := f.Styles[id]; ok && idRe.MatchString(id) && len(s) <= chatMaxStyle {
					c.byID[id] = string(s)
					c.order = append(c.order, id)
				}
			}
		}
	}
	return c
}

func (c *chatStyles) saveLocked() {
	if c.path == "" {
		return
	}
	f := struct {
		Styles map[string]json.RawMessage `json:"styles"`
		Order  []string                   `json:"order"`
		Keys   map[string]string          `json:"keys"`
	}{map[string]json.RawMessage{}, c.order, c.keys}
	for id, s := range c.byID {
		f.Styles[id] = json.RawMessage(s)
	}
	b, err := json.Marshal(f)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(c.path), 0o755)
	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, c.path)
	}
}

func (c *chatStyles) get(id string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.byID[id]
	return s, ok
}

var chatKeyRe = regexp.MustCompile(`^[A-Za-z0-9]{16,40}$`)

// setKey keeps the control key of a chat ID; getKey returns it ("" if there is none).
func (c *chatStyles) setKey(id, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keys[id] = key
	c.saveLocked()
}

func (c *chatStyles) getKey(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keys[id]
}

// set stores a style (style "" deletes it).
func (c *chatStyles) set(id, style string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if style == "" {
		delete(c.byID, id)
		for i, o := range c.order {
			if o == id {
				c.order = append(c.order[:i], c.order[i+1:]...)
				break
			}
		}
		c.saveLocked()
		return
	}
	if _, ok := c.byID[id]; !ok {
		c.order = append(c.order, id)
		for len(c.order) > chatMaxIDs {
			delete(c.byID, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.byID[id] = style
	c.saveLocked()
}

// ---- the pages ---------------------------------------------------------------------------

// chatPublic serves the read-only parts that OBS loads. It returns true if it handled the request.
func (r *relay) chatPublic(w http.ResponseWriter, req *http.Request, path string) bool {
	file := ""
	ctype := ""
	switch path {
	case "/chat":
		if req.Method == http.MethodGet || req.Method == http.MethodHead {
			http.Redirect(w, req, "/chat/chat.html?"+req.URL.RawQuery, http.StatusFound)
			return true
		}
		return false
	case "/chat/chat.html":
		file, ctype = "chatpage/chat.html", "text/html; charset=utf-8"
	case "/chat/chat.css":
		file, ctype = "chatpage/chat.css", "text/css; charset=utf-8"
	case "/chat/chat.js":
		file, ctype = "chatpage/chat.js", "application/javascript; charset=utf-8"
	case "/chat/control":
		r.chatControl(w, req)
		return true
	case "/chat/control.html", "/chat/control.js":
		if !hostOK(req.Host) || !isControlClient(req.RemoteAddr) {
			fail(w, 403, "forbidden: the control page opens from this computer or from the relay's own network only")
			return true
		}
		file, ctype = "chatpage/control.html", "text/html; charset=utf-8"
		if path == "/chat/control.js" {
			file, ctype = "chatpage/control.js", "application/javascript; charset=utf-8"
		}
	case "/poll":
		if req.Method != http.MethodGet {
			return false
		}
		r.poll(w, req)
		return true
	case "/lib/link.js":
		file, ctype = "chatpage/link.js", "application/javascript; charset=utf-8"
	case "/lib/chatmaker.js":
		file, ctype = "chatpage/chatmaker.js", "application/javascript; charset=utf-8"
	case "/chat/style":
		if req.Method != http.MethodGet {
			return false
		}
		id := req.URL.Query().Get("id")
		if !idRe.MatchString(id) {
			fail(w, 400, "bad id")
			return true
		}
		out := map[string]interface{}{"ok": true, "style": nil}
		if r.chat != nil {
			if s, ok := r.chat.get(id); ok {
				out["style"] = json.RawMessage(s)
			}
		}
		writeJSON(w, 200, out)
		return true
	default:
		return false
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	b, err := chatPage.ReadFile(file)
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

// ---- orders from the control page ---------------------------------------------------------

// isControlClient: the request comes from this computer, or from a private address inside a network this computer
// is part of (the relay's own LAN). Never from the internet: a public address is refused.
func isControlClient(remote string) bool {
	if isLocalClient(remote) {
		return true
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return false
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, ifc := range ifs {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// chatControl is POST /chat/control {act:"pin"|"unpin"|"delete", lid, id, k}. Who may give orders: this computer or
// a device in the relay's own network (isControlClient), that knows a chat ID and its control key (made by the
// extension and set with the style), from the relay's own control page: a numeric or localhost host name, the page's
// own origin, and a header that another web page cannot send (the preflight does not allow it). The order goes to
// every open chat overlay, as a chat event, which the speech page ignores.
func (r *relay) chatControl(w http.ResponseWriter, req *http.Request) {
	o := req.Header.Get("Origin")
	if req.Method != http.MethodPost || !hostOK(req.Host) || !isControlClient(req.RemoteAddr) || req.Header.Get("X-Relay-Control") != "1" || o != "" && o != "http://"+req.Host {
		fail(w, 403, "forbidden")
		return
	}
	var in struct {
		Act string `json:"act"`
		Lid string `json:"lid"`
		ID  string `json:"id"`
		K   string `json:"k"`
	}
	if json.NewDecoder(io.LimitReader(req.Body, 1024)).Decode(&in) != nil || in.Lid == "" || len(in.Lid) > 40 || !idRe.MatchString(in.ID) {
		fail(w, 400, "invalid order")
		return
	}
	key := ""
	if r.chat != nil {
		key = r.chat.getKey(in.ID)
	}
	if key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(in.K)) != 1 {
		fail(w, 403, "wrong or missing control key: copy the Chat controls address again from the extension")
		return
	}
	order := map[string]interface{}{"v": 1}
	switch in.Act {
	case "pin", "unpin":
		order[in.Act] = in.Lid
	case "delete":
		order["x"] = []string{in.Lid}
	default:
		fail(w, 400, "invalid order")
		return
	}
	text, _ := json.Marshal(order)
	b, _ := json.Marshal(map[string]interface{}{"v": 1, "text": string(text), "ts": time.Now().UnixMilli()})
	writeJSON(w, 200, map[string]interface{}{"ok": true, "listeners": r.hub.all("event: chat\ndata: " + string(b) + "\n\n")})
}

// all sends one event to every listener of every room.
func (h *hub) all(line string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, room := range h.rooms {
		for c := range room {
			n++
			select {
			case c.ch <- line:
			default: // a stuck listener must not block the others
			}
		}
	}
	return n
}

// ---- lines -------------------------------------------------------------------------------

// isChatLine says whether a /send body is a chat line (it needs no voice).
func isChatLine(p map[string]interface{}) bool {
	k, _ := p["kind"].(string)
	return k == "chatline"
}

// sendChatLine passes one chat line to its rooms. The text is the extension's packed line (JSON, at most 2000
// characters); the relay does not look inside it, the chat page checks everything it draws.
func (r *relay) sendChatLine(w http.ResponseWriter, p map[string]interface{}, id string) {
	text, ok := str(p["text"], 2000)
	if !ok {
		fail(w, 400, "invalid payload")
		return
	}
	ev := map[string]interface{}{"v": 1, "text": text, "ts": time.Now().UnixMilli()}
	if s, ok := p["user"].(string); ok {
		ev["user"] = cut(s, 100)
	}
	if s, ok := p["platform"].(string); ok {
		ev["platform"] = cut(s, 30)
	}
	rooms := []string{id}
	if raw, ok := p["to"].([]interface{}); ok {
		for _, x := range raw {
			t, ok := x.(string)
			if !ok || !idRe.MatchString(t) || len(rooms) > chatMaxTo {
				continue
			}
			dup := false
			for _, e := range rooms {
				if e == t {
					dup = true
				}
			}
			if !dup {
				rooms = append(rooms, t)
			}
		}
	}
	b, _ := json.Marshal(ev)
	line := "event: chat\ndata: " + string(b) + "\n\n"
	n := 0
	for _, room := range rooms {
		n += r.hub.broadcast(room, line)
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "listeners": n})
}

// chatStyleCall is POST /v1/chat/style {ids:[...], style:{...}|null} (signed).
func (r *relay) chatStyleCall(w http.ResponseWriter, req *http.Request) {
	if r.chat == nil {
		fail(w, 503, "chat not available")
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, chatStyleCap+1))
	if err != nil || len(body) > chatStyleCap {
		chatV1JSON(w, 413, map[string]interface{}{"ok": false, "error": "bad body"})
		return
	}
	var in struct {
		IDs   []string        `json:"ids"`
		Style json.RawMessage `json:"style"`
		Key   string          `json:"key"`
	}
	if json.Unmarshal(body, &in) != nil || len(in.IDs) == 0 || len(in.IDs) > chatMaxPerReq {
		chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "invalid payload"})
		return
	}
	style := strings.TrimSpace(string(in.Style))
	if style == "null" || style == "" {
		style = ""
	} else {
		var probe map[string]interface{}
		var buf bytes.Buffer
		if json.Unmarshal([]byte(style), &probe) != nil || json.Compact(&buf, []byte(style)) != nil || buf.Len() > chatMaxStyle {
			chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "invalid style"})
			return
		}
		style = buf.String() // one line, so it can travel as one event
	}
	for _, id := range in.IDs {
		if !idRe.MatchString(id) {
			chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "bad id"})
			return
		}
	}
	if in.Key != "" && !chatKeyRe.MatchString(in.Key) {
		chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "invalid key"})
		return
	}
	for _, id := range in.IDs {
		r.chat.set(id, style)
		if in.Key != "" {
			r.chat.setKey(id, in.Key)
		}
		data := "null"
		if style != "" {
			data = style
		}
		r.hub.broadcast(id, "event: chatstyle\ndata: {\"style\":"+data+"}\n\n")
	}
	chatV1JSON(w, 200, map[string]interface{}{"ok": true})
}
