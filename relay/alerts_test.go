// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newTestAlerts(t *testing.T, files ...string) (*alerts, *hub, string) {
	t.Helper()
	h := newHub()
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	dir := t.TempDir()
	a := newAlerts(filepath.Join(dir, "alerts.json"), h, func(n string) bool { return have[n] })
	return a, h, dir
}

func listen(h *hub, id string) *client {
	c := &client{ch: make(chan string, 64)}
	h.add(id, c)
	return c
}

func TestStyleSanitizing(t *testing.T) {
	ok := func(n string) bool { return n == "party.webm" || n == "ding.m4a" }
	s := defaultStyle("twitch", "follow")
	s.Media, s.Sound = "party.webm", "ding.m4a"
	s.Size, s.Weight, s.Duration, s.Volume = 99999, 650, 5, 500
	s.Color, s.Font = "red; background:url(x)", "Bad;Font{}"
	s.BorderColors = []string{"#abc", "#112233", "javascript:1", "#445566", "#778899", "#aabbcc"}
	s.Text = "Hi {name}‮\x00\n<b>x</b>"
	c, err := sanitizeStyle(s, ok)
	if err != nil {
		t.Fatal(err)
	}
	if c.Size != 400 || c.Weight != 600 || c.Duration != 1000 || c.Volume != 100 || c.Color != "#ffffff" || c.Font != "Arial" {
		t.Fatalf("%+v", c)
	}
	if len(c.BorderColors) != 4 || c.BorderColors[0] != "#112233" {
		t.Fatalf("colors %v", c.BorderColors)
	}
	if strings.ContainsAny(c.Text, "‮\x00\n") {
		t.Fatalf("control characters stayed: %q", c.Text)
	}
	for _, bad := range []alertStyle{
		{Platform: "twitch", Event: "raid2"},
		{Platform: "rumble", Event: "raid"},
		func() alertStyle { x := defaultStyle("twitch", "follow"); x.Media = "../etc/passwd"; return x }(),
		func() alertStyle { x := defaultStyle("twitch", "follow"); x.Media = "nope.webm"; return x }(),
		func() alertStyle { x := defaultStyle("twitch", "follow"); x.Sound = "party.webm"; return x }(),
		func() alertStyle { x := defaultStyle("twitch", "tip"); x.Min, x.Max = 10, 5; return x }(),
	} {
		if _, err := sanitizeStyle(bad, ok); err == nil {
			t.Errorf("must be refused: %+v", bad)
		}
	}
}

func TestFillTextEscapesNothingButMarksParts(t *testing.T) {
	e := cleanEvent(alertEvent{Platform: "twitch", Kind: "tip", Name: "<img src=x onerror=alert(1)>", Amount: 5, Currency: "USD", Message: "hello\nworld‮"})
	p := fillText("{name} sent {amount}! {message}", e)
	var got []string
	for _, x := range p {
		got = append(got, x.T)
	}
	if strings.Join(got, "|") != "<img src=x onerror=alert(1)>| sent |5 USD|! |hello world" {
		t.Fatalf("%q", got)
	}
	// an empty message leaves no dangling space
	e.Message = ""
	p = fillText("{name} sent {amount}! {message}", e)
	if last := p[len(p)-1].T; last != "!" {
		t.Fatalf("%q", last)
	}
	// unknown placeholders and double braces stay as they are
	p = fillText("{{name}} {foo}", e)
	if p[0].T != "{" || p[len(p)-1].T != "} {foo}" {
		t.Fatalf("%+v", p)
	}
	// long input is cut
	long := cleanEvent(alertEvent{Name: strings.Repeat("a", 500), Message: strings.Repeat("b", 900)})
	if len([]rune(long.Name)) != 40 || len([]rune(long.Message)) != 200 {
		t.Fatalf("%d %d", len([]rune(long.Name)), len([]rune(long.Message)))
	}
	if cleanEvent(alertEvent{}).Name != "Someone" {
		t.Fatal("empty name")
	}
}

