// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// connections keeps the relay's logins to the platforms' APIs and runs one small loop per connected platform.
// The relay connects OUT to the platforms; keys and tokens stay inside this program (a file only this user can
// read) and are never given to the extension, to the panel pages or to OBS. What leaves a connection is an
// alertEvent, which goes through the same checks as every other alert (see alerts.go).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rumbleKeys struct {
	Key string `json:"key"`
}

type platformKeys struct {
	Rumble  rumbleKeys `json:"rumble"`
	Twitch  twitchKeys `json:"twitch"`
	YouTube ytKeys     `json:"youtube"`
	Kick    kickKeys   `json:"kick"`
}

// endpoints are the addresses of the platforms; the tests point them at fake servers.
type endpoints struct {
	RumbleAPI                     string
	TwitchID, TwitchAPI, TwitchWS string
	GoogleAuth, GoogleAPI         string
	KickID, KickAPI               string
}

func realEndpoints() endpoints {
	return endpoints{
		RumbleAPI: "https://rumble.com/-livestream-api/get-data",
		TwitchID:  "https://id.twitch.tv/oauth2", TwitchAPI: "https://api.twitch.tv/helix", TwitchWS: "wss://eventsub.wss.twitch.tv/ws",
		GoogleAuth: "https://oauth2.googleapis.com", GoogleAPI: "https://www.googleapis.com/youtube/v3",
		KickID: "https://id.kick.com", KickAPI: "https://api.kick.com/public/v1",
	}
}

type connections struct {
	mu      sync.Mutex
	path    string
	keys    platformKeys
	state   map[string]apiState
	cancels map[string]context.CancelFunc
	emit    func(alertEvent)
	hc      *http.Client
	ep      endpoints
	logins  map[string]*loginFlow // a login that waits for the user (twitch, youtube, kick)
	rumble  rumbleSnap
	roles   map[string]roleHit // role answers of the other platforms, kept for a few minutes
	kick    kickRuntime
	ctx     context.Context
	stop    context.CancelFunc
	now     func() time.Time
	sleep   func(ctx context.Context, d time.Duration) bool // false when ctx ended
}

func newConnections(path string, emit func(alertEvent)) *connections {
	ctx, cancel := context.WithCancel(context.Background())
	c := &connections{path: path, state: map[string]apiState{}, cancels: map[string]context.CancelFunc{}, emit: emit, ep: realEndpoints(), logins: map[string]*loginFlow{},
		hc: &http.Client{Timeout: 20 * time.Second}, ctx: ctx, stop: cancel, now: time.Now, sleep: sleepCtx}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &c.keys)
	}
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (c *connections) saveLocked() {
	b, _ := json.MarshalIndent(c.keys, "", "  ")
	os.MkdirAll(filepath.Dir(c.path), 0o700)
	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, c.path)
	}
}

func (c *connections) close() { c.stop() }

func (c *connections) setState(p string, s apiState) {
	c.mu.Lock()
	c.state[p] = s
	c.mu.Unlock()
}

func (c *connections) states() map[string]apiState {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]apiState{}
	for k, v := range c.state {
		out[k] = v
	}
	for p, f := range c.logins { // a login that waits for the user shows as "connecting"
		if _, ok := out[p]; !ok || out[p].State == "none" {
			if f.expires.After(c.now()) {
				out[p] = apiState{State: "connecting", Detail: "Waiting for you to allow access on the platform's page."}
			}
		}
	}
	return out
}

// exportKeys / importKeys carry the logins through a backup (the file is only ever put in the encrypted part).
func (c *connections) exportKeys() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keys == (platformKeys{}) {
		return nil
	}
	b, _ := json.MarshalIndent(c.keys, "", "  ")
	return b
}

func (c *connections) importKeys(data []byte) error {
	var k platformKeys
	if err := json.Unmarshal(data, &k); err != nil {
		return errors.New("the platform logins in the backup are not valid")
	}
	c.mu.Lock()
	c.keys = k
	c.saveLocked()
	c.mu.Unlock()
	c.startAll()
	return nil
}

// run starts (or restarts) the loop of one platform.
func (c *connections) run(p string, fn func(ctx context.Context)) {
	c.mu.Lock()
	if cancel := c.cancels[p]; cancel != nil {
		cancel()
	}
	ctx, cancel := context.WithCancel(c.ctx)
	c.cancels[p] = cancel
	c.mu.Unlock()
	go fn(ctx)
}

func (c *connections) halt(p string) {
	c.mu.Lock()
	if cancel := c.cancels[p]; cancel != nil {
		cancel()
		delete(c.cancels, p)
	}
	delete(c.state, p)
	c.mu.Unlock()
}

// startAll starts every platform that has a login.
func (c *connections) startAll() {
	c.mu.Lock()
	k := c.keys
	c.mu.Unlock()
	if k.Rumble.Key != "" {
		c.run("rumble", c.runRumble)
	}
	if k.Twitch.Refresh != "" {
		c.run("twitch", c.runTwitch)
	}
	if k.YouTube.Refresh != "" {
		c.run("youtube", c.runYouTube)
	}
	if k.Kick.Refresh != "" {
		c.run("kick", c.runKick)
	}
}

