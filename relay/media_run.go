// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Media manager, part 2: the library folder, the upload check, the queue (one file at a time, with progress and a
// cancel button) and the panel's /api/media/... calls. Files are referred to by their REAL names. The relay serves
// only this folder to the OBS pages (see serveMediaFile), never anything else on the computer.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxMediaUpload = 8 << 30 // one upload
	maxNameBytes   = 120
	indexName      = ".media-index.json"
)

// mediaPlatforms are the tags a file can carry. They are only for filtering the library.
var mediaPlatforms = []string{"rumble", "youtube", "twitch", "kick"}

func validPlatform(p string) bool {
	for _, x := range mediaPlatforms {
		if x == p {
			return true
		}
	}
	return false
}

func cleanPlatforms(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range in {
		p = strings.ToLower(strings.TrimSpace(p))
		if validPlatform(p) && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

var mediaExts = map[string]bool{".webm": true, ".mp4": true, ".m4a": true, ".webp": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".mkv": true, ".mov": true, ".avi": true, ".mp3": true, ".wav": true, ".flac": true, ".ogg": true, ".opus": true, ".aac": true, ".apng": true, ".bmp": true, ".tif": true, ".tiff": true}

var reservedNames = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CLOCK$": true}

// cleanName makes sure a file name is one plain name that is safe on Windows, macOS and Linux.
func cleanName(s string) (string, error) {
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", errors.New("The file name has characters that cannot be used.")
	}
	for _, r := range s {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) || unicode.Is(unicode.Cf, r) {
			return "", errors.New("The file name has characters that cannot be used. Avoid < > : \" / \\ | ? *")
		}
	}
	s = strings.TrimRight(s, " .")
	if s == "" || strings.HasPrefix(s, ".") {
		return "", errors.New("Please give the file a name (it cannot start with a dot).")
	}
	if len(s) > maxNameBytes {
		return "", errors.New("The file name is too long.")
	}
	stem := strings.ToUpper(strings.TrimSuffix(s, filepath.Ext(s)))
	if reservedNames[stem] || ((strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && len(stem) == 4 && stem[3] >= '1' && stem[3] <= '9') {
		return "", errors.New("This name is reserved by Windows. Please choose another one.")
	}
	return s, nil
}

// outName makes the name of the finished file: the wanted name with the extension that the result has.
func outName(want, ext string) (string, error) {
	n, err := cleanName(want)
	if err != nil {
		return "", err
	}
	if e := filepath.Ext(n); mediaExts[strings.ToLower(e)] {
		n = strings.TrimSuffix(n, e)
	}
	n = strings.TrimRight(n, " .")
	if n == "" {
		return "", errors.New("Please give the file a name.")
	}
	return cleanName(n + ext)
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- library index (tags and facts about each file) --------------------------------------

type mediaMeta struct {
	Kind      string   `json:"kind"`
	W         int      `json:"w,omitempty"`
	H         int      `json:"h,omitempty"`
	FPS       float64  `json:"fps,omitempty"`
	Dur       float64  `json:"dur,omitempty"`
	Alpha     bool     `json:"alpha,omitempty"`
	Platforms []string `json:"platforms"`
	// facts for the details of the media manager; Detail says the file was looked at since these were added
	Detail   bool   `json:"detail,omitempty"`
	VCodec   string `json:"vcodec,omitempty"`
	ACodec   string `json:"acodec,omitempty"`
	Channels int    `json:"channels,omitempty"`
	Rate     int    `json:"rate,omitempty"`
	Bitrate  int    `json:"bitrate,omitempty"` // kbit/s of the whole file
}

type mediaEntry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
	mediaMeta
	UsedBy []string `json:"usedBy"` // the alert styles that use the file
}

type mediaPending struct {
	ID      string
	Orig    string
	Path    string
	Size    int64
	Info    mediaInfo
	Plan    mediaPlan
	Name    string // the suggested name of the result
	Created time.Time
}

type mediaJob struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Orig      string    `json:"orig"`
	State     string    `json:"state"` // queued, running, done, failed, cancelled
	Progress  float64   `json:"progress"`
	Err       string    `json:"error,omitempty"`
	Mode      string    `json:"mode"`
	Platforms []string  `json:"platforms"`
	Updated   time.Time `json:"-"`

	src       string
	info      mediaInfo
	plan      mediaPlan
	overwrite bool
	cancelled bool
	stop      func()
}

