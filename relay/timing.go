// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// Timing records for the extension's "Debug timing" (test build). Each message the extension sends can
// carry a "dbg" object: a number and a list of times (milliseconds since 1970, one per step). The relay
// adds its own times, the OBS page adds its times and posts the whole record back here, and the extension
// fetches the records to put them next to its own. Nothing is written to disk; nothing is kept for
// messages without "dbg". The records hold no chat text.

const (
	timingKeep   = 200 // records per OBS page id
	timingRooms  = 20  // OBS page ids with records
	timingMaxKey = 40  // steps per record
)

var timingKeyRe = regexp.MustCompile(`^[a-z][a-z0-9]{0,3}$`)

// dbgInfo is the "dbg" part of a message and of a stored record.
type dbgInfo struct {
	N int64            `json:"n"`
	T map[string]int64 `json:"t"`
}

// cleanDbg checks a "dbg" value from the outside. nil means: not there or not usable.
func cleanDbg(raw interface{}) *dbgInfo {
	m, ok := raw.(map[string]interface{})
	if !ok {
		return nil
	}
	n, ok := m["n"].(float64)
	if !ok || n < 0 || n > 9e15 {
		return nil
	}
	out := &dbgInfo{N: int64(n), T: map[string]int64{}}
	if t, ok := m["t"].(map[string]interface{}); ok {
		for k, v := range t {
			f, isNum := v.(float64)
			if !isNum || f < 0 || f > 4e12 || !timingKeyRe.MatchString(k) || len(out.T) >= timingMaxKey {
				continue
			}
			out.T[k] = int64(f)
		}
	}
	return out
}

type timingStore struct {
	mu    sync.Mutex
	rooms map[string][]dbgInfo
}

func (s *timingStore) add(id string, rec dbgInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rooms == nil {
		s.rooms = map[string][]dbgInfo{}
	}
	if _, known := s.rooms[id]; !known && len(s.rooms) >= timingRooms {
		for k := range s.rooms {
			delete(s.rooms, k)
			break
		}
	}
	list := append(s.rooms[id], rec)
	if len(list) > timingKeep {
		list = list[len(list)-timingKeep:]
	}
	s.rooms[id] = list
}

func (s *timingStore) get(id string) []dbgInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]dbgInfo{}, s.rooms[id]...)
}

func (s *timingStore) clear(id string) {
	s.mu.Lock()
	delete(s.rooms, id)
	s.mu.Unlock()
}

// timingHTTP serves /dbg (POST: the OBS page stores a record, with only the ID; GET: the extension reads them, with
// the secret) and /dbg/clear (with the secret).
func (r *relay) timingHTTP(w http.ResponseWriter, req *http.Request, id string) {
	if !idRe.MatchString(id) {
		fail(w, 400, "bad id")
		return
	}
	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/dbg":
		if !r.pairedRelay(w, req) {
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "now": time.Now().UnixMilli(), "records": r.timing.get(id)})
	case req.Method == http.MethodPost && req.URL.Path == "/dbg/clear":
		if !r.pairedRelay(w, req) {
			return
		}
		r.timing.clear(id)
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	case req.Method == http.MethodPost && req.URL.Path == "/dbg":
		body, err := readBody(req)
		if err != nil {
			fail(w, 413, "bad body")
			return
		}
		var raw interface{}
		if json.Unmarshal(body, &raw) != nil {
			fail(w, 400, "invalid json")
			return
		}
		rec := cleanDbg(raw)
		if rec == nil {
			fail(w, 400, "invalid record")
			return
		}
		r.timing.add(id, *rec)
		writeJSON(w, 200, map[string]interface{}{"ok": true})
	default:
		fail(w, 404, "not found")
	}
}

// stamp sets a time header (milliseconds since 1970) on an answer; the OBS page reads it.
func stamp(w http.ResponseWriter, name string) {
	w.Header().Set(name, strconv.FormatInt(time.Now().UnixMilli(), 10))
}
