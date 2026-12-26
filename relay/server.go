// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

//go:embed overlay.html
var overlayHTML []byte

//go:embed overlay.js
var overlayJS []byte

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

const maxBody = 16 * 1024

// ---- rooms (one per OBS ID) --------------------------------------------------------

type client struct{ ch chan string }

type hub struct {
	mu      sync.Mutex
	rooms   map[string]map[*client]struct{}
	pollers map[string]*poller // pages that ask instead of staying connected (poll.go)
}

func newHub() *hub { return &hub{rooms: map[string]map[*client]struct{}{}} }

func (h *hub) add(id string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[id] == nil {
		h.rooms[id] = map[*client]struct{}{}
	}
	h.rooms[id][c] = struct{}{}
}

func (h *hub) remove(id string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms[id], c)
	if len(h.rooms[id]) == 0 {
		delete(h.rooms, id)
	}
}

func (h *hub) count(id string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms[id])
}

// broadcast sends a line to every listener of an ID and returns how many there were.
func (h *hub) broadcast(id, line string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for c := range h.rooms[id] {
		n++
		select {
		case c.ch <- line:
		default: // a stuck listener must not block the others
		}
	}
	return n
}

func (h *hub) ping() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.rooms {
		for c := range set {
			select {
			case c.ch <- ": ping\n\n":
			default:
			}
		}
	}
}

// ---- helpers -----------------------------------------------------------------------

func cors(w http.ResponseWriter) {
	hd := w.Header()
	hd.Set("Access-Control-Allow-Origin", "*")
	hd.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	hd.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	hd.Set("Access-Control-Allow-Private-Network", "true")
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	cors(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]interface{}{"ok": false, "error": msg})
}

// jsLen counts UTF-16 units, so limits match what the browser-side code measures.
func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

func str(v interface{}, max int) (string, bool) {
	s, ok := v.(string)
	if !ok || s == "" || jsLen(s) > max {
		return "", false
	}
	return s, true
}

