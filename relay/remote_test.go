//go:build !windows

// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

// ext is a request as the browser extension sends it.
func (e *env) ext(t *testing.T, method, path, auth string, body io.Reader, ctype string) (int, map[string]interface{}, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, body)
	req.Header.Set("Origin", "chrome-extension://abcdef")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]interface{}
	json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

func TestSoundbitesPlayRenameDeleteFromTheExtension(t *testing.T) {
	e := newEnv(t)
	e.waitReady(t)
	good := "Bearer " + e.r.pairSecret()
	if code, _ := e.remoteAdd(t, good, "Choppa", constWAV(1, 5000)); code != 200 {
		t.Fatal("add", code)
	}
	for _, p := range []struct{ m, path, body string }{
		{"GET", "/v1/soundbites/play?name=choppa", ""},
		{"POST", "/v1/soundbites/rename", `{"name":"choppa","newName":"boom"}`},
		{"POST", "/v1/soundbites/delete", `{"name":"choppa"}`},
	} {
		if code, _, _ := e.ext(t, p.m, p.path, "Bearer wrong", strings.NewReader(p.body), "application/json"); code != 401 {
			t.Errorf("%s without the secret: %d", p.path, code)
		}
	}
	if !e.r.sounds.has("choppa") {
		t.Fatal("refused requests must not change anything")
	}
	if code, _, raw := e.ext(t, "GET", "/v1/soundbites/play?name=choppa", good, nil, ""); code != 200 || !bytes.HasPrefix(raw, []byte("RIFF")) {
		t.Fatalf("play: %d", code)
	}
	if code, _, _ := e.ext(t, "POST", "/v1/soundbites/rename", good, strings.NewReader(`{"name":"choppa","newName":"Boom"}`), "application/json"); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if e.r.sounds.has("choppa") || !e.r.sounds.has("boom") {
		t.Fatal("the clip must have the new name only")
	}
	if code, _, raw := e.ext(t, "GET", "/v1/soundbites/play?name=boom", good, nil, ""); code != 200 || !bytes.HasPrefix(raw, []byte("RIFF")) {
		t.Fatalf("play after rename: %d", code)
	}
	if code, _ := e.remoteAdd(t, good, "other", constWAV(1, 4000)); code != 200 {
		t.Fatal("add other", code)
	}
	for _, body := range []string{`{"name":"boom","newName":"OTHER"}`, `{"name":"boom","newName":"bad name"}`, `{"name":"boom","newName":""}`} {
		if code, _, _ := e.ext(t, "POST", "/v1/soundbites/rename", good, strings.NewReader(body), "application/json"); code != 400 {
			t.Errorf("%s should be refused: %d", body, code)
		}
	}
	if code, _, _ := e.ext(t, "POST", "/v1/soundbites/rename", good, strings.NewReader(`{"name":"nope","newName":"x"}`), "application/json"); code != 404 {
		t.Errorf("unknown clip: %d", code)
	}
	if code, _, _ := e.ext(t, "POST", "/v1/soundbites/rename", good, strings.NewReader(`{"name":"boom","newName":"BOOM"}`), "application/json"); code != 200 || !e.r.sounds.has("boom") {
		t.Errorf("only the case changes: %d", code)
	}
	if code, _, _ := e.ext(t, "POST", "/v1/soundbites/delete", good, strings.NewReader(`{"name":"boom"}`), "application/json"); code != 200 || e.r.sounds.has("boom") {
		t.Errorf("delete: %d", code)
	}
	// the panel can rename too (this computer only)
	e.sbAdd(t, "panelclip", constWAV(1, 3000), "1", true)
	if code, _ := e.panelPost(t, "/api/soundbites/rename", `{"name":"panelclip","newName":"renamed"}`, false); code != 403 {
		t.Errorf("panel rename without the header: %d", code)
	}
	if code, _ := e.panelPost(t, "/api/soundbites/rename", `{"name":"panelclip","newName":"renamed"}`, true); code != 200 || !e.r.sounds.has("renamed") {
		t.Errorf("panel rename: %d", code)
	}
}