func TestPickByAmount(t *testing.T) {
	a, _, _ := newTestAlerts(t)
	mk := func(name string, min, max float64, on bool) {
		s := defaultStyle("twitch", "tip")
		s.Name, s.Min, s.Max, s.Enabled = name, min, max, on
		if _, err := a.saveStyle(s); err != nil {
			t.Fatal(err)
		}
	}
	mk("small", 0, 0, true)
	mk("big", 100, 0, true)
	mk("huge", 1000, 0, false) // switched off
	cases := map[float64]string{1: "small", 99.99: "small", 100: "big", 5000: "big"}
	for amount, want := range cases {
		s, ok := a.pick(alertEvent{Platform: "twitch", Kind: "tip", Amount: amount})
		if !ok || s.Name != want {
			t.Errorf("amount %v: %v %q, want %q", amount, ok, s.Name, want)
		}
	}
	if _, ok := a.pick(alertEvent{Platform: "twitch", Kind: "follow"}); ok {
		t.Error("no style for follow")
	}
	if _, ok := a.pick(alertEvent{Platform: "kick", Kind: "tip", Amount: 1}); ok {
		t.Error("styles are per platform")
	}
}

func TestEmitDeliversToPlatformAndGlobalAndSetsLimits(t *testing.T) {
	a, h, _ := newTestAlerts(t, "party.webm")
	s := defaultStyle("twitch", "follow")
	s.Media = "party.webm"
	if _, err := a.saveStyle(s); err != nil {
		t.Fatal(err)
	}
	d := a.snapshot()
	plat := listen(h, d.IDs["twitch"])
	glob := listen(h, d.Global)
	other := listen(h, d.IDs["kick"])
	// a platform is locked until the owner switches it on: nothing reaches OBS
	if n, why := a.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "Anna", ID: "e1"}); n != 0 || why != "locked" {
		t.Fatalf("locked platform: %d %q", n, why)
	}
	select {
	case <-plat.ch:
		t.Fatal("a locked platform must not deliver")
	default:
	}
	if err := a.setLocked("twitch", false); err != nil {
		t.Fatal(err)
	}
	n, why := a.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "Anna", ID: "e1"})
	if n != 2 || why != "" {
		t.Fatalf("%d %q", n, why)
	}
	line := <-plat.ch
	<-glob.ch
	if !strings.HasPrefix(line, "event: alert\ndata: {") || !strings.Contains(line, `"name":"party.webm"`) || !strings.Contains(line, `"type":"video"`) {
		t.Fatalf("%s", line)
	}
	select {
	case <-other.ch:
		t.Fatal("another platform's page must not get it")
	default:
	}
	// the same event id again is ignored
	if n, why := a.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "Anna", ID: "e1"}); n != 0 || why != "repeat" {
		t.Fatalf("repeat: %d %q", n, why)
	}
	// speed limit: a burst of 10, then refused
	passed := 0
	for i := 0; i < 40; i++ {
		if _, why := a.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "x"}); why == "" {
			passed++
		}
	}
	if passed > 10 || passed < 8 {
		t.Fatalf("burst of %d", passed)
	}
	// after some time it lets one through again
	now := time.Now()
	a.now = func() time.Time { return now.Add(3 * time.Second) }
	if _, why := a.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "later"}); why != "" {
		t.Fatalf("after waiting: %q", why)
	}
	if _, why := a.emit(alertEvent{Platform: "twitch", Kind: "bogus"}); why != "unknown event" {
		t.Fatalf("%q", why)
	}
}

