// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmojiLookLinesAndPages(t *testing.T) {
	r := chatNewTestRelay()
	r.emoji = newEmojiStore(t.TempDir() + "/emoji-looks.json")
	call := func(path, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		w := httptest.NewRecorder()
		r.emojiCall(w, req)
		return w.Code
	}
	get := func(uri string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, uri, nil)
		if !r.emojiPublic(w, req, req.URL.Path) {
			return 0, ""
		}
		return w.Code, w.Body.String()
	}
	const id = "emojiabcdefgh1234"
	if _, body := get("/emoji/look?id=" + id); !strings.Contains(body, `"ok":false`) {
		t.Fatal(body)
	}
	page := chatListen(r, id)
	if call("/v1/emoji/look", `{"id":"`+id+`","style":{"move":"rain"}}`) != 200 || !strings.Contains(<-page.ch, "reload") {
		t.Fatal("look")
	}
	if _, body := get("/emoji/look?id=" + id); !strings.Contains(body, `"move":"rain"`) {
		t.Fatal(body)
	}
	if newEmojiStore(r.emoji.path).ids()[0] != id {
		t.Fatal("not kept")
	}
	if call("/v1/emoji/add", `{"items":[{"platform":"rumble","user":"A","kind":"bogus","emotes":[{"c":"x"},{"u":"http://no"},{"u":"https://yes/a.gif","n":"a"}]}]}`) != 200 {
		t.Fatal("add")
	}
	line := <-page.ch
	if !strings.Contains(line, "event: emoji") || !strings.Contains(line, "https://yes/a.gif") || strings.Contains(line, "http://no") || strings.Contains(line, "bogus") {
		t.Fatal(line)
	}
	if call("/v1/emoji/do", `{"action":"clear"}`) != 200 || !strings.Contains(<-page.ch, `"do":"clear"`) {
		t.Fatal("clear")
	}
	for _, f := range []string{"/emoji/emoji.html", "/emoji/emoji.js", "/lib/emoji.js"} {
		if code, body := get(f); code != 200 || len(body) < 100 {
			t.Fatal(f)
		}
	}
	if call("/v1/emoji/look", `{"id":"`+id+`","style":null}`) != 200 || len(r.emoji.ids()) != 0 {
		t.Fatal("delete")
	}
	if call("/v1/emoji/look", `{"id":"x","style":{}}`) != 400 || call("/v1/emoji/do", `{"action":"explode"}`) != 400 {
		t.Fatal("bad input accepted")
	}
}
