// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	vecSecret = "0123456789abcdef01234567"
	vecNonce  = "0123456789abcdef0123456789abcdef"
)

// The same two vectors sit in the extension's tests (made with Python's hmac, not with this code), so both
// sides must produce the same signature.
func TestSignatureVectors(t *testing.T) {
	if got := computeSig(vecSecret, "POST", "/send?id=abc_DEF-12", 1733300000000, vecNonce, []byte(`{"text":"hi"}`)); got != "f1ba5c1fa01bf49674db1a6e3b318ba7fe7378d8f1d3090568249f298dd940b8" {
		t.Errorf("POST vector: %s", got)
	}
	if got := computeSig(vecSecret, "GET", "/status?id=x", 1733300000000, vecNonce, nil); got != "03dab118ded1d6e7ff193b7bface0257f4dbe8f65a2e8b3fe1df8ade73a0c94e" {
		t.Errorf("GET vector: %s", got)
	}
}

func signHeader(secret, method, uri string, body []byte, at time.Time) (string, string) {
	nb := make([]byte, 16)
	rand.Read(nb)
	n := hex.EncodeToString(nb)
	t := at.UnixMilli()
	return "SV4 t=" + strconv.FormatInt(t, 10) + " n=" + n + " s=" + computeSig(secret, method, uri, t, n, body), n
}

