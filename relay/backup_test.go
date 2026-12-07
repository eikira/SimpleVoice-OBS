// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"simplevoice-obs-relay/internal/aeszip"
)

// isolate keeps settings.txt and the data folder out of the real ones.
func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	exe, _ := os.Executable()
	primary := filepath.Join(filepath.Dir(exe), "settings.txt")
	if _, err := os.Stat(primary); err == nil {
		t.Skip("settings.txt exists next to the test binary")
	}
	t.Cleanup(func() { os.Remove(primary) })
	return dir
}

type benv struct {
	r      *relay
	root   string
	voices string
	sounds string
}

func newBackupEnv(t *testing.T) *benv {
	t.Helper()
	root := t.TempDir()
	r := newRelay(nil, voiceStore{dir: filepath.Join(root, "voices")})
	os.MkdirAll(r.voices.dir, 0o755)
	r.sounds = newSoundbites(filepath.Join(root, "soundbites"))
	os.MkdirAll(r.sounds.dir, 0o755)
	r.pairFile = filepath.Join(root, "pairing-secret.txt")
	r.media = newMediaMgr("", filepath.Join(root, "media"), filepath.Join(root, "work"))
	t.Cleanup(r.media.close)
	r.alerts = newAlerts(filepath.Join(root, "alerts.json"), r.hub, r.media.exists)
	r.media.usedBy = r.alerts.usedBy
	r.media.renamed = r.alerts.renameMedia
	r.backups = newBackupMgr(r, filepath.Join(root, "backup-work"))
	return &benv{r: r, root: root}
}

func (e *benv) fill(t *testing.T) {
	t.Helper()
	w := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(filepath.Join(e.r.voices.dir, "Anna.wav"), "RIFFvoicewave")
	w(filepath.Join(e.r.voices.dir, "Anna.txt"), "hello there\n")
	w(filepath.Join(e.r.sounds.dir, "boom.wav"), "RIFFboomwave")
	w(filepath.Join(e.r.sounds.dir, "index.json"), `[{"name":"boom","volume":1,"seconds":1}]`)
	w(filepath.Join(e.r.media.folder(), "party.webm"), strings.Repeat("webm", 1000))
	w(filepath.Join(e.r.media.folder(), "Das ist ein Bild (1).webp"), "webp")
	w(filepath.Join(e.r.media.folder(), indexName), `{"party.webm":{"kind":"video","platforms":["twitch"]}}`)
	s := defaultStyle("twitch", "follow")
	s.Media = "party.webm"
	if _, err := e.r.alerts.saveStyle(s); err != nil {
		t.Fatal(err)
	}
}

