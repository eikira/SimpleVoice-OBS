// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"testing"
	"time"
)

func TestFollowLog(t *testing.T) {
	var l followLog
	if seq, items := l.since(0); seq != 0 || len(items) != 0 {
		t.Fatalf("empty: %d %v", seq, items)
	}
	l.add("rumble", "Anna")
	l.add("rumble", "anna") // the same viewer again
	l.add("twitch", "Anna") // another platform
	l.add("rumble", " ")
	seq, items := l.since(0)
	if seq != 2 || len(items) != 2 || items[0].Name != "Anna" || items[1].Platform != "twitch" {
		t.Fatalf("%d %+v", seq, items)
	}
	if _, items = l.since(1); len(items) != 1 || items[0].Seq != 2 {
		t.Fatalf("since 1: %+v", items)
	}
	for i := 0; i < 150; i++ {
		l.add("kick", fmt.Sprintf("v%d", i))
	}
	if seq, items = l.since(0); seq != 152 || len(items) != followLogSize || items[0].Seq != 53 {
		t.Fatalf("kept: %d %d %+v", seq, len(items), items[0])
	}
}

func TestFollowsCallIsSigned(t *testing.T) {
	r := alertRelay(t)
	secret := r.pairSecret()
	r.follows.add("rumble", "Anna")
	r.follows.add("rumble", "Ben")
	do := func(uri string, signed bool) (int, map[string]interface{}) {
		auth := ""
		if signed {
			auth, _ = signHeader(secret, "GET", uri, nil, time.Now())
		}
		return callRelay(r, otherPC, "GET", uri, auth, nil)
	}
	if code, _ := do("/v1/follows?since=0", false); code != 401 {
		t.Fatalf("unsigned: %d", code)
	}
	code, m := do("/v1/follows?since=1", true)
	items, _ := m["items"].([]interface{})
	if code != 200 || m["seq"].(float64) != 2 || len(items) != 1 || items[0].(map[string]interface{})["name"] != "Ben" {
		t.Fatalf("%d %v", code, m)
	}
}
