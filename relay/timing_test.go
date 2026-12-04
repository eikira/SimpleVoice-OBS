// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const tid = "0123456789abcdef0123456789abcdef"

func TestTimingSendCarriesDbg(t *testing.T) {
	r := newRelay(nil, voiceStore{dir: t.TempDir()})
	r.pairFile = filepath.Join(t.TempDir(), "pairing-secret.txt")
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/events?id=" + tid)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				lines <- sc.Text()[6:]
			}
		}
	}()
	for i := 0; i < 50 && r.hub.count(tid) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}

	post := func(body string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/send?id="+tid, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+r.pairSecret())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if post(`{"text":"hi","voice":"v","dbg":{"n":7,"t":{"cs":100,"x y":5,"bad":"no","ex":200}}}`) != 200 {
		t.Fatal("send with dbg refused")
	}
	var got payload
	select {
	case l := <-lines:
		if err := json.Unmarshal([]byte(l), &got); err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
	}
	if got.Dbg == nil || got.Dbg.N != 7 || got.Dbg.T["cs"] != 100 || got.Dbg.T["ex"] != 200 {
		t.Fatalf("dbg lost: %+v", got.Dbg)
	}
	if _, bad := got.Dbg.T["x y"]; bad || len(got.Dbg.T) != 4 {
		t.Fatalf("unexpected keys: %+v", got.Dbg.T)
	}
	if got.Dbg.T["rs"] == 0 || got.Dbg.T["rb"] < got.Dbg.T["rs"] {
		t.Fatalf("relay times missing: %+v", got.Dbg.T)
	}

	// a message without dbg stays without
	post(`{"text":"hi","voice":"v"}`)
	select {
	case l := <-lines:
		if strings.Contains(l, "dbg") {
			t.Fatalf("dbg added to a plain message: %s", l)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no second event")
	}
}

func TestTimingRecords(t *testing.T) {
	r := newRelay(nil, voiceStore{dir: t.TempDir()})
	r.pairFile = filepath.Join(t.TempDir(), "pairing-secret.txt")
	srv := httptest.NewServer(r)
	defer srv.Close()
	u := srv.URL + "/dbg?id=" + tid
	auth := func(req *http.Request) *http.Request {
		req.Header.Set("Authorization", "Bearer "+r.pairSecret())
		return req
	}

	res, _ := http.Post(u, "application/json", strings.NewReader(`{"n":1,"t":{"oe":10,"os":20}}`))
	if res.StatusCode != 200 {
		t.Fatalf("store: %d", res.StatusCode)
	}
	res, _ = http.Post(u, "application/json", strings.NewReader(`{"t":{}}`))
	if res.StatusCode != 400 {
		t.Fatalf("record without number should be refused, got %d", res.StatusCode)
	}
	for i := 0; i < timingKeep+5; i++ {
		r.timing.add(tid, dbgInfo{N: int64(100 + i), T: map[string]int64{}})
	}
	if res, _ = http.Get(u); res.StatusCode != 401 {
		t.Fatalf("reading the records needs the secret: %d", res.StatusCode)
	}
	if res, _ = http.Post(srv.URL+"/dbg/clear?id="+tid, "application/json", nil); res.StatusCode != 401 {
		t.Fatalf("clearing the records needs the secret: %d", res.StatusCode)
	}
	res, _ = http.DefaultClient.Do(auth(mustReq("GET", u)))
	var out struct {
		Now     int64     `json:"now"`
		Records []dbgInfo `json:"records"`
	}
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	if len(out.Records) != timingKeep || out.Now == 0 || out.Records[len(out.Records)-1].N != int64(100+timingKeep+4) {
		t.Fatalf("keep/order wrong: %d records", len(out.Records))
	}
	if res, _ = http.DefaultClient.Do(auth(mustReq("POST", srv.URL+"/dbg/clear?id="+tid))); res.StatusCode != 200 || len(r.timing.get(tid)) != 0 {
		t.Fatal("clear failed")
	}
	if res, _ = http.DefaultClient.Do(auth(mustReq("GET", srv.URL+"/dbg?id=x"))); res.StatusCode != 400 {
		t.Fatalf("bad id: %d", res.StatusCode)
	}
}

func mustReq(method, url string) *http.Request {
	req, _ := http.NewRequest(method, url, nil)
	return req
}