func (e *benv) call(method, uri, body string) (int, []byte) {
	req := httptest.NewRequest(method, "http://127.0.0.1:8787"+uri, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:4000"
	req.Header.Set("X-Relay-Panel", "1")
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes()
}

func (e *benv) wait(t *testing.T, token string) bjob {
	t.Helper()
	for i := 0; i < 600; i++ {
		code, b := e.call("GET", "/api/backup/status?token="+token, "")
		var m struct{ Job bjob }
		json.Unmarshal(b, &m)
		if code == 200 && m.Job.State != "running" {
			return m.Job
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return bjob{}
}

func (e *benv) makeBackup(t *testing.T, body string) (token string, job bjob) {
	t.Helper()
	code, b := e.call("POST", "/api/backup/create", body)
	var m struct {
		Token string
		Error string
	}
	json.Unmarshal(b, &m)
	if code != 200 {
		t.Fatalf("create: %d %s", code, b)
	}
	return m.Token, e.wait(t, m.Token)
}

func (e *benv) download(t *testing.T, token, part string) []byte {
	t.Helper()
	code, b := e.call("GET", "/api/backup/download?token="+token+"&part="+part, "")
	if code != 200 {
		t.Fatalf("download %d %s", code, b)
	}
	return b
}

func TestPasswordPolicy(t *testing.T) {
	good := []string{"Abcdefgh1!", "Ümlaut-Passwort9", "Zz9#zzzzzz", "ABCdef123$%^"}
	bad := []string{"", "short1A!", "alllowercase1!", "NoDigitsHere!", "NoSpecial12345", "ALLCAPS123456", "Has space 1A", strings.Repeat("A1!", 100)}
	for _, p := range good {
		if err := checkBackupPassword(p); err != nil && p != "Has space 1A" {
			t.Errorf("%q should pass: %v", p, err)
		}
	}
	for _, p := range bad {
		if p == "Has space 1A" { // no special character
			if checkBackupPassword(p) == nil {
				t.Errorf("%q must fail (a space is not a special character)", p)
			}
			continue
		}
		if checkBackupPassword(p) == nil {
			t.Errorf("%q must fail", p)
		}
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	isolate(t)
	src := newBackupEnv(t)
	src.fill(t)
	writeSetting("ENGINE", "cpu")
	pw := "Correct-Horse9!"

	// no password, no secrets: a plain zip any program opens
	tok, job := src.makeBackup(t, `{"sections":["voices","soundbites"],"one":true}`)
	if job.State != "done" || job.Encrypted || !job.Unlocked || len(job.Parts) != 1 {
		t.Fatalf("%+v", job)
	}
	plain := src.download(t, tok, job.Parts[0].Name)
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		t.Fatalf("the standard zip reader must open a backup without secrets: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, n := range []string{"manifest.json", "voices/Anna.wav", "voices/Anna.txt", "soundbites/boom.wav", "soundbites/index.json"} {
		if !names[n] {
			t.Errorf("missing %s in %v", n, names)
		}
	}
	if names["media/party.webm"] || names["secrets/pairing-secret.txt"] {
		t.Error("unchosen sections must not be in the zip")
	}

	// everything with secrets: needs a good password, twice
	if code, _ := src.call("POST", "/api/backup/create", `{"sections":["settings"],"secrets":true,"password":"weak","one":true}`); code != 400 {
		t.Fatalf("a weak password must be refused: %d", code)
	}
	if code, _ := src.call("POST", "/api/backup/create", `{"sections":[],"one":true}`); code != 400 {
		t.Fatalf("nothing chosen: %d", code)
	}
	if code, _ := src.call("POST", "/api/backup/create", `{"sections":["voices"],"one":false,"each":false}`); code != 400 {
		t.Fatalf("no download kind: %d", code)
	}
	if code, _ := src.call("POST", "/api/backup/create", `{"sections":["bogus"],"one":true}`); code != 400 {
		t.Fatalf("unknown section: %d", code)
	}
	tok, job = src.makeBackup(t, `{"sections":["settings","voices","soundbites","media"],"secrets":true,"password":"`+pw+`","one":true,"each":true}`)
	if job.State != "done" || !job.Encrypted || job.Unlocked || len(job.Parts) != 6 {
		t.Fatalf("%+v", job)
	}
	one := job.Parts[0].Name
	// the download button does not appear before the password was confirmed again
	if code, _ := src.call("GET", "/api/backup/download?token="+tok+"&part="+one, ""); code != 403 {
		t.Fatalf("download before confirming: %d", code)
	}
	if code, _ := src.call("POST", "/api/backup/unlock", `{"token":"`+tok+`","password":"Other-Pass9!"}`); code != 403 {
		t.Fatalf("a different password: %d", code)
	}
	if code, _ := src.call("POST", "/api/backup/unlock", `{"token":"`+tok+`","password":"`+pw+`"}`); code != 200 {
		t.Fatalf("right password: %d", code)
	}
	all := src.download(t, tok, one)

	// readable only with the password: the secret is not in the clear anywhere in the file
	if bytes.Contains(all, []byte(src.r.pairSecret())) || bytes.Contains(all, []byte("RIFFvoicewave")) || bytes.Contains(all, []byte("hello there")) {
		t.Fatal("content of an encrypted backup is visible")
	}
	// and nothing of the password leaks into the job view
	if _, b := src.call("GET", "/api/backup/status?token="+tok, ""); bytes.Contains(b, []byte(pw)) {
		t.Fatal("the password is in the status")
	}
	// one zip per section also exists and is encrypted
	for _, p := range job.Parts[1:] {
		d := src.download(t, tok, p.Name)
		if !strings.Contains(p.Name, "-") || bytes.Contains(d, []byte("RIFFboomwave")) {
			t.Fatalf("%s", p.Name)
		}
	}

	// a second computer: empty, with other values
	dst := newBackupEnv(t)
	os.WriteFile(filepath.Join(dst.r.voices.dir, "Anna.txt"), []byte("OLD TEXT\n"), 0o644)
	os.WriteFile(filepath.Join(dst.r.media.folder(), "party.webm"), []byte("OLD VIDEO"), 0o644)
	os.WriteFile(filepath.Join(dst.r.media.folder(), "keep.webp"), []byte("mine"), 0o644)
	dst.r.pairSecret()
	oldSecret := dst.r.pairSecret()
	writeSetting("ENGINE", "gpu")

	code, b := dst.call("POST", "/api/backup/restore/upload", string(all))
	var up struct {
		Backup restoreInfo
		Error  string
	}
	json.Unmarshal(b, &up)
	if code != 200 || !up.Backup.Encrypted || len(up.Backup.Sections) != 5 || up.Backup.Files["media"] != 3 || up.Backup.Version != version {
		t.Fatalf("upload: %d %s", code, b)
	}
	id := up.Backup.ID

	// a wrong password changes nothing
	if code, b := dst.call("POST", "/api/backup/restore/apply", `{"id":"`+id+`","sections":["voices","media"],"password":"Wrong-Pass9!"}`); code != 200 {
		t.Fatalf("apply: %d %s", code, b)
	}
	if j := dst.wait(t, id); j.State != "failed" || !strings.Contains(j.Err, "password") {
		t.Fatalf("wrong password: %+v", j)
	}
	if got, _ := os.ReadFile(filepath.Join(dst.r.media.folder(), "party.webm")); string(got) != "OLD VIDEO" {
		t.Fatal("a failed restore changed a file")
	}
	if got, _ := os.ReadFile(filepath.Join(dst.r.voices.dir, "Anna.txt")); string(got) != "OLD TEXT\n" {
		t.Fatal("a failed restore changed a voice")
	}
	if ents, _ := os.ReadDir(dst.r.media.folder()); len(ents) != 2 {
		t.Fatalf("leftovers in the media folder: %v", ents)
	}

	// the right password restores, replaces same-named files and keeps the others
	dst.call("POST", "/api/backup/restore/apply", `{"id":"`+id+`","sections":["settings","voices","soundbites","media","secrets"],"password":"`+pw+`"}`)
	j := dst.wait(t, id)
	if j.State != "done" {
		t.Fatalf("restore: %+v", j)
	}
	res := j.Result.(map[string]interface{})
	if res["pairAgain"] != true || res["safetyBackup"] == "" {
		t.Fatalf("%v", res)
	}
	check := func(p, want string) {
		t.Helper()
		got, err := os.ReadFile(p)
		if err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), want %q", p, got, err, want)
		}
	}
	check(filepath.Join(dst.r.voices.dir, "Anna.txt"), "hello there\n")
	check(filepath.Join(dst.r.voices.dir, "Anna.wav"), "RIFFvoicewave")
	check(filepath.Join(dst.r.media.folder(), "party.webm"), strings.Repeat("webm", 1000))
	check(filepath.Join(dst.r.media.folder(), "Das ist ein Bild (1).webp"), "webp")
	check(filepath.Join(dst.r.media.folder(), "keep.webp"), "mine")
	check(filepath.Join(dst.r.sounds.dir, "boom.wav"), "RIFFboomwave")
	if !dst.r.sounds.has("boom") {
		t.Error("the soundbite list was not reloaded")
	}
	if dst.r.pairSecret() != src.r.pairSecret() || dst.r.pairSecret() == oldSecret {
		t.Error("pairing secret not restored")
	}
	if readSettings()["ENGINE"] != "cpu" {
		t.Errorf("ENGINE = %q", readSettings()["ENGINE"])
	}
	if dst.r.alerts.snapshot().Global != src.r.alerts.snapshot().Global || len(dst.r.alerts.snapshot().Styles) != 1 {
		t.Error("alerts not restored")
	}
	idx := dst.r.media.readIndex()
	if idx["party.webm"].Platforms[0] != "twitch" {
		t.Errorf("tags: %v", idx)
	}
	if ents, _ := os.ReadDir(dst.r.media.folder()); len(ents) != 4 { // 3 files + index
		t.Errorf("staging folder left behind: %v", ents)
	}
	// the safety copy holds what was replaced
	sz, err := zip.OpenReader(res["safetyBackup"].(string))
	if err != nil {
		t.Fatal(err)
	}
	defer sz.Close()
	found := map[string]string{}
	for _, f := range sz.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		found[f.Name] = string(b)
	}
	if found["media/party.webm"] != "OLD VIDEO" || found["voices/Anna.txt"] != "OLD TEXT\n" || found["secrets/pairing-secret.txt"] != oldSecret+"\n" || !strings.Contains(found["settings/settings.txt"], "ENGINE=gpu") {
		t.Fatalf("safety copy: %v", found)
	}
	if _, ok := found["media/keep.webp"]; ok {
		t.Error("only replaced files go to the safety copy")
	}
}

func TestTamperedBackupChangesNothing(t *testing.T) {
	isolate(t)
	src := newBackupEnv(t)
	src.fill(t)
	pw := "Correct-Horse9!"
	tok, job := src.makeBackup(t, `{"sections":["voices","media"],"secrets":true,"password":"`+pw+`","one":true}`)
	src.call("POST", "/api/backup/unlock", `{"token":"`+tok+`","password":"`+pw+`"}`)
	data := src.download(t, tok, job.Parts[0].Name)
	// change a byte in the middle of the encrypted media file
	i := bytes.Index(data, []byte("media/party.webm"))
	bad := append([]byte(nil), data...)
	bad[i+16+60] ^= 0x55
	dst := newBackupEnv(t)
	os.WriteFile(filepath.Join(dst.r.media.folder(), "party.webm"), []byte("MINE"), 0o644)
	code, b := dst.call("POST", "/api/backup/restore/upload", string(bad))
	if code != 200 {
		t.Fatalf("the tampered file is only damaged inside the data, so the upload must pass and the restore must fail: %d %s", code, b)
	}
	var up struct{ Backup restoreInfo }
	json.Unmarshal(b, &up)
	dst.call("POST", "/api/backup/restore/apply", `{"id":"`+up.Backup.ID+`","sections":["voices","media"],"password":"`+pw+`"}`)
	if j := dst.wait(t, up.Backup.ID); j.State != "failed" {
		t.Fatalf("a damaged backup must fail: %+v", j)
	}
	if got, _ := os.ReadFile(filepath.Join(dst.r.media.folder(), "party.webm")); string(got) != "MINE" {
		t.Fatal("changed")
	}
	if ents, _ := os.ReadDir(dst.r.voices.dir); len(ents) != 0 {
		t.Fatalf("a failed restore must leave the voices untouched: %v", ents)
	}
}

func hostileZip(t *testing.T, manifest string, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if manifest != "" {
		w, _ := zw.Create("manifest.json")
		w.Write([]byte(manifest))
	}
	for n, c := range entries {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(c))
	}
	zw.Close()
	return buf.Bytes()
}

