// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The chat controls: who may give an order, and that the order reaches every open overlay.
func TestChatControlNeedsTheKeyAndTheRightNetwork(t *testing.T) {
	r := chatTestRelay()
	r.chat = newChatStyles("")
	const id, key = "chatabcdefgh1234", "AbCdEfGhIjKlMnOpQrStUv"
	if chatPost(r, r.chatStyleCall, `{"ids":["`+id+`"],"style":{},"key":"`+key+`"}`).Code != 200 {
		t.Fatal("the style call refused a valid key")
	}
	if chatPost(r, r.chatStyleCall, `{"ids":["`+id+`"],"style":{},"key":"short"}`).Code != 400 {
		t.Fatal("a short key was accepted")
	}
	c := chatListen(r, "overlayid123456")
	order := func(remote, body string, header bool) int {
		req := httptest.NewRequest(http.MethodPost, "/chat/control", strings.NewReader(body))
		req.Host, req.RemoteAddr = "127.0.0.1:8787", remote
		if header {
			req.Header.Set("X-Relay-Control", "1")
		}
		w := httptest.NewRecorder()
		r.chatControl(w, req)
		return w.Code
	}
	good := `{"act":"delete","lid":"a-1","id":"` + id + `","k":"` + key + `"}`
	if order("127.0.0.1:5000", good, true) != 200 {
		t.Fatal("this computer with the right key was refused")
	}
	select {
	case line := <-c.ch:
		if !strings.Contains(line, `\"x\":[\"a-1\"]`) {
			t.Fatalf("the overlay got %q", line)
		}
	default:
		t.Fatal("the order did not reach the overlay")
	}
	if order("127.0.0.1:5000", `{"act":"delete","lid":"a-1","id":"`+id+`","k":"wrongwrongwrongwrong1"}`, true) != 403 {
		t.Fatal("a wrong key was accepted")
	}
	if order("127.0.0.1:5000", `{"act":"delete","lid":"a-1","id":"chatother1234567","k":"`+key+`"}`, true) != 403 {
		t.Fatal("a key for another chat ID was accepted")
	}
	if order("127.0.0.1:5000", good, false) != 403 {
		t.Fatal("an order without the header was accepted")
	}
	if order("203.0.113.9:5000", good, true) != 403 {
		t.Fatal("an address from the internet was accepted")
	}
	if !isControlClient("127.0.0.1:1") || isControlClient("8.8.8.8:1") || isControlClient("[2001:db8::1]:1") {
		t.Fatal("isControlClient")
	}
}

func TestChatControlKeySurvivesARestart(t *testing.T) {
	path := t.TempDir() + "/chat-styles.json"
	a := newChatStyles(path)
	a.set("chatabcdefgh1234", `{"theme":"neon"}`)
	a.setKey("chatabcdefgh1234", "AbCdEfGhIjKlMnOpQrStUv")
	if b := newChatStyles(path); b.getKey("chatabcdefgh1234") != "AbCdEfGhIjKlMnOpQrStUv" {
		t.Fatal("the key was not kept")
	}
}
