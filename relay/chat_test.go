// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func chatTestRelay() *relay {
	r := chatNewTestRelay()
	return r
}

func chatListen(r *relay, id string) *client {
	c := &client{ch: make(chan string, 16)}
	r.hub.add(id, c)
	return c
}

func chatPost(r *relay, f func(http.ResponseWriter, *http.Request), body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f(w, httptest.NewRequest("POST", "/x", strings.NewReader(body)))
	return w
}

func TestChatLineGoesToItsRoomsAsAChatEvent(t *testing.T) {
	r := chatTestRelay()
	all, tw, other := chatListen(r, "chatabcdefgh1234"), chatListen(r, "chatabcdefgh1234-twitch"), chatListen(r, "chatabcdefgh1234-kick")
	var p map[string]interface{}
	json.Unmarshal([]byte(`{"kind":"chatline","text":"{\"v\":1}","user":"Anna","platform":"twitch","to":["chatabcdefgh1234-twitch","bad id","chatabcdefgh1234"]}`), &p)
	if !isChatLine(p) {
		t.Fatal("not recognised as a chat line")
	}
	w := httptest.NewRecorder()
	r.sendChatLine(w, p, "chatabcdefgh1234")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"listeners":2`) {
		t.Fatalf("answer %d %s", w.Code, w.Body.String())
	}
	for _, c := range []*client{all, tw} {
		select {
		case line := <-c.ch:
			if !strings.HasPrefix(line, "event: chat\n") || !strings.Contains(line, `"user":"Anna"`) {
				t.Fatalf("line %q", line)
			}
		default:
			t.Fatal("a room did not get the line")
		}
	}
	select {
	case line := <-other.ch:
		t.Fatalf("a room that was not named got %q", line)
	default:
	}
}

func TestChatLineNeedsTextButNoVoice(t *testing.T) {
	r := chatTestRelay()
	w := httptest.NewRecorder()
	r.sendChatLine(w, map[string]interface{}{"kind": "chatline"}, "chatabcdefgh1234")
	if w.Code != 400 {
		t.Fatalf("no text must be refused, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.sendChatLine(w, map[string]interface{}{"kind": "chatline", "text": strings.Repeat("x", 2001)}, "chatabcdefgh1234")
	if w.Code != 400 {
		t.Fatalf("too long must be refused, got %d", w.Code)
	}
	if isChatLine(map[string]interface{}{"kind": "chat"}) {
		t.Fatal("a line that is read aloud is not a chat line")
	}
}

func TestChatStyleIsKeptSentAndSaved(t *testing.T) {
	r := chatTestRelay()
	path := filepath.Join(t.TempDir(), "chat-styles.json")
	r.chat = newChatStyles(path)
	c := chatListen(r, "chatabcdefgh1234")
	w := chatPost(r, r.chatStyleCall, "{\"ids\":[\"chatabcdefgh1234\",\"overlayid123456\"],\"style\":{\"theme\":\"neon\",\n \"fs\":30}}")
	if w.Code != 200 {
		t.Fatalf("set: %d %s", w.Code, w.Body.String())
	}
	select {
	case line := <-c.ch:
		if line != "event: chatstyle\ndata: {\"style\":{\"theme\":\"neon\",\"fs\":30}}\n\n" {
			t.Fatalf("event %q", line)
		}
	default:
		t.Fatal("the listener was not told")
	}
	srv := httptest.NewRecorder()
	r.ServeHTTP(srv, httptest.NewRequest("GET", "/chat/style?id=overlayid123456", nil))
	if !strings.Contains(srv.Body.String(), `"theme":"neon"`) {
		t.Fatalf("style not served: %s", srv.Body.String())
	}
	again := newChatStyles(path) // after a restart
	if s, ok := again.get("overlayid123456"); !ok || !strings.Contains(s, "neon") {
		t.Fatal("the style was not saved")
	}
	chatPost(r, r.chatStyleCall, `{"ids":["overlayid123456"],"style":null}`)
	srv = httptest.NewRecorder()
	r.ServeHTTP(srv, httptest.NewRequest("GET", "/chat/style?id=overlayid123456", nil))
	if !strings.Contains(srv.Body.String(), `"style":null`) {
		t.Fatalf("style not removed: %s", srv.Body.String())
	}
	if chatPost(r, r.chatStyleCall, `{"ids":["x"],"style":{}}`).Code != 400 {
		t.Fatal("a bad id must be refused")
	}
	if chatPost(r, r.chatStyleCall, `{"ids":["chatabcdefgh1234"],"style":"text"}`).Code != 400 {
		t.Fatal("a style must be an object")
	}
}

func TestChatPagesAreServed(t *testing.T) {
	r := chatTestRelay()
	for path, want := range map[string]string{"/chat/chat.html": "<html", "/chat/chat.css": "msg", "/chat/chat.js": "ChatFX", "/lib/chatmaker.js": "VSChat"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/chat?id=abc12345", nil))
	if w.Code != 302 || w.Header().Get("Location") != "/chat/chat.html?id=abc12345" {
		t.Fatalf("redirect %d %s", w.Code, w.Header().Get("Location"))
	}
}