func cut(s string, max int) string {
	u := utf16.Encode([]rune(s))
	if len(u) > max {
		return string(utf16.Decode(u[:max]))
	}
	return s
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- payload -----------------------------------------------------------------------

type payload struct {
	V        int    `json:"v"`
	ID       string `json:"id"`
	Text     string `json:"text"`
	Voice    string `json:"voice"`
	Model    string `json:"model"`
	User     string `json:"user"`
	Command  string `json:"command"`
	Platform string `json:"platform"`
	TS       int64  `json:"ts"`
	// Intro is a short first clip in its own voice ("Paul says"), played before the message. Kind "chat"
	// marks a line read from the chat (not a command), and MaxQueue is how many such lines may wait; the
	// oldest waiting chat line is dropped first.
	Intro    *intro `json:"intro,omitempty"`
	Kind     string `json:"kind,omitempty"`
	MaxQueue int    `json:"maxQueue,omitempty"`
	// Gain makes one message louder or quieter on the OBS page (the donation voice), 0.1 to 1.5.
	Gain float64 `json:"gain,omitempty"`
	// Turn is set on the donation voice: the OBS page lets this line and the alert of the same donation take turns.
	Turn *turn `json:"turn,omitempty"`
	// Step times for the extension's "Debug timing" (see timing.go). Only present when the extension asks.
	Dbg *dbgInfo `json:"dbg,omitempty"`
}

type turn struct {
	Kind   string  `json:"kind"` // the alert's event: tip, gift, sub or raid
	Name   string  `json:"name"`
	Amount float64 `json:"amount"` // money or number of gifts, 0 when unknown
	Order  string  `json:"order"`  // the voice speaks "after" or "before" the alert
}

type intro struct {
	Text  string `json:"text"`
	Voice string `json:"voice"`
	Model string `json:"model,omitempty"`
}

// protocolVersion tells the extension which features this relay understands. Protocol 4: every call of the
// extension is signed with the pairing secret (see sign.go), /info names the program (kind) and its version, and
// no speed or format is sent. Protocol 5 adds the alert addresses (/v1/alerts/*) and the signed role check
// (/v1/roles/check). Protocol 6 adds chat lines ("chatline" in /send, the pages under /chat, /v1/chat/style); the other calls are unchanged.
const protocolVersion = 6

// relayKind is the fixed program type this relay serves; the extension reads it from /info.
const relayKind = "simplevoice"

func validate(p map[string]interface{}) *payload {
	if p == nil {
		return nil
	}
	text, ok1 := str(p["text"], 2000)
	voice, ok2 := str(p["voice"], 200)
	if !ok1 || !ok2 {
		return nil
	}
	out := &payload{V: 3, Text: text, Voice: voice, Model: "omnivoice", TS: time.Now().UnixMilli()}
	if id, ok := str(p["id"], 64); ok {
		out.ID = id
	} else {
		out.ID = strconv.FormatInt(out.TS, 10) + randomHex(3)
	}
	if m, ok := str(p["model"], 100); ok {
		out.Model = m
	}
	if s, ok := p["user"].(string); ok {
		out.User = cut(s, 100)
	}
	if s, ok := p["command"].(string); ok {
		out.Command = cut(s, 50)
	}
	if s, ok := p["platform"].(string); ok {
		out.Platform = cut(s, 30)
	}
	if m, ok := p["turn"].(map[string]interface{}); ok {
		t := &turn{Order: "after"}
		t.Kind, _ = str(m["kind"], 10)
		t.Name, _ = str(m["name"], 100)
		if n, ok := m["amount"].(float64); ok && n > 0 {
			t.Amount = n
		}
		if m["order"] == "before" {
			t.Order = "before"
		}
		if t.Kind != "" {
			out.Turn = t
		}
	}
	if raw, present := p["intro"]; present && raw != nil {
		m, isMap := raw.(map[string]interface{})
		if !isMap {
			return nil
		}
		it, ok1 := str(m["text"], 300)
		iv, ok2 := str(m["voice"], 200)
		if !ok1 || !ok2 {
			return nil
		}
		in := &intro{Text: it, Voice: iv}
		if im, ok := str(m["model"], 100); ok {
			in.Model = im
		}
		out.Intro = in
	}
	if g, ok := p["gain"].(float64); ok && g > 0 && g != 1 {
		out.Gain = math.Max(0.1, math.Min(1.5, g))
	}
	if k, ok := p["kind"].(string); ok && k == "chat" {
		out.Kind = "chat"
		if mq, ok := p["maxQueue"].(float64); ok && mq >= 1 && mq <= 100 {
			out.MaxQueue = int(mq)
		}
	}
	out.Dbg = cleanDbg(p["dbg"])
	return out
}

func readBody(r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBody {
		return nil, fmt.Errorf("too large")
	}
	return b, nil
}

// ---- server ------------------------------------------------------------------------

type relay struct {
	hub      *hub
	quit     chan struct{}
	once     sync.Once
	eng      *engine
	voices   voiceStore
	ffmpeg   string       // path of ffmpeg, "" if not installed
	drafts   string       // recordings waiting for the user's review
	sounds   *soundbites  // sound clips played for :NAME: in a message (nil in tests that do not use them)
	media    *mediaMgr    // the media library and its converter (nil in tests that do not use it)
	chat     *chatStyles  // the look of each chat address (chat.go)
	credits  *credits     // who took part, for the credits roll (credits.go)
	emoji    *emojiStore  // the look of the emoji overlay (emoji.go)
	alerts   *alerts      // alert styles, OBS addresses and sending (nil in tests that do not use it)
	conns    *connections // the logins to the platforms (nil when none is set up)
	follows  followLog    // the last follows, for the extension's shout-outs (follows.go)
	backups  *backupMgr   // backup and restore (nil in tests that do not use it)
	pairFile string       // the secret that lets the browser extension add soundbites from another computer
	fmtOnce  sync.Once
	fmts     []string
	timing   timingStore // step times of messages that carry "dbg"
	extMu    sync.Mutex
	extVer   string    // the version of the browser extension that called last (it names itself in /status)
	extSeen  time.Time // and when
}

// extVerRe is what an extension version looks like: up to four numbers with dots.
var extVerRe = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){1,3}$`)

// noteExtension remembers which extension version called, from the "ext" value of a /status call.
func (r *relay) noteExtension(v string) {
	if !extVerRe.MatchString(v) {
		return
	}
	r.extMu.Lock()
	r.extVer, r.extSeen = v, time.Now()
	r.extMu.Unlock()
}

// extension returns the extension version seen in the last ten minutes ("" if none).
func (r *relay) extension() string {
	r.extMu.Lock()
	defer r.extMu.Unlock()
	if r.extVer == "" || time.Since(r.extSeen) > 10*time.Minute {
		return ""
	}
	return r.extVer
}

func newRelay(eng *engine, vs voiceStore) *relay {
	return &relay{
		eng:    eng,
		voices: vs,
		hub:    newHub(),
		chat:   newChatStyles(""),
		quit:   make(chan struct{}),
	}
}

func (r *relay) requestQuit() { r.once.Do(func() { close(r.quit) }) }

// isLoopback: the request comes from this computer (see isLocalClient in network.go).
func isLoopback(remote string) bool { return isLocalClient(remote) }

func (r *relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	path := req.URL.Path

	if req.Method == http.MethodOptions && strings.HasPrefix(path, "/v1/") {
		if guard(w, req) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	if req.Method == http.MethodOptions {
		cors(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if path == "/kick/webhook" && r.conns != nil { // signed by Kick; checked inside
		r.conns.webhook(w, req)
		return
	}
	if path == "/kick/callback" {
		r.kickCallback(w, req)
		return
	}

	if r.handleNetwork(w, req, path) {
		return
	}
	if r.chatPublic(w, req, path) {
		return
	}
	if r.creditsPublic(w, req, path) {
		return
	}
	if r.emojiPublic(w, req, path) {
		return
	}

	switch {
	case req.Method == http.MethodGet && (path == "/overlay.html" || path == "/overlay.js"):
		cors(w)
		if path == "/overlay.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(overlayHTML)
		} else {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(overlayJS)
		}

	case path == "/alerts" || strings.HasPrefix(path, "/alerts/"):
		r.alertsPublic(w, req)

	case strings.HasPrefix(path, "/v1/"):
		r.v1(w, req)

	case path == "/" || strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/panel/"):
		r.panel(w, req)

	case req.Method == http.MethodGet && path == "/info":
		st := r.eng.status()
		writeJSON(w, 200, map[string]interface{}{"ok": true, "name": "SimpleVoice OBS Relay", "kind": relayKind, "listening": listenHost(), "adapter": listenAdapter(), "version": version, "protocol": protocolVersion, "updateCheck": false,
			"latest": "", "updateAvailable": false, "downloadUrl": "", "engine": st.State})

	case req.Method == http.MethodPost && path == "/open-folder":
		// Opens the folder this program runs from. Same protection as /shutdown: this computer only,
		// and a custom header that a web page cannot send.
		if !isLoopback(req.RemoteAddr) || req.Header.Get("X-Relay-Open") != "1" {
			fail(w, 403, "forbidden")
			return
		}
		if err := openPath(appDir()); err != nil {
			fail(w, 500, "could not open the folder")
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "path": appDir()})

	case req.Method == http.MethodGet && path == "/status":
		if !r.pairedRelay(w, req) {
			return
		}
		if !idRe.MatchString(id) {
			fail(w, 400, "bad id")
			return
		}
		r.noteExtension(req.URL.Query().Get("ext"))
		writeJSON(w, 200, map[string]interface{}{"ok": true, "listeners": r.hub.count(id)})

	case req.Method == http.MethodGet && path == "/events":
		r.events(w, req, id)

	case req.Method == http.MethodPost && path == "/send":
		if r.pairedRelay(w, req) {
			r.send(w, req, id)
		}

	case path == "/dbg" || path == "/dbg/clear":
		r.timingHTTP(w, req, id)

	case req.Method == http.MethodPost && path == "/shutdown":
		// Only from this computer, and only with a custom header (a web page cannot add one
		// without a CORS preflight, which this server refuses for that header).
		if !isLoopback(req.RemoteAddr) || req.Header.Get("X-Relay-Stop") != "1" {
			fail(w, 403, "forbidden")
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true})
		go func() { time.Sleep(150 * time.Millisecond); r.requestQuit() }()

	default:
		fail(w, 404, "not found")
	}
}

func (r *relay) events(w http.ResponseWriter, req *http.Request, id string) {
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "streaming unsupported")
		return
	}
	cors(w)
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream; charset=utf-8")
	hd.Set("Cache-Control", "no-cache, no-transform")
	hd.Set("Connection", "keep-alive")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	io.WriteString(w, "retry: 2000\n\n")
	fl.Flush()
	c := &client{ch: make(chan string, 64)}
	r.hub.add(id, c)
	defer r.hub.remove(id, c)
	for {
		select {
		case line := <-c.ch:
			if _, err := io.WriteString(w, line); err != nil {
				return
			}
			fl.Flush()
		case <-req.Context().Done():
			return
		case <-r.quit:
			return
		}
	}
}

func (r *relay) send(w http.ResponseWriter, req *http.Request, id string) {
	recv := time.Now().UnixMilli()
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	body, err := readBody(req)
	if err != nil {
		fail(w, 413, "bad body")
		return
	}
	var parsed map[string]interface{}
	if json.Unmarshal(body, &parsed) != nil {
		fail(w, 400, "invalid json")
		return
	}
	if isChatLine(parsed) { // a chat line for the chat pages: no voice, never spoken (chat.go)
		r.sendChatLine(w, parsed, id)
		return
	}
	p := validate(parsed)
	if p == nil {
		fail(w, 400, "invalid payload")
		return
	}
	// no alert will come (no style for it, platform locked or not connected): the voice does not wait
	if p.Turn != nil && !r.expectsAlert(id, p.Platform, p.Turn.Kind) {
		p.Turn = nil
	}
	if p.Dbg != nil {
		p.Dbg.T["rs"] = recv
		p.Dbg.T["rb"] = time.Now().UnixMilli()
	}
	data, _ := json.Marshal(p)
	n := r.hub.broadcast(id, "data: "+string(data)+"\n\n")
	cmd := "message"
	if p.Command != "" {
		cmd = "!" + p.Command
	}
	suffix := "s"
	if n == 1 {
		suffix = ""
	}
	logf("%s... %s -> voice \"%s\" (%d OBS listener%s)", id[:4], cmd, p.Voice, n, suffix)
	writeJSON(w, 200, map[string]interface{}{"ok": true, "listeners": n})
}