type mediaMgr struct {
	mu      sync.Mutex
	ffmpeg  string
	work    string
	dir     string
	pend    map[string]*mediaPending
	jobs    []*mediaJob
	wake    chan struct{}
	quit    chan struct{}
	usedBy  func(name string) []string // which alert styles use a file (set by the alerts part)
	renamed func(old, now string)      // tells the alerts part that a file has a new name, so styles follow it
}

func newMediaMgr(ffmpeg, dir, work string) *mediaMgr {
	m := &mediaMgr{ffmpeg: ffmpeg, dir: dir, work: work, pend: map[string]*mediaPending{}, wake: make(chan struct{}, 1), quit: make(chan struct{})}
	os.MkdirAll(dir, 0o755)
	os.RemoveAll(work) // left-overs of an earlier run; nothing in there is kept
	os.MkdirAll(work, 0o755)
	go m.loop()
	return m
}

func (m *mediaMgr) close() { close(m.quit) }

func (m *mediaMgr) folder() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dir
}

func (m *mediaMgr) readIndex() map[string]mediaMeta {
	idx := map[string]mediaMeta{}
	if b, err := os.ReadFile(filepath.Join(m.dir, indexName)); err == nil {
		json.Unmarshal(b, &idx)
	}
	return idx
}

func (m *mediaMgr) writeIndex(idx map[string]mediaMeta) {
	b, _ := json.MarshalIndent(idx, "", "  ")
	tmp := filepath.Join(m.dir, indexName+".tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(m.dir, indexName))
	}
}

func metaFromInfo(in mediaInfo, platforms []string) mediaMeta {
	return mediaMeta{Kind: in.Kind, W: in.W, H: in.H, FPS: in.FPS, Dur: in.Duration, Alpha: in.Alpha, Platforms: cleanPlatforms(platforms),
		Detail: true, VCodec: in.VCodec, ACodec: in.ACodec, Channels: in.Channels, Rate: in.Rate, Bitrate: in.Bitrate}
}

// list returns the files of the library. Files that were put there by hand (or restored from a backup without
// an index) are looked at once, so their kind and size are known.
func (m *mediaMgr) list(ctx context.Context) ([]mediaEntry, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ents, _ := os.ReadDir(m.dir)
	idx := m.readIndex()
	var out []mediaEntry
	var total int64
	probed, changed := 0, false
	for _, e := range ents {
		n := e.Name()
		if strings.HasPrefix(n, ".") || e.Type()&os.ModeSymlink != 0 || !e.Type().IsRegular() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		meta, ok := idx[n]
		if (!ok || !meta.Detail) && probed < 25 { // new files, and files from before the details were kept
			probed++
			if in, err := probeMedia(ctx, m.ffmpeg, filepath.Join(m.dir, n)); err == nil {
				meta = metaFromInfo(in, meta.Platforms)
				idx[n] = meta
				changed = true
			} else if !ok {
				meta = mediaMeta{Kind: "unknown", Platforms: []string{}}
			}
		}
		if meta.Platforms == nil {
			meta.Platforms = []string{}
		}
		total += fi.Size()
		out = append(out, mediaEntry{Name: n, Size: fi.Size(), Mod: fi.ModTime().Unix(), mediaMeta: meta})
	}
	for n := range idx { // forget files that are gone
		if _, err := os.Stat(filepath.Join(m.dir, n)); err != nil {
			delete(idx, n)
			changed = true
		}
	}
	if changed {
		m.writeIndex(idx)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, total
}

// path returns the full path of a library file, or "" if the name is not a plain existing file of the library.
func (m *mediaMgr) path(name string) string {
	m.mu.Lock()
	dir := m.dir
	m.mu.Unlock()
	return libraryPath(dir, name)
}

func libraryPath(dir, name string) string {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) {
		return ""
	}
	p := filepath.Join(dir, name)
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return p
}