func TestIDsSurviveRestartAndNewIDWorks(t *testing.T) {
	a, h, dir := newTestAlerts(t)
	before := a.snapshot()
	b := newAlerts(filepath.Join(dir, "alerts.json"), h, func(string) bool { return true })
	after := b.snapshot()
	if before.Global != after.Global || before.IDs["rumble"] != after.IDs["rumble"] || !idRe.MatchString(before.Global) {
		t.Fatalf("%v %v", before, after)
	}
	if a.roomOf(before.Global) != "global" || a.roomOf(before.IDs["kick"]) != "kick" || a.roomOf("nope1234") != "" || a.roomOf("") != "" {
		t.Fatal("roomOf")
	}
	old := before.IDs["twitch"]
	nid, err := a.newID("twitch")
	if err != nil || nid == old || a.roomOf(old) != "" || a.roomOf(nid) != "twitch" {
		t.Fatalf("newID %q %q %v", old, nid, err)
	}
	if _, err := a.newID("bogus"); err == nil {
		t.Fatal("unknown address")
	}
	// every platform starts locked
	for _, p := range platformOrder {
		if !a.snapshot().Locked[p] {
			t.Fatalf("%s must start locked", p)
		}
	}
	a.setLocked("kick", false)
	if a.snapshot().Locked["kick"] {
		t.Fatal("unlock")
	}
	if b := newAlerts(filepath.Join(dir, "alerts.json"), h, func(string) bool { return true }); b.snapshot().Locked["kick"] {
		t.Fatal("unlock must be kept")
	}
	// the file holds no secret of the pairing and is private
	if st, err := os.Stat(filepath.Join(dir, "alerts.json")); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		t.Errorf("alerts.json must be private, mode %v", st.Mode())
	}
}

func alertRelay(t *testing.T) *relay {
	t.Helper()
	r := signTestRelay(t)
	root := t.TempDir()
	r.media = newMediaMgr("", filepath.Join(root, "media"), filepath.Join(root, "work"))
	t.Cleanup(r.media.close)
	r.alerts = newAlerts(filepath.Join(root, "alerts.json"), r.hub, r.media.exists)
	r.media.usedBy = r.alerts.usedBy
	r.media.renamed = r.alerts.renameMedia
	return r
}

