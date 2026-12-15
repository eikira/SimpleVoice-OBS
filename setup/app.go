// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// The relay program itself travels inside setup.exe, so one file installs everything.
//
//go:embed all:payload
var payload embed.FS

const (
	appName = "SimpleVoice OBS"
	// setupBuild numbers the test builds of the installer. It shows in the window, the log, the Apps list and the file name.
	setupBuild = "1.2.2"
	regUninst  = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\SimpleVoiceOBS`
	runValue   = "SimpleVoiceOBS"
	regRun     = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
)

// appExeName is the relay program's file name.
var appExeName = pickStr(isUnix, "SimpleVoiceOBSRelay", "SimpleVoiceOBSRelay.exe")

// uninstallName is the uninstaller's file name (a copy of this program).
var uninstallName = pickStr(isUnix, "Uninstall", "Uninstall.exe")

// options are the choices on the setup page.
type options struct{ Desktop, Autostart bool }

func (i *installer) appExe() string       { return filepath.Join(i.dir, appExeName) }
func (i *installer) uninstallExe() string { return filepath.Join(i.dir, uninstallName) }

// ownedFiles are the files setup puts into the install folder. voices\ and anything else the
// user adds there are never touched.
func (i *installer) ownedFiles() []string {
	return []string{i.appExe(), i.uninstallExe(), filepath.Join(i.dir, "LICENSE"),
		filepath.Join(i.dir, "THIRD-PARTY-NOTICES.txt"), filepath.Join(i.dir, "settings.txt"), i.inventoryPath(),
	}
}

// ownedOutside are folders the program makes outside the install folder (its log and engine script).
func (i *installer) ownedOutside() []string {
	var out []string
	if i.appData != "" {
		out = append(out, i.appData)
	}
	return append(out, i.unixOutside()...)
}

// stopApp asks a running relay to close, so its files can be replaced or removed.
// It returns false when the relay was still running after a short wait.
func (i *installer) stopApp(ctx context.Context) bool {
	if _, err := os.Stat(i.appExe()); err == nil {
		i.shell(ctx, nil, func(string) {}, i.appExe(), "--stop")
		return waitUnused(ctx, i.appExe(), stopWait)
	}
	return true
}

// stopWait is how long Setup waits for a relay it asked to close; a variable so tests can shorten it.
var stopWait = 5 * time.Second

// waitUnused waits until path can be opened for writing, which fails while the program is still
// running (Linux: "text file busy"; Windows: sharing violation). It gives up after limit: the
// files are then replaced with replaceFile, which also works under a running program. It
// returns false when the program was still running after limit.
func waitUnused(ctx context.Context, path string, limit time.Duration) bool {
	end := time.Now().Add(limit)
	for {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err == nil {
			f.Close()
			return true
		}
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return true // not a running program: nothing to wait for (a failure to write is reported when the file is replaced)
		}
		if !time.Now().Before(end) || ctx.Err() != nil {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// replaceFile writes data to a new file next to path and renames it over path. A program that is
// running from path keeps its old file (Linux and macOS) or can be renamed away (Windows), so
// this works where writing into the file itself fails with "text file busy".
func replaceFile(path string, data []byte, mode os.FileMode) error {
	return replaceWith(path, mode, func(w io.Writer) error { _, err := w.Write(data); return err })
}

func replaceWith(path string, mode os.FileMode, fill func(io.Writer) error) error {
	tmp := path + ".new"
	os.Remove(path + ".old") // left by an earlier replace on Windows
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if err := fill(out); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		// Windows will not replace a running program, but lets it be renamed.
		old := path + ".old"
		if err2 := os.Rename(path, old); err2 != nil {
			os.Remove(tmp)
			return err
		}
		if err2 := os.Rename(tmp, path); err2 != nil {
			os.Rename(old, path)
			os.Remove(tmp)
			return err2
		}
		os.Remove(old) // fails while it still runs; removed at the next install or uninstall
	}
	return nil
}

// installProgram puts the relay program, the licence texts and the uninstaller into the folder.
func (i *installer) installProgram(ctx context.Context) error {
	if !i.stopApp(ctx) {
		i.logf("The earlier relay is still running. The new version is installed anyway; close the running relay and start SimpleVoice OBS again to use it.")
	}
	if err := os.MkdirAll(i.dir, 0o755); err != nil {
		return err
	}
	for _, f := range []struct{ from, to string }{
		{"payload/" + appExeName, i.appExe()},
		{"payload/LICENSE", filepath.Join(i.dir, "LICENSE")},
		{"payload/THIRD-PARTY-NOTICES.txt", filepath.Join(i.dir, "THIRD-PARTY-NOTICES.txt")},
	} {
		b, err := payload.ReadFile(f.from)
		if err != nil {
			return err
		}
		if err := replaceFile(f.to, b, 0o755); err != nil {
			return err
		}
	}
	// The uninstaller is this very program; it opens in uninstall mode (Windows Apps list).
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if sameFile(self, i.uninstallExe()) {
		return nil
	}
	return copyFile(self, i.uninstallExe())
}

func sameFile(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return replaceWith(to, 0o755, func(w io.Writer) error { _, err := io.Copy(w, in); return err })
}

// The Start menu entry always; the desktop one only if chosen. Windows knows where the user's
// folders really are (OneDrive can move the desktop), so PowerShell is asked for them.
const shortcutScript = `$ErrorActionPreference = 'Stop'
$ws = New-Object -ComObject WScript.Shell
$exe = $env:OV_EXE
$places = @(Join-Path ([Environment]::GetFolderPath('Programs')) 'SimpleVoice OBS.lnk')
$places += Join-Path ([Environment]::GetFolderPath('Desktop')) 'SimpleVoice OBS.lnk'
foreach ($p in $places) {
  if ($env:OV_ACTION -eq 'remove') { Remove-Item -LiteralPath $p -Force -ErrorAction SilentlyContinue; continue }
  if ($p -eq $places[1] -and $env:OV_DESKTOP -ne '1') { continue }
  $l = $ws.CreateShortcut($p)
  $l.TargetPath = $exe
  $l.Arguments = '--open-panel'
  $l.WorkingDirectory = Split-Path $exe
  $l.IconLocation = $exe
  $l.Description = 'SimpleVoice OBS'
  $l.Save()
}
`

func (i *installer) shortcuts(ctx context.Context, action string) error {
	if isUnix {
		return nil // the Mac and Linux entries are made by registerUnix
	}
	f, err := os.CreateTemp("", "ov-shortcuts-*.ps1")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	f.WriteString(shortcutScript)
	f.Close()
	d := "0"
	if i.opts.Desktop {
		d = "1"
	}
	env := append(os.Environ(), "OV_EXE="+i.appExe(), "OV_ACTION="+action, "OV_DESKTOP="+d)
	return i.shell(ctx, env, i.logf, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f.Name())
}

func (i *installer) reg(ctx context.Context, key, name, value string) error {
	return i.shell(ctx, nil, func(string) {}, "reg.exe", "add", key, "/v", name, "/t", "REG_SZ", "/d", value, "/f")
}

// register adds the entry in Windows' list of installed apps, the shortcuts, and the optional
// start with Windows.
func (i *installer) register(ctx context.Context) error {
	if isUnix {
		return i.registerUnix()
	}
	if err := i.shortcuts(ctx, "create"); err != nil {
		return fmt.Errorf("shortcuts: %w", err)
	}
	for _, kv := range [][2]string{{"DisplayName", appName}, {"DisplayVersion", setupBuild}, {"Publisher", "eikira"},
		{"DisplayIcon", i.appExe()}, {"InstallLocation", i.dir}, {"UninstallString", `"` + i.uninstallExe() + `" --uninstall`}} {
		if err := i.reg(ctx, regUninst, kv[0], kv[1]); err != nil {
			return fmt.Errorf("Windows app list: %w", err)
		}
	}
	if i.opts.Autostart {
		if err := i.reg(ctx, regRun, runValue, `"`+i.appExe()+`"`); err != nil {
			return fmt.Errorf("start with Windows: %w", err)
		}
	}
	return nil
}

// unregister removes everything register made. Missing entries are fine.
func (i *installer) unregister(ctx context.Context) {
	if isUnix {
		i.unregisterUnix()
		return
	}
	i.shortcuts(ctx, "remove")
	i.shell(ctx, nil, func(string) {}, "reg.exe", "delete", regUninst, "/f")
	i.shell(ctx, nil, func(string) {}, "reg.exe", "delete", regRun, "/v", runValue, "/f")
}

// launch starts the relay and opens its control panel. The program keeps running after setup ends.
func (i *installer) launch() error {
	if _, err := os.Stat(i.appExe()); err != nil {
		return errors.New("SimpleVoice OBS is not installed")
	}
	c := exec.Command(i.appExe(), "--open-panel")
	c.Dir = i.dir
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

// selfDelete removes the uninstaller after it has quit (a running program cannot delete itself).
func selfDelete(dir string) {
	self, err := os.Executable()
	if err != nil || filepath.Dir(self) != dir {
		return
	}
	if isUnix { // a running program can delete itself here
		os.Remove(self)
		os.Remove(dir)
		return
	}
	script := `ping 127.0.0.1 -n 4 >nul & del /f /q "` + self + `" & rmdir "` + dir + `"`
	c := exec.Command("cmd.exe", "/c", script)
	hideWindow(c)
	c.Start()
}
