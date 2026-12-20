// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sync"
)

// Adding a voice from the browser extension (also from another computer). Same pairing secret as the
// soundbites. Only the graphics card engine can clone a voice, so everything here is refused without it.
// The engine writes the words down in the background: the extension asks for the state until it is done.
// Only one recording is written down at a time, so a network upload cannot keep the graphics card busy.

type draftJob struct {
	id, state, text, note string // state: working | done
}

var (
	jobMu sync.Mutex
	job   *draftJob
)

// voiceUploadOK says whether voices can be added now, and if not, why.
func (r *relay) voiceUploadOK() (bool, string) {
	st := r.eng.status()
	switch {
	case st.Kind != "gpu":
		return false, "Voices can only be added with the graphics card engine (NVIDIA or Apple Silicon). This computer uses the processor engine."
	case st.State != "ready":
		return false, "The graphics card engine is not ready yet (" + st.Msg + ")."
	}
	return true, ""
}

func jobBusy() bool {
	jobMu.Lock()
	defer jobMu.Unlock()
	return job != nil && job.state == "working"
}

// voiceUploadInfo tells the extension whether it may offer the voice upload, and whether one is running.
func (r *relay) voiceUploadInfo(w http.ResponseWriter, req *http.Request) {
	if !r.paired(w, req) {
		return
	}
	ok, why := r.voiceUploadOK()
	writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "available": ok, "why": why, "busy": jobBusy(), "maxSeconds": maxSecs})
}

// voiceDraftRemote converts the recording at once and starts writing down the words in the background.
func (r *relay) voiceDraftRemote(w http.ResponseWriter, req *http.Request) {
	if !r.paired(w, req) {
		return
	}
	if ok, why := r.voiceUploadOK(); !ok {
		speechError(w, 409, why)
		return
	}
	jobMu.Lock()
	if job != nil && job.state == "working" {
		jobMu.Unlock()
		speechError(w, 409, "SimpleVoice OBS is still writing down the last recording. Wait until it is done.")
		return
	}
	job = &draftJob{state: "working"}
	mine := job
	jobMu.Unlock()
	id, secs, ok := r.prepareDraft(w, req, maxRemoteUpload)
	if !ok {
		jobMu.Lock()
		job = nil
		jobMu.Unlock()
		return
	}
	jobMu.Lock()
	mine.id = id
	jobMu.Unlock()
	go func() {
		text, note := r.transcribeDraft(context.Background(), id)
		jobMu.Lock()
		mine.state, mine.text, mine.note = "done", text, note
		jobMu.Unlock()
	}()
	writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "draft": id, "seconds": secs, "working": true})
}

// voiceDraftState answers the extension's question: still working, or done with the words.
func (r *relay) voiceDraftState(w http.ResponseWriter, req *http.Request) {
	if !r.paired(w, req) {
		return
	}
	id := req.URL.Query().Get("draft")
	jobMu.Lock()
	defer jobMu.Unlock()
	if job == nil || job.id != id || !draftRe.MatchString(id) {
		speechError(w, 404, "No such recording. Upload it again.")
		return
	}
	out := map[string]interface{}{"ok": true, "state": job.state}
	if job.state == "done" {
		out["transcript"], out["note"] = job.text, job.note
	}
	writeJSONNoCORS(w, 200, out)
}

func (r *relay) voiceSaveRemote(w http.ResponseWriter, req *http.Request) {
	if !r.paired(w, req) {
		return
	}
	var p struct{ Draft, Name, Transcript string }
	if json.NewDecoder(io.LimitReader(req.Body, 16<<10)).Decode(&p) != nil {
		speechError(w, 400, "bad request")
		return
	}
	r.saveDraft(w, p.Draft, p.Name, p.Transcript)
}

func (r *relay) voiceDiscardRemote(w http.ResponseWriter, req *http.Request) {
	if !r.paired(w, req) {
		return
	}
	var p struct{ Draft string }
	if json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(&p) == nil && draftRe.MatchString(p.Draft) {
		os.Remove(r.draftPath(p.Draft))
	}
	writeOK(w)
}
