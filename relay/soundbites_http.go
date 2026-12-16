// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/base64"
	"encoding/json"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Control panel side of the soundbites.

func (r *relay) soundbiteList(w http.ResponseWriter) {
	list := []sbEntry{}
	if r.sounds != nil {
		list = r.sounds.entries()
	}
	writeJSONNoCORS(w, 200, map[string]interface{}{"soundbites": list})
}

// soundbiteAdd is the control panel's way to add a clip (this computer only).
func (r *relay) soundbiteAdd(w http.ResponseWriter, req *http.Request) {
	if guardPanel(w, req) {
		r.storeSoundbite(w, req)
	}
}

// soundbiteAddRemote lets the browser extension on another computer add a clip. The request must carry
// the pairing secret (see pairSecret); without it nothing is read from the upload.
func (r *relay) soundbiteAddRemote(w http.ResponseWriter, req *http.Request) {
	if r.paired(w, req) {
		r.storeSoundbite(w, req)
	}
}

// storeSoundbite takes the uploaded sound, makes the clip and saves it under the given name.
func (r *relay) storeSoundbite(w http.ResponseWriter, req *http.Request) {
	if r.eng != nil && r.eng.off() {
		speechError(w, 409, engineOffMsg)
		return
	}
	if r.sounds == nil {
		speechError(w, 500, "Soundbites are not available.")
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, maxRemoteUpload)
	if err := req.ParseMultipartForm(8 << 20); err != nil {
		speechError(w, 400, "The upload failed or is larger than 50 MB.")
		return
	}
	name := strings.Trim(strings.TrimSpace(req.FormValue("name")), ":")
	if !sbNameRe.MatchString(name) {
		speechError(w, 400, "The name may only have letters, digits, - and _ (1 to 40 characters). Write it without the colons, for example choppa.")
		return
	}
	volume := 1.0
	if v, err := strconv.ParseFloat(req.FormValue("volume"), 64); err == nil {
		volume = v
	}
	in, ok := r.saveUpload(w, req, "Choose a sound file.")
	if !ok {
		return
	}
	defer os.Remove(in)
	out := r.draftPath(randomHex(8))
	defer os.Remove(out)
	if err := toClipWAV(req.Context(), r.ffmpeg, in, out, sbMaxSecs+1); err != nil {
		speechError(w, 400, err.Error())
		return
	}
	data, err := os.ReadFile(out)
	if err != nil {
		speechError(w, 500, "Could not read the converted clip.")
		return
	}
	if err := r.sounds.add(name, data, volume); err != nil {
		speechError(w, 400, err.Error())
		return
	}
	writeOK(w)
}

// maxRemoteUpload is the largest upload accepted for a soundbite or a voice.
const maxRemoteUpload = 50 << 20

func (r *relay) soundbiteDelete(w http.ResponseWriter, req *http.Request) {
	if guardPanel(w, req) {
		r.deleteSoundbite(w, req)
	}
}

func (r *relay) deleteSoundbite(w http.ResponseWriter, req *http.Request) {
	var p struct{ Name string }
	if r.sounds == nil || json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(&p) != nil || !sbNameRe.MatchString(p.Name) {
		speechError(w, 400, "bad request")
		return
	}
	r.sounds.remove(p.Name)
	writeOK(w)
}

func (r *relay) soundbiteRename(w http.ResponseWriter, req *http.Request) {
	if guardPanel(w, req) {
		r.renameSoundbite(w, req)
	}
}

func (r *relay) renameSoundbite(w http.ResponseWriter, req *http.Request) {
	var p struct{ Name, NewName string }
	if r.sounds == nil || json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(&p) != nil || !sbNameRe.MatchString(p.Name) {
		speechError(w, 400, "bad request")
		return
	}
	if err := r.sounds.rename(p.Name, strings.Trim(strings.TrimSpace(p.NewName), ":")); err != nil {
		code := 400
		if err == errNoClip {
			code = 404
		}
		speechError(w, code, err.Error())
		return
	}
	writeOK(w)
}

// soundbitePlayRemote lets the extension play a clip (with its volume) before it is used.
func (r *relay) soundbitePlayRemote(w http.ResponseWriter, req *http.Request) {
	if r.paired(w, req) {
		r.soundbitePlay(w, req)
	}
}

