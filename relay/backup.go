// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Backup and restore. A backup is one zip with everything chosen, and/or one zip per section:
//
//	settings/   settings.txt (engine, quality, language, numbers, port) and alerts.json (alert styles and OBS addresses)
//	voices/     the voice recordings and their transcripts
//	soundbites/ the sound clips and their list
//	media/      the media manager files (and their tags)
//	secrets/    the pairing secret and the platform logins - only when asked for, and then the backup needs a password
//
// With a password every file of the zip is encrypted with AES-256 (the WinZip method, which 7-Zip and most other zip
// programs open); manifest.json stays readable so a restore knows what it is looking at. Zip files are made with
// the default compression. A restore refuses anything unexpected (names, sizes, newer versions), checks the whole
// backup first (including the password), saves a copy of everything it is about to overwrite, and only then replaces.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"simplevoice-obs-relay/internal/aeszip"
)

const (
	backupFormat      = "simplevoice-obs-backup"
	backupFormatVer   = 1
	maxRestoreFiles   = 100000
	maxRestoreFile    = 64 << 30  // one file inside a backup
	maxRestoreTotal   = 400 << 30 // everything in one backup
	maxManifestBytes  = 256 << 10
	maxRestoreUpload  = 400 << 30
	backupKeepMinutes = 45
	safetyKeep        = 5
)

var backupSections = []string{"settings", "voices", "soundbites", "media"}

var backupLabels = map[string]string{"settings": "Settings", "voices": "Voices", "soundbites": "Soundbites", "media": "Media manager files", "secrets": "Secrets"}

// settingsKeysInBackup are the settings.txt lines that go into a backup. Paths and the listening address belong
// to one computer and are not carried over.
var settingsKeysInBackup = []string{"ENGINE", "STEPS", "LANGUAGE", "NUMBERS", "PORT"}

// checkBackupPassword: at least 10 characters, one capital letter, one digit, one special character.
func checkBackupPassword(p string) error {
	if len([]rune(p)) < 10 {
		return errors.New("The password needs at least 10 characters.")
	}
	if len(p) > 200 {
		return errors.New("The password is too long (200 characters at most).")
	}
	var up, dig, sp bool
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsDigit(r):
			dig = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			sp = true
		case unicode.IsControl(r):
			return errors.New("The password has a character that cannot be used.")
		}
	}
	if !up || !dig || !sp {
		return errors.New("The password needs at least one capital letter, one digit and one special character (for example ! # % & ?).")
	}
	return nil
}

// ---- what a section holds ---------------------------------------------------------------------

type bfile struct {
	Zip  string // the name inside the zip
	Path string // the file on disk ("" when Data holds the content)
	Data []byte
	Size int64
}

var (
	reVoiceFile = regexp.MustCompile(`^[^/\\]{1,120}\.(wav|txt)$`)
	reSoundFile = regexp.MustCompile(`^((?:[rR]\+)?[A-Za-z0-9_-]{1,40}\.wav|index\.json)$`)
)

func listDir(dir string, ok func(name string) bool) []bfile {
	ents, _ := os.ReadDir(dir)
	var out []bfile
	for _, e := range ents {
		n := e.Name()
		if !e.Type().IsRegular() || !ok(n) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, bfile{Path: filepath.Join(dir, n), Zip: n, Size: fi.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Zip < out[j].Zip })
	return out
}

