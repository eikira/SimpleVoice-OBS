// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const pinA = "0123456789abcdef0123456789abcdef01234567"

func TestParseResources(t *testing.T) {
	good := `{"schema":1,"models":{"` + modelRepo + `":"` + pinA + `","` + asrRepo + `":"` + pinA + `"}}`
	pins, ignored, err := parseResources([]byte(good))
	if err != nil || len(pins) != 2 || pins[modelRepo] != pinA || len(ignored) != 0 {
		t.Fatalf("%v %v %v", pins, ignored, err)
	}
	// only the repositories Setup knows, only full commit hashes
	pins, ignored, err = parseResources([]byte(`{"schema":1,"models":{"evil/Repo":"` + pinA + `","` + modelRepo + `":"main","` + asrRepo + `":"ABCDEF"}}`))
	if err != nil || len(pins) != 0 || len(ignored) != 3 {
		t.Fatalf("%v %v %v", pins, ignored, err)
	}
	for _, bad := range []string{`not json`, `{"schema":2,"models":{}}`, `{"models":{}}`, ``} {
		if _, _, err := parseResources([]byte(bad)); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}

func resourcesServer(t *testing.T, status int, body string) (*httptest.Server, *int) {
	t.Helper()
	hits := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func TestLoadResourcesAcceptsOnlyGoodPins(t *testing.T) {
	ctx := context.Background()
	run := func(status int, body string) (map[string]string, string, int) {
		srv, hits := resourcesServer(t, status, body)
		i := testInstaller(t)
		var log []string
		i.logf = func(s string) { log = append(log, s) }
		i.resourcesURL, i.resourcesHosts = srv.URL+"/resources.json", []string{"127.0.0.1"}
		i.loadResources(ctx)
		return i.revs, strings.Join(log, "\n"), *hits
	}
	revs, log, _ := run(200, `{"schema":1,"models":{"`+modelRepo+`":"`+pinA+`"}}`)
	if revs[modelRepo] != pinA || revs[asrRepo] != "" || !strings.Contains(log, "1 model version(s) pinned") {
		t.Fatalf("%v\n%s", revs, log)
	}
	for name, c := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"missing":   {404, "nope", "No resources.json"},
		"invalid":   {200, "{{{", "not valid"},
		"too big":   {200, strings.Repeat("x", resourcesMax+10), "too big"},
		"bad pin":   {200, `{"schema":1,"models":{"` + modelRepo + `":"latest"}}`, "ignored an entry"},
		"bad shape": {200, `{"schema":9}`, "not valid"},
	} {
		revs, log, _ := run(c.status, c.body)
		if revs[modelRepo] != "" || revs[asrRepo] != "" || !strings.Contains(log, c.want) {
			t.Fatalf("%s: %v\n%s", name, revs, log)
		}
	}
}

func TestLoadResourcesReadsNothingFromAHostThatIsNotAllowed(t *testing.T) {
	srv, hits := resourcesServer(t, 200, `{"schema":1,"models":{"`+modelRepo+`":"`+pinA+`"}}`)
	i := testInstaller(t)
	i.resourcesURL = srv.URL + "/resources.json" // 127.0.0.1 is not in the default list (raw.githubusercontent.com)
	i.loadResources(context.Background())
	if *hits != 0 || i.revs[modelRepo] != "" {
		t.Fatalf("a host that is not allowed was asked (%d) or believed", *hits)
	}
	// plain http is refused for a real host, whatever the list says
	i.resourcesURL, i.resourcesHosts = "http://raw.githubusercontent.com/x/resources.json", []string{"raw.githubusercontent.com"}
	if u := mustURL(i.resourcesURL); i.resourcesHostOK(u) {
		t.Fatal("http to a real host must be refused")
	}
	// a redirect to another host is refused
	other, otherHits := resourcesServer(t, 200, `{"schema":1,"models":{"`+modelRepo+`":"`+pinA+`"}}`)
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1)+"/resources.json", http.StatusFound)
	}))
	defer redir.Close()
	i.resourcesURL, i.resourcesHosts = redir.URL+"/resources.json", []string{"127.0.0.1"}
	i.loadResources(context.Background())
	if *otherHits != 0 || i.revs[modelRepo] != "" {
		t.Fatal("a redirect to a host that is not allowed was followed")
	}
}

func TestNoResourcesAddressReadsNothing(t *testing.T) {
	i := testInstaller(t)
	i.loadResources(context.Background())
	if i.revs == nil || i.revs[modelRepo] != "" {
		t.Fatalf("%v", i.revs)
	}
}

func TestInstallReadsResourcesOnlyWhenInstallRuns(t *testing.T) {
	srv, hits := resourcesServer(t, 404, "")
	i := testInstaller(t)
	i.resourcesURL, i.resourcesHosts = srv.URL+"/resources.json", []string{"127.0.0.1"}
	i.needs()
	i.components()
	i.planned(selection{CPU: true})
	if *hits != 0 {
		t.Fatal("resources.json must not be read before the user presses Install")
	}
}

func blobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// hfFake serves one small repo and records what was asked.
type hfFake struct {
	mu     sync.Mutex
	paths  []string
	sha    string // what the API says the commit is
	blobID string // the Git hash it lists for config.json
	rev    string
}