func (m *mediaMgr) exists(name string) bool { return m.path(name) != "" }

// ---- upload and check --------------------------------------------------------------------

var errNoMediaTools = errors.New("ffmpeg was not found. Run Setup again to install it.")

// receive stores one upload in the work folder, looks at it and makes the plan.
func (m *mediaMgr) receive(ctx context.Context, name string, body io.Reader) (*mediaPending, error) {
	if m.ffmpeg == "" {
		return nil, errNoMediaTools
	}
	clean, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	id := newID()
	ext := strings.ToLower(filepath.Ext(clean))
	if len(ext) > 6 || strings.ContainsAny(ext, " ") {
		ext = ""
	}
	path := filepath.Join(m.work, id+ext)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.New("Could not store the upload.")
	}
	n, err := io.Copy(f, io.LimitReader(body, maxMediaUpload+1))
	f.Close()
	if err != nil || n > maxMediaUpload || n == 0 {
		os.Remove(path)
		if n > maxMediaUpload {
			return nil, errors.New("This file is larger than 8 GB.")
		}
		return nil, errors.New("The upload did not arrive completely.")
	}
	in, err := probeMedia(ctx, m.ffmpeg, path)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	plan, err := planMedia(in, ext, false)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	p := &mediaPending{ID: id, Orig: clean, Path: path, Size: n, Info: in, Plan: plan, Created: time.Now()}
	p.Name = suggestName(clean, plan.OutExt)
	m.mu.Lock()
	m.pend[id] = p
	m.mu.Unlock()
	return p, nil
}

func suggestName(orig, ext string) string {
	if n, err := outName(orig, ext); err == nil {
		return n
	}
	return "file" + ext
}

func (m *mediaMgr) discard(id string) {
	m.mu.Lock()
	p := m.pend[id]
	delete(m.pend, id)
	m.mu.Unlock()
	if p != nil {
		os.Remove(p.Path)
	}
}

// pendingView is what the panel shows in the check step.
func (m *mediaMgr) pendingView(p *mediaPending) map[string]interface{} {
	return map[string]interface{}{"id": p.ID, "orig": p.Orig, "size": p.Size, "info": p.Info, "plan": p.Plan, "name": p.Name, "exists": m.exists(p.Name)}
}

// replan makes the plan again, for example after "crop to 16:9" was ticked.
func (m *mediaMgr) replan(id string, crop bool) (*mediaPending, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pend[id]
	if p == nil {
		return nil, errors.New("This file is no longer waiting.")
	}
	plan, err := planMedia(p.Info, strings.ToLower(filepath.Ext(p.Path)), crop)
	if err != nil {
		return nil, err
	}
	p.Plan = plan
	if want, err := outName(strings.TrimSuffix(p.Name, filepath.Ext(p.Name)), plan.OutExt); err == nil {
		p.Name = want
	}
	return p, nil
}

type confirmItem struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Crop      bool     `json:"crop"`
	Overwrite bool     `json:"overwrite"`
	Platforms []string `json:"platforms"`
}

// confirm puts the checked files in the queue. Nothing is converted before this.
func (m *mediaMgr) confirm(items []confirmItem) (queued []string, problems map[string]string) {
	problems = map[string]string{}
	taken := map[string]bool{}
	for _, it := range items {
		m.mu.Lock()
		p := m.pend[it.ID]
		m.mu.Unlock()
		if p == nil {
			problems[it.ID] = "This file is no longer waiting."
			continue
		}
		plan, err := planMedia(p.Info, strings.ToLower(filepath.Ext(p.Path)), it.Crop)
		if err != nil {
			problems[it.ID] = err.Error()
			continue
		}
		want := it.Name
		if want == "" {
			want = p.Name
		}
		name, err := outName(want, plan.OutExt)
		if err != nil {
			problems[it.ID] = err.Error()
			continue
		}
		if taken[strings.ToLower(name)] {
			problems[it.ID] = "Another file in this batch has the same name."
			continue
		}
		if m.exists(name) && !it.Overwrite {
			problems[it.ID] = "exists"
			continue
		}
		taken[strings.ToLower(name)] = true
		j := &mediaJob{ID: it.ID, Name: name, Orig: p.Orig, State: "queued", Mode: plan.Mode, Platforms: cleanPlatforms(it.Platforms),
			src: p.Path, info: p.Info, plan: plan, overwrite: it.Overwrite, Updated: time.Now()}
		m.mu.Lock()
		delete(m.pend, it.ID)
		m.jobs = append(m.jobs, j)
		m.mu.Unlock()
		queued = append(queued, it.ID)
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return
}

func (m *mediaMgr) jobList() []mediaJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]mediaJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, mediaJob{ID: j.ID, Name: j.Name, Orig: j.Orig, State: j.State, Progress: j.Progress, Err: j.Err, Mode: j.Mode, Platforms: j.Platforms})
	}
	return out
}