// sectionFiles lists what a section would put into a backup.
func (r *relay) sectionFiles(section string) []bfile {
	var out []bfile
	switch section {
	case "settings":
		s := readSettings()
		var b strings.Builder
		for _, k := range settingsKeysInBackup {
			if v := s[k]; v != "" {
				b.WriteString(k + "=" + v + "\r\n")
			}
		}
		out = append(out, bfile{Zip: "settings.txt", Data: []byte(b.String())})
		if r.alerts != nil {
			if d, err := json.MarshalIndent(r.alerts.exportData(), "", "  "); err == nil {
				out = append(out, bfile{Zip: "alerts.json", Data: d})
			}
		}
	case "voices":
		out = listDir(r.voices.dir, func(n string) bool { return reVoiceFile.MatchString(n) })
	case "soundbites":
		if r.sounds != nil {
			out = listDir(r.sounds.dir, func(n string) bool { return reSoundFile.MatchString(n) })
		}
	case "media":
		if r.media != nil {
			out = listDir(r.media.folder(), func(n string) bool {
				if n == indexName {
					return true
				}
				_, err := cleanName(n)
				return err == nil && !strings.HasPrefix(n, ".")
			})
		}
	case "secrets":
		if s := r.pairSecret(); s != "" {
			out = append(out, bfile{Zip: "pairing-secret.txt", Data: []byte(s + "\n")})
		}
		if r.conns != nil {
			if d := r.conns.exportKeys(); len(d) > 0 {
				out = append(out, bfile{Zip: "platform-keys.json", Data: d})
			}
		}
	}
	for i := range out {
		out[i].Zip = section + "/" + out[i].Zip
		if out[i].Data != nil {
			out[i].Size = int64(len(out[i].Data))
		}
	}
	return out
}

type sectionInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

func (r *relay) backupInfo() []sectionInfo {
	var out []sectionInfo
	for _, s := range append(append([]string{}, backupSections...), "secrets") {
		fs := r.sectionFiles(s)
		si := sectionInfo{ID: s, Label: backupLabels[s], Files: len(fs)}
		for _, f := range fs {
			si.Bytes += f.Size
		}
		out = append(out, si)
	}
	return out
}

// ---- making a backup ------------------------------------------------------------------------------

type backupManifest struct {
	Format        string         `json:"format"`
	FormatVersion int            `json:"formatVersion"`
	App           string         `json:"app"`
	AppVersion    string         `json:"appVersion"`
	Created       string         `json:"created"`
	Part          string         `json:"part"` // "all" or the one section in this zip
	Sections      []string       `json:"sections"`
	Files         map[string]int `json:"files"`
	Encrypted     bool           `json:"encrypted"`
}

type backupPart struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	path string
}

type bjob struct {
	Token     string       `json:"token"`
	Kind      string       `json:"kind"`  // create or restore
	State     string       `json:"state"` // running, done, failed, cancelled
	Progress  float64      `json:"progress"`
	Err       string       `json:"error,omitempty"`
	Parts     []backupPart `json:"parts,omitempty"`
	Encrypted bool         `json:"encrypted"`
	Unlocked  bool         `json:"unlocked"`
	Result    interface{}  `json:"result,omitempty"`
	Created   time.Time    `json:"-"`

	password string
	cancel   chan struct{}
	dir      string
	file     string
	info     *restoreInfo
}

type backupMgr struct {
	mu   sync.Mutex
	work string
	jobs map[string]*bjob
	r    *relay
}

func newBackupMgr(r *relay, work string) *backupMgr {
	os.RemoveAll(work) // nothing in here survives a restart
	os.MkdirAll(work, 0o700)
	return &backupMgr{work: work, jobs: map[string]*bjob{}, r: r}
}

func (b *backupMgr) sweep() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for t, j := range b.jobs {
		if j.State != "running" && time.Since(j.Created) > backupKeepMinutes*time.Minute {
			os.RemoveAll(j.dir)
			os.Remove(j.file)
			delete(b.jobs, t)
		}
	}
}

func (b *backupMgr) get(token string) *bjob {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.jobs[token]
}

func (b *backupMgr) view(j *bjob) bjob {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := *j
	c.Parts = append([]backupPart(nil), j.Parts...)
	return c
}

func (b *backupMgr) set(j *bjob, f func()) {
	b.mu.Lock()
	f()
	b.mu.Unlock()
}

type createReq struct {
	Sections []string `json:"sections"`
	Secrets  bool     `json:"secrets"`
	Password string   `json:"password"`
	One      bool     `json:"one"`
	Each     bool     `json:"each"`
}