func TestHostileBackupsAreRefused(t *testing.T) {
	isolate(t)
	env := newBackupEnv(t)
	okMan := `{"format":"simplevoice-obs-backup","formatVersion":1,"app":"SimpleVoice OBS","appVersion":"` + version + `","created":"2026-12-05T10:00:00Z","part":"all","sections":["voices"],"files":{"voices":1},"encrypted":false}`
	cases := map[string][]byte{
		"zip-slip":         hostileZip(t, okMan, map[string]string{"voices/../../evil.wav": "x"}),
		"dots":             hostileZip(t, okMan, map[string]string{"../evil.wav": "x"}),
		"absolute":         hostileZip(t, okMan, map[string]string{"/etc/passwd": "x"}),
		"drive":            hostileZip(t, okMan, map[string]string{"C:\\evil.wav": "x"}),
		"backslash":        hostileZip(t, okMan, map[string]string{"voices\\a.wav": "x"}),
		"subfolder":        hostileZip(t, okMan, map[string]string{"voices/sub/a.wav": "x"}),
		"other section":    hostileZip(t, okMan, map[string]string{"etc/a.wav": "x"}),
		"script":           hostileZip(t, okMan, map[string]string{"voices/run.sh": "x"}),
		"hidden media":     hostileZip(t, okMan, map[string]string{"media/.hidden.webm": "x"}),
		"reserved name":    hostileZip(t, okMan, map[string]string{"media/CON.webm": "x"}),
		"no manifest":      hostileZip(t, "", map[string]string{"voices/a.wav": "x"}),
		"wrong format":     hostileZip(t, strings.Replace(okMan, backupFormat, "something-else", 1), map[string]string{"voices/a.wav": "x"}),
		"newer format":     hostileZip(t, strings.Replace(okMan, `"formatVersion":1`, `"formatVersion":2`, 1), map[string]string{"voices/a.wav": "x"}),
		"newer app":        hostileZip(t, strings.Replace(okMan, `"appVersion":"`+version+`"`, `"appVersion":"99.0.0"`, 1), map[string]string{"voices/a.wav": "x"}),
		"empty":            hostileZip(t, okMan, nil),
		"not a zip":        []byte("this is not a zip file at all"),
		"manifest garbage": hostileZip(t, "{not json", map[string]string{"voices/a.wav": "x"}),
		"case duplicate":   hostileZip(t, okMan, map[string]string{"voices/A.wav": "x", "voices/a.wav": "y"}),
	}
	for name, data := range cases {
		code, b := env.call("POST", "/api/backup/restore/upload", string(data))
		if code != 400 {
			t.Errorf("%s must be refused, got %d %s", name, code, b)
		}
	}
	// a good one passes the same door
	good := hostileZip(t, okMan, map[string]string{"voices/Anna.wav": "RIFFxxxx"})
	if code, b := env.call("POST", "/api/backup/restore/upload", string(good)); code != 200 {
		t.Fatalf("good: %d %s", code, b)
	}
	// nothing was written anywhere outside the work folder
	for _, p := range []string{filepath.Join(env.root, "evil.wav"), filepath.Join(filepath.Dir(env.root), "evil.wav"), "/evil.wav"} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s was written", p)
		}
	}
	if ents, _ := os.ReadDir(env.r.voices.dir); len(ents) != 0 {
		t.Fatalf("voices touched: %v", ents)
	}
}