// soundbitePlay lets the panel play a clip (with its volume) before it is used.
func (r *relay) soundbitePlay(w http.ResponseWriter, req *http.Request) {
	if r.eng != nil && r.eng.off() {
		speechError(w, 409, engineOffMsg)
		return
	}
	name := req.URL.Query().Get("name")
	if r.sounds == nil || !sbNameRe.MatchString(name) {
		fail(w, 404, "not found")
		return
	}
	c, ok := r.sounds.audio(name)
	if !ok {
		fail(w, 404, "not found")
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(buildWAVn(c.rate, c.ch, c.pcm))
}

// ---- pairing secret -----------------------------------------------------------------------
// Adding a clip from another computer is the one change that is allowed from the network. It needs a
// secret that only the control panel shows (this computer only). Whoever has it can add clips.

var pairMu sync.Mutex

// pairSecret returns the saved secret and makes one the first time it is needed.
func (r *relay) pairSecret() string {
	pairMu.Lock()
	defer pairMu.Unlock()
	if data, err := os.ReadFile(r.pairFile); err == nil {
		if s := strings.TrimSpace(string(data)); len(s) >= 24 {
			return s
		}
	}
	return r.savePair(randomHex(12))
}

func (r *relay) savePair(s string) string {
	os.MkdirAll(filepath.Dir(r.pairFile), 0o755)
	if os.WriteFile(r.pairFile, []byte(s+"\n"), 0o600) != nil {
		return ""
	}
	return s
}

// paired checks the pairing secret of a call under /v1/ (see authorize in sign.go: a signature, or the plain
// secret from this computer only). A wrong secret is answered slowly.
func (r *relay) paired(w http.ResponseWriter, req *http.Request) bool {
	if !guard(w, req) {
		return false
	}
	return r.checkSecret(w, req, writeJSONNoCORS)
}

// pairedRelay is the secret check for the calls that are not under /v1/ (send, status, timing): the same check,
// without the browser-origin rules that /v1/ has.
func (r *relay) pairedRelay(w http.ResponseWriter, req *http.Request) bool {
	return r.checkSecret(w, req, writeJSON)
}

func (r *relay) checkSecret(w http.ResponseWriter, req *http.Request, write func(http.ResponseWriter, int, interface{})) bool {
	res := authorize(w, req, r.pairSecret(), "the SimpleVoice OBS panel")
	if res.OK {
		return true
	}
	if res.Slow {
		time.Sleep(500 * time.Millisecond)
	}
	write(w, 401, authBody(res))
	return false
}

// pairInfo is what the control panel shows: the secret, and the pairing code that carries the secret and the
// address the relay listens on (see pairCode). local is true when that address only works on this computer.
func (r *relay) pairInfo(secret string) map[string]interface{} {
	host, _ := listeningInfo()
	port := activeCfg.port
	if port == "" {
		port = "8787"
	}
	addr := "http://" + net.JoinHostPort(host, port)
	ip := net.ParseIP(host)
	local := host == "localhost" || (ip != nil && ip.IsLoopback())
	return map[string]interface{}{"secret": secret, "code": pairCode(addr, secret), "address": addr, "local": local}
}

// pairCode is one line that sets up the extension: SVOBS1-<address and secret, base64url JSON>-<check>.
// It is not encrypted (the extension would need the key): whoever has it has the secret.
func pairCode(addr, secret string) string {
	b, _ := json.Marshal(struct {
		A string `json:"a"`
		S string `json:"s"`
	}{addr, secret})
	p := base64.RawURLEncoding.EncodeToString(b)
	return "SVOBS1-" + p + "-" + pairCheck(p)
}

// pairCheck are 4 characters from the CRC-32 of the middle part; the extension recomputes them to catch a damaged copy.
func pairCheck(p string) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	sum := crc32.ChecksumIEEE([]byte(p))
	out := make([]byte, 4)
	for i := range out {
		out[i] = alphabet[(sum>>(5*uint(i)))&31]
	}
	return string(out)
}

// pairShow gives the control panel the secret and the pairing code.
func (r *relay) pairShow(w http.ResponseWriter, req *http.Request) {
	if guardPanel(w, req) {
		writeJSONNoCORS(w, 200, r.pairInfo(r.pairSecret()))
	}
}

// pairNew replaces the secret: every extension that had the old one has to be given the new one.
func (r *relay) pairNew(w http.ResponseWriter, req *http.Request) {
	if guardPanel(w, req) {
		pairMu.Lock()
		s := r.savePair(randomHex(12))
		pairMu.Unlock()
		writeJSONNoCORS(w, 200, r.pairInfo(s))
	}
}