func (e *env) voiceUpload(t *testing.T, auth string) (int, map[string]interface{}) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("audio", "me.wav")
	fw.Write(makeWAV(4))
	mw.Close()
	code, m, _ := e.ext(t, "POST", "/v1/voices/draft", auth, &buf, mw.FormDataContentType())
	return code, m
}

func TestVoiceUploadFromTheExtension(t *testing.T) {
	e := newEnv(t)
	e.waitReady(t)
	good := "Bearer " + e.r.pairSecret()
	if code, _ := e.voiceUpload(t, ""); code != 401 {
		t.Fatalf("no secret: %d", code)
	}
	if code, m, _ := e.ext(t, "GET", "/v1/voices/upload", good, nil, ""); code != 200 || m["available"] != true || m["busy"] != false {
		t.Fatalf("info: %d %v", code, m)
	}
	code, m := e.voiceUpload(t, good)
	if code != 200 || m["working"] != true {
		t.Fatalf("upload: %d %v", code, m)
	}
	id, _ := m["draft"].(string)
	var st map[string]interface{}
	for i := 0; i < 100; i++ {
		_, st, _ = e.ext(t, "GET", "/v1/voices/draft/state?draft="+id, good, nil, "")
		if st["state"] == "done" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st["state"] != "done" {
		t.Fatalf("never finished: %v", st)
	}
	if code, _, _ := e.ext(t, "GET", "/v1/voices/draft/state?draft=0000000000000000", good, nil, ""); code != 404 {
		t.Errorf("unknown recording: %d", code)
	}
	if code, _, _ := e.ext(t, "POST", "/v1/voices/save", "Bearer wrong", strings.NewReader(`{"draft":"`+id+`","name":"Remote","transcript":"Some words."}`), "application/json"); code != 401 {
		t.Errorf("save without the secret: %d", code)
	}
	if code, _, _ := e.ext(t, "POST", "/v1/voices/save", good, strings.NewReader(`{"draft":"`+id+`","name":"Remote","transcript":"Some words."}`), "application/json"); code != 200 {
		t.Fatalf("save: %d", code)
	}
	if wav := e.r.voices.wavFor("Remote"); wav == "" {
		t.Fatal("the voice was not saved")
	}
	// a second upload while the first is still being written down is refused
	jobMu.Lock()
	job = &draftJob{id: "1111111111111111", state: "working"}
	jobMu.Unlock()
	if code, m, _ := e.ext(t, "GET", "/v1/voices/upload", good, nil, ""); code != 200 || m["busy"] != true {
		t.Errorf("busy not reported: %v", m)
	}
	if code, _ := e.voiceUpload(t, good); code != 409 {
		t.Errorf("a second upload must be refused: %d", code)
	}
	jobMu.Lock()
	job = nil
	jobMu.Unlock()
	// discard
	_, m = e.voiceUpload(t, good)
	id2, _ := m["draft"].(string)
	if code, _, _ := e.ext(t, "POST", "/v1/voices/discard", good, strings.NewReader(`{"draft":"`+id2+`"}`), "application/json"); code != 200 {
		t.Errorf("discard: %d", code)
	}
}

func TestVoiceUploadIsRefusedWithoutTheGraphicsCardEngine(t *testing.T) {
	e := newEnvMode(t, "cpu")
	e.waitReady(t)
	good := "Bearer " + e.r.pairSecret()
	if code, m, _ := e.ext(t, "GET", "/v1/voices/upload", good, nil, ""); code != 200 || m["available"] != false || m["why"] == "" {
		t.Fatalf("info: %d %v", code, m)
	}
	if code, _ := e.voiceUpload(t, good); code != 409 {
		t.Fatalf("the processor engine cannot add voices: %d", code)
	}
}