func TestPublicPagesAndMediaNeedAKnownID(t *testing.T) {
	r := alertRelay(t)
	os.WriteFile(filepath.Join(r.media.folder(), "ding.m4a"), []byte("sound"), 0o644)
	os.WriteFile(filepath.Join(r.media.folder(), ".media-index.json"), []byte("{}"), 0o644)
	d := r.alerts.snapshot()
	get := func(uri string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://192.168.1.5:8787"+uri, nil)
		req.RemoteAddr = otherPC // OBS may run on another computer
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := get("/alerts/media/ding.m4a"); w.Code != 404 {
		t.Fatalf("no id: %d", w.Code)
	}
	if w := get("/alerts/media/ding.m4a?id=guess12345"); w.Code != 404 {
		t.Fatalf("wrong id: %d", w.Code)
	}
	if w := get("/alerts/media/ding.m4a?id=" + d.IDs["rumble"]); w.Code != 200 || w.Body.String() != "sound" || w.Header().Get("Content-Type") != "audio/mp4" {
		t.Fatalf("right id: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if w := get("/alerts/media/.media-index.json?id=" + d.Global); w.Code != 404 {
		t.Fatalf("hidden: %d", w.Code)
	}
	if w := get("/alerts/media/..%2F..%2Fsettings.txt?id=" + d.Global); w.Code != 404 {
		t.Fatalf("escape: %d", w.Code)
	}
	if w := get("/alerts/media/%2e%2e/alerts.json?id=" + d.Global); w.Code != 404 {
		t.Fatalf("escape2: %d", w.Code)
	}
	if w := get("/alerts?id=" + d.Global); w.Code != 200 || !strings.Contains(w.Body.String(), "SVAlert") {
		t.Fatalf("page: %d", w.Code)
	}
	if w := get("/alerts/alert.js"); w.Code != 200 || !strings.Contains(w.Body.String(), "textContent") {
		t.Fatalf("js: %d", w.Code)
	}
	// the pages are read-only: nothing can be posted to them
	req := httptest.NewRequest("POST", "http://192.168.1.5:8787/alerts?id="+d.Global, strings.NewReader(`{"kind":"follow"}`))
	req.RemoteAddr = otherPC
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 405 {
		t.Fatalf("POST: %d", w.Code)
	}
}

func TestExtensionCallsAreSigned(t *testing.T) {
	r := alertRelay(t)
	secret := r.pairSecret()
	s := defaultStyle("rumble", "follow")
	r.alerts.saveStyle(s)
	do := func(method, uri string, body []byte, signed bool) (int, map[string]interface{}) {
		auth := ""
		if signed {
			auth, _ = signHeader(secret, method, uri, body, time.Now())
		}
		return callRelay(r, otherPC, method, uri, auth, body)
	}
	if code, _ := do("GET", "/v1/alerts/urls", nil, false); code != 401 {
		t.Fatalf("unsigned urls: %d", code)
	}
	code, m := do("GET", "/v1/alerts/urls", nil, true)
	if code != 200 {
		t.Fatalf("urls: %d %v", code, m)
	}
	g := m["global"].(map[string]interface{})
	if !strings.HasPrefix(g["url"].(string), "http://192.168.1.5:8787/overlay.html?id=") {
		t.Fatalf("global url %v", g["url"])
	}
	pl := m["platforms"].(map[string]interface{})["kick"].(map[string]interface{})
	if !strings.HasPrefix(pl["url"].(string), "http://192.168.1.5:8787/alerts?id=") || len(m["api"].(map[string]interface{})) != 4 {
		t.Fatalf("%v", m)
	}
	old := pl["id"].(string)
	code, m = do("POST", "/v1/alerts/newid", []byte(`{"which":"kick"}`), true)
	nw := m["platforms"].(map[string]interface{})["kick"].(map[string]interface{})["id"].(string)
	if code != 200 || nw == old {
		t.Fatalf("newid: %d", code)
	}
	if code, _ = do("POST", "/v1/alerts/newid", []byte(`{"which":"bogus"}`), true); code != 400 {
		t.Fatalf("bogus: %d", code)
	}
	// the test alert needs the signature too
	c := listen(r.hub, r.alerts.snapshot().IDs["rumble"])
	if code, _ = do("POST", "/v1/alerts/test", []byte(`{"platform":"rumble","kind":"follow"}`), false); code != 401 {
		t.Fatalf("unsigned test: %d", code)
	}
	if len(c.ch) != 0 {
		t.Fatal("an unsigned test must send nothing")
	}
	if code, m = do("POST", "/v1/alerts/test", []byte(`{"platform":"rumble","kind":"follow"}`), true); code != 200 || m["listeners"].(float64) != 1 {
		t.Fatalf("signed test: %d %v", code, m)
	}
	if line := <-c.ch; !strings.Contains(line, `"kind":"follow"`) {
		t.Fatal(line)
	}
	// a replayed signed request is refused
	body := []byte(`{"platform":"rumble","kind":"follow"}`)
	auth, _ := signHeader(secret, "POST", "/v1/alerts/test", body, time.Now())
	callRelay(r, otherPC, "POST", "/v1/alerts/test", auth, body)
	if code, _ := callRelay(r, otherPC, "POST", "/v1/alerts/test", auth, body); code != 401 {
		t.Fatalf("replay: %d", code)
	}
}

func TestPanelAlertCallsAreLocalOnly(t *testing.T) {
	r := alertRelay(t)
	call := func(remote, method, uri string, body string, hdr bool) (int, []byte) {
		req := httptest.NewRequest(method, "http://127.0.0.1:8787"+uri, strings.NewReader(body))
		req.RemoteAddr = remote
		if hdr {
			req.Header.Set("X-Relay-Panel", "1")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	if code, _ := call(otherPC, "GET", "/api/alerts", "", false); code != 403 {
		t.Fatalf("from another PC: %d", code)
	}
	code, b := call("127.0.0.1:1", "GET", "/api/alerts", "", false)
	var m struct {
		Urls   map[string]interface{}
		Locked map[string]bool
		Kinds  map[string][]map[string]string
		Api    map[string]apiState
	}
	if json.Unmarshal(b, &m) != nil || code != 200 || len(m.Kinds["twitch"]) != 5 || len(m.Kinds["rumble"]) != 4 || m.Api["kick"].State != "none" {
		t.Fatalf("%d %s", code, b)
	}
	if code, _ := call("127.0.0.1:1", "POST", "/api/alerts/style", `{}`, false); code != 403 {
		t.Fatalf("change without header: %d", code)
	}
	s := defaultStyle("kick", "follow")
	sb, _ := json.Marshal(s)
	code, b = call("127.0.0.1:1", "POST", "/api/alerts/style", string(sb), true)
	var saved struct{ Style alertStyle }
	json.Unmarshal(b, &saved)
	if code != 200 || saved.Style.ID == "" {
		t.Fatalf("save: %d %s", code, b)
	}
	if code, _ = call("127.0.0.1:1", "POST", "/api/alerts/test", `{"id":"`+saved.Style.ID+`"}`, true); code != 200 {
		t.Fatalf("test: %d", code)
	}
	// the editor tests the style as it is being edited, saved or not
	if code, b = call("127.0.0.1:1", "POST", "/api/alerts/test", `{"style":`+string(sb)+`}`, true); code != 200 || !bytes.Contains(b, []byte(`"listeners"`)) {
		t.Fatalf("test of an unsaved style: %d %s", code, b)
	}
	if code, _ = call("127.0.0.1:1", "POST", "/api/alerts/test", `{"style":{"platform":"kick","event":"nonsense"}}`, true); code != 400 {
		t.Fatalf("test of a broken style: %d", code)
	}
	if got := eventLabel("twitch", "tip"); got != "Cheer (bits)" {
		t.Fatalf("label: %s", got)
	}
	code, b = call("127.0.0.1:1", "POST", "/api/alerts/preview", string(sb), true)
	if code != 200 || !bytes.Contains(b, []byte(`"instruction"`)) || !bytes.Contains(b, []byte("ViewerName")) {
		t.Fatalf("preview: %d %s", code, b)
	}
	if code, _ = call("127.0.0.1:1", "POST", "/api/alerts/style/delete", `{"id":"`+saved.Style.ID+`"}`, true); code != 200 {
		t.Fatalf("delete: %d", code)
	}
}

func TestMediaDeleteAsksWhenAStyleUsesTheFile(t *testing.T) {
	r := alertRelay(t)
	os.WriteFile(filepath.Join(r.media.folder(), "party.webm"), []byte("x"), 0o644)
	s := defaultStyle("twitch", "follow")
	s.Media = "party.webm"
	if _, err := r.alerts.saveStyle(s); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://127.0.0.1:8787/api/media/delete", strings.NewReader(`{"name":"party.webm"}`))
	req.RemoteAddr = "127.0.0.1:1"
	req.Header.Set("X-Relay-Panel", "1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Twitch") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	req = httptest.NewRequest("POST", "http://127.0.0.1:8787/api/media/delete", strings.NewReader(`{"name":"party.webm","force":true}`))
	req.RemoteAddr = "127.0.0.1:1"
	req.Header.Set("X-Relay-Panel", "1")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
}

// a real SSE connection: the page gets the alert as an "alert" event and old speech listeners are not disturbed
func TestAlertArrivesOverEvents(t *testing.T) {
	r := alertRelay(t)
	srv := httptest.NewServer(r)
	defer srv.Close()
	s := defaultStyle("twitch", "follow")
	r.alerts.saveStyle(s)
	r.alerts.setLocked("twitch", false)
	id := r.alerts.snapshot().IDs["twitch"]
	resp, err := http.Get(srv.URL + "/events?id=" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	go func() {
		time.Sleep(200 * time.Millisecond)
		r.alerts.emit(alertEvent{Platform: "twitch", Kind: "follow", Name: "Zed"})
	}()
	var gotEvent, gotData string
	deadline := time.After(5 * time.Second)
	lines := make(chan string)
	go func() {
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	for gotData == "" {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatal("closed")
			}
			if strings.HasPrefix(l, "event: ") {
				gotEvent = l
			}
			if strings.HasPrefix(l, "data: {") {
				gotData = l
			}
		case <-deadline:
			t.Fatal("no alert")
		}
	}
	if gotEvent != "event: alert" || !strings.Contains(gotData, "Zed") {
		t.Fatalf("%q %q", gotEvent, gotData)
	}
}

func TestFirstExtensionKeepsItsAddress(t *testing.T) {
	r := alertRelay(t)
	secret := r.pairSecret()
	do := func(path, body string) map[string]interface{} {
		auth, _ := signHeader(secret, "POST", path, []byte(body), time.Now())
		code, m := callRelay(r, otherPC, "POST", path, auth, []byte(body))
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, m)
		}
		return m
	}
	m := do("/v1/alerts/adopt", `{"id":"my-ext-id-1234567890"}`)
	if m["global"].(map[string]interface{})["id"] != "my-ext-id-1234567890" {
		t.Fatalf("not adopted: %v", m["global"])
	}
	m = do("/v1/alerts/adopt", `{"id":"another-id-0987654321"}`)
	if m["global"].(map[string]interface{})["id"] != "my-ext-id-1234567890" {
		t.Fatal("a second extension must not take the address over")
	}
	if r.alerts.roomOf("my-ext-id-1234567890") != "global" {
		t.Fatal("the adopted id must reach the global room")
	}
	// after "New ID" the relay decides: adopting changes nothing
	do("/v1/alerts/newid", `{"which":"global"}`)
	g := r.alerts.snapshot().Global
	do("/v1/alerts/adopt", `{"id":"third-id-1122334455"}`)
	if r.alerts.snapshot().Global != g {
		t.Fatal("adopt after New ID")
	}
	// an id that a platform address already uses is refused
	r2 := alertRelay(t)
	if r2.alerts.adoptGlobal(r2.alerts.snapshot().IDs["rumble"]) {
		t.Fatal("a platform id must not become the global id")
	}
}

// The media box may reach far out of the picture (a tall picture as wide as the screen is over 300% high); the text box may not.
func TestStyleBoxLimits(t *testing.T) {
	s := alertStyle{Platform: "twitch", Event: "follow", Name: "x", MX: -400, MY: -108, MW: 100, MH: 316, TX: -400, TY: 900, TW: 900, TH: 900}
	out, err := sanitizeStyle(s, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if out.MX != -400 || out.MY != -108 || out.MW != 100 || out.MH != 316 {
		t.Fatalf("media box: %+v", out)
	}
	if out.TX != -50 || out.TY != 150 || out.TW != 200 || out.TH != 200 {
		t.Fatalf("text box: %+v", out)
	}
	s.MW, s.MH, s.MX = 9000, 0, 9000
	if out, _ = sanitizeStyle(s, func(string) bool { return true }); out.MW != 600 || out.MH != 1 || out.MX != 600 {
		t.Fatalf("limits: %+v", out)
	}
}

// Styles follow a media file that gets a new name (picture and sound).
func TestStylesFollowRenamedMedia(t *testing.T) {
	r := alertRelay(t)
	r.alerts.mu.Lock()
	r.alerts.data.Styles = append(r.alerts.data.Styles, alertStyle{ID: "s1", Platform: "twitch", Event: "follow", Name: "x", Media: "old.webm", Sound: "old.webm"}, alertStyle{ID: "s2", Platform: "twitch", Event: "sub", Name: "y", Media: "other.webm"})
	r.alerts.mu.Unlock()
	r.alerts.renameMedia("old.webm", "new.webm")
	s1, _ := r.alerts.style("s1")
	s2, _ := r.alerts.style("s2")
	if s1.Media != "new.webm" || s1.Sound != "new.webm" || s2.Media != "other.webm" {
		t.Fatalf("%+v %+v", s1, s2)
	}
}
