// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Alerts, part 2: the addresses that OBS, the panel and the extension use.
//
//	OBS (read-only, only an ID):  /overlay.html?id=GLOBAL   (speech and all alerts)
//	                              /alerts?id=PLATFORM-ID    (the alerts of one platform)
//	                              /alerts/media/NAME?id=ID  (a file of the media library, only with a known ID)
//	panel (this computer only):   /api/alerts/...
//	extension (signed):           /v1/alerts/urls, /v1/alerts/newid, /v1/alerts/test, /v1/alerts/chatname, /v1/alerts/event

import (
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

//go:embed alerts.html
var alertsHTML []byte

//go:embed alert.js
var alertJS []byte

// apiState is what the relay knows about the connection to one platform's API.
type apiState struct {
	State   string `json:"state"` // none (not connected), connecting, ok, error
	Account string `json:"account,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// apiStates is filled in by the platform connections (platforms.go); without them every platform says "none".
func (r *relay) apiStates() map[string]apiState {
	out := map[string]apiState{}
	for p := range alertPlatformKinds {
		out[p] = apiState{State: "none"}
	}
	if r.conns != nil {
		for p, s := range r.conns.states() {
			out[p] = s
		}
	}
	return out
}

// urlsFor builds the OBS addresses from a base such as http://192.168.1.20:8787.
func (r *relay) urlsFor(base string) map[string]interface{} {
	d := r.alerts.snapshot()
	entry := func(id, path string) map[string]interface{} {
		return map[string]interface{}{"id": id, "url": base + path + "?id=" + url.QueryEscape(id), "connected": r.hub.count(id)}
	}
	plat := map[string]interface{}{}
	for _, p := range platformOrder {
		plat[p] = entry(d.IDs[p], "/alerts")
	}
	return map[string]interface{}{"global": entry(d.Global, "/overlay.html"), "platforms": plat}
}

var platformOrder = []string{"rumble", "youtube", "twitch", "kick"}

// panelBase is the address OBS should use, as the control panel shows it.
func panelBase() string {
	host, _ := listeningInfo()
	port := activeCfg.port
	if port == "" {
		port = "8787"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// alertsPublic serves the read-only parts that OBS loads.
func (r *relay) alertsPublic(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		fail(w, 405, "method not allowed")
		return
	}
	path := req.URL.Path
	switch {
	case path == "/alerts":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(alertsHTML)
	case path == "/alerts/alert.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(alertJS)
	case strings.HasPrefix(path, "/alerts/media/"):
		if r.alerts == nil || r.media == nil || r.alerts.roomOf(req.URL.Query().Get("id")) == "" {
			fail(w, 404, "not found")
			return
		}
		name, err := url.PathUnescape(strings.TrimPrefix(path, "/alerts/media/"))
		if err != nil {
			fail(w, 404, "not found")
			return
		}
		r.media.serveMediaFile(w, req, name)
	default:
		fail(w, 404, "not found")
	}
}

// alertsPanel is the control panel's side (this computer only; changes need the panel header).
func (r *relay) alertsPanel(w http.ResponseWriter, req *http.Request) {
	a := r.alerts
	if a == nil {
		fail(w, 503, "alerts not available")
		return
	}
	path := req.URL.Path
	jsonIn := func(v interface{}) bool {
		return json.NewDecoder(io.LimitReader(req.Body, 64<<10)).Decode(v) == nil
	}
	switch {
	case req.Method == http.MethodGet && path == "/api/alerts":
		d := a.snapshot()
		kinds := map[string][]map[string]string{}
		for p, ks := range alertPlatformKinds {
			for _, k := range ks {
				kinds[p] = append(kinds[p], map[string]string{"id": k, "label": eventLabel(p, k)})
			}
		}
		defaults := map[string]map[string]alertStyle{}
		for p, ks := range alertPlatformKinds {
			defaults[p] = map[string]alertStyle{}
			for _, k := range ks {
				defaults[p][k] = defaultStyle(p, k)
			}
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"urls": r.urlsFor(panelBase()), "locked": d.Locked, "styles": d.Styles, "kinds": kinds, "defaults": defaults,
			"api": r.apiStates(), "platforms": platformOrder,
			"items": map[string]alertItem{"media": newItem("media"), "text": newItem("text"), "sound": newItem("sound")}})
	case req.Method == http.MethodPost && path == "/api/alerts/style":
		if !guardPanel(w, req) {
			return
		}
		var s alertStyle
		if !jsonIn(&s) {
			speechError(w, 400, "Bad request.")
			return
		}
		saved, err := a.saveStyle(s)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "style": saved})
	case req.Method == http.MethodPost && path == "/api/alerts/style/delete":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ ID string }
		if !jsonIn(&b) || !a.deleteStyle(b.ID) {
			speechError(w, 404, "No such style.")
			return
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/alerts/lock":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Platform string
			Locked   bool
		}
		if !jsonIn(&b) || a.setLocked(b.Platform, b.Locked) != nil {
			speechError(w, 400, "Bad request.")
			return
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/alerts/newid":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ Which string }
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		if _, err := a.newID(b.Which); err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "urls": r.urlsFor(panelBase())})
	case req.Method == http.MethodPost && path == "/api/alerts/test":
		if !guardPanel(w, req) {
			return
		}
		// either a saved style (by id) or the style as it is being edited
		var b struct {
			ID    string
			Style *alertStyle
		}
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		var n int
		var err error
		if b.Style != nil {
			n, err = a.testDraft(*b.Style)
		} else {
			n, err = a.testStyle(b.ID)
		}
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "listeners": n})
	case req.Method == http.MethodPost && path == "/api/alerts/preview":
		// The editor's preview: the same finished instruction the OBS page would get for a sample event.
		var s alertStyle
		if !guardPanel(w, req) {
			return
		}
		if !jsonIn(&s) {
			speechError(w, 400, "Bad request.")
			return
		}
		c, err := sanitizeStyle(s, func(n string) bool { return r.media != nil && r.media.exists(n) })
		if err != nil {
			// a missing file only means "no picture yet" in a preview
			s = migrateStyle(s)
			for i := range s.Items {
				s.Items[i].File = ""
			}
			if c, err = sanitizeStyle(s, func(string) bool { return false }); err != nil {
				speechError(w, 400, err.Error())
				return
			}
		}
		ins := instruction(c, sampleEvent(c.Platform, c.Event), func(n string) bool { return r.media != nil && r.media.exists(n) })
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "instruction": ins})
	default:
		fail(w, 404, "not found")
	}
}

// alertsV1 is the extension's side. The caller has already passed the signature check.
func (r *relay) alertsV1(w http.ResponseWriter, req *http.Request) {
	a := r.alerts
	if a == nil {
		writeJSONNoCORS(w, 503, map[string]interface{}{"ok": false, "error": "alerts not available"})
		return
	}
	base := "http://" + req.Host
	body := func(v interface{}) bool {
		return json.NewDecoder(io.LimitReader(req.Body, 4096)).Decode(v) == nil
	}
	reply := func() map[string]interface{} {
		m := r.urlsFor(base)
		m["ok"] = true
		m["api"] = r.apiStates()
		return m
	}
	switch req.URL.Path {
	case "/v1/alerts/urls":
		writeJSONNoCORS(w, 200, reply())
	case "/v1/alerts/adopt":
		var b struct{ ID string }
		if !body(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		a.adoptGlobal(b.ID)
		writeJSONNoCORS(w, 200, reply())
	case "/v1/alerts/newid":
		var b struct{ Which string }
		if !body(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		if _, err := a.newID(b.Which); err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, reply())
	case "/v1/alerts/chatname":
		var b struct {
			Kind, Name, Text string
			Amount           float64
		}
		if !body(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": a.noteChat(b.Kind, b.Name, b.Text, b.Amount)})
	case "/v1/alerts/event":
		// An event only the browser extension can see: a raid on Rumble, shown in its chat.
		var b struct{ Platform, Kind, Name, ID string }
		if !body(&b) || b.Platform != "rumble" || b.Kind != "raid" || b.Name == "" {
			speechError(w, 400, "Bad request.")
			return
		}
		n, why := a.raid(b.Name, b.ID)
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "listeners": n, "result": why})
	case "/v1/alerts/test":
		var b struct{ Platform, Kind string }
		if !body(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		n, err := a.testEvent(b.Platform, b.Kind)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "listeners": n})
	default:
		fail(w, 404, "not found")
	}
}