// clearJobs removes finished jobs (done, failed, cancelled) from the list: the one with this id, or all of them when
// id is empty. Waiting and running jobs are never removed. It returns how many were removed.
func (m *mediaMgr) clearJobs(id string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keep []*mediaJob
	n := 0
	for _, j := range m.jobs {
		if (j.State == "done" || j.State == "failed" || j.State == "cancelled") && (id == "" || j.ID == id) {
			n++
			continue
		}
		keep = append(keep, j)
	}
	m.jobs = keep
	return n
}

// cancel stops a waiting or running job. A running ffmpeg is asked to stop with "q" and removed if it does not.
func (m *mediaMgr) cancel(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID != id {
			continue
		}
		switch j.State {
		case "queued":
			j.State, j.cancelled, j.Updated = "cancelled", true, time.Now()
			os.Remove(j.src)
			return true
		case "running":
			j.cancelled = true
			if j.stop != nil {
				go j.stop()
			}
			return true
		}
	}
	return false
}

func (m *mediaMgr) loop() {
	for {
		select {
		case <-m.quit:
			return
		case <-m.wake:
		case <-time.After(10 * time.Second):
		}
		for {
			j := m.nextJob()
			if j == nil {
				break
			}
			m.run(j)
			m.trimJobs()
		}
	}
}

func (m *mediaMgr) nextJob() *mediaJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.State == "queued" {
			j.State, j.Progress, j.Updated = "running", 0, time.Now()
			return j
		}
	}
	return nil
}

func (m *mediaMgr) trimJobs() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.jobs) <= 60 {
		return
	}
	var keep []*mediaJob
	drop := len(m.jobs) - 60
	for _, j := range m.jobs {
		if drop > 0 && j.State != "queued" && j.State != "running" {
			drop--
			continue
		}
		keep = append(keep, j)
	}
	m.jobs = keep
}

func (m *mediaMgr) isCancelled(j *mediaJob) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return j.cancelled
}

func (m *mediaMgr) finish(j *mediaJob, state, msg string) {
	m.mu.Lock()
	j.State, j.Err, j.Updated, j.stop = state, msg, time.Now(), nil
	if state == "done" {
		j.Progress = 1
	}
	m.mu.Unlock()
}

// moveFile renames, or copies when the folders are on different disks.
func moveFile(from, to string) error {
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Remove(from)
}

func (m *mediaMgr) run(j *mediaJob) {
	defer os.Remove(j.src)
	dir := m.folder()
	dest := filepath.Join(dir, j.Name)
	if !j.overwrite && m.exists(j.Name) {
		m.finish(j, "failed", "A file with this name appeared in the meantime.")
		return
	}
	result := j.src
	if j.plan.Mode != "keep" {
		out := filepath.Join(m.work, j.ID+".out"+j.plan.OutExt)
		defer os.Remove(out)
		if err := m.transcode(j, out); err != nil {
			if m.isCancelled(j) {
				m.finish(j, "cancelled", "")
			} else {
				m.finish(j, "failed", err.Error())
			}
			return
		}
		result = out
	}
	if m.isCancelled(j) {
		m.finish(j, "cancelled", "")
		return
	}
	// the finished file is looked at again, so the library knows its real size and kind
	in, err := probeMedia(context.Background(), m.ffmpeg, result)
	if err != nil {
		m.finish(j, "failed", "The result could not be read: "+err.Error())
		return
	}
	m.mu.Lock()
	err = moveFile(result, dest)
	if err == nil {
		idx := m.readIndex()
		idx[j.Name] = metaFromInfo(in, j.Platforms)
		m.writeIndex(idx)
	}
	m.mu.Unlock()
	if err != nil {
		m.finish(j, "failed", "The file could not be stored: "+err.Error())
		return
	}
	m.finish(j, "done", "")
}

