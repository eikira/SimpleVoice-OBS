// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

// Which version of a model repository Setup downloads.
//
// A model repository on Hugging Face can change at any time. A revision is the 40-character commit that names one
// exact state of it. With a revision Setup asks for exactly that state, checks that Hugging Face answered with
// it, and checks every file against the checksum Hugging Face lists (SHA-256 for large files, the Git object
// hash for small ones). Without one ("") Setup downloads the latest state, as before, and writes the revision it
// got into the log, so that it can be pinned.
//
// The pins can come from two places: builtinRevisions (below, part of this Setup) and, when the user has pressed
// Install, the file resources.json of this project on GitHub (one small read through the setup proxy, only the
// revisions of the two known repositories, nothing else). A missing, unreachable or invalid file changes nothing.

const resourcesURL = "https://raw.githubusercontent.com/eikira/SimpleVoice-OBS/main/resources.json"

// resourcesMax is the biggest resources.json that is read.
const resourcesMax = 64 << 10

var revisionRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// builtinRevisions are the revisions this Setup was tested with. "" = not pinned: the latest state.
func builtinRevisions() map[string]string {
	return map[string]string{modelRepo: "", asrRepo: ""}
}

// parseResources reads resources.json: {"schema":1,"models":{"<repo>":"<40 hex>"}}. Only the repositories Setup
// knows and only full commit hashes are accepted; anything else is named in the second result and ignored.
func parseResources(b []byte) (map[string]string, []string, error) {
	var f struct {
		Schema int               `json:"schema"`
		Models map[string]string `json:"models"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, nil, err
	}
	if f.Schema != 1 {
		return nil, nil, fmt.Errorf("schema %d is not known", f.Schema)
	}
	known := builtinRevisions()
	out := map[string]string{}
	var ignored []string
	for repo, rev := range f.Models {
		if _, ok := known[repo]; !ok || !revisionRE.MatchString(rev) {
			ignored = append(ignored, repo)
			continue
		}
		out[repo] = rev
	}
	return out, ignored, nil
}

// loadResources reads resources.json once, at the start of an installation. It uses the setup client (so the
// setup proxy rules and the firewall entry of Setup apply), only from an allowed host, only over https
// (a local test server excepted), and keeps the built-in pins when anything is wrong.
func (i *installer) loadResources(ctx context.Context) {
	if i.revs == nil {
		i.revs = builtinRevisions()
	}
	if i.resourcesURL == "" {
		return
	}
	u, err := url.Parse(i.resourcesURL)
	if err != nil || !i.resourcesHostOK(u) {
		i.logf("resources.json is not read: its address is not an allowed one. The built-in model versions are used.")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return
	}
	c := *i.client
	c.Timeout = 20 * time.Second
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || !i.resourcesHostOK(r.URL) {
			return errors.New("redirect to a host that is not allowed")
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		i.logf("resources.json could not be read (" + err.Error() + "). The built-in model versions are used.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		i.logf("No resources.json (HTTP " + strconv.Itoa(resp.StatusCode) + "). The built-in model versions are used.")
		return
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, resourcesMax+1))
	if err != nil || len(b) > resourcesMax {
		i.logf("resources.json could not be read or is too big. The built-in model versions are used.")
		return
	}
	pins, ignored, err := parseResources(b)
	if err != nil {
		i.logf("resources.json is not valid (" + err.Error() + "). The built-in model versions are used.")
		return
	}
	for repo, rev := range pins {
		i.revs[repo] = rev
	}
	if len(pins) > 0 {
		i.logf(fmt.Sprintf("resources.json: %d model version(s) pinned.", len(pins)))
	}
	for _, repo := range ignored {
		i.logf("resources.json: ignored an entry it does not understand (" + repo + ").")
	}
}

func (i *installer) resourcesHostOK(u *url.URL) bool {
	for _, h := range i.resourcesHosts {
		if u.Hostname() == h {
			return u.Scheme == "https" || (u.Scheme == "http" && (h == "127.0.0.1" || h == "localhost"))
		}
	}
	return false
}

// verifyGitBlob checks a downloaded file against the Git object hash Hugging Face lists for files that are not
// stored as large files: SHA-1 of "blob <size>", a zero byte and the content. A wrong file is removed.
func verifyGitBlob(path, want string) error {
	if !revisionRE.MatchString(want) {
		return nil // nothing usable to check against
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", st.Size())
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		f.Close()
		os.Remove(path)
		return fmt.Errorf("the file %s does not match the checksum Hugging Face lists for it", path)
	}
	return nil
}
