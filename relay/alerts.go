// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Alerts, part 1: the styles, the OBS addresses (IDs), and turning an event into a finished instruction for the
// OBS page. The rules that keep this safe:
//   - events only come from this relay's own platform connections (it connects OUT to the platforms); there is
//     no address that a stranger can post an event to, except the test alert, which needs the signed secret;
//   - the OBS page only gets a finished instruction (media file name, filled text, look) and only draws it;
//   - viewer text is cleaned and length-limited here, and the page shows it as text, never as HTML;
//   - media is chosen by the style, never by event data, and only files of the media library can be served;
//   - a limit on how fast alerts are accepted, and the page caps its own queue.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// the event kinds a platform can send (what the platform's own events are mapped to)
var alertPlatformKinds = map[string][]string{
	"rumble":  {"follow", "sub", "gift", "tip", "raid"},                 // raid: not in Rumble's API, the browser extension sees it in the chat
	"youtube": {"follow", "sub", "milestone", "gift", "tip", "sticker"}, // follow: a new channel subscriber
	"twitch":  {"follow", "sub", "gift", "tip", "raid"},
	"kick":    {"follow", "sub", "gift", "tip"},
}

func validAlertKind(platform, kind string) bool {
	for _, k := range alertPlatformKinds[platform] {
		if k == kind {
			return true
		}
	}
	return false
}

type alertStyle struct {
	ID       string  `json:"id"`
	Platform string  `json:"platform"`
	Event    string  `json:"event"`
	Name     string  `json:"name"`
	Enabled  bool    `json:"enabled"`
	Random   bool    `json:"random"` // in the randomizer: one of the fitting styles that are is picked by chance
	Min      float64 `json:"min"`    // the style is used from this amount (money, gifted subs, raid viewers)
	Max      float64 `json:"max"`    // up to this amount; 0 = no upper limit

	VoiceWith bool `json:"voiceWith"` // the donation voice starts with this alert, not before or after it

	Duration     int  `json:"duration"` // milliseconds
	EndWithMedia bool `json:"endWithMedia"`

	Items []alertItem `json:"items"` // in the order of the Layers list: the first is in front

	Loop      bool       `json:"loop"`      // videos and sounds play several times
	Loops     int        `json:"loops"`     // how often, when Loop is on
	PerGift   bool       `json:"perGift"`   // gifted subs: the number of gifts says how often
	GiftSteps []giftStep `json:"giftSteps"` // how often for which number of gifts

	AnimIn  string `json:"animIn"`
	AnimOut string `json:"animOut"`
	AnimMs  int    `json:"animMs"`

	legacyFields
}

// defaultText is what a new style says for each event.
var defaultText = map[string]string{
	"follow": "{name} just followed!",
	"sub":    "{name} subscribed!",
	"gift":   "{name} gifted {amount} subs!",
	"tip":    "{name} sent {amount}! {message}",
	"raid":   "{name} is raiding with {amount} viewers!",
	// YouTube only
	"milestone": "{name} has been a member for {amount} months! {message}",
	"sticker":   "{name} sent a Super Sticker for {amount}!",
}

var eventLabels = map[string]string{"follow": "Follow", "sub": "Subscription", "gift": "Gifted subscriptions", "tip": "Tip", "raid": "Raid", "milestone": "Member milestone", "sticker": "Super Sticker"}

// platformLabels are the names a platform itself uses for an event kind.
var platformLabels = map[string]map[string]string{
	"rumble":  {"tip": "Rant"},
	"youtube": {"follow": "New subscriber", "sub": "New member", "gift": "Gifted memberships", "tip": "Super Chat"},
	"twitch":  {"follow": "New follower", "tip": "Cheer (bits)"},
	"kick":    {"tip": "Kicks"},
}

func eventLabel(platform, kind string) string {
	if l, ok := platformLabels[platform][kind]; ok {
		return l
	}
	return eventLabels[kind]
}

// defaultTextFor: Rumble does not say how many viewers come with a raid, so its text has no number.
func defaultTextFor(platform, event string) string {
	if platform == "rumble" && event == "raid" {
		return "{name} raided the stream!"
	}
	return defaultText[event]
}

func defaultStyle(platform, event string) alertStyle {
	text := newItem("text")
	text.ID, text.Name, text.Text = "t1", "Text 001", defaultTextFor(platform, event)
	return alertStyle{
		Platform: platform, Event: event, Name: eventLabel(platform, event), Enabled: true, Duration: 6000, Loops: 2, GiftSteps: defaultGiftSteps(),
		Items: []alertItem{text}, AnimIn: "fade", AnimOut: "fade", AnimMs: 500,
	}
}