func (b *backupMgr) create(q createReq) (*bjob, error) {
	b.sweep()
	seen := map[string]bool{}
	var secs []string
	for _, s := range q.Sections {
		known := false
		for _, k := range backupSections {
			known = known || k == s
		}
		if !known {
			return nil, errors.New("Unknown section.")
		}
		if !seen[s] {
			seen[s] = true
			secs = append(secs, s)
		}
	}
	if q.Secrets {
		secs = append(secs, "secrets")
	}
	if len(secs) == 0 {
		return nil, errors.New("Choose at least one section.")
	}
	if !q.One && !q.Each {
		return nil, errors.New("Choose how to download: one zip, one zip per section, or both.")
	}
	if q.Secrets {
		if err := checkBackupPassword(q.Password); err != nil {
			return nil, err
		}
	}
	b.mu.Lock()
	running := 0
	for _, j := range b.jobs {
		if j.State == "running" {
			running++
		}
	}
	b.mu.Unlock()
	if running > 0 {
		return nil, errors.New("Another backup or restore is still running.")
	}
	token := newID() + newID()
	j := &bjob{Token: token, Kind: "create", State: "running", Created: time.Now(), cancel: make(chan struct{}), Encrypted: q.Secrets, Unlocked: !q.Secrets,
		dir: filepath.Join(b.work, token)}
	if q.Secrets {
		j.password = q.Password
	}
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return nil, errors.New("The work folder could not be created.")
	}
	b.mu.Lock()
	b.jobs[token] = j
	b.mu.Unlock()
	go b.runCreate(j, secs, q)
	return j, nil
}

func stampName() string { return time.Now().Format("20060102-150405") }

func (b *backupMgr) runCreate(j *bjob, secs []string, q createReq) {
	files := map[string][]bfile{}
	var total int64
	for _, s := range secs {
		files[s] = b.r.sectionFiles(s)
		for _, f := range files[s] {
			total += f.Size
		}
	}
	var done int64
	type partPlan struct {
		name string
		secs []string
	}
	var plans []partPlan
	stamp := stampName()
	if q.One {
		plans = append(plans, partPlan{"simplevoice-complete-backup-" + stamp + ".zip", secs})
	}
	if q.Each {
		for _, s := range secs {
			plans = append(plans, partPlan{"simplevoice-" + s + "-" + stamp + ".zip", []string{s}})
		}
	}
	if q.One && q.Each {
		total *= 2
	} else if q.Each {
		// one zip per section holds each file once
	}
	for _, p := range plans {
		path := filepath.Join(j.dir, p.name)
		n, err := b.writeZip(j, path, p.secs, files, q.Secrets, q.Password, &done, total)
		if err != nil {
			os.Remove(path)
			b.set(j, func() {
				if errors.Is(err, errCancelled) {
					j.State = "cancelled"
				} else {
					j.State, j.Err = "failed", err.Error()
				}
			})
			return
		}
		b.set(j, func() { j.Parts = append(j.Parts, backupPart{Name: p.name, Size: n, path: path}) })
	}
	b.set(j, func() { j.State, j.Progress = "done", 1 })
}

var errCancelled = errors.New("cancelled")

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// progressReader counts what is read and stops when the job is cancelled.
type progressReader struct {
	r      io.Reader
	b      *backupMgr
	j      *bjob
	done   *int64
	total  int64
	lastUp time.Time
}

func (p *progressReader) Read(buf []byte) (int, error) {
	select {
	case <-p.j.cancel:
		return 0, errCancelled
	default:
	}
	n, err := p.r.Read(buf)
	*p.done += int64(n)
	if time.Since(p.lastUp) > 200*time.Millisecond && p.total > 0 {
		p.lastUp = time.Now()
		pr := float64(*p.done) / float64(p.total)
		if pr > 0.99 {
			pr = 0.99
		}
		p.b.set(p.j, func() { p.j.Progress = pr })
	}
	return n, err
}

