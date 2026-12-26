// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Credits roll. The extension reads the chats and tells the relay who took part; the relay keeps one list and the
// OBS page draws it. Rants, gifts, subscriptions and follows are remembered with the name. The list empties by
// itself a number of hours after the last chat message, or with the "clear" button.
//
//	OBS (read-only, only an ID):  /credits/credits.html?id=ID, /credits/data?id=ID  (an ID that has a look)
//	extension (signed):           POST /v1/credits/add {entries:[{platform,name,kind,amount}]}
//	                              POST /v1/credits/look {id, style, hours}
//	                              POST /v1/credits/reset, POST /v1/credits/roll
//	                              POST /v1/credits/test (made-up names on the page), /v1/credits/stoptest
//
// The page is told to reload or to roll again with the event "credits" (poll.go).
// This file is the same in SimpleVoice OBS and in the VoiceStudio OBS Connector Relay; the files of the page
// (creditspage/) are copies of extension/credits/*.

import (
	"bytes"
	"embed"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed creditspage/credits.html creditspage/credits.js
var creditsPage embed.FS

const (
	creditsMaxPeople  = 5000
	creditsMaxLooks   = 8
	creditsMaxBody    = 64 * 1024
	creditsMaxEntries = 200
	creditsHours      = 6 // empty the list this long after the last chat message, unless the user says otherwise
)

type creditPerson struct {
	Platform string  `json:"platform"`
	Name     string  `json:"name"`
	Chat     bool    `json:"chat"`
	Rant     float64 `json:"rant"`  // money, as read in the chat
	Gifts    float64 `json:"gifts"` // gifted subs, as read in the chat
	Sub      bool    `json:"sub"`
	Follow   bool    `json:"follow"`
	APIRant  float64 `json:"apiRant,omitempty"` // the same from a platform connection: the larger one counts
	APIGifts float64 `json:"apiGifts,omitempty"`
	Order    int     `json:"order"`
}

type creditsData struct {
	People map[string]*creditPerson   `json:"people"`
	Last   int64                      `json:"last"` // when the last chat message came (Unix seconds)
	Hours  int                        `json:"hours"`
	Looks  map[string]json.RawMessage `json:"looks"`
	Order  int                        `json:"order"`
}

type credits struct {
	mu   sync.Mutex
	path string
	d    creditsData
	seen map[string]bool // ids of platform events already counted
	now  func() time.Time
}

func newCredits(path string) *credits {
	c := &credits{path: path, seen: map[string]bool{}, now: time.Now}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &c.d)
		}
	}
	if c.d.People == nil {
		c.d.People = map[string]*creditPerson{}
	}
	if c.d.Looks == nil {
		c.d.Looks = map[string]json.RawMessage{}
	}
	if c.d.Hours < 1 || c.d.Hours > 24 {
		c.d.Hours = creditsHours
	}
	return c
}

func (c *credits) saveLocked() {
	if c.path == "" {
		return
	}
	b, err := json.Marshal(c.d)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(c.path), 0o755)
	tmp := c.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, c.path)
	}
}

// expireLocked empties the list when the stream is over: no chat message for the set number of hours.
func (c *credits) expireLocked() {
	if len(c.d.People) > 0 && c.d.Last > 0 && c.now().Unix()-c.d.Last > int64(c.d.Hours)*3600 {
		c.clearLocked()
	}
}

func (c *credits) clearLocked() {
	c.d.People, c.d.Last, c.d.Order = map[string]*creditPerson{}, 0, 0
	c.seen = map[string]bool{}
}