// transcode runs ffmpeg and reports progress. Software encoding only.
func (m *mediaMgr) transcode(j *mediaJob, out string) error {
	args := buildArgs(j.info, j.plan, j.src, out)
	c := exec.Command(m.ffmpeg, args...)
	hideWindow(c)
	stdin, err := c.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	c.Stderr = &limitedBuf{b: &stderr, max: 8192}
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	var once sync.Once
	stopFn := func() {
		once.Do(func() {
			io.WriteString(stdin, "q") // ffmpeg's own way to finish early
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				c.Process.Kill()
			}
		})
	}
	m.mu.Lock()
	j.stop = stopFn
	already := j.cancelled // cancelled between "running" and now
	m.mu.Unlock()
	if already {
		go stopFn()
	}
	timer := time.AfterFunc(6*time.Hour, func() { c.Process.Kill() })
	defer timer.Stop()
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "out_time_us=") {
				us, err := strconv.ParseInt(strings.TrimPrefix(line, "out_time_us="), 10, 64)
				if err == nil && j.info.Duration > 0 {
					pr := float64(us) / 1e6 / j.info.Duration
					if pr > 0.99 {
						pr = 0.99
					}
					if pr < 0 {
						pr = 0
					}
					m.mu.Lock()
					j.Progress = pr
					m.mu.Unlock()
				}
			}
		}
	}()
	err = c.Wait()
	close(done)
	stdin.Close()
	if err != nil {
		msg := strings.TrimSpace(lastLine(stderr.String()))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New("Converting failed: " + msg)
	}
	return nil
}

type limitedBuf struct {
	b   *bytes.Buffer
	max int
}

func (l *limitedBuf) Write(p []byte) (int, error) {
	if l.b.Len() < l.max {
		l.b.Write(p)
	}
	return len(p), nil
}

// ---- delete, tags, folder ----------------------------------------------------------------

func (m *mediaMgr) remove(name string, force bool) (usedBy []string, err error) {
	p := m.path(name)
	if p == "" {
		return nil, errors.New("No such file.")
	}
	if m.usedBy != nil && !force {
		if u := m.usedBy(name); len(u) > 0 {
			return u, errors.New("used")
		}
	}
	if err := os.Remove(p); err != nil {
		return nil, errors.New("The file could not be deleted.")
	}
	m.mu.Lock()
	idx := m.readIndex()
	delete(idx, name)
	m.writeIndex(idx)
	m.mu.Unlock()
	return nil, nil
}

// rename gives a file a new name (its extension stays) and lets the alert styles that use it follow. A name that
// exists already (letter case ignored) is refused; changing only the letter case of the file's own name is allowed.
func (m *mediaMgr) rename(old, want string) (string, error) {
	p := m.path(old)
	if p == "" {
		return "", errors.New("No such file.")
	}
	n, err := outName(want, filepath.Ext(old))
	if err != nil {
		return "", err
	}
	if n == old {
		return n, nil
	}
	m.mu.Lock()
	dir := m.dir
	m.mu.Unlock()
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if strings.EqualFold(e.Name(), n) && !strings.EqualFold(old, n) {
				return "", errors.New("A file with this name exists already. Please choose another name.")
			}
		}
	}
	if err := os.Rename(p, filepath.Join(dir, n)); err != nil {
		return "", errors.New("The file could not be renamed.")
	}
	m.mu.Lock()
	idx := m.readIndex()
	if meta, ok := idx[old]; ok {
		idx[n] = meta
		delete(idx, old)
		m.writeIndex(idx)
	}
	m.mu.Unlock()
	if m.renamed != nil {
		m.renamed(old, n)
	}
	return n, nil
}