func (b *backupMgr) writeZip(j *bjob, path string, secs []string, files map[string][]bfile, encrypt bool, password string, done *int64, total int64) (int64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, errors.New("The backup file could not be created.")
	}
	cw := &countingWriter{w: f}
	zw := aeszip.NewWriter(cw)
	man := backupManifest{Format: backupFormat, FormatVersion: backupFormatVer, App: "SimpleVoice OBS", AppVersion: version, Created: time.Now().UTC().Format(time.RFC3339),
		Part: "all", Sections: secs, Files: map[string]int{}, Encrypted: encrypt}
	if len(secs) == 1 {
		man.Part = secs[0]
	}
	for _, s := range secs {
		man.Files[s] = len(files[s])
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	mw, err := zw.Create("manifest.json") // never encrypted, so a restore can tell what the zip is
	if err == nil {
		_, err = mw.Write(mb)
	}
	for _, s := range secs {
		for _, bf := range files[s] {
			if err != nil {
				break
			}
			var w io.Writer
			if encrypt {
				w, err = zw.Encrypt(bf.Zip, password, aeszip.AES256Encryption)
			} else {
				w, err = zw.Create(bf.Zip)
			}
			if err != nil {
				break
			}
			if bf.Data != nil {
				_, err = w.Write(bf.Data)
				*done += int64(len(bf.Data))
				continue
			}
			src, oerr := os.Open(bf.Path)
			if oerr != nil {
				err = fmt.Errorf("%s could not be read: %v", filepath.Base(bf.Path), oerr)
				break
			}
			_, err = io.Copy(w, &progressReader{r: src, b: b, j: j, done: done, total: total})
			src.Close()
		}
	}
	if err == nil {
		err = zw.Close()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	return cw.n, nil
}

func (b *backupMgr) unlock(token, password string) error {
	j := b.get(token)
	if j == nil || j.Kind != "create" {
		return errors.New("This backup is no longer available. Make a new one.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if j.State != "done" {
		return errors.New("The backup is not finished yet.")
	}
	if j.Encrypted && subtle.ConstantTimeCompare([]byte(password), []byte(j.password)) != 1 {
		return errors.New("This is not the same password. Enter the password you chose for the backup.")
	}
	j.Unlocked = true
	j.password = ""
	return nil
}

func (b *backupMgr) discard(token string) {
	b.mu.Lock()
	j := b.jobs[token]
	if j != nil && j.State == "running" {
		close(j.cancel)
		j.State = "cancelled"
	}
	delete(b.jobs, token)
	b.mu.Unlock()
	if j != nil {
		go func() {
			time.Sleep(500 * time.Millisecond)
			os.RemoveAll(j.dir)
			os.Remove(j.file)
		}()
	}
}

// ---- restoring ----------------------------------------------------------------------------------------

type restoreInfo struct {
	ID        string           `json:"id"`
	App       string           `json:"app"`
	Version   string           `json:"version"`
	Created   string           `json:"created"`
	Sections  []string         `json:"sections"`
	Files     map[string]int   `json:"files"`
	Bytes     map[string]int64 `json:"bytes"`
	Encrypted bool             `json:"encrypted"`
}

func cmpVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// targetFor says if a name inside a backup is allowed and which section it belongs to.
func allowedBackupName(name string) (section, base string, ok bool) {
	i := strings.IndexByte(name, '/')
	if i <= 0 || strings.Contains(name[i+1:], "/") || strings.Contains(name, "\\") || strings.Contains(name, "\x00") {
		return "", "", false
	}
	section, base = name[:i], name[i+1:]
	switch section {
	case "settings":
		ok = base == "settings.txt" || base == "alerts.json"
	case "voices":
		ok = reVoiceFile.MatchString(base)
		if ok {
			_, err := cleanName(base)
			ok = err == nil
		}
	case "soundbites":
		ok = reSoundFile.MatchString(base)
	case "media":
		if base == indexName {
			ok = true
		} else if c, err := cleanName(base); err == nil && c == base && !strings.HasPrefix(base, ".") {
			ok = true
		}
	case "secrets":
		ok = base == "pairing-secret.txt" || base == "platform-keys.json"
	}
	return
}

// receiveRestore stores an uploaded backup and reads its manifest.
func (b *backupMgr) receiveRestore(body io.Reader) (*bjob, error) {
	b.sweep()
	token := newID() + newID()
	j := &bjob{Token: token, Kind: "restore", State: "ready", Created: time.Now(), cancel: make(chan struct{}), dir: filepath.Join(b.work, token)}
	os.MkdirAll(j.dir, 0o700)
	j.file = filepath.Join(j.dir, "upload.zip")
	f, err := os.OpenFile(j.file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.New("Could not store the upload.")
	}
	n, err := io.Copy(f, io.LimitReader(body, maxRestoreUpload+1))
	f.Close()
	if err != nil || n == 0 || n > maxRestoreUpload {
		os.RemoveAll(j.dir)
		return nil, errors.New("The backup file did not arrive completely.")
	}
	info, err := inspectBackup(j.file)
	if err != nil {
		os.RemoveAll(j.dir)
		return nil, err
	}
	info.ID = token
	j.info = info
	j.Encrypted = info.Encrypted
	b.mu.Lock()
	b.jobs[token] = j
	b.mu.Unlock()
	return j, nil
}

func inspectBackup(path string) (*restoreInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := aeszip.NewReader(f, st.Size())
	if err != nil {
		return nil, errors.New("This is not a zip file, or it is damaged.")
	}
	if len(zr.File) > maxRestoreFiles {
		return nil, errors.New("This backup has too many files.")
	}
	var man *backupManifest
	bytesBy := map[string]int64{}
	filesBy := map[string]int{}
	var total uint64
	seen := map[string]bool{}
	for _, e := range zr.File {
		if e.Name == "manifest.json" {
			if e.UncompressedSize64 > maxManifestBytes {
				return nil, errors.New("This is not a SimpleVoice OBS backup.")
			}
			rc, err := e.Open()
			if err != nil {
				return nil, errors.New("This is not a SimpleVoice OBS backup.")
			}
			var m backupManifest
			err = json.NewDecoder(io.LimitReader(rc, maxManifestBytes)).Decode(&m)
			rc.Close()
			if err != nil {
				return nil, errors.New("This is not a SimpleVoice OBS backup.")
			}
			man = &m
			continue
		}
		if strings.HasSuffix(e.Name, "/") {
			continue
		}
		sec, _, ok := allowedBackupName(e.Name)
		if !ok {
			return nil, errors.New("This backup contains a file that is not allowed here (" + plain(e.Name, 60) + "). Nothing was restored.")
		}
		low := strings.ToLower(e.Name)
		if seen[low] {
			return nil, errors.New("This backup lists the same file twice. Nothing was restored.")
		}
		seen[low] = true
		if e.UncompressedSize64 > maxRestoreFile {
			return nil, errors.New("A file in this backup is too large.")
		}
		total += e.UncompressedSize64
		if total > maxRestoreTotal {
			return nil, errors.New("This backup is too large.")
		}
		bytesBy[sec] += int64(e.UncompressedSize64)
		filesBy[sec]++
	}
	if man == nil || man.Format != backupFormat || man.App != "SimpleVoice OBS" {
		return nil, errors.New("This is not a SimpleVoice OBS backup.")
	}
	if man.FormatVersion < 1 || man.FormatVersion > backupFormatVer {
		return nil, errors.New("This backup was made by a newer version of SimpleVoice OBS and cannot be read by this one. Update SimpleVoice OBS first.")
	}
	if cmpVersion(man.AppVersion, version) > 0 {
		return nil, errors.New("This backup was made by SimpleVoice OBS " + plain(man.AppVersion, 20) + ", which is newer than this one (" + version + "). Update SimpleVoice OBS first.")
	}
	info := &restoreInfo{App: man.App, Version: plain(man.AppVersion, 20), Created: plain(man.Created, 40), Files: filesBy, Bytes: bytesBy, Encrypted: man.Encrypted}
	for _, s := range append(append([]string{}, backupSections...), "secrets") {
		if filesBy[s] > 0 {
			info.Sections = append(info.Sections, s)
		}
	}
	if len(info.Sections) == 0 {
		return nil, errors.New("This backup has no files in it.")
	}
	return info, nil
}

func plain(s string, n int) string { return plainText(s, n) }

type restoreReq struct {
	ID       string   `json:"id"`
	Sections []string `json:"sections"`
	Password string   `json:"password"`
}

type restoreResult struct {
	Restored      map[string]int `json:"restored"`
	SafetyBackup  string         `json:"safetyBackup"`
	RestartNeeded bool           `json:"restartNeeded"`
	PairAgain     bool           `json:"pairAgain"`
	Notes         []string       `json:"notes"`
}

func (b *backupMgr) startRestore(q restoreReq) error {
	j := b.get(q.ID)
	if j == nil || j.Kind != "restore" || j.info == nil {
		return errors.New("This backup is no longer waiting. Choose the file again.")
	}
	b.mu.Lock()
	for _, o := range b.jobs {
		if o.State == "running" {
			b.mu.Unlock()
			return errors.New("Another backup or restore is still running.")
		}
	}
	if j.Encrypted && q.Password == "" {
		b.mu.Unlock()
		return errors.New("This backup is password protected. Enter the password.")
	}
	var secs []string
	for _, s := range q.Sections {
		for _, have := range j.info.Sections {
			if s == have {
				secs = append(secs, s)
			}
		}
	}
	if len(secs) == 0 {
		b.mu.Unlock()
		return errors.New("Choose at least one section to restore.")
	}
	j.State, j.Progress, j.Err, j.Result = "running", 0, "", nil
	b.mu.Unlock()
	go b.runRestore(j, secs, q.Password)
	return nil
}

func (b *backupMgr) fail(j *bjob, msg string) {
	b.set(j, func() { j.State, j.Err = "failed", msg })
}

// stagedFile is a file that was read out of the backup and waits next to its destination.
type stagedFile struct {
	section, name, staged, target string
}

func (b *backupMgr) runRestore(j *bjob, secs []string, password string) {
	r := b.r
	f, err := os.Open(j.file)
	if err != nil {
		b.fail(j, "The backup file could not be opened.")
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	zr, err := aeszip.NewReader(f, st.Size())
	if err != nil {
		b.fail(j, "This is not a zip file, or it is damaged.")
		return
	}
	want := map[string]bool{}
	for _, s := range secs {
		want[s] = true
	}
	roots := map[string]string{"settings": appDirData(), "secrets": appDirData()}
	roots["voices"] = r.voices.dir
	if r.sounds != nil {
		roots["soundbites"] = r.sounds.dir
	}
	if r.media != nil {
		roots["media"] = r.media.folder()
	}
	stageDirs := map[string]string{}
	cleanup := func() {
		for _, d := range stageDirs {
			os.RemoveAll(d)
		}
	}
	defer cleanup()

	var total uint64
	for _, e := range zr.File {
		if sec, _, ok := allowedBackupName(e.Name); ok && want[sec] {
			total += e.UncompressedSize64
		}
	}
	var done int64
	var staged []stagedFile
	for _, e := range zr.File {
		sec, base, ok := allowedBackupName(e.Name)
		if !ok || !want[sec] {
			continue
		}
		root := roots[sec]
		if root == "" {
			b.fail(j, "The section "+backupLabels[sec]+" is not available in this program.")
			return
		}
		sd := stageDirs[sec]
		if sd == "" {
			sd = filepath.Join(root, ".restore-"+j.Token[:12])
			if err := os.MkdirAll(sd, 0o700); err != nil {
				b.fail(j, "A work folder could not be created next to the "+backupLabels[sec]+".")
				return
			}
			stageDirs[sec] = sd
		}
		if e.IsEncrypted() {
			e.SetPassword(password)
		} else if j.info.Encrypted && password != "" {
			// a file that is not encrypted although the backup says so: still fine to read
			_ = password
		}
		rc, err := e.Open()
		if err != nil {
			b.fail(j, restoreOpenError(err))
			return
		}
		out := filepath.Join(sd, base)
		of, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			rc.Close()
			b.fail(j, "A file could not be written: "+plain(base, 60))
			return
		}
		lim := int64(e.UncompressedSize64)
		n, err := io.Copy(of, &progressReader{r: io.LimitReader(rc, lim+1), b: b, j: j, done: &done, total: int64(total)})
		rc.Close()
		of.Close()
		if err == nil && n != lim {
			err = errors.New("size")
		}
		if err != nil {
			if errors.Is(err, errCancelled) {
				b.set(j, func() { j.State = "cancelled" })
				return
			}
			b.fail(j, restoreOpenError(err))
			return
		}
		staged = append(staged, stagedFile{section: sec, name: base, staged: out})
	}
	// the whole backup has been read and checked: now it is safe to touch the current files
	res := restoreResult{Restored: map[string]int{}}
	safety, err := b.safetyBackup(staged, roots, secs)
	if err != nil {
		b.fail(j, "The safety copy of your current files could not be made, so nothing was changed: "+err.Error())
		return
	}
	res.SafetyBackup = safety
	oldSecret := ""
	for _, s := range staged {
		if s.section == "secrets" && s.name == "pairing-secret.txt" {
			oldSecret = r.pairSecret()
		}
	}
	for _, s := range staged {
		if err := r.commitRestored(s, &res); err != nil {
			b.fail(j, "Restoring "+plain(s.name, 60)+" failed: "+err.Error()+". A safety copy of your earlier files is in "+safety)
			return
		}
		res.Restored[s.section]++
	}
	if oldSecret != "" && r.pairSecret() != oldSecret {
		res.PairAgain = true
		res.Notes = append(res.Notes, "The pairing secret changed: paste the pairing code into the extension again.")
	}
	if r.sounds != nil && res.Restored["soundbites"] > 0 {
		r.sounds.reload()
	}
	b.set(j, func() { j.State, j.Progress, j.Result = "done", 1, res })
}

func restoreOpenError(err error) string {
	switch {
	case errors.Is(err, aeszip.ErrPassword):
		return "The password is wrong. Nothing was changed."
	case errors.Is(err, aeszip.ErrAuthentication), errors.Is(err, aeszip.ErrChecksum):
		return "The backup is damaged (a check failed). Nothing was changed."
	case errors.Is(err, aeszip.ErrDecryption):
		return "The backup could not be decrypted. Is the password right? Nothing was changed."
	}
	return "The backup could not be read completely: " + err.Error() + ". Nothing was changed."
}

// appDirData is where the alerts file and the pairing secret live.
func appDirData() string { return dataDir() }

// safetyBackup keeps a copy of every file that the restore is about to replace.
func (b *backupMgr) safetyBackup(staged []stagedFile, roots map[string]string, secs []string) (string, error) {
	r := b.r
	dir := filepath.Join(dataDir(), "safety-backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Join(dir, "before-restore-"+stampName()+".zip")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.DefaultCompression) })
	count := 0
	add := func(zipName string, src io.Reader) error {
		w, err := zw.Create(zipName)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, src)
		count++
		return err
	}
	var werr error
	for _, s := range staged {
		if werr != nil { // the cases below `continue`, so an earlier error must stop the loop here, not be overwritten
			break
		}
		var cur string
		switch {
		case s.section == "settings" && s.name == "settings.txt":
			var sb strings.Builder
			for k, v := range readSettings() {
				sb.WriteString(k + "=" + v + "\r\n")
			}
			werr = add("settings/settings.txt", strings.NewReader(sb.String()))
			continue
		case s.section == "settings" && s.name == "alerts.json":
			if r.alerts != nil {
				d, _ := json.MarshalIndent(r.alerts.exportData(), "", "  ")
				werr = add("settings/alerts.json", bytes.NewReader(d))
			}
			continue
		case s.section == "secrets" && s.name == "pairing-secret.txt":
			werr = add("secrets/pairing-secret.txt", strings.NewReader(r.pairSecret()+"\n"))
			continue
		case s.section == "secrets" && s.name == "platform-keys.json":
			if r.conns != nil {
				werr = add("secrets/platform-keys.json", bytes.NewReader(r.conns.exportKeys()))
			}
			continue
		default:
			cur = filepath.Join(roots[s.section], s.name)
		}
		if werr != nil {
			break
		}
		if src, err := os.Open(cur); err == nil {
			werr = add(s.section+"/"+s.name, src)
			src.Close()
		}
	}
	if werr == nil {
		werr = zw.Close()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(name)
		return "", werr
	}
	if count == 0 {
		os.Remove(name)
		return "(nothing existed that had to be saved)", nil
	}
	// keep the last few
	ents, _ := os.ReadDir(dir)
	var olds []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "before-restore-") {
			olds = append(olds, e.Name())
		}
	}
	sort.Strings(olds)
	for len(olds) > safetyKeep {
		os.Remove(filepath.Join(dir, olds[0]))
		olds = olds[1:]
	}
	return name, nil
}