func creditName(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimPrefix(strings.TrimSpace(s), "@") {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if n++; n > 40 {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func (c *credits) personLocked(platform, name string) *creditPerson {
	key := platform + "|" + strings.ToLower(name)
	p := c.d.People[key]
	if p == nil {
		if len(c.d.People) >= creditsMaxPeople {
			return nil
		}
		c.d.Order++
		p = &creditPerson{Platform: platform, Name: name, Order: c.d.Order}
		c.d.People[key] = p
	}
	return p
}

type creditEntry struct {
	Platform string  `json:"platform"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // chat, tip, gift, sub
	Amount   float64 `json:"amount"`
	Chatted  bool    `json:"chatted"` // a notice (a subscription, a gift) is not a chat message
}

var creditPlatforms = map[string]bool{"rumble": true, "youtube": true, "twitch": true, "kick": true}

func safeAmount(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return math.Min(v, 1e7)
}

// add takes what the extension saw in the chats.
func (c *credits) add(entries []creditEntry) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked()
	for i, e := range entries {
		if i >= creditsMaxEntries {
			break
		}
		name := creditName(e.Name)
		if name == "" || !creditPlatforms[e.Platform] {
			continue
		}
		p := c.personLocked(e.Platform, name)
		if p == nil {
			continue
		}
		p.Name = name
		if e.Chatted {
			p.Chat = true
		}
		switch e.Kind {
		case "tip":
			p.Rant += safeAmount(e.Amount)
		case "gift":
			p.Gifts += math.Max(1, safeAmount(e.Amount))
		case "sub":
			p.Sub = true
		}
		c.d.Last = c.now().Unix()
	}
	c.saveLocked()
	return len(c.d.People)
}

// platformEvent takes a follow, subscription, gift or tip that a platform connection of this program reported. It
// adds what the chat reader cannot see (followers) or missed; a rant or gift both saw is not counted twice.
// kindGroup is the group an alert kind belongs to: a Super Sticker is a tip, a member milestone a subscription.
// The credits roll counts by group, and a donation voice (which names the group) finds its alert by it.
func kindGroup(kind string) string {
	switch kind {
	case "sticker":
		return "tip"
	case "milestone":
		return "sub"
	}
	return kind
}

func (c *credits) platformEvent(platform, kind, id, name string, amount float64, currency string) {
	name = creditName(name)
	if name == "" || !creditPlatforms[platform] {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked()
	if id != "" {
		key := platform + "|" + id
		if c.seen[key] {
			return
		}
		c.seen[key] = true
	}
	p := c.personLocked(platform, name)
	if p == nil {
		return
	}
	switch kind {
	case "follow":
		p.Follow = true
	case "sub":
		p.Sub = true
	case "gift":
		p.APIGifts += math.Max(1, safeAmount(amount))
	case "tip":
		if currency == "bits" || currency == "kicks" { // about 100 to the dollar
			amount /= 100
		}
		p.APIRant += safeAmount(amount)
	}
	if c.d.Last == 0 {
		c.d.Last = c.now().Unix()
	}
	c.saveLocked()
}

// list is what the page draws, in the order people appeared.
func (c *credits) list() []creditPerson {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expireLocked()
	out := make([]creditPerson, 0, len(c.d.People))
	for _, p := range c.d.People {
		x := *p
		x.Rant, x.Gifts = math.Max(x.Rant, x.APIRant), math.Max(x.Gifts, x.APIGifts)
		x.APIRant, x.APIGifts = 0, 0
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

func (c *credits) look(id string) (json.RawMessage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.d.Looks[id]
	return s, ok
}

func (c *credits) ids() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for id := range c.d.Looks {
		out = append(out, id)
	}
	return out
}

// tell sends the credits pages an order: "reload" (new list or look) or "roll" (start again from the top).
func (r *relay) creditsTell(do string) int {
	n := 0
	for _, id := range r.credits.ids() {
		n += r.hub.broadcast(id, "event: credits\ndata: {\"do\":\""+do+"\"}\n\n")
	}
	return n
}

// creditsPublic serves what OBS loads. It returns true if it handled the request.
func (r *relay) creditsPublic(w http.ResponseWriter, req *http.Request, path string) bool {
	file, ctype := "", ""
	switch path {
	case "/credits/credits.html":
		file, ctype = "creditspage/credits.html", "text/html; charset=utf-8"
	case "/credits/credits.js":
		file, ctype = "creditspage/credits.js", "application/javascript; charset=utf-8"
	case "/credits/data":
		if req.Method != http.MethodGet || r.credits == nil {
			return false
		}
		style, ok := r.credits.look(req.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, "not found")
			return true
		}
		cors(w)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]interface{}{"ok": true, "style": style, "people": r.credits.list()})
		return true
	default:
		return false
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	b, err := creditsPage.ReadFile(file)
	if err != nil {
		fail(w, 404, "not found")
		return true
	}
	cors(w)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
	return true
}

// creditsCall is the extension's side. The caller has already passed the signature check.
func (r *relay) creditsCall(w http.ResponseWriter, req *http.Request) {
	c := r.credits
	if c == nil {
		chatV1JSON(w, 503, map[string]interface{}{"ok": false, "error": "credits not available"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, creditsMaxBody+1))
	if err != nil || len(body) > creditsMaxBody {
		chatV1JSON(w, 413, map[string]interface{}{"ok": false, "error": "bad body"})
		return
	}
	bad := func() { chatV1JSON(w, 400, map[string]interface{}{"ok": false, "error": "invalid payload"}) }
	switch req.URL.Path {
	case "/v1/credits/add":
		var in struct {
			Entries []creditEntry `json:"entries"`
		}
		if json.Unmarshal(body, &in) != nil {
			bad()
			return
		}
		chatV1JSON(w, 200, map[string]interface{}{"ok": true, "people": c.add(in.Entries)})
	case "/v1/credits/look":
		var in struct {
			ID    string          `json:"id"`
			Style json.RawMessage `json:"style"`
			Hours int             `json:"hours"`
		}
		var probe map[string]interface{}
		var buf bytes.Buffer
		if json.Unmarshal(body, &in) != nil || !idRe.MatchString(in.ID) || json.Unmarshal(in.Style, &probe) != nil || json.Compact(&buf, in.Style) != nil || buf.Len() > 16*1024 {
			bad()
			return
		}
		c.mu.Lock()
		if len(c.d.Looks) >= creditsMaxLooks {
			c.d.Looks = map[string]json.RawMessage{} // old addresses: only the one in use matters
		}
		c.d.Looks[in.ID] = json.RawMessage(buf.Bytes())
		if in.Hours >= 1 && in.Hours <= 24 {
			c.d.Hours = in.Hours
		}
		c.saveLocked()
		c.mu.Unlock()
		r.creditsTell("reload")
		chatV1JSON(w, 200, map[string]interface{}{"ok": true})
	case "/v1/credits/reset":
		c.mu.Lock()
		c.clearLocked()
		c.saveLocked()
		c.mu.Unlock()
		r.creditsTell("reload")
		chatV1JSON(w, 200, map[string]interface{}{"ok": true, "people": 0})
	case "/v1/credits/test", "/v1/credits/stoptest": // made-up names, only on the page: the list is not touched
		n := r.creditsTell(strings.TrimPrefix(req.URL.Path, "/v1/credits/"))
		chatV1JSON(w, 200, map[string]interface{}{"ok": true, "listeners": n})
	case "/v1/credits/roll":
		n := r.creditsTell("roll")
		chatV1JSON(w, 200, map[string]interface{}{"ok": true, "listeners": n, "people": len(c.list())})
	default:
		chatV1JSON(w, 404, map[string]interface{}{"ok": false, "error": "not found"})
	}
}
