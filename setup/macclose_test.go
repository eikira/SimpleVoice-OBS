//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"strings"
	"testing"
)

func TestMacCloseScripts(t *testing.T) {
	if got := ttyDevice("ttys001\n"); got != "/dev/ttys001" {
		t.Fatalf("tty: %q", got)
	}
	if ttyDevice("??\n") != "" || ttyDevice("  ") != "" {
		t.Fatal("no terminal must give no device")
	}
	if got := ttyDevice("/dev/ttys004"); got != "/dev/ttys004" {
		t.Fatalf("tty: %q", got)
	}
	s := browserTabScript("Google Chrome", "http://127.0.0.1:5555/")
	for _, want := range []string{`application "Google Chrome" is running`, `URL starts with "http://127.0.0.1:5555/"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
	if !strings.Contains(browserTabScript("Safari", "http://127.0.0.1:1/"), `application "Safari" is running`) {
		t.Fatal("Safari script must only act when Safari is already running")
	}
	ts := terminalScript(`/dev/ttys001"; do shell script "x`)
	if strings.Contains(ts, `"; do shell script "x`) {
		t.Fatalf("a quote in the device name must be escaped:\n%s", ts)
	}
	if !strings.Contains(terminalScript("/dev/ttys009"), `tty of t is "/dev/ttys009"`) {
		t.Fatal("terminal script must match the window by its device")
	}
}

func TestMacTerminalScripts(t *testing.T) {
	hide := terminalHideScript("/dev/ttys002", true)
	for _, want := range []string{`tty of t is "/dev/ttys002"`, `set miniaturized of w to true`} {
		if !strings.Contains(hide, want) {
			t.Fatalf("missing %q in:\n%s", want, hide)
		}
	}
	if !strings.Contains(terminalHideScript("/dev/ttys002", false), `set miniaturized of w to false`) {
		t.Fatal("the window must come back when setup did not finish")
	}
	if strings.Contains(terminalHideScript(`/dev/x"; do shell script "y`, true), `x"; do shell script "y`) {
		t.Fatal("a quote in the device name must be escaped")
	}
	// the only window of Terminal: Terminal quits (a Terminal without a window can open an empty new one); otherwise only our window closes
	cs := terminalScript("/dev/ttys002")
	if !strings.Contains(cs, "if (count of windows) is 1 then\nquit\nelse\nclose w saving no\nend if") {
		t.Fatalf("closing script:\n%s", cs)
	}
}