func (f *hfFake) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.paths = append(f.paths, r.URL.Path)
	f.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/models/"):
		fmt.Fprintf(w, `{"sha":%q,"siblings":[{"rfilename":"config.json","size":2,"blobId":%q}]}`, f.sha, f.blobID)
	case strings.HasSuffix(r.URL.Path, "/config.json"):
		w.Write([]byte("{}"))
	default:
		http.NotFound(w, r)
	}
}

func TestPinnedRevisionIsAskedForAndChecked(t *testing.T) {
	f := &hfFake{sha: pinA, blobID: blobID([]byte("{}"))}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	defer srv.Close()
	i := testInstaller(t)
	var log []string
	i.logf = func(s string) { log = append(log, s) }
	i.hf = srv.URL
	i.revs = map[string]string{modelRepo: pinA}
	dir := t.TempDir()
	if err := i.repoViaSetup(context.Background(), modelRepo, dir, nil); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.paths, " ")
	if !strings.Contains(got, "/api/models/"+modelRepo+"/revision/"+pinA) || !strings.Contains(got, "/"+modelRepo+"/resolve/"+pinA+"/config.json") || strings.Contains(got, "/resolve/main/") {
		t.Fatalf("asked for: %s", got)
	}
	if !strings.Contains(strings.Join(log, "\n"), "(pinned)") {
		t.Fatalf("log: %v", log)
	}
	// Hugging Face answers with another commit than the pin: nothing is downloaded
	f2 := &hfFake{sha: "ffffffffffffffffffffffffffffffffffffffff", blobID: blobID([]byte("{}"))}
	srv2 := httptest.NewServer(http.HandlerFunc(f2.handler))
	defer srv2.Close()
	i.hf = srv2.URL
	dir2 := t.TempDir()
	if err := i.repoViaSetup(context.Background(), modelRepo, dir2, nil); err == nil || !strings.Contains(err.Error(), "not the pinned") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "config.json")); err == nil {
		t.Fatal("a file of the wrong revision was kept")
	}
}

func TestUnpinnedRepoUsesMainAndLogsTheRevisionToPin(t *testing.T) {
	f := &hfFake{sha: pinA, blobID: blobID([]byte("{}"))}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	defer srv.Close()
	i := testInstaller(t)
	var log []string
	i.logf = func(s string) { log = append(log, s) }
	i.hf = srv.URL
	if err := i.repoViaSetup(context.Background(), modelRepo, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.paths, " "); !strings.Contains(got, "/resolve/main/config.json") || strings.Contains(got, "/revision/") {
		t.Fatalf("asked for: %s", got)
	}
	if !strings.Contains(strings.Join(log, "\n"), pinA+" (latest; this is what to pin)") {
		t.Fatalf("log: %v", log)
	}
}

func TestSmallFilesAreCheckedAgainstTheGitHashHuggingFaceLists(t *testing.T) {
	f := &hfFake{sha: pinA, blobID: blobID([]byte("{ }"))} // the list says another content than the file has
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	defer srv.Close()
	i := testInstaller(t)
	i.hf = srv.URL
	dir := t.TempDir()
	err := i.repoViaSetup(context.Background(), modelRepo, dir, nil)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		t.Fatal("a file with the wrong checksum was kept")
	}
	if err := verifyGitBlob("/does/not/exist", blobID([]byte("x"))); err == nil {
		t.Fatal("a missing file is not verified")
	}
	if err := verifyGitBlob("/does/not/exist", ""); err != nil {
		t.Fatal("no usable checksum: nothing to check")
	}
}

func TestPythonFallbackAsksForTheSameRevision(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) }))
	defer down.Close()
	i := testInstaller(t)
	i.hf = down.URL
	i.retries = 0
	i.revs = map[string]string{modelRepo: pinA}
	var env []string
	var script string
	i.exec = func(ctx context.Context, e []string, logf func(string), name string, args ...string) error {
		env = e
		script = strings.Join(args, " ")
		return nil
	}
	i.downloadRepo(context.Background(), "x", modelRepo, t.TempDir(), nil)
	found := false
	for _, e := range env {
		if e == "SV_HF_REVISION="+pinA {
			found = true
		}
	}
	if !found || !strings.Contains(script, `revision=os.environ.get("SV_HF_REVISION")`) {
		t.Fatalf("revision not handed to python:\nenv=%v\nscript=%s", env, script)
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func TestAnInstallationReadsResourcesFirstAndGoesOnWithoutThem(t *testing.T) {
	srv, hits := resourcesServer(t, 404, "")
	i, _, _ := fakeSetup(t)
	var logs []string
	i.logf = func(l string) { logs = append(logs, l) }
	i.resourcesURL, i.resourcesHosts = srv.URL+"/resources.json", []string{"127.0.0.1"}
	if err := i.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *hits != 1 || !strings.Contains(strings.Join(logs, "\n"), "No resources.json (HTTP 404). The built-in model versions are used.") {
		t.Fatalf("hits=%d\n%s", *hits, strings.Join(logs, "\n"))
	}
}
