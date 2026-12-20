// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

// Engine "None": nothing starts, and the choice can be saved and restored like the others.
func TestEngineNone(t *testing.T) {
	e := newEngine(engineCfg{})
	if !e.setMode("none") || !e.off() || !validEngineMode("none") {
		t.Fatal("none is not accepted")
	}
	e.start()
	if st := e.status(); st.State != "off" || st.Mode != "none" {
		t.Fatalf("state %q mode %q", st.State, st.Mode)
	}
	e.stop()
	e.start()
	if st := e.status(); st.State != "off" {
		t.Fatalf("after a restart: %q", st.State)
	}
	if !e.setMode("auto") || e.off() {
		t.Fatal("auto should switch the engine on again")
	}
}
