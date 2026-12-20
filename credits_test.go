// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCreditsListCountsEachPersonOnce(t *testing.T) {
	c := newCredits("")
	c.add([]creditEntry{{Platform: "rumble", Name: "Anna", Kind: "chat", Chatted: true}, {Platform: "rumble", Name: "@anna", Kind: "tip", Amount: 5, Chatted: true},
		{Platform: "rumble", Name: "Ben", Kind: "gift", Amount: 3}, {Platform: "rumble", Name: "Cleo", Kind: "sub"},
		{Platform: "myspace", Name: "x", Kind: "chat", Chatted: true}, {Platform: "rumble", Name: "  ", Kind: "chat"}})
	// the platform connection reports the same rant and gift, and a follower the chat cannot show
	c.platformEvent("rumble", "tip", "r1", "Anna", 5, "USD")
	c.platformEvent("rumble", "tip", "r1", "Anna", 5, "USD")
	c.platformEvent("rumble", "gift", "g1", "ben", 3, "")
	c.platformEvent("rumble", "follow", "f1", "Dora", 0, "")
	c.platformEvent("twitch", "tip", "t1", "Eli", 500, "bits")
	got := map[string]creditPerson{}
	for _, p := range c.list() {
		got[p.Name] = p
	}
	if len(got) != 5 {
		t.Fatalf("%+v", got)
	}
	if a := got["anna"]; !a.Chat || a.Rant != 5 {
		t.Fatalf("anna %+v", a)
	}
	if got["Ben"].Gifts != 3 || got["Ben"].Chat || !got["Cleo"].Sub || !got["Dora"].Follow || got["Eli"].Rant != 5 {
		t.Fatalf("%+v", got)
	}
}

func TestCreditsEmptyAfterTheHours(t *testing.T) {
	path := t.TempDir() + "/credits.json"
	c := newCredits(path)
	now := time.Now()
	c.now = func() time.Time { return now }
	c.add([]creditEntry{{Platform: "kick", Name: "A", Kind: "chat", Chatted: true}})
	now = now.Add(5 * time.Hour)
	if len(c.list()) != 1 {
		t.Fatal("gone too early")
	}
	// it is kept across a restart
	again := newCredits(path)
	again.now = c.now
	if len(again.list()) != 1 {
		t.Fatal("not kept")
	}
	now = now.Add(2 * time.Hour)
	if len(c.list()) != 0 {
		t.Fatal("still there after 7 hours without chat")
	}
}

func TestCreditsPageAndCalls(t *testing.T) {
	r := chatNewTestRelay()
	r.credits = newCredits("")
	call := func(path, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		w := httptest.NewRecorder()
		r.creditsCall(w, req)
		return w.Code
	}
	const id = "creditsabcdefgh123"
	get := func(uri string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, uri, nil)
		if !r.creditsPublic(w, req, req.URL.Path) {
			return 0, ""
		}
		return w.Code, w.Body.String()
	}
	if code, _ := get("/credits/data?id=" + id); code != 404 {
		t.Fatalf("an unknown id: %d", code)
	}
	page := chatListen(r, id)
	if call("/v1/credits/look", `{"id":"`+id+`","style":{"size":40},"hours":12}`) != 200 || r.credits.d.Hours != 12 {
		t.Fatal("look")
	}
	if line := <-page.ch; !strings.Contains(line, "event: credits") || !strings.Contains(line, "reload") {
		t.Fatal(line)
	}
	if call("/v1/credits/add", `{"entries":[{"platform":"youtube","name":"<b>Zed</b>","kind":"chat","chatted":true}]}`) != 200 {
		t.Fatal("add")
	}
	code, body := get("/credits/data?id=" + id)
	if code != 200 || !strings.Contains(body, "Zed") || !strings.Contains(body, `"size":40`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body = get("/credits/credits.html"); code != 200 || !strings.Contains(body, "credits.js") {
		t.Fatal("page")
	}
	if call("/v1/credits/roll", `{}`) != 200 || !strings.Contains(<-page.ch, "roll") {
		t.Fatal("roll")
	}
	if call("/v1/credits/reset", `{}`) != 200 || len(r.credits.list()) != 0 {
		t.Fatal("reset")
	}
	if call("/v1/credits/add", `nonsense`) != 400 || call("/v1/credits/look", `{"id":"x","style":{}}`) != 400 {
		t.Fatal("bad input accepted")
	}
}