var (
	reColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	reFont    = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,60}$`)
	reHolder  = regexp.MustCompile(`\{(name|amount|message)\}`)
	reCur     = regexp.MustCompile(`^[A-Za-z]{1,10}$`)
	reStyleID = regexp.MustCompile(`^[0-9a-f]{12}$`)
	reItemID  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,16}$`)
)

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	return math.Min(hi, math.Max(lo, v))
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func oneOf(v string, list ...string) string {
	for _, l := range list {
		if v == l {
			return v
		}
	}
	return list[0]
}

func goodColor(v, def string) string {
	if reColor.MatchString(v) {
		return strings.ToLower(v)
	}
	return def
}

// plainText removes control and direction-changing characters, turns line breaks into spaces and cuts to n runes.
func plainText(s string, n int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			r = ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == ' ' || r == ' ':
			continue
		}
		b.WriteRune(r)
		count++
		if count >= n {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

var audioExts = map[string]bool{".m4a": true, ".mp3": true, ".ogg": true, ".opus": true, ".wav": true, ".aac": true, ".flac": true}

// sanitizeStyle checks and clamps every field. mediaOK says if a library file exists.
func sanitizeStyle(s alertStyle, mediaOK func(string) bool) (alertStyle, error) {
	if !validAlertKind(s.Platform, s.Event) {
		return s, errors.New("This event does not exist for this platform.")
	}
	out := migrateStyle(s)
	out.Name = plainText(s.Name, 60)
	if out.Name == "" {
		out.Name = eventLabel(s.Platform, s.Event)
	}
	out.Min = clampF(s.Min, 0, 1e7)
	out.Max = clampF(s.Max, 0, 1e7)
	if out.Max != 0 && out.Max < out.Min {
		return s, errors.New("The highest amount is lower than the lowest amount.")
	}
	items, err := sanitizeItems(out.Items, mediaOK)
	if err != nil {
		return s, err
	}
	out.Items = items
	out.Duration = clampI(s.Duration, 1000, 60000)
	if s.Loops == 0 {
		out.Loops = 2
	}
	out.Loops = clampI(out.Loops, 1, maxPlays)
	out.GiftSteps = goodGiftSteps(s.GiftSteps)
	out.AnimIn = oneOf(s.AnimIn, "fade", "none", "slideup", "slidedown", "slideleft", "slideright", "zoom", "bounce")
	out.AnimOut = oneOf(s.AnimOut, "fade", "none", "slideup", "slidedown", "slideleft", "slideright", "zoom")
	out.AnimMs = clampI(s.AnimMs, 0, 3000)
	return out, nil
}

// ---- events ----------------------------------------------------------------------------

type alertEvent struct {
	ID       string // the platform's own id for this event (to ignore a repeat), "" if it has none
	Platform string
	Kind     string
	Name     string
	Amount   float64
	Currency string
	Message  string
	Test     bool
}

func cleanEvent(e alertEvent) alertEvent {
	e.Name = plainText(e.Name, 40)
	if e.Name == "" {
		e.Name = "Someone"
	}
	e.Message = plainText(e.Message, 200)
	e.Amount = clampF(e.Amount, 0, 1e9)
	if !reCur.MatchString(e.Currency) {
		e.Currency = ""
	}
	return e
}

func formatAmount(e alertEvent) string {
	var n string
	if e.Amount == math.Floor(e.Amount) {
		n = fmt.Sprintf("%d", int64(e.Amount))
	} else {
		n = fmt.Sprintf("%.2f", e.Amount)
	}
	if (e.Kind == "tip" || e.Kind == "sticker") && e.Currency != "" {
		return n + " " + e.Currency
	}
	return n
}

type textPart struct {
	T string `json:"t"`
	H bool   `json:"h,omitempty"`
}

// fillText puts the event into the template. The filled-in parts are marked, so the page can color them.
func fillText(tpl string, e alertEvent) []textPart {
	var parts []textPart
	last := 0
	for _, m := range reHolder.FindAllStringSubmatchIndex(tpl, -1) {
		if m[0] > last {
			parts = append(parts, textPart{T: tpl[last:m[0]]})
		}
		var v string
		switch tpl[m[2]:m[3]] {
		case "name":
			v = e.Name
		case "amount":
			v = formatAmount(e)
		case "message":
			v = e.Message
		}
		if v != "" {
			parts = append(parts, textPart{T: v, H: true})
		}
		last = m[1]
	}
	if last < len(tpl) {
		parts = append(parts, textPart{T: tpl[last:]})
	}
	// a template that ends because an empty {message} was dropped must not leave a dangling space
	if n := len(parts); n > 0 && !parts[n-1].H {
		parts[n-1].T = strings.TrimRight(parts[n-1].T, " ")
	}
	return parts
}

func mediaKindOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".webm", ".mp4", ".mkv", ".mov", ".avi":
		return "video"
	case ".m4a", ".mp3", ".ogg", ".opus", ".wav", ".aac", ".flac":
		return "audio"
	}
	return "image"
}

