// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later
//
// Signed requests (protocol 4). A call from another computer must not carry the pairing secret in the clear,
// because anyone on the same network could read it and reuse it. The extension sends a signature instead:
//
//	Authorization: SV4 t=<unix milliseconds> n=<random hex> s=<hex HMAC-SHA-256>
//
// The signature is made with the secret over the method, the request address (path and query exactly as sent),
// the time, the one-time value and the SHA-256 of the body. So a captured request cannot be changed, cannot be
// used for another address and cannot be sent twice. The secret itself never travels.
// This file is the same in both relays (SimpleVoice OBS Relay and VoiceStudio OBS Connector Relay).
//
// "Authorization: Bearer <secret>" still works, from this computer only (nothing can be read there).

package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	signScheme    = "SV4"
	signWindowMS  = 60 * 1000 // how far the time of a request may be from the relay's clock
	maxNonces     = 20000
	smallBodyCap  = 4 << 20  // every call except an upload
	uploadBodyCap = 52 << 20 // the 50 MB upload limit plus the form around the file
)

// bigBodyPaths are the only calls that may carry a large body.
var bigBodyPaths = []string{"/v1/soundbites/add", "/v1/voices/draft"}

func signedBodyLimit(path string) int64 {
	if path == "/v1/chat/style" {
		return chatStyleCap // a chat look with its own notification sounds
	}
	for _, p := range bigBodyPaths {
		if path == p {
			return uploadBodyCap
		}
	}
	return smallBodyCap
}

type signResult int

const (
	signOK        signResult = iota
	signMalformed            // not a signature at all
	signBad                  // the signature does not match: wrong secret or a changed request
	signClock                // the time is too far from the relay's clock
	signReplay               // the same request was sent before
	signTooBig               // the body is larger than this call may have
)

type signedAuth struct {
	t    int64
	n, s string
}

func isHex(s string, min, max int) bool {
	if len(s) < min || len(s) > max {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// parseSigned reads "SV4 t=... n=... s=...".
func parseSigned(h string) (signedAuth, bool) {
	rest, ok := strings.CutPrefix(h, signScheme+" ")
	if !ok {
		return signedAuth{}, false
	}
	var a signedAuth
	var haveT bool
	for _, f := range strings.Fields(strings.ReplaceAll(rest, ",", " ")) {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			return signedAuth{}, false
		}
		switch k {
		case "t":
			t, err := strconv.ParseInt(v, 10, 64)
			if err != nil || t <= 0 {
				return signedAuth{}, false
			}
			a.t, haveT = t, true
		case "n":
			a.n = v
		case "s":
			a.s = v
		}
	}
	if !haveT || !isHex(a.n, 16, 64) || !isHex(a.s, 64, 64) {
		return signedAuth{}, false
	}
	return a, true
}

// computeSig is the signature (hex) the extension and the relay both make.
func computeSig(secret, method, requestURI string, t int64, n string, body []byte) string {
	sum := sha256.Sum256(body)
	msg := strings.Join([]string{signScheme, method, requestURI, strconv.FormatInt(t, 10), n, hex.EncodeToString(sum[:])}, "\n")
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// requestURI is the address as the client sent it (path and query). A request line that carries a whole address
// (some proxies do that) is cut down to path and query.
func requestURI(req *http.Request) string {
	if strings.HasPrefix(req.RequestURI, "/") {
		return req.RequestURI
	}
	return req.URL.RequestURI()
}

// nonceStore remembers the one-time values of valid requests until they could no longer pass the time check.
type nonceStore struct {
	mu   sync.Mutex
	seen map[string]int64 // value -> time (ms) after which it may be forgotten
}

var nonces = &nonceStore{seen: map[string]int64{}}

// use records the value; false means it was used before (or the store is full of recent values).
func (s *nonceStore) use(n string, nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.seen) >= 512 {
		for k, exp := range s.seen {
			if nowMS > exp {
				delete(s.seen, k)
			}
		}
	}
	if len(s.seen) >= maxNonces {
		return false
	}
	if exp, ok := s.seen[n]; ok && nowMS <= exp {
		return false
	}
	s.seen[n] = nowMS + 2*signWindowMS
	return true
}

// verifySigned checks a signed request. It reads the body (and gives it back) because the body is part of the
// signature; the size is limited per call, and nothing is read for a request whose time is already wrong.
func verifySigned(w http.ResponseWriter, req *http.Request, secret string, now time.Time) signResult {
	a, ok := parseSigned(req.Header.Get("Authorization"))
	if !ok {
		return signMalformed
	}
	nowMS := now.UnixMilli()
	if d := nowMS - a.t; d > signWindowMS || d < -signWindowMS {
		return signClock
	}
	limit := signedBodyLimit(req.URL.Path)
	if req.ContentLength > limit {
		return signTooBig
	}
	var body []byte
	if req.Body != nil && req.Body != http.NoBody {
		b, err := io.ReadAll(http.MaxBytesReader(w, req.Body, limit))
		if err != nil {
			return signTooBig
		}
		body = b
		req.Body = io.NopCloser(bytes.NewReader(b))
	}
	want := computeSig(secret, req.Method, requestURI(req), a.t, a.n, body)
	if !hmac.Equal([]byte(want), []byte(a.s)) {
		return signBad
	}
	if !nonces.use(a.n, nowMS) {
		return signReplay
	}
	return signOK
}

// authResult is the outcome of the one secret check both relays use.
type authResult struct {
	OK    bool
	Clock bool   // the request was fine but the clocks differ: the answer carries the relay's time
	Msg   string // what to tell the user
	Slow  bool   // a wrong secret is answered slowly
}

// authorize checks "Authorization": a signature from anyone, or "Bearer <secret>" from this computer only.
// pairWhere says where the user finds the secret ("the relay's page", "the SimpleVoice OBS panel").
func authorize(w http.ResponseWriter, req *http.Request, secret, pairWhere string) authResult {
	h := req.Header.Get("Authorization")
	wrong := authResult{Msg: "The pairing secret is missing or wrong. Copy it again from " + pairWhere + ".", Slow: true}
	if secret == "" {
		return wrong
	}
	if strings.HasPrefix(h, signScheme+" ") {
		switch verifySigned(w, req, secret, time.Now()) {
		case signOK:
			return authResult{OK: true}
		case signClock:
			return authResult{Clock: true, Msg: "The clock of this computer and the clock of the relay differ by more than a minute. Set both to the right time."}
		case signReplay:
			return authResult{Msg: "This request was already received."}
		case signTooBig:
			return authResult{Msg: "The request is larger than this call allows."}
		}
		return wrong
	}
	if got, ok := strings.CutPrefix(h, "Bearer "); ok {
		if !isLocalClient(req.RemoteAddr) {
			return authResult{Msg: "From another computer the extension must sign its requests. Update the extension (this relay needs version 0.3.5 or newer).", Slow: true}
		}
		if hmac.Equal([]byte(strings.TrimSpace(got)), []byte(secret)) {
			return authResult{OK: true}
		}
	}
	return wrong
}

// authBody is the JSON of a refused call. A clock problem carries the relay's time, so the extension can
// correct itself and try once more.
func authBody(res authResult) map[string]interface{} {
	m := map[string]interface{}{"ok": false, "error": res.Msg}
	if res.Clock {
		m["clock"] = true
		m["time"] = time.Now().UnixMilli()
	}
	return m
}