// ---- Rumble -------------------------------------------------------------------------------------------

// What the Rumble Live Stream API says (only the parts that are used; the answer also holds the stream key, which
// is never kept or logged).
type rumbleAnswer struct {
	Username  string `json:"username"`
	Followers struct {
		Recent []struct {
			Username   string `json:"username"`
			FollowedOn string `json:"followed_on"`
		} `json:"recent_followers"`
	} `json:"followers"`
	Subscribers struct {
		Num    int64 `json:"num_subscribers"`
		Recent []struct {
			User         string `json:"user"`
			Username     string `json:"username"`
			AmountCents  int64  `json:"amount_cents"`
			SubscribedOn string `json:"subscribed_on"`
		} `json:"recent_subscribers"`
	} `json:"subscribers"`
	GiftedSubs struct {
		Recent []rumbleGift `json:"recent_gifted_subs"`
	} `json:"gifted_subs"`
	Livestreams []struct {
		Chat struct {
			RecentRants []struct {
				Username    string `json:"username"`
				Text        string `json:"text"`
				CreatedOn   string `json:"created_on"`
				AmountCents int64  `json:"amount_cents"`
			} `json:"recent_rants"`
		} `json:"chat"`
	} `json:"livestreams"`
}

// rumbleGift is one purchase of gifted subscriptions. Rumble's page lists purchased_by, total_gifts, remaining_gifts,
// gift_type and video_id; whether and how it stamps the time is not documented, so every field whose name ends in
// "_on" or "_at" (the pattern of followed_on, subscribed_on, created_on) is taken as the time, if there is one.
type rumbleGift struct {
	PurchasedBy string
	Total       int64
	Type        string
	Video       string
	When        string
}

func (g *rumbleGift) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	text := func(k string) string { // a string or a number, as text
		raw := bytes.TrimSpace(m[k])
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		if string(raw) == "null" {
			return ""
		}
		return string(raw)
	}
	g.PurchasedBy, g.Type, g.Video = text("purchased_by"), text("gift_type"), text("video_id")
	g.Total, _ = strconv.ParseInt(text("total_gifts"), 10, 64)
	keys := make([]string, 0, len(m))
	for k := range m {
		if strings.HasSuffix(k, "_on") || strings.HasSuffix(k, "_at") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		g.When += k + "=" + text(k) + ";"
	}
	return nil
}

type rumbleSnap struct {
	at    time.Time
	owner string
	subs  map[string]bool
}

var reRumbleKey = regexp.MustCompile(`^[^\s&"'<>?#]{8,300}$`)

// cleanRumbleKey takes what the user pasted: the key, or the whole address with ?key=... in it.
func cleanRumbleKey(text string) string {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "key="); i >= 0 && (strings.Contains(t, "?") || strings.Contains(t, "&")) {
		t = t[i+4:]
		if j := strings.IndexAny(t, "&# \t"); j >= 0 {
			t = t[:j]
		}
	}
	if !reRumbleKey.MatchString(t) {
		return ""
	}
	return t
}

