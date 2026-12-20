//go:build !windows

// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// On macOS the setup page opens as a tab in the normal browser and setup itself runs inside a Terminal
// window. When setup finishes successfully both are closed, so nothing is left behind. This is best effort:
// browsers other than Safari and the Chromium family (Firefox cannot be scripted) keep their tab, and a
// refusal of the "control this app" question just leaves the window open. Nothing is closed when setup failed
// or was cancelled, because then the Terminal text is what the person needs to read.

// browserTabScript closes every tab whose address starts with url in the named browser, only if that
// browser is already running (it must never start one).
func browserTabScript(app, url string) string {
	u := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(url)
	if app == "Safari" {
		return `if application "Safari" is running then
tell application "Safari"
repeat with w in windows
try
close (every tab of w whose URL starts with "` + u + `")
end try
end repeat
end tell
end if`
	}
	return `if application "` + app + `" is running then
tell application "` + app + `"
repeat with w in windows
try
close (every tab of w whose URL starts with "` + u + `")
end try
end repeat
end tell
end if`
}

// terminalScript closes the Terminal window whose terminal device is tty (for example /dev/ttys001).
func terminalScript(tty string) string {
	t := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(tty)
	// If that is the only window, Terminal quits with it: a Terminal without windows can open a new empty one.
	return `tell application "Terminal"
repeat with w in windows
repeat with t in tabs of w
if tty of t is "` + t + `" then
if (count of windows) is 1 then
quit
else
close w saving no
end if
return
end if
end repeat
end repeat
end tell`
}

// terminalHideScript minimises (hidden=true) or brings back (hidden=false) the Terminal window whose device is tty.
func terminalHideScript(tty string, hidden bool) string {
	t := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(tty)
	v := "false"
	if hidden {
		v = "true"
	}
	return `tell application "Terminal"
repeat with w in windows
repeat with t in tabs of w
if tty of t is "` + t + `" then
set miniaturized of w to ` + v + `
return
end if
end repeat
end repeat
end tell`
}

// macTTY is the terminal device of this program when it runs in the Terminal app, otherwise "".
func macTTY() string {
	if runtime.GOOS != "darwin" || os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
		return ""
	}
	out, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return ""
	}
	return ttyDevice(string(out))
}

// setMacTerminalHidden puts the Terminal window setup runs in out of the way while the page does the talking,
// and back when setup did not finish (its text is then what the person needs). Best effort, nothing on failure.
func setMacTerminalHidden(hidden bool) {
	if tty := macTTY(); tty != "" {
		runScript(terminalHideScript(tty, hidden), 4*time.Second)
	}
}

// ttyDevice turns the output of "ps -o tty=" into a device path, or "" when there is no terminal.
func ttyDevice(psOut string) string {
	s := strings.TrimSpace(psOut)
	if s == "" || strings.Contains(s, "?") {
		return ""
	}
	if !strings.HasPrefix(s, "/dev/") {
		s = "/dev/" + s
	}
	return s
}

func runScript(script string, wait time.Duration) {
	c := exec.Command("osascript", "-e", script)
	if c.Start() != nil {
		return
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(wait):
		c.Process.Kill()
	}
}

// closeMacWindows closes the setup tab and the Terminal window it ran in. host is "127.0.0.1:port".
func closeMacWindows(host string) {
	if runtime.GOOS != "darwin" {
		return
	}
	url := "http://" + host + "/"
	for _, app := range []string{"Safari", "Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"} {
		runScript(browserTabScript(app, url), 4*time.Second)
	}
	if os.Getenv("TERM_PROGRAM") != "Apple_Terminal" {
		return
	}
	out, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil {
		return
	}
	tty := ttyDevice(string(out))
	if tty == "" {
		return
	}
	// After this process has ended: closing the window of a running program would ask for confirmation.
	c := exec.Command("sh", "-c", `sleep 1; osascript -e "$1"`, "sh", terminalScript(tty))
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Start()
}
