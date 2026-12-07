// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
)

// backupHTTP is the control panel's side of backup and restore (this computer only; changes need the panel header).
//
//	GET  /api/backup/info                 what could go into a backup and how big it is
//	POST /api/backup/create               start making the zip(s)
//	GET  /api/backup/status?token=        progress (also for a restore)
//	POST /api/backup/unlock               the password typed a second time; only then can the zip be downloaded
//	GET  /api/backup/download?token=&part=
//	POST /api/backup/discard              forget it and delete the files ("New backup")
//	POST /api/backup/restore/upload       a backup file; the answer says what is in it
//	POST /api/backup/restore/apply        restore the chosen sections
func (r *relay) backupHTTP(w http.ResponseWriter, req *http.Request) {
	b := r.backups
	if b == nil {
		fail(w, 503, "backup not available")
		return
	}
	path := req.URL.Path
	jsonIn := func(v interface{}) bool {
		return json.NewDecoder(io.LimitReader(req.Body, 16<<10)).Decode(v) == nil
	}
	switch {
	case req.Method == http.MethodGet && path == "/api/backup/info":
		writeJSONNoCORS(w, 200, map[string]interface{}{"sections": r.backupInfo()})
	case req.Method == http.MethodPost && path == "/api/backup/create":
		if !guardPanel(w, req) {
			return
		}
		var q createReq
		if !jsonIn(&q) {
			speechError(w, 400, "Bad request.")
			return
		}
		j, err := b.create(q)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "token": j.Token})
	case req.Method == http.MethodGet && path == "/api/backup/status":
		j := b.get(req.URL.Query().Get("token"))
		if j == nil {
			speechError(w, 404, "This backup is no longer available.")
			return
		}
		v := b.view(j)
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "job": v})
	case req.Method == http.MethodPost && path == "/api/backup/unlock":
		if !guardPanel(w, req) {
			return
		}
		var q struct{ Token, Password string }
		if !jsonIn(&q) {
			speechError(w, 400, "Bad request.")
			return
		}
		if err := b.unlock(q.Token, q.Password); err != nil {
			speechError(w, 403, err.Error())
			return
		}
		writeOK(w)
	case req.Method == http.MethodGet && path == "/api/backup/download":
		j := b.get(req.URL.Query().Get("token"))
		if j == nil || j.Kind != "create" {
			fail(w, 404, "not found")
			return
		}
		v := b.view(j)
		if v.State != "done" || !v.Unlocked {
			fail(w, 403, "forbidden")
			return
		}
		name := req.URL.Query().Get("part")
		for _, p := range v.Parts {
			if p.Name == name {
				f, err := os.Open(p.path)
				if err != nil {
					fail(w, 404, "not found")
					return
				}
				defer f.Close()
				st, _ := f.Stat()
				w.Header().Set("Content-Type", "application/zip")
				w.Header().Set("Content-Disposition", `attachment; filename="`+p.Name+`"`)
				w.Header().Set("Cache-Control", "no-store")
				http.ServeContent(w, req, p.Name, st.ModTime(), f)
				return
			}
		}
		fail(w, 404, "not found")
	case req.Method == http.MethodPost && path == "/api/backup/discard":
		if !guardPanel(w, req) {
			return
		}
		var q struct{ Token string }
		if jsonIn(&q) {
			b.discard(q.Token)
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/backup/restore/upload":
		if !guardPanel(w, req) {
			return
		}
		j, err := b.receiveRestore(req.Body)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "backup": j.info})
	case req.Method == http.MethodPost && path == "/api/backup/restore/apply":
		if !guardPanel(w, req) {
			return
		}
		var q restoreReq
		if !jsonIn(&q) {
			speechError(w, 400, "Bad request.")
			return
		}
		if err := b.startRestore(q); err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "token": strings.TrimSpace(q.ID)})
	default:
		fail(w, 404, "not found")
	}
}
