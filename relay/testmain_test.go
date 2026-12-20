// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"testing"
)

// TestMain points every place a relay keeps its files (settings, pairing secret, keys, backups) at one
// temporary folder for the whole test run. Before this, a single test run on its own could delete the real
// pairing secret or the real Rumble key of whoever ran it, because those tests only worked on a copy
// when another test had redirected the folders first.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "relay-test-home-")
	if err != nil {
		panic(err)
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		os.Setenv(k, dir)
	}
	os.Setenv("RELAY_NO_RESTART", "1")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