// instruction is the finished thing the OBS page draws.
func instruction(s alertStyle, e alertEvent, hasMedia func(string) bool) map[string]interface{} {
	items := itemInstructions(s.Items, e, hasMedia)
	loops := plays(s, e)
	timed := false // something in it has an end of its own
	for _, it := range items {
		if it["type"] == "sound" || it["type"] == "media" && it["kind"] != "image" {
			timed = true
		}
	}
	return map[string]interface{}{"v": 2, "platform": e.Platform, "kind": e.Kind, "dur": s.Duration, "endWithMedia": (s.EndWithMedia || loops > 1) && timed,
		"who": e.Name, "amount": e.Amount, "voiceWith": s.VoiceWith, "loops": loops, "items": items, "anim": map[string]interface{}{"in": s.AnimIn, "out": s.AnimOut, "ms": s.AnimMs}}
}

// sampleEvent is what the editor's preview and the test button show.
func sampleEvent(platform, kind string) alertEvent {
	e := alertEvent{Platform: platform, Kind: kind, Name: "ViewerName", Test: true}
	if platform == "rumble" && kind == "raid" {
		return e // no number of viewers
	}
	switch kind {
	case "tip":
		e.Amount, e.Currency, e.Message = 5, "USD", "Great stream, keep it up!"
		switch platform {
		case "twitch":
			e.Amount, e.Currency = 500, "bits"
		case "kick":
			e.Amount, e.Currency = 100, "kicks"
		}
	case "sticker":
		e.Amount, e.Currency = 2, "USD"
	case "milestone":
		e.Amount, e.Message = 6, "Still here, still loving it!"
	case "gift":
		e.Amount = 5
	case "raid":
		e.Amount = 42
	}
	return e
}

// ---- store and sending ----------------------------------------------------------------------

type alertData struct {
	Global string            `json:"global"`
	Taken  bool              `json:"taken"` // the global ID was already given its final value (adopted from the extension, or made new)
	IDs    map[string]string `json:"ids"`
	Locked map[string]bool   `json:"locked"` // a platform that is not listed is locked
	Styles []alertStyle      `json:"styles"`
}

type bucket struct {
	tokens float64
	last   time.Time
}

type alerts struct {
	mu      sync.Mutex
	path    string
	data    alertData
	hub     *hub
	mediaOK func(string) bool
	seen    map[string]time.Time
	buckets map[string]*bucket
	last    map[string]string // the style the randomizer took last, per platform and event
	chat    []*chatNote       // rants and gifts the extension saw in the chat (see alerts_chat.go)
	raidAt  time.Time         // the last Rumble raid alert (at most one a minute)
	now     func() time.Time
}

const (
	rateBurst   = 10.0
	rateEvery   = 1500 * time.Millisecond
	seenKeep    = time.Hour
	seenMax     = 2000
	maxStyles   = 200
	alertsFile  = "alerts.json"
	alertIDHexN = 12
)

func newAlerts(path string, h *hub, mediaOK func(string) bool) *alerts {
	a := &alerts{path: path, hub: h, mediaOK: mediaOK, seen: map[string]time.Time{}, buckets: map[string]*bucket{}, last: map[string]string{}, now: time.Now}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &a.data)
	}
	changed := false
	if !idRe.MatchString(a.data.Global) {
		a.data.Global, changed = randomHex(alertIDHexN), true
	}
	if a.data.IDs == nil {
		a.data.IDs = map[string]string{}
	}
	for p := range alertPlatformKinds {
		if !idRe.MatchString(a.data.IDs[p]) {
			a.data.IDs[p], changed = randomHex(alertIDHexN), true
		}
	}
	if a.data.Locked == nil {
		a.data.Locked = map[string]bool{}
	}
	var keep []alertStyle
	for _, s := range a.data.Styles { // a style that no longer passes the checks is dropped, not trusted
		if c, err := sanitizeStyle(s, func(string) bool { return true }); err == nil && s.ID != "" {
			c.ID = s.ID
			keep = append(keep, c)
		} else {
			changed = true
		}
	}
	a.data.Styles = keep
	if changed {
		a.saveLocked()
	}
	return a
}