func (m *mediaMgr) setTags(name string, platforms []string) error {
	if m.path(name) == "" {
		return errors.New("No such file.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.readIndex()
	meta := idx[name]
	meta.Platforms = cleanPlatforms(platforms)
	if meta.Kind == "" {
		meta.Kind = "unknown"
	}
	idx[name] = meta
	m.writeIndex(idx)
	return nil
}

// changeFolder points the library at another folder. With move=true the files go along (a file with the same
// name in the new folder is not touched and stops the move before anything is moved).
func (m *mediaMgr) changeFolder(path string, move bool) error {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) {
		return errors.New("Please give the full path of a folder.")
	}
	path = filepath.Clean(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if path == m.dir {
		return nil
	}
	if rel, err := filepath.Rel(m.work, path); err == nil && !strings.HasPrefix(rel, "..") {
		return errors.New("This folder cannot be used.")
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return errors.New("The folder could not be created or opened.")
	}
	probe := filepath.Join(path, ".write-test")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		return errors.New("This folder cannot be written to.")
	}
	os.Remove(probe)
	if move {
		ents, _ := os.ReadDir(m.dir)
		var names []string
		for _, e := range ents {
			if e.Type().IsRegular() {
				names = append(names, e.Name())
				if _, err := os.Lstat(filepath.Join(path, e.Name())); err == nil {
					return errors.New("The new folder already has a file named " + e.Name() + ". Nothing was moved.")
				}
			}
		}
		for _, n := range names {
			if err := moveFile(filepath.Join(m.dir, n), filepath.Join(path, n)); err != nil {
				return fmt.Errorf("Moving %s failed: %v (files already moved stay in the new folder)", n, err)
			}
		}
	}
	m.dir = path
	return nil
}

// ---- serving files -------------------------------------------------------------------------

func mediaType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".webm":
		return "video/webm"
	case ".mp4":
		return "video/mp4"
	case ".m4a":
		return "audio/mp4"
	case ".webp":
		return "image/webp"
	case ".png", ".apng":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".mp3":
		return "audio/mpeg"
	case ".ogg", ".opus":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	}
	if t := mime.TypeByExtension(filepath.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// serveMediaFile sends one library file (with range support, so video can seek). Only the library is served.
func (m *mediaMgr) serveMediaFile(w http.ResponseWriter, req *http.Request, name string) {
	p := m.path(name)
	if p == "" {
		fail(w, 404, "not found")
		return
	}
	f, err := os.Open(p)
	if err != nil {
		fail(w, 404, "not found")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		fail(w, 404, "not found")
		return
	}
	w.Header().Set("Content-Type", mediaType(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	http.ServeContent(w, req, name, fi.ModTime(), f)
}

// ---- panel calls -----------------------------------------------------------------------------

func (r *relay) mediaHTTP(w http.ResponseWriter, req *http.Request) {
	m := r.media
	if m == nil {
		fail(w, 503, "media manager not available")
		return
	}
	path := req.URL.Path
	jsonIn := func(v interface{}) bool {
		return json.NewDecoder(io.LimitReader(req.Body, 64<<10)).Decode(v) == nil
	}
	switch {
	case req.Method == http.MethodPost && path == "/api/media/upload":
		if !guardPanel(w, req) {
			return
		}
		p, err := m.receive(req.Context(), req.URL.Query().Get("name"), req.Body)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "file": m.pendingView(p)})
	case req.Method == http.MethodGet && path == "/api/media/pending":
		m.mu.Lock()
		var ps []*mediaPending
		for _, p := range m.pend {
			ps = append(ps, p)
		}
		m.mu.Unlock()
		sort.Slice(ps, func(i, j int) bool { return ps[i].Created.Before(ps[j].Created) })
		out := []map[string]interface{}{}
		for _, p := range ps {
			out = append(out, m.pendingView(p))
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"files": out})
	case req.Method == http.MethodPost && path == "/api/media/replan":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			ID   string
			Crop bool
		}
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		p, err := m.replan(b.ID, b.Crop)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "file": m.pendingView(p)})
	case req.Method == http.MethodPost && path == "/api/media/discard":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ ID string }
		if jsonIn(&b) {
			m.discard(b.ID)
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/media/confirm":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ Items []confirmItem }
		if !jsonIn(&b) || len(b.Items) == 0 {
			speechError(w, 400, "Bad request.")
			return
		}
		q, problems := m.confirm(b.Items)
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": len(problems) == 0, "queued": q, "problems": problems})
	case req.Method == http.MethodGet && path == "/api/media/jobs":
		writeJSONNoCORS(w, 200, map[string]interface{}{"jobs": m.jobList()})
	case req.Method == http.MethodPost && path == "/api/media/jobs/clear":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ ID string }
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "removed": m.clearJobs(b.ID)})
	case req.Method == http.MethodPost && path == "/api/media/cancel":
		if !guardPanel(w, req) {
			return
		}
		var b struct{ ID string }
		if !jsonIn(&b) || !m.cancel(b.ID) {
			speechError(w, 404, "Nothing to cancel.")
			return
		}
		writeOK(w)
	case req.Method == http.MethodGet && path == "/api/media/list":
		files, total := m.list(req.Context())
		for i := range files { // outside the library lock: the alerts part has its own
			files[i].UsedBy = []string{}
			if m.usedBy != nil {
				if u := m.usedBy(files[i].Name); u != nil {
					files[i].UsedBy = u
				}
			}
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"files": files, "total": total, "folder": m.folder(), "platforms": mediaPlatforms})
	case req.Method == http.MethodPost && path == "/api/media/delete":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Name  string
			Force bool
		}
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		used, err := m.remove(b.Name, b.Force)
		if err != nil {
			if err.Error() == "used" {
				writeJSONNoCORS(w, 409, map[string]interface{}{"ok": false, "error": "used", "usedBy": used})
				return
			}
			speechError(w, 404, err.Error())
			return
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/media/rename":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Name    string
			NewName string
		}
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		n, err := m.rename(b.Name, b.NewName)
		if err != nil {
			speechError(w, 400, err.Error())
			return
		}
		writeJSONNoCORS(w, 200, map[string]interface{}{"ok": true, "name": n})
	case req.Method == http.MethodPost && path == "/api/media/tags":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Name      string
			Platforms []string
		}
		if !jsonIn(&b) || m.setTags(b.Name, b.Platforms) != nil {
			speechError(w, 400, "Bad request.")
			return
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/media/folder":
		if !guardPanel(w, req) {
			return
		}
		var b struct {
			Path string
			Move bool
		}
		if !jsonIn(&b) {
			speechError(w, 400, "Bad request.")
			return
		}
		if err := m.changeFolder(b.Path, b.Move); err != nil {
			speechError(w, 400, err.Error())
			return
		}
		if err := writeSetting("MEDIADIR", m.folder()); err != nil {
			logf("could not save the media folder: %v", err)
		}
		writeOK(w)
	case req.Method == http.MethodPost && path == "/api/media/open":
		if !guardPanel(w, req) {
			return
		}
		if err := openPath(m.folder()); err != nil {
			speechError(w, 500, "Could not open the folder.")
			return
		}
		writeOK(w)
	case req.Method == http.MethodGet && path == "/api/media/file":
		m.serveMediaFile(w, req, req.URL.Query().Get("name"))
	default:
		fail(w, 404, "not found")
	}
}

// mergeIndex adds the tags of a restored index to the current one (other files keep their tags).
func (m *mediaMgr) mergeIndex(data []byte) error {
	var in map[string]mediaMeta
	if err := json.Unmarshal(data, &in); err != nil {
		return errors.New("the media list in the backup is not valid")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.readIndex()
	for name, meta := range in {
		if _, err := cleanName(name); err != nil || strings.HasPrefix(name, ".") {
			continue
		}
		meta.Platforms = cleanPlatforms(meta.Platforms)
		idx[name] = meta
	}
	m.writeIndex(idx)
	return nil
}