func TestDiscardDeletesTheFiles(t *testing.T) {
	isolate(t)
	env := newBackupEnv(t)
	env.fill(t)
	tok, job := env.makeBackup(t, `{"sections":["voices"],"one":true}`)
	p := job.Parts[0]
	if _, err := os.Stat(filepath.Join(env.root, "backup-work", tok, p.Name)); err != nil {
		t.Fatal(err)
	}
	env.call("POST", "/api/backup/discard", `{"token":"`+tok+`"}`)
	time.Sleep(900 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(env.root, "backup-work", tok)); err == nil {
		t.Fatal("the backup stayed on disk after New backup")
	}
	if code, _ := env.call("GET", "/api/backup/download?token="+tok+"&part="+p.Name, ""); code != 404 {
		t.Fatalf("%d", code)
	}
}

func TestBackupCallsNeedThePanelHeader(t *testing.T) {
	isolate(t)
	env := newBackupEnv(t)
	for _, c := range [][2]string{{"POST", "/api/backup/create"}, {"POST", "/api/backup/unlock"}, {"POST", "/api/backup/discard"}, {"POST", "/api/backup/restore/upload"}, {"POST", "/api/backup/restore/apply"}} {
		req := httptest.NewRequest(c[0], "http://127.0.0.1:8787"+c[1], strings.NewReader("{}"))
		req.RemoteAddr = "127.0.0.1:1"
		w := httptest.NewRecorder()
		env.r.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Errorf("%s without header: %d", c[1], w.Code)
		}
		req = httptest.NewRequest(c[0], "http://127.0.0.1:8787"+c[1], strings.NewReader("{}"))
		req.RemoteAddr = otherPC
		req.Header.Set("X-Relay-Panel", "1")
		w = httptest.NewRecorder()
		env.r.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Errorf("%s from another computer: %d", c[1], w.Code)
		}
	}
}

func TestAESZipOpenedByTheLibraryOnlyWithPassword(t *testing.T) {
	// the file a backup makes is what the aeszip reader (and other programs) open with the password
	isolate(t)
	env := newBackupEnv(t)
	env.fill(t)
	pw := "Correct-Horse9!"
	tok, job := env.makeBackup(t, `{"sections":["voices"],"secrets":true,"password":"`+pw+`","one":true}`)
	env.call("POST", "/api/backup/unlock", `{"token":"`+tok+`","password":"`+pw+`"}`)
	data := env.download(t, tok, job.Parts[0].Name)
	zr, err := aeszip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			if f.IsEncrypted() {
				t.Error("the manifest must be readable without a password")
			}
			continue
		}
		if !f.IsEncrypted() {
			t.Errorf("%s is not encrypted", f.Name)
		}
		f.SetPassword(pw)
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if _, err := io.ReadAll(rc); err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		rc.Close()
	}
}