func (a *alerts) saveLocked() {
	b, _ := json.MarshalIndent(a.data, "", "  ")
	os.MkdirAll(filepath.Dir(a.path), 0o755)
	tmp := a.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, a.path)
	}
}

// snapshot gives a copy of the data for the panel.
func (a *alerts) snapshot() alertData {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.data
	d.IDs = map[string]string{}
	for k, v := range a.data.IDs {
		d.IDs[k] = v
	}
	d.Locked = map[string]bool{}
	for p := range alertPlatformKinds {
		d.Locked[p] = a.lockedLocked(p)
	}
	d.Styles = append([]alertStyle(nil), a.data.Styles...)
	return d
}

func (a *alerts) lockedLocked(p string) bool {
	v, ok := a.data.Locked[p]
	return !ok || v
}

// roomOf says which address an ID is ("global", a platform name) or "" if it is not one of ours.
func (a *alerts) roomOf(id string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == "" {
		return ""
	}
	if id == a.data.Global {
		return "global"
	}
	for p, v := range a.data.IDs {
		if v == id {
			return p
		}
	}
	return ""
}

// adoptGlobal lets the FIRST extension that connects keep the OBS address it already uses: its own ID becomes the global
// ID, once. After that (or after "New ID") the relay decides and the call changes nothing. Returns true if it adopted.
func (a *alerts) adoptGlobal(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.data.Taken || !idRe.MatchString(id) {
		return false
	}
	for _, v := range a.data.IDs {
		if v == id {
			return false
		}
	}
	a.data.Global, a.data.Taken = id, true
	a.saveLocked()
	return true
}

func (a *alerts) newID(which string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := randomHex(alertIDHexN)
	switch {
	case which == "global":
		a.data.Global, a.data.Taken = id, true
	case alertPlatformKinds[which] != nil:
		a.data.IDs[which] = id
	default:
		return "", errors.New("Unknown address.")
	}
	a.saveLocked()
	return id, nil
}