// commitRestored puts one checked file in place.
func (r *relay) commitRestored(s stagedFile, res *restoreResult) error {
	switch {
	case s.section == "settings" && s.name == "settings.txt":
		data, err := os.ReadFile(s.staged)
		if err != nil {
			return err
		}
		tmp := map[string]string{}
		os.WriteFile(s.staged+".txt", data, 0o600)
		parseSettings(s.staged+".txt", tmp)
		os.Remove(s.staged + ".txt")
		for _, k := range settingsKeysInBackup {
			v, ok := tmp[k]
			if !ok || strings.ContainsAny(v, "\r\n") {
				continue
			}
			if k == "PORT" && !validPort(v) {
				continue
			}
			if k == "ENGINE" && !validEngineMode(v) {
				continue
			}
			if err := writeSetting(k, v); err != nil {
				return err
			}
			if k == "PORT" && v != activeCfg.port {
				res.RestartNeeded = true
			}
		}
		// the running engine takes the new values now
		s2 := readSettings()
		if m := strings.ToLower(s2["ENGINE"]); validEngineMode(m) && r.eng != nil {
			r.eng.setMode(m)
		}
		if n, err := strconv.Atoi(s2["STEPS"]); err == nil && r.eng != nil && (n == 16 || n == 32 || n == 48) {
			r.eng.setSteps(n)
		}
		if r.eng != nil {
			r.eng.setOptions(validLanguage(strings.ToLower(s2["LANGUAGE"])), strings.EqualFold(s2["NUMBERS"], "on"))
		}
		res.Notes = append(res.Notes, "Engine changes apply after the engine is restarted (Settings page, Restart engine).")
		return nil
	case s.section == "settings" && s.name == "alerts.json":
		data, err := os.ReadFile(s.staged)
		if err != nil || r.alerts == nil {
			return errors.New("alerts could not be read")
		}
		return r.alerts.importData(data)
	case s.section == "secrets" && s.name == "pairing-secret.txt":
		data, err := os.ReadFile(s.staged)
		sec := strings.TrimSpace(string(data))
		if err != nil || len(sec) < 24 || len(sec) > 200 {
			return errors.New("the pairing secret in the backup is not valid")
		}
		pairMu.Lock()
		defer pairMu.Unlock()
		return replaceFile(s.staged, r.pairFile)
	case s.section == "secrets" && s.name == "platform-keys.json":
		data, err := os.ReadFile(s.staged)
		if err != nil || r.conns == nil {
			return errors.New("platform logins are not available")
		}
		return r.conns.importKeys(data)
	case s.section == "media" && s.name == indexName:
		data, err := os.ReadFile(s.staged)
		if err != nil || r.media == nil {
			return errors.New("the media index could not be read")
		}
		return r.media.mergeIndex(data)
	}
	root := ""
	switch s.section {
	case "voices":
		root = r.voices.dir
	case "soundbites":
		if r.sounds != nil {
			root = r.sounds.dir
		}
	case "media":
		if r.media != nil {
			root = r.media.folder()
		}
	}
	if root == "" {
		return errors.New("not available")
	}
	return replaceFile(s.staged, filepath.Join(root, s.name))
}

func validEngineMode(m string) bool {
	switch m {
	case "auto", "gpu", "cpu", "mlx", "none":
		return true
	}
	return false
}

// replaceFile moves a file over another one (an existing file of the same name is replaced).
func replaceFile(from, to string) error {
	os.MkdirAll(filepath.Dir(to), 0o755)
	return moveFile(from, to)
}
