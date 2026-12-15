// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A running program, as the relay is when Setup is run over an earlier install. The test binary
// itself is copied to the path and started in a mode where it answers "ping" with "pong" until
// its input closes. That is a real executable on every system (a copied "sleep" is not: on some
// Linux systems it is a multi-call program that exits when its name is different).
func TestHelperRunningProgram(t *testing.T) {
	if os.Getenv("SV_TEST_RUNNING_PROGRAM") != "1" {
		t.Skip("helper for the tests that need a running program")
	}
	in := bufio.NewScanner(os.Stdin)
	os.Stdout.WriteString("ready\n")
	for in.Scan() {
		os.Stdout.WriteString("pong\n")
	}
}

type running struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

// startRunning puts a running program at path. The test ends it again at the end.
func startRunning(t *testing.T, path string) *running {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a running program cannot be written to; this test is for Linux and macOS")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(path, "-test.run=^TestHelperRunningProgram$")
	c.Env = append(os.Environ(), "SV_TEST_RUNNING_PROGRAM=1")
	in, _ := c.StdinPipe()
	outPipe, _ := c.StdoutPipe()
	for try := 0; ; try++ { // a fresh executable can be "busy" for a moment while another process still holds a write handle
		if err = c.Start(); err == nil {
			break
		}
		if try >= 40 {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
		c = exec.Command(path, "-test.run=^TestHelperRunningProgram$")
		c.Env = append(os.Environ(), "SV_TEST_RUNNING_PROGRAM=1")
		in, _ = c.StdinPipe()
		outPipe, _ = c.StdoutPipe()
	}
	r := &running{cmd: c, in: in, out: bufio.NewReader(outPipe)}
	t.Cleanup(func() { in.Close(); c.Process.Kill(); c.Wait() })
	if line, err := r.out.ReadString('\n'); err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("the helper program did not start: %q %v", line, err)
	}
	return r
}

// answers is true while the program is really running: it answers a ping.
func (r *running) answers() bool {
	done := make(chan bool, 1)
	go func() {
		if _, err := io.WriteString(r.in, "ping\n"); err != nil {
			done <- false
			return
		}
		line, err := r.out.ReadString('\n')
		done <- err == nil && strings.TrimSpace(line) == "pong"
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(5 * time.Second):
		return false
	}
}

func TestReplaceFileWorksUnderARunningProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Relay")
	r := startRunning(t, path)
	if !r.answers() {
		t.Fatal("the test program is not running")
	}
	if runtime.GOOS == "linux" { // the failure that was reported: "text file busy"
		if err := os.WriteFile(path, []byte("new"), 0o755); !errors.Is(err, syscall.ETXTBSY) {
			t.Fatalf("expected text file busy while the program runs, got %v", err)
		}
	}
	if err := replaceFile(path, []byte("new program"), 0o755); err != nil {
		t.Fatalf("replacing a running program failed: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new program" {
		t.Fatalf("new content not in place: %q, %v", got, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755", fi.Mode().Perm())
	}
	if !r.answers() {
		t.Error("the running program was disturbed")
	}
	for _, left := range []string{path + ".new", path + ".old"} {
		if _, err := os.Stat(left); err == nil {
			t.Errorf("leftover file %s", left)
		}
	}
}

func TestReplaceFileWhenNothingIsThereYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Relay")
	if err := replaceFile(path, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "x" {
		t.Fatalf("got %q", b)
	}
	if _, err := os.Stat(path + ".new"); err == nil {
		t.Error("temporary file left behind")
	}
}

func TestReplaceFileFailureKeepsTheOldFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Relay")
	os.WriteFile(path, []byte("old"), 0o755)
	err := replaceWith(path, 0o755, func(w io.Writer) error { w.Write([]byte("half")); return errors.New("disk full") })
	if err == nil {
		t.Fatal("the error was lost")
	}
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatalf("old file damaged: %q", b)
	}
	if _, err := os.Stat(path + ".new"); err == nil {
		t.Error("temporary file left behind")
	}
}

// The reported case: Setup run over an earlier install whose relay is still running.
func TestInstallProgramOverARunningRelay(t *testing.T) {
	old := stopWait
	stopWait = 200 * time.Millisecond
	t.Cleanup(func() { stopWait = old })
	var lines []string
	i := testInstaller(t)
	i.logf = func(l string) { lines = append(lines, l) }
	r := startRunning(t, i.appExe())
	if err := i.installProgram(context.Background()); err != nil {
		t.Fatalf("install over a running relay failed: %v", err)
	}
	want, _ := payload.ReadFile("payload/" + appExeName)
	if got, err := os.ReadFile(i.appExe()); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("new relay not in place: %v", err)
	}
	if !r.answers() {
		t.Error("the running program was disturbed")
	}
	if _, err := os.Stat(i.uninstallExe()); err != nil {
		t.Errorf("uninstaller missing: %v", err)
	}
	if runtime.GOOS == "linux" && !strings.Contains(strings.Join(lines, "\n"), "still running") {
		t.Errorf("the user was not told that the earlier relay still runs: %q", lines)
	}
}

// Uninstall while the relay runs and cannot be closed from here: the files go, the user is told.
func TestUninstallWithARunningRelayTellsTheUser(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux refuses to open a running program for writing")
	}
	old := stopWait
	stopWait = 200 * time.Millisecond
	t.Cleanup(func() { stopWait = old })
	var lines []string
	i := testInstaller(t)
	i.logf = func(l string) { lines = append(lines, l) }
	r := startRunning(t, i.appExe())
	if err := i.uninstall(false); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if _, err := os.Stat(i.appExe()); err == nil {
		t.Error("the relay file was not removed")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "still running") {
		t.Errorf("the user was not told: %q", lines)
	}
	if !r.answers() {
		t.Error("the running program was disturbed")
	}
}

// Running Setup twice: the second run replaces the files of the first.
func TestInstallProgramTwice(t *testing.T) {
	i := testInstaller(t)
	for n := 0; n < 2; n++ {
		if err := i.installProgram(context.Background()); err != nil {
			t.Fatalf("run %d: %v", n+1, err)
		}
	}
	for _, f := range []string{i.appExe(), i.uninstallExe()} {
		if _, err := os.Stat(f + ".new"); err == nil {
			t.Errorf("temporary file left behind: %s", f)
		}
	}
}