func (a *alerts) setLocked(platform string, locked bool) error {
	if alertPlatformKinds[platform] == nil {
		return errors.New("Unknown platform.")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.data.Locked[platform] = locked
	a.saveLocked()
	return nil
}

func (a *alerts) saveStyle(s alertStyle) (alertStyle, error) {
	c, err := sanitizeStyle(s, a.mediaOK)
	if err != nil {
		return s, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.ID != "" {
		for i := range a.data.Styles {
			if a.data.Styles[i].ID == s.ID {
				if a.data.Styles[i].Platform != c.Platform {
					return s, errors.New("A style cannot change its platform.")
				}
				c.ID = s.ID
				a.data.Styles[i] = c
				a.saveLocked()
				return c, nil
			}
		}
		return s, errors.New("This style does not exist any more.")
	}
	if len(a.data.Styles) >= maxStyles {
		return s, errors.New("There are too many styles. Delete some first.")
	}
	c.ID = randomHex(6)
	a.data.Styles = append(a.data.Styles, c)
	a.saveLocked()
	return c, nil
}

func (a *alerts) deleteStyle(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.data.Styles {
		if a.data.Styles[i].ID == id {
			a.data.Styles = append(a.data.Styles[:i], a.data.Styles[i+1:]...)
			a.saveLocked()
			return true
		}
	}
	return false
}

func (a *alerts) style(id string) (alertStyle, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.data.Styles {
		if s.ID == id {
			return s, true
		}
	}
	return alertStyle{}, false
}

// usedBy lists the styles that use a media file.
func (a *alerts) usedBy(media string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, s := range a.data.Styles {
		for _, it := range s.Items {
			if it.File == media {
				out = append(out, strings.ToUpper(s.Platform[:1])+s.Platform[1:]+": "+s.Name)
				break
			}
		}
	}
	return out
}

// renameMedia makes the styles follow a media file that got a new name.
func (a *alerts) renameMedia(old, now string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	changed := false
	for i := range a.data.Styles {
		for j := range a.data.Styles[i].Items {
			if a.data.Styles[i].Items[j].File == old {
				a.data.Styles[i].Items[j].File, changed = now, true
			}
		}
	}
	if changed {
		a.saveLocked()
	}
}

// pick chooses the style for an event: enabled, same platform and event, the amount in range; of several, those
// with the highest lowest-amount (the most specific). If some of those are in the randomizer, one of them is taken
// by chance, not the same one twice in a row; otherwise the first.
func (a *alerts) pick(e alertEvent) (alertStyle, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var fit []alertStyle
	for _, s := range a.data.Styles {
		if !s.Enabled || s.Platform != e.Platform || s.Event != e.Kind || e.Amount < s.Min || (s.Max > 0 && e.Amount > s.Max) {
			continue
		}
		if len(fit) > 0 && s.Min < fit[0].Min {
			continue
		}
		if len(fit) > 0 && s.Min > fit[0].Min {
			fit = fit[:0]
		}
		fit = append(fit, s)
	}
	if len(fit) == 0 {
		return alertStyle{}, false
	}
	var pool []alertStyle
	for _, s := range fit {
		if s.Random {
			pool = append(pool, s)
		}
	}
	if len(pool) == 0 {
		return fit[0], true
	}
	key := e.Platform + "|" + e.Kind
	if len(pool) > 1 {
		for i, s := range pool {
			if s.ID == a.last[key] {
				pool = append(pool[:i], pool[i+1:]...)
				break
			}
		}
	}
	s := pool[rand.Intn(len(pool))]
	a.last[key] = s.ID
	return s, true
}

// allow is the speed limit: a short burst, then about one alert every 1.5 seconds per platform.
func (a *alerts) allow(platform string) bool {
	now := a.now()
	b := a.buckets[platform]
	if b == nil {
		b = &bucket{tokens: rateBurst, last: now}
		a.buckets[platform] = b
	}
	b.tokens = math.Min(rateBurst, b.tokens+float64(now.Sub(b.last))/float64(rateEvery))
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// firstTime is false for an event that was already handled (platforms may send the same event again).
func (a *alerts) firstTime(e alertEvent) bool {
	if e.ID == "" {
		return true
	}
	now := a.now()
	key := e.Platform + "|" + e.ID
	if t, ok := a.seen[key]; ok && now.Sub(t) < seenKeep {
		return false
	}
	if len(a.seen) >= seenMax {
		for k, t := range a.seen {
			if now.Sub(t) >= seenKeep {
				delete(a.seen, k)
			}
		}
		if len(a.seen) >= seenMax { // still full: drop the oldest quarter
			type kt struct {
				k string
				t time.Time
			}
			var all []kt
			for k, t := range a.seen {
				all = append(all, kt{k, t})
			}
			sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
			for _, x := range all[:len(all)/4] {
				delete(a.seen, x.k)
			}
		}
	}
	a.seen[key] = now
	return true
}

// deliver sends a finished instruction to the platform's address and to the global address.
func (a *alerts) deliver(platform string, ins map[string]interface{}) int {
	a.mu.Lock()
	ids := []string{a.data.IDs[platform], a.data.Global}
	a.mu.Unlock()
	b, err := json.Marshal(ins)
	if err != nil {
		return 0
	}
	line := "event: alert\ndata: " + string(b) + "\n\n"
	n := 0
	for _, id := range ids {
		n += a.hub.broadcast(id, line)
	}
	return n
}

// raid shows the alert for a raid the extension saw in the Rumble chat. It passes the same checks as every
// platform event, and there is at most one a minute.
func (a *alerts) raid(name, id string) (listeners int, why string) {
	a.mu.Lock()
	soon := !a.raidAt.IsZero() && a.now().Sub(a.raidAt) < time.Minute
	a.mu.Unlock()
	if soon {
		return 0, "too fast"
	}
	n, why := a.emit(alertEvent{ID: plainText(id, 80), Platform: "rumble", Kind: "raid", Name: name})
	if why == "" {
		a.mu.Lock()
		a.raidAt = a.now()
		a.mu.Unlock()
	}
	return n, why
}

// expects says whether an event of this kind would show an alert on the address id.
func (a *alerts) expects(id, platform, kind string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lockedLocked(platform) || id != a.data.Global && id != a.data.IDs[platform] {
		return false
	}
	for _, s := range a.data.Styles {
		if s.Enabled && s.Platform == platform && kindGroup(s.Event) == kindGroup(kind) {
			return true
		}
	}
	return false
}

// expectsAlert also needs the platform to be connected: without it no event arrives.
func (r *relay) expectsAlert(id, platform, kind string) bool {
	if r.alerts == nil || !r.alerts.expects(id, platform, kind) {
		return false
	}
	return r.conns == nil || r.conns.states()[platform].State == "ok"
}

// emit handles an event from a platform connection. The result says what happened (for the log).
func (a *alerts) emit(e alertEvent) (listeners int, why string) {
	if !validAlertKind(e.Platform, e.Kind) {
		return 0, "unknown event"
	}
	e = cleanEvent(e)
	a.mu.Lock()
	if a.lockedLocked(e.Platform) {
		// The platform's switch in the panel is off: nothing from it is shown in OBS.
		// The event is not remembered, so it counts normally once the platform is unlocked.
		a.mu.Unlock()
		return 0, "locked"
	}
	first := a.firstTime(e)
	ok := first && a.allow(e.Platform)
	if ok {
		e = a.chatNameLocked(e)
	}
	a.mu.Unlock()
	if !first {
		return 0, "repeat"
	}
	if !ok {
		return 0, "too fast"
	}
	s, found := a.pick(e)
	if !found {
		return 0, "no style"
	}
	return a.deliver(e.Platform, instruction(s, e, a.mediaOK)), ""
}

// testStyle plays one style with sample data (the "Test" button).
func (a *alerts) testStyle(id string) (int, error) {
	s, ok := a.style(id)
	if !ok {
		return 0, errors.New("This style does not exist.")
	}
	return a.deliver(s.Platform, instruction(s, sampleEvent(s.Platform, s.Event), a.mediaOK)), nil
}

// testDraft plays a style as it is being edited, saved or not, after the same checks a save would make.
func (a *alerts) testDraft(s alertStyle) (int, error) {
	c, err := sanitizeStyle(s, a.mediaOK)
	if err != nil {
		return 0, err
	}
	return a.deliver(c.Platform, instruction(c, sampleEvent(c.Platform, c.Event), a.mediaOK)), nil
}

// testEvent plays whichever style fits a sample event of a platform (used by the signed test call).
func (a *alerts) testEvent(platform, kind string) (int, error) {
	if !validAlertKind(platform, kind) {
		return 0, errors.New("This event does not exist for this platform.")
	}
	e := sampleEvent(platform, kind)
	a.mu.Lock()
	ok := a.allow(platform)
	a.mu.Unlock()
	if !ok {
		return 0, errors.New("Too many alerts at once. Try again in a moment.")
	}
	s, found := a.pick(e)
	if !found {
		return 0, errors.New("There is no style for this event yet.")
	}
	return a.deliver(platform, instruction(s, e, a.mediaOK)), nil
}

// exportData is what a backup keeps of the alerts: the styles, the OBS addresses and the lock state.
func (a *alerts) exportData() alertData { return a.snapshot() }

// importData replaces the alerts with the ones from a backup. Every style goes through the checks again; a media
// file that is not in the library yet is accepted (the media may be restored from another zip).
func (a *alerts) importData(b []byte) error {
	var d alertData
	if err := json.Unmarshal(b, &d); err != nil {
		return errors.New("the alert settings in the backup are not valid")
	}
	if !idRe.MatchString(d.Global) {
		return errors.New("the alert settings in the backup are not valid")
	}
	for p := range alertPlatformKinds {
		if !idRe.MatchString(d.IDs[p]) {
			return errors.New("the alert settings in the backup are not valid")
		}
	}
	if len(d.Styles) > maxStyles {
		return errors.New("the backup has too many alert styles")
	}
	var keep []alertStyle
	for _, s := range d.Styles {
		c, err := sanitizeStyle(s, func(string) bool { return true })
		if err != nil || !reStyleID.MatchString(s.ID) {
			continue
		}
		c.ID = s.ID
		keep = append(keep, c)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.data.Global, a.data.Taken = d.Global, true
	a.data.IDs = map[string]string{}
	for p := range alertPlatformKinds {
		a.data.IDs[p] = d.IDs[p]
	}
	a.data.Locked = map[string]bool{}
	for p := range alertPlatformKinds {
		if v, ok := d.Locked[p]; ok {
			a.data.Locked[p] = v
		}
	}
	a.data.Styles = keep
	a.saveLocked()
	return nil
}