func nameKey(s string) string { return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@")) }

var errRumbleKey = errors.New("Rumble did not accept the key.")

// fetchRumble asks the API once. The key never appears in an error text.
func (c *connections) fetchRumble(ctx context.Context, key string) (*rumbleAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", c.ep.RumbleAPI+"?key="+urlQueryEscape(key), nil)
	if err != nil {
		return nil, errors.New("bad address")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, errors.New("Cannot reach Rumble.")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 404:
		return nil, errRumbleKey
	case resp.StatusCode != 200:
		return nil, errors.New("Rumble answered " + http.StatusText(resp.StatusCode) + ".")
	}
	var a rumbleAnswer
	if err := json.NewDecoder(limitReader(resp.Body, 8<<20)).Decode(&a); err != nil {
		return nil, errors.New("Rumble gave no usable answer.")
	}
	return &a, nil
}

// connectRumble checks the key once and starts the loop.
func (c *connections) connectRumble(ctx context.Context, text string) error {
	key := cleanRumbleKey(text)
	if key == "" {
		return errors.New("This does not look like a Rumble key. Paste the whole Live Stream API address from Rumble, or just the key.")
	}
	a, err := c.fetchRumble(ctx, key)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.keys.Rumble.Key = key
	c.saveLocked()
	c.mu.Unlock()
	c.noteRumble(a)
	c.setState("rumble", apiState{State: "ok", Account: a.Username})
	c.run("rumble", c.runRumble)
	return nil
}

func (c *connections) noteRumble(a *rumbleAnswer) {
	subs := map[string]bool{}
	for _, s := range a.Subscribers.Recent {
		if k := nameKey(firstNonEmpty(s.Username, s.User)); k != "" && len(subs) < 20000 {
			subs[k] = true
		}
	}
	c.mu.Lock()
	c.rumble = rumbleSnap{at: c.now(), owner: nameKey(a.Username), subs: subs}
	c.mu.Unlock()
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

// seenSet remembers which events were already announced (bounded).
type seenSet struct {
	m     map[string]bool
	order []string
}

func (s *seenSet) add(k string) bool {
	if s.m == nil {
		s.m = map[string]bool{}
	}
	if s.m[k] {
		return false
	}
	s.m[k] = true
	s.order = append(s.order, k)
	if len(s.order) > 3000 {
		for _, o := range s.order[:1000] {
			delete(s.m, o)
		}
		s.order = append([]string(nil), s.order[1000:]...)
	}
	return true
}

// rumbleEvents turns an answer into events; the first answer after connecting is only the starting point.
func rumbleEvents(a *rumbleAnswer, seen *seenSet, baseline bool) []alertEvent {
	var out []alertEvent
	add := func(key string, e alertEvent) {
		if seen.add(key) && !baseline {
			e.ID, e.Platform = key, "rumble"
			out = append(out, e)
		}
	}
	for i := len(a.Followers.Recent) - 1; i >= 0; i-- { // the list is newest first; announce the oldest first
		f := a.Followers.Recent[i]
		add("f|"+nameKey(f.Username)+"|"+f.FollowedOn, alertEvent{Kind: "follow", Name: f.Username})
	}
	for i := len(a.Subscribers.Recent) - 1; i >= 0; i-- {
		s := a.Subscribers.Recent[i]
		n := firstNonEmpty(s.Username, s.User)
		add("s|"+nameKey(n)+"|"+s.SubscribedOn, alertEvent{Kind: "sub", Name: n, Amount: float64(s.AmountCents) / 100, Currency: "USD"})
	}
	// remaining_gifts is left out of the key on purpose: it falls as the gifts are claimed, which would announce the same purchase again
	for i := len(a.GiftedSubs.Recent) - 1; i >= 0; i-- {
		g := a.GiftedSubs.Recent[i]
		add("g|"+nameKey(g.PurchasedBy)+"|"+g.Video+"|"+itoa(g.Total)+"|"+g.Type+"|"+g.When, alertEvent{Kind: "gift", Name: g.PurchasedBy, Amount: float64(g.Total)})
	}
	for _, ls := range a.Livestreams {
		for i := len(ls.Chat.RecentRants) - 1; i >= 0; i-- {
			r := ls.Chat.RecentRants[i]
			add("r|"+nameKey(r.Username)+"|"+r.CreatedOn+"|"+itoa(r.AmountCents), alertEvent{Kind: "tip", Name: r.Username, Amount: float64(r.AmountCents) / 100, Currency: "USD", Message: r.Text})
		}
	}
	return out
}

func (c *connections) runRumble(ctx context.Context) {
	var seen seenSet
	baseline := true
	fails := 0
	for {
		c.mu.Lock()
		key := c.keys.Rumble.Key
		c.mu.Unlock()
		if key == "" {
			return
		}
		a, err := c.fetchRumble(ctx, key)
		wait := 4 * time.Second
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			fails++
			c.setState("rumble", apiState{State: "error", Detail: err.Error()})
			wait = time.Duration(minInt(fails, 6)) * 10 * time.Second
			if errors.Is(err, errRumbleKey) {
				wait = time.Minute
			}
		default:
			fails = 0
			c.noteRumble(a)
			c.setState("rumble", apiState{State: "ok", Account: a.Username})
			for _, e := range rumbleEvents(a, &seen, baseline) {
				c.emit(e)
			}
			baseline = false
		}
		if !c.sleep(ctx, wait) {
			return
		}
	}
}

// rumbleRole answers "is this chat name a subscriber or the owner of the channel?" from the API (30 seconds old at most).
func (c *connections) rumbleRole(ctx context.Context, user string) (known, subscriber, owner bool) {
	c.mu.Lock()
	key := c.keys.Rumble.Key
	snap := c.rumble
	c.mu.Unlock()
	if key == "" {
		return false, false, false
	}
	if snap.subs == nil || c.now().Sub(snap.at) > 30*time.Second {
		a, err := c.fetchRumble(ctx, key)
		if err != nil {
			return false, false, false
		}
		c.noteRumble(a)
		c.mu.Lock()
		snap = c.rumble
		c.mu.Unlock()
	}
	u := nameKey(user)
	return true, u != "" && snap.subs[u], u != "" && u == snap.owner
}

func (c *connections) disconnect(p string) {
	c.halt(p)
	c.mu.Lock()
	switch p {
	case "rumble":
		c.keys.Rumble = rumbleKeys{}
		c.rumble = rumbleSnap{}
	case "twitch":
		c.keys.Twitch = twitchKeys{}
	case "youtube":
		c.keys.YouTube = ytKeys{}
	case "kick":
		c.keys.Kick = kickKeys{}
	}
	delete(c.logins, p)
	c.saveLocked()
	c.mu.Unlock()
}