// call sends a request into the relay as a client at the given address (no network involved).
func callRelay(r *relay, remote, method, uri, auth string, body []byte) (int, map[string]interface{}) {
	req := httptest.NewRequest(method, "http://192.168.1.5:8787"+uri, bytes.NewReader(body))
	req.RemoteAddr = remote
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var m map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func signTestRelay(t *testing.T) *relay {
	t.Helper()
	r := newRelay(newEngine(engineCfg{}), voiceStore{dir: t.TempDir()})
	r.pairFile = t.TempDir() + "/pairing-secret.txt"
	return r
}

const otherPC = "203.0.113.9:50000" // an address that is not this computer

func TestSignedCallsFromAnotherComputer(t *testing.T) {
	r := signTestRelay(t)
	secret := r.pairSecret()
	uri := "/status?id=abcdef12"
	now := time.Now()

	h, _ := signHeader(secret, "GET", uri, nil, now)
	if code, m := callRelay(r, otherPC, "GET", uri, h, nil); code != 200 || m["ok"] != true {
		t.Fatalf("a signed call must pass: %d %v", code, m)
	}
	// the plain secret from another computer is refused, even though it is right
	if code, m := callRelay(r, otherPC, "GET", uri, "Bearer "+secret, nil); code != 401 || !strings.Contains(m["error"].(string), "sign") {
		t.Fatalf("Bearer from another computer: %d %v", code, m)
	}
	// from this computer the plain secret still works
	if code, _ := callRelay(r, "127.0.0.1:50000", "GET", uri, "Bearer "+secret, nil); code != 200 {
		t.Fatalf("Bearer from this computer: %d", code)
	}
	// nothing at all
	if code, _ := callRelay(r, otherPC, "GET", uri, "", nil); code != 401 {
		t.Fatalf("no secret: %d", code)
	}
}

func TestSignatureCannotBeReusedOrChanged(t *testing.T) {
	r := signTestRelay(t)
	secret := r.pairSecret()
	now := time.Now()
	uri := "/status?id=abcdef12"

	// wrong secret
	h, _ := signHeader("ffffffffffffffffffffffff", "GET", uri, nil, now)
	if code, _ := callRelay(r, otherPC, "GET", uri, h, nil); code != 401 {
		t.Errorf("wrong secret: %d", code)
	}
	// the same request twice: the second one is a replay
	h, _ = signHeader(secret, "GET", uri, nil, now)
	if code, _ := callRelay(r, otherPC, "GET", uri, h, nil); code != 200 {
		t.Fatalf("first: %d", code)
	}
	if code, m := callRelay(r, otherPC, "GET", uri, h, nil); code != 401 || !strings.Contains(m["error"].(string), "already") {
		t.Errorf("replay: %d %v", code, m)
	}
	// a signature for one address does not work for another (id changed)
	h, _ = signHeader(secret, "GET", uri, nil, now)
	if code, _ := callRelay(r, otherPC, "GET", "/status?id=zzzzzzzz", h, nil); code != 401 {
		t.Errorf("changed address: %d", code)
	}
	// ... nor for another method
	h, _ = signHeader(secret, "GET", "/send?id=abcdef12", nil, now)
	if code, _ := callRelay(r, otherPC, "POST", "/send?id=abcdef12", h, []byte(`{}`)); code != 401 {
		t.Errorf("changed method: %d", code)
	}
	// a changed body (the text of a message)
	good := []byte(`{"text":"hello"}`)
	h, _ = signHeader(secret, "POST", "/send?id=abcdef12", good, now)
	if code, _ := callRelay(r, otherPC, "POST", "/send?id=abcdef12", h, []byte(`{"text":"hullo"}`)); code != 401 {
		t.Errorf("changed body: %d", code)
	}
	// a request that was not changed passes (and the failed tries above did not use up its one-time value)
	h, _ = signHeader(secret, "POST", "/send?id=abcdef12", good, now)
	if code, m := callRelay(r, otherPC, "POST", "/send?id=abcdef12", h, good); code == 401 {
		t.Errorf("a good signed body was refused: %d %v", code, m)
	}
}

func TestSignatureClockWindow(t *testing.T) {
	r := signTestRelay(t)
	secret := r.pairSecret()
	uri := "/status?id=abcdef12"
	for _, d := range []time.Duration{-90 * time.Second, 90 * time.Second} {
		h, _ := signHeader(secret, "GET", uri, nil, time.Now().Add(d))
		code, m := callRelay(r, otherPC, "GET", uri, h, nil)
		if code != 401 || m["clock"] != true {
			t.Fatalf("off by %v: %d %v", d, code, m)
		}
		rt, _ := m["time"].(float64)
		if diff := time.Now().UnixMilli() - int64(rt); diff < -2000 || diff > 2000 {
			t.Errorf("the answer must carry the relay's time, got %v", m["time"])
		}
	}
	// 30 seconds off is inside the window
	h, _ := signHeader(secret, "GET", uri, nil, time.Now().Add(-30*time.Second))
	if code, _ := callRelay(r, otherPC, "GET", uri, h, nil); code != 200 {
		t.Errorf("30 s off: %d", code)
	}
}

func TestMalformedSignaturesAreRefused(t *testing.T) {
	r := signTestRelay(t)
	uri := "/status?id=abcdef12"
	for _, h := range []string{
		"SV4", "SV4 ", "SV4 t=1 n=zz s=yy", "SV4 t=abc n=0123456789abcdef0123456789abcdef s=" + strings.Repeat("a", 64),
		"SV4 t=1733300000000 n=0123456789abcdef0123456789abcdef s=" + strings.Repeat("a", 63),
		"SV4 t=-5 n=0123456789abcdef0123456789abcdef s=" + strings.Repeat("a", 64),
		"Basic abc",
	} {
		if code, _ := callRelay(r, otherPC, "GET", uri, h, nil); code != 401 {
			t.Errorf("%q: %d", h, code)
		}
	}
}

func TestNonceStoreForgetsOldValuesAndHasALimit(t *testing.T) {
	s := &nonceStore{seen: map[string]int64{}}
	if !s.use("a1", 1000) || s.use("a1", 1500) {
		t.Fatal("a value may be used once")
	}
	if !s.use("a1", 1000+2*signWindowMS+1) {
		t.Fatal("a value is forgotten after it could no longer pass the time check")
	}
	full := &nonceStore{seen: map[string]int64{}}
	for i := 0; i < maxNonces; i++ {
		full.seen[strconv.Itoa(i)] = 1 << 60
	}
	if full.use("new", 1000) {
		t.Fatal("a full store of recent values must refuse instead of growing")
	}
}

func TestSignedBodyLimit(t *testing.T) {
	if signedBodyLimit("/send") != smallBodyCap || signedBodyLimit("/v1/soundbites/add") != uploadBodyCap || signedBodyLimit("/v1/voices/draft") != uploadBodyCap || signedBodyLimit("/v1/voices/upload") != smallBodyCap {
		t.Fatal("only the two uploads (soundbites/add and voices/draft) may be large; voices/upload is a small status call")
	}
	r := signTestRelay(t)
	secret := r.pairSecret()
	big := bytes.Repeat([]byte("x"), smallBodyCap+10)
	h, _ := signHeader(secret, "POST", "/send?id=abcdef12", big, time.Now())
	if code, _ := callRelay(r, otherPC, "POST", "/send?id=abcdef12", h, big); code != 401 {
		t.Errorf("a signed body over the cap: %d", code)
	}
}

// ---- versions: the panel shows its own, and the extension names itself in /status ----------------------------

func TestPanelShowsTheVersionAndTheExtensionThatCalled(t *testing.T) {
	r := signTestRelay(t)
	secret := r.pairSecret()
	page := httptest.NewRecorder()
	pq := httptest.NewRequest("GET", "http://127.0.0.1:8787/", nil)
	pq.RemoteAddr = "127.0.0.1:50000"
	r.ServeHTTP(page, pq)
	if !strings.Contains(page.Body.String(), "Version "+version) || strings.Contains(page.Body.String(), "{{VERSION}}") {
		t.Fatal("the panel title must carry the version")
	}
	statusExt := func() interface{} {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/status", nil)
		q.RemoteAddr = "127.0.0.1:50000"
		r.ServeHTTP(w, q)
		var m map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &m)
		if m["minExtension"] != minExtension {
			t.Fatalf("minExtension: %v", m["minExtension"])
		}
		return m["extension"]
	}
	if statusExt() != "" {
		t.Fatal("no extension has called yet")
	}
	uri := "/status?id=abcdef12&ext=0.3.5"
	h, _ := signHeader(secret, "GET", uri, nil, time.Now())
	if code, _ := callRelay(r, "127.0.0.1:50000", "GET", uri, h, nil); code != 200 {
		t.Fatalf("status %d", code)
	}
	if statusExt() != "0.3.5" {
		t.Fatalf("the extension version was not kept: %v", statusExt())
	}
	// nonsense in the value is ignored, and an unsigned call is not believed
	r.noteExtension("<script>")
	r.noteExtension("")
	bad := "/status?id=abcdef12&ext=9.9.9"
	callRelay(r, "127.0.0.1:50000", "GET", bad, "", nil)
	if statusExt() != "0.3.5" {
		t.Fatalf("%v", statusExt())
	}
	// after ten minutes it is forgotten
	r.extMu.Lock()
	r.extSeen = time.Now().Add(-11 * time.Minute)
	r.extMu.Unlock()
	if statusExt() != "" {
		t.Fatal("an old sighting must not be shown")
	}
}
