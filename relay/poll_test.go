package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPagesAskForTheirEvents(t *testing.T) {
	r := &relay{hub: newHub()}
	const id = "pollid1234567890"
	ask := func(key string) (string, [][2]string) {
		w := httptest.NewRecorder()
		r.poll(w, httptest.NewRequest(http.MethodGet, "/poll?id="+id+"&k="+key, nil))
		var out struct {
			K  string      `json:"k"`
			Ev [][2]string `json:"ev"`
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Ev == nil {
			t.Fatalf("poll: %d %s", w.Code, w.Body.String())
		}
		return out.K, out.Ev
	}
	key, ev := ask("")
	if key == "" || len(ev) != 0 || r.hub.count(id) != 1 {
		t.Fatalf("first call: key %q, %d events, %d listeners", key, len(ev), r.hub.count(id))
	}
	r.hub.ping()
	r.hub.broadcast(id, "data: {\"a\":1}\n\n")
	r.hub.broadcast(id, "event: alert\ndata: {\"b\":2}\n\n")
	r.hub.broadcast("someoneelse12345", "data: no\n\n")
	again, ev := ask(key)
	if again != key || len(ev) != 2 || ev[0] != [2]string{"message", `{"a":1}`} || ev[1] != [2]string{"alert", `{"b":2}`} {
		t.Fatalf("second call: %q %v", again, ev)
	}
	if _, ev = ask(key); len(ev) != 0 {
		t.Fatalf("events came twice: %v", ev)
	}
	// every page gets its own copy
	other, _ := ask("")
	r.hub.broadcast(id, "data: x\n\n")
	_, a := ask(key)
	_, b := ask(other)
	if len(a) != 1 || len(b) != 1 || r.hub.count(id) != 2 {
		t.Fatalf("two pages: %v %v, %d listeners", a, b, r.hub.count(id))
	}
}

func TestAPageThatStopsAskingIsRemoved(t *testing.T) {
	old := pollIdle
	pollIdle = 30 * time.Millisecond
	defer func() { pollIdle = old }()
	h := newHub()
	key, _ := h.poller("pollid1234567890", "")
	for i := 0; i < 100 && h.count("pollid1234567890") > 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if h.count("pollid1234567890") != 0 {
		t.Fatal("still listed")
	}
	if again, _ := h.poller("pollid1234567890", key); again == key {
		t.Fatal("the old key still works")
	}
}
