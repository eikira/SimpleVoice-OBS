package main

// GET /poll?id=ID&k=KEY is how the OBS pages hear from the relay. A browser (also the one inside OBS) opens only
// six connections to one address, and all Browser Sources share them: a page that keeps a connection open for
// itself (/events) takes one away, and with six pages nothing else loads any more, no video and no sound. So the
// pages do not stay connected: they ask ten times a second and hang up (lib/link.js).
//
// The first call (no KEY, or one the relay no longer knows) makes a waiting room for that page and returns its key.
// Every broadcast for the ID is put into the room; the next call takes it out. A room nobody asks for is removed.
// Answer: {"ok":true,"k":KEY,"ev":[["event","data"], ...]}; an event without a name is "message".

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

const (
	pollRoom    = 256  // events kept for one page between two calls
	pollMaxSize = 1000 // waiting rooms altogether
)

var pollIdle = 15 * time.Second // a page that did not ask for this long is gone (a variable for the tests)

type poller struct {
	c     *client
	timer *time.Timer
}

// poller returns the waiting room of a page, or makes one. An empty key means there is no space left.
func (h *hub) poller(id, key string) (string, *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p := h.pollers[id+"/"+key]; p != nil {
		p.timer.Reset(pollIdle)
		return key, p.c
	}
	if len(h.pollers) >= pollMaxSize {
		return "", nil
	}
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", nil
	}
	key = hex.EncodeToString(b)
	p := &poller{c: &client{ch: make(chan string, pollRoom)}}
	if h.pollers == nil {
		h.pollers = map[string]*poller{}
	}
	if h.rooms[id] == nil {
		h.rooms[id] = map[*client]struct{}{}
	}
	h.rooms[id][p.c] = struct{}{}
	h.pollers[id+"/"+key] = p
	p.timer = time.AfterFunc(pollIdle, func() {
		h.mu.Lock()
		delete(h.pollers, id+"/"+key)
		h.mu.Unlock()
		h.remove(id, p.c)
	})
	return key, p.c
}

// pollEvent turns one line of the event stream into name and data. Keep-alive lines are not events.
func pollEvent(line string) (ev [2]string, ok bool) {
	ev[0] = "message"
	for _, l := range strings.Split(line, "\n") {
		if v, found := strings.CutPrefix(l, "event: "); found {
			ev[0] = v
		} else if v, found := strings.CutPrefix(l, "data: "); found {
			ev[1], ok = v, true
		}
	}
	return ev, ok
}

func (r *relay) poll(w http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	key, c := r.hub.poller(id, req.URL.Query().Get("k"))
	if c == nil {
		fail(w, 429, "too many pages")
		return
	}
	out := [][2]string{}
	for len(out) < pollRoom {
		select {
		case line := <-c.ch:
			if ev, ok := pollEvent(line); ok {
				out = append(out, ev)
			}
			continue
		default:
		}
		break
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "k": key, "ev": out})
}
