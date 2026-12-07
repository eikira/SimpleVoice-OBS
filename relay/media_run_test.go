// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestMedia(t *testing.T, ff string) (*mediaMgr, string) {
	t.Helper()
	root := t.TempDir()
	m := newMediaMgr(ff, filepath.Join(root, "media"), filepath.Join(root, "incoming"))
	t.Cleanup(m.close)
	return m, root
}

func waitJob(t *testing.T, m *mediaMgr, id string, states ...string) mediaJob {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		for _, j := range m.jobList() {
			if j.ID == id {
				for _, s := range states {
					if j.State == s {
						return j
					}
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach %v: %+v", id, states, m.jobList())
	return mediaJob{}
}

func TestCleanName(t *testing.T) {
	good := map[string]string{"clip.webm": "clip.webm", "C:\\Users\\x\\My Clip (1).mp4": "My Clip (1).mp4", "a/b/c.png": "c.png", "  spaced  .gif ": "spaced  .gif", "Größe 日本.webp": "Größe 日本.webp"}
	for in, want := range good {
		got, err := cleanName(in)
		if err != nil || got != want {
			t.Errorf("cleanName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", ".hidden", "..", "a:b.png", "x*.png", "CON.png", "com1.webm", "nul", strings.Repeat("a", 130), "bad\x00.png", "ctrl\n.png", "a|b", "\xff\xfe.png"} {
		if n, err := cleanName(bad); err == nil {
			t.Errorf("cleanName(%q) must fail, got %q", bad, n)
		}
	}
	for in, want := range map[string]string{"clip.mkv": "clip.webm", "clip": "clip.webm", "v1.2 intro": "v1.2 intro.webm", "Clip.WEBM": "Clip.webm", "photo.png": "photo.webm"} {
		got, err := outName(in, ".webm")
		if err != nil || got != want {
			t.Errorf("outName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestPipelineKeepRemuxEncode(t *testing.T) {
	ff := testFFmpeg(t)
	m, _ := newTestMedia(t, ff)
	src := mkFixture(t, ff, "photo.png", "-f", "lavfi", "-i", "testsrc2=s=2400x1200:r=1", "-frames:v", "1")
	data, _ := os.ReadFile(src)
	p, err := m.receive(context.Background(), "My Photo.png", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "My Photo.webp" || p.Plan.Mode != "encode" || p.Plan.OutW != 1920 || p.Plan.OutH != 960 {
		t.Fatalf("%+v", p.Plan)
	}
	// nothing is converted before the confirm
	if q, _ := m.confirm([]confirmItem{{ID: p.ID, Name: "chosen name", Platforms: []string{"twitch", "bogus", "kick"}}}); len(q) != 1 {
		t.Fatal("not queued")
	}
	j := waitJob(t, m, p.ID, "done", "failed")
	if j.State != "done" || j.Name != "chosen name.webp" {
		t.Fatalf("%+v", j)
	}
	files, total := m.list(context.Background())
	if len(files) != 1 || files[0].Name != "chosen name.webp" || files[0].Kind != "image" || files[0].W != 1920 || total == 0 {
		t.Fatalf("%+v", files)
	}
	if got := strings.Join(files[0].Platforms, ","); got != "kick,twitch" {
		t.Fatalf("tags %q", got)
	}
	// the same name again is refused unless overwrite is chosen
	p2, _ := m.receive(context.Background(), "again.png", bytes.NewReader(data))
	_, problems := m.confirm([]confirmItem{{ID: p2.ID, Name: "chosen name"}})
	if problems[p2.ID] != "exists" {
		t.Fatalf("%v", problems)
	}
	if q, _ := m.confirm([]confirmItem{{ID: p2.ID, Name: "chosen name", Overwrite: true}}); len(q) != 1 {
		t.Fatal("overwrite not queued")
	}
	waitJob(t, m, p2.ID, "done")

	// a finished .webp that fits is kept as it is (moved, not converted)
	webp := mkFixture(t, ff, "ok.webp", "-f", "lavfi", "-i", "color=c=red:s=64x64:r=1", "-frames:v", "1", "-c:v", "libwebp")
	wd, _ := os.ReadFile(webp)
	p3, _ := m.receive(context.Background(), "ok.webp", bytes.NewReader(wd))
	if p3.Plan.Mode != "keep" {
		t.Fatalf("%+v", p3.Plan)
	}
	m.confirm([]confirmItem{{ID: p3.ID}})
	waitJob(t, m, p3.ID, "done")
	got, _ := os.ReadFile(filepath.Join(m.folder(), "ok.webp"))
	if !bytes.Equal(got, wd) {
		t.Fatal("a file that fits must stay byte for byte the same")
	}

	// delete asks first when a style uses the file
	m.usedBy = func(n string) []string {
		if n == "ok.webp" {
			return []string{"Twitch follow"}
		}
		return nil
	}
	if u, err := m.remove("ok.webp", false); err == nil || len(u) != 1 {
		t.Fatalf("expected a warning: %v %v", u, err)
	}
	if _, err := m.remove("ok.webp", true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.remove("../x", true); err == nil {
		t.Fatal("path names must be refused")
	}
}

func TestRefusedFiles(t *testing.T) {
	ff := testFFmpeg(t)
	m, _ := newTestMedia(t, ff)
	for name, body := range map[string]string{
		"list.m3u8":  "#EXTM3U\n#EXTINF:1,\nhttp://127.0.0.1:1/x.ts\n",
		"concat.txt": "ffconcat version 1.0\nfile '/etc/passwd'\n",
		"text.png":   "just text",
		"empty.webm": "",
		"pic.svg":    `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><script>1</script></svg>`,
	} {
		if _, err := m.receive(context.Background(), name, strings.NewReader(body)); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if ents, _ := os.ReadDir(m.work); len(ents) != 0 {
		t.Fatalf("refused uploads must not stay: %v", ents)
	}
}

func TestCancelRunningAndQueued(t *testing.T) {
	ff := testFFmpeg(t)
	m, _ := newTestMedia(t, ff)
	// a long-enough encode: 1080p, 20 s of test pattern
	long := mkFixture(t, ff, "long.mkv", "-f", "lavfi", "-i", "testsrc2=s=1920x1080:r=30:d=40", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
	short := mkFixture(t, ff, "short.png", "-f", "lavfi", "-i", "testsrc2=s=64x64:r=1", "-frames:v", "1")
	ld, _ := os.ReadFile(long)
	sd, _ := os.ReadFile(short)
	a, err := m.receive(context.Background(), "long.mkv", bytes.NewReader(ld))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := m.receive(context.Background(), "short.png", bytes.NewReader(sd))
	m.confirm([]confirmItem{{ID: a.ID}, {ID: b.ID}})
	waitJob(t, m, a.ID, "running")
	// one at a time: the second waits
	for _, j := range m.jobList() {
		if j.ID == b.ID && j.State != "queued" {
			t.Fatalf("second job must wait: %+v", j)
		}
	}
	// progress moves
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		var pr float64
		for _, j := range m.jobList() {
			if j.ID == a.ID {
				pr = j.Progress
			}
		}
		if pr > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !m.cancel(a.ID) {
		t.Fatal("cancel refused")
	}
	if j := waitJob(t, m, a.ID, "cancelled", "failed", "done"); j.State != "cancelled" {
		t.Fatalf("%+v", j)
	}
	if j := waitJob(t, m, b.ID, "done"); j.State != "done" {
		t.Fatalf("the next file must go on: %+v", j)
	}
	if m.exists("long.webm") {
		t.Fatal("a cancelled conversion must leave no file")
	}
	// the half-made file in the work folder is gone as well
	time.Sleep(200 * time.Millisecond)
	if ents, _ := os.ReadDir(m.work); len(ents) != 0 {
		t.Fatalf("left in work folder: %v", ents)
	}
}

func TestChangeFolder(t *testing.T) {
	ff := testFFmpeg(t)
	m, root := newTestMedia(t, ff)
	os.WriteFile(filepath.Join(m.folder(), "a.webp"), []byte("x"), 0o644)
	newDir := filepath.Join(root, "other")
	if err := m.changeFolder("relative/path", false); err == nil {
		t.Fatal("relative path must fail")
	}
	if err := m.changeFolder(filepath.Join(m.work, "sub"), false); err == nil {
		t.Fatal("the work folder must be refused")
	}
	if err := m.changeFolder(newDir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "a.webp")); err != nil {
		t.Fatal("file did not move")
	}
	if m.folder() != newDir {
		t.Fatal("folder not changed")
	}
	// a clash stops everything before anything moves
	back := filepath.Join(root, "third")
	os.MkdirAll(back, 0o755)
	os.WriteFile(filepath.Join(back, "a.webp"), []byte("y"), 0o644)
	if err := m.changeFolder(back, true); err == nil {
		t.Fatal("a clash must stop the move")
	}
	if m.folder() != newDir {
		t.Fatal("folder must not change after a refused move")
	}
}

func TestMediaHTTP(t *testing.T) {
	ff := testFFmpeg(t)
	m, _ := newTestMedia(t, ff)
	r := &relay{media: m}
	os.WriteFile(filepath.Join(m.folder(), "f.webm"), []byte("0123456789"), 0o644)
	os.WriteFile(filepath.Join(m.folder(), ".media-index.json"), []byte("{}"), 0o644)
	do := func(method, path string, body []byte, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:5555"
		req.Host = "127.0.0.1:8787"
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.panel(w, req)
		return w
	}
	// changing things needs the panel header
	if w := do("POST", "/api/media/delete", []byte(`{"name":"f.webm"}`), nil); w.Code != 403 {
		t.Fatalf("delete without header: %d", w.Code)
	}
	if w := do("GET", "/api/media/file?name=.media-index.json", nil, nil); w.Code != 404 {
		t.Fatalf("hidden file served: %d", w.Code)
	}
	if w := do("GET", "/api/media/file?name=../x", nil, nil); w.Code != 404 {
		t.Fatalf("path escape: %d", w.Code)
	}
	w := do("GET", "/api/media/file?name=f.webm", nil, map[string]string{"Range": "bytes=2-4"})
	if w.Code != http.StatusPartialContent || w.Body.String() != "234" || w.Header().Get("Content-Type") != "video/webm" {
		t.Fatalf("range: %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Type"))
	}
	w = do("GET", "/api/media/list", nil, nil)
	var l struct {
		Files []mediaEntry
		Total int64
	}
	json.Unmarshal(w.Body.Bytes(), &l)
	if w.Code != 200 || len(l.Files) != 1 || l.Files[0].Name != "f.webm" || l.Total != 10 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	hdr := map[string]string{"X-Relay-Panel": "1"}
	if w := do("POST", "/api/media/tags", []byte(`{"name":"f.webm","platforms":["rumble"]}`), hdr); w.Code != 200 {
		t.Fatalf("tags %d", w.Code)
	}
	if w := do("POST", "/api/media/delete", []byte(`{"name":"f.webm"}`), hdr); w.Code != 200 {
		t.Fatalf("delete %d", w.Code)
	}
}

// Finished notices can be removed one by one or all at once; waiting and running ones never.
func TestClearJobs(t *testing.T) {
	m := &mediaMgr{jobs: []*mediaJob{
		{ID: "a", State: "done"}, {ID: "b", State: "failed"}, {ID: "c", State: "running"},
		{ID: "d", State: "queued"}, {ID: "e", State: "cancelled"}, {ID: "f", State: "done"},
	}}
	if n := m.clearJobs("c"); n != 0 {
		t.Fatalf("a running job must stay: %d", n)
	}
	if n := m.clearJobs("a"); n != 1 || len(m.jobs) != 5 {
		t.Fatalf("one finished job: %d, %d left", n, len(m.jobs))
	}
	if n := m.clearJobs(""); n != 3 {
		t.Fatalf("all finished: %d", n)
	}
	if len(m.jobs) != 2 || m.jobs[0].ID != "c" || m.jobs[1].ID != "d" {
		t.Fatalf("left: %+v", m.jobs)
	}
}

// A file can be renamed: the extension stays, a name that exists is refused (letter case ignored), the index and the
// styles that use the file follow.
func TestRenameMedia(t *testing.T) {
	m, _ := newTestMedia(t, "")
	dir := m.folder()
	os.WriteFile(filepath.Join(dir, "a.webp"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(dir, "B.webp"), []byte("b"), 0o644)
	m.writeIndex(map[string]mediaMeta{"a.webp": {Kind: "image", Platforms: []string{"twitch"}}})
	var seen [2]string
	m.renamed = func(o, n string) { seen = [2]string{o, n} }
	if _, err := m.rename("a.webp", "b"); err == nil {
		t.Fatal("a name that exists (other letter case) must be refused")
	}
	if _, err := m.rename("a.webp", "../x"); err != nil {
		t.Fatalf("a path is cut down to the name: %v", err)
	}
	if n, err := m.rename("x.webp", "nice.png"); err != nil || n != "nice.webp" {
		t.Fatalf("extension must stay: %q %v", n, err)
	}
	if seen != [2]string{"x.webp", "nice.webp"} {
		t.Fatalf("styles were not told: %v", seen)
	}
	if _, err := os.Stat(filepath.Join(dir, "nice.webp")); err != nil {
		t.Fatal(err)
	}
	if meta, ok := m.readIndex()["nice.webp"]; !ok || len(meta.Platforms) != 1 {
		t.Fatalf("index did not follow: %+v", m.readIndex())
	}
	if _, err := m.rename("nope.webp", "z"); err == nil {
		t.Fatal("missing file")
	}
	if _, err := m.rename("nice.webp", "CON"); err == nil {
		t.Fatal("reserved name")
	}
}
