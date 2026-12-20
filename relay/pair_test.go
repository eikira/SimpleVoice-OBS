// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestEveryExtensionCallNeedsTheSecret(t *testing.T) {
	r := newRelay(nil, voiceStore{dir: t.TempDir()})
	r.pairFile = filepath.Join(t.TempDir(), "pairing-secret.txt")
	srv := httptest.NewServer(r)
	defer srv.Close()
	secret := r.pairSecret()
	const id = "abcdefgh1234"
	body := `{"text":"hi","voice":"a"}`
	calls := []struct{ method, path string }{{"POST", "/send?id=" + id}, {"GET", "/status?id=" + id}, {"GET", "/dbg?id=" + id}, {"POST", "/dbg/clear?id=" + id}}
	for _, c := range calls {
		for _, auth := range []string{"", "Bearer nope", secret} { // a bare secret without "Bearer " is refused too
			req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(body))
			if auth != "" {
				req.Header.Set("Authorization", auth)
			}
			resp, _ := http.DefaultClient.Do(req)
			resp.Body.Close()
			if resp.StatusCode != 401 {
				t.Errorf("%s %s auth=%q: %d", c.method, c.path, auth, resp.StatusCode)
			}
		}
		req, _ := http.NewRequest(c.method, srv.URL+c.path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+secret)
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s %s with the secret: %d", c.method, c.path, resp.StatusCode)
		}
	}
	// the OBS page keeps working with the ID only: its record post and the overlay (/info is checked in the engine tests)
	resp, _ := http.Post(srv.URL+"/dbg?id="+id, "application/json", strings.NewReader(`{"n":1,"t":{"oe":1}}`))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("the OBS page's /dbg post must stay open: %d", resp.StatusCode)
	}
	for _, p := range []string{"/overlay.html", "/overlay.js"} {
		resp, _ := http.Get(srv.URL + p)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Errorf("%s must stay open: %d", p, resp.StatusCode)
		}
	}
}

func TestPayloadHasNoSpeedFormatOrEndpoint(t *testing.T) {
	p := validate(map[string]interface{}{"text": "hi", "voice": "a", "speed": 2.0, "format": "mp3", "endpoint": "http://x/"})
	if p == nil || p.V != 3 || p.Model != "omnivoice" {
		t.Fatalf("payload: %+v", p)
	}
	if validate(map[string]interface{}{"text": "hi"}) != nil {
		t.Error("a voice is required")
	}
}

func TestPortKindAndMessage(t *testing.T) {
	mk := func(h http.HandlerFunc) (config, func()) {
		s := httptest.NewServer(h)
		host, port, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
		return config{host: host, port: port}, s.Close
	}
	cfg, stop := mk(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true,"kind":"voicestudio","protocol":3}`))
	})
	defer stop()
	if k := portKind(cfg); k != "voicestudio" {
		t.Fatalf("kind: %q", k)
	}
	if m := portBusyMessage(cfg, "voicestudio"); !strings.Contains(m, "VoiceStudio OBS Connector Relay is already running") || !strings.Contains(m, cfg.port) {
		t.Errorf("message: %s", m)
	}
	cfg2, stop2 := mk(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`hello`)) })
	defer stop2()
	if k := portKind(cfg2); k != "" || !strings.Contains(portBusyMessage(cfg2, ""), "another program") {
		t.Errorf("other program: %q", k)
	}
	cfg3, stop3 := mk(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"kind":"simplevoice"}`)) })
	defer stop3()
	if portKind(cfg3) != relayKind {
		t.Error("this relay must recognise itself")
	}
	if _, err := strconv.Atoi(cfg3.port); err != nil {
		t.Fatal(err)
	}
}
