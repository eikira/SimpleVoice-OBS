// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"
	"time"
)

func TestARumbleRaidShowsItsAlertOnceAMinute(t *testing.T) {
	a, h, _ := newTestAlerts(t)
	now := time.Now()
	a.now = func() time.Time { return now }
	c := listen(h, a.snapshot().Global)
	s := defaultStyle("rumble", "raid")
	s.ID = "0123456789ab"
	a.mu.Lock()
	a.data.Locked["rumble"] = false
	a.mu.Unlock()
	if _, why := a.raid("Raider", "r1"); why != "no style" {
		t.Fatalf("without a style: %q", why)
	}
	a.mu.Lock()
	a.data.Styles = []alertStyle{s}
	a.mu.Unlock()
	if n, why := a.raid("Raider", "r2"); n != 1 || why != "" {
		t.Fatalf("shown: %d %q (a raid that had no style does not block the next one)", n, why)
	}
	line := <-c.ch
	if !strings.Contains(line, "Raider") || !strings.Contains(line, "raided the stream") || strings.Contains(line, "viewers") {
		t.Fatalf("alert: %s", line)
	}
	now = now.Add(30 * time.Second)
	if _, why := a.raid("Other", "r3"); why != "too fast" {
		t.Fatalf("a second one within a minute: %q", why)
	}
	now = now.Add(31 * time.Second)
	if _, why := a.raid("Other", "r4"); why != "" {
		t.Fatalf("after a minute: %q", why)
	}
}
