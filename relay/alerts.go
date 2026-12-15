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
	"rumble":  {"follow", "sub", "gift", "tip"},
	"youtube": {"sub", "gift", "tip"},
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
	Min      float64 `json:"min"` // the style is used from this amount (money, gifted subs, raid viewers)
	Max      float64 `json:"max"` // up to this amount; 0 = no upper limit

	Media        string  `json:"media"` // a file name of the media library, "" = none
	MX           float64 `json:"mx"`    // where the media is on the 16:9 stage, in percent
	MY           float64 `json:"my"`
	MW           float64 `json:"mw"`
	MH           float64 `json:"mh"`
	Fit          string  `json:"fit"` // contain, cover or fill
	Sound        string  `json:"sound"`
	Volume       int     `json:"volume"`
	Duration     int     `json:"duration"` // milliseconds
	EndWithMedia bool    `json:"endWithMedia"`

	Text         string  `json:"text"` // with {name}, {amount} and {message}
	TX           float64 `json:"tx"`
	TY           float64 `json:"ty"`
	TW           float64 `json:"tw"`
	TH           float64 `json:"th"`
	Font         string  `json:"font"`
	Size         int     `json:"size"`
	Weight       int     `json:"weight"`
	Italic       bool    `json:"italic"`
	Color        string  `json:"color"`
	HL           string  `json:"hl"` // color of the filled-in parts ({name} and so on)
	Align        string  `json:"align"`
	Outline      int     `json:"outline"`
	OutlineColor string  `json:"outlineColor"`
	Shadow       bool    `json:"shadow"`

	BoxColor   string `json:"boxColor"`
	BoxOpacity int    `json:"boxOpacity"`
	BoxRadius  int    `json:"boxRadius"`
	BoxPad     int    `json:"boxPad"`

	BorderStyle  string   `json:"borderStyle"` // none, solid, multi, animated
	BorderW      int      `json:"borderW"`
	BorderColors []string `json:"borderColors"`
	BorderSpeed  float64  `json:"borderSpeed"`

	AnimIn  string `json:"animIn"`
	AnimOut string `json:"animOut"`
	AnimMs  int    `json:"animMs"`
}

// defaultText is what a new style says for each event.
var defaultText = map[string]string{
	"follow": "{name} just followed!",
	"sub":    "{name} subscribed!",
	"gift":   "{name} gifted {amount} subs!",
	"tip":    "{name} sent {amount}! {message}",
	"raid":   "{name} is raiding with {amount} viewers!",
}

var eventLabels = map[string]string{"follow": "Follow", "sub": "Subscription", "gift": "Gifted subscriptions", "tip": "Tip", "raid": "Raid"}

// platformLabels are the names a platform itself uses for an event kind.
var platformLabels = map[string]map[string]string{
	"rumble":  {"tip": "Rant"},
	"youtube": {"sub": "New member", "gift": "Gifted memberships", "tip": "Super Chat"},
	"twitch":  {"follow": "New follower", "tip": "Cheer (bits)"},
	"kick":    {"tip": "Kicks"},
}

func eventLabel(platform, kind string) string {
	if l, ok := platformLabels[platform][kind]; ok {
		return l
	}
	return eventLabels[kind]
}

func defaultStyle(platform, event string) alertStyle {
	return alertStyle{
		Platform: platform, Event: event, Name: eventLabel(platform, event), Enabled: true,
		MX: 30, MY: 5, MW: 40, MH: 60, Fit: "contain", Volume: 80, Duration: 6000,
		Text: defaultText[event], TX: 10, TY: 72, TW: 80, TH: 18,
		Font: "Arial", Size: 64, Weight: 700, Color: "#ffffff", HL: "#5cb3ff", Align: "center", Outline: 3, OutlineColor: "#000000", Shadow: true,
		BoxColor: "#000000", BoxOpacity: 0, BoxRadius: 16, BoxPad: 12,
		BorderStyle: "none", BorderW: 6, BorderColors: []string{"#5cb3ff", "#ff5c8a", "#ffd25c"}, BorderSpeed: 4,
		AnimIn: "fade", AnimOut: "fade", AnimMs: 500,
	}
}

var (
	reColor   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	reFont    = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,60}$`)
	reHolder  = regexp.MustCompile(`\{(name|amount|message)\}`)
	reCur     = regexp.MustCompile(`^[A-Za-z]{1,10}$`)
	reStyleID = regexp.MustCompile(`^[0-9a-f]{12}$`)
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
	d := defaultStyle(s.Platform, s.Event)
	out := s
	out.Name = plainText(s.Name, 60)
	if out.Name == "" {
		out.Name = eventLabel(s.Platform, s.Event)
	}
	out.Min = clampF(s.Min, 0, 1e7)
	out.Max = clampF(s.Max, 0, 1e7)
	if out.Max != 0 && out.Max < out.Min {
		return s, errors.New("The highest amount is lower than the lowest amount.")
	}
	for _, f := range []struct {
		name string
		v    *string
	}{{"media", &out.Media}, {"sound", &out.Sound}} {
		*f.v = strings.TrimSpace(*f.v)
		if *f.v == "" {
			continue
		}
		if *f.v != filepath.Base(*f.v) || strings.HasPrefix(*f.v, ".") || !mediaOK(*f.v) {
			return s, fmt.Errorf("The %s file \"%s\" is not in the media manager.", f.name, plainText(*f.v, 60))
		}
	}
	if out.Sound != "" && !audioExts[strings.ToLower(filepath.Ext(out.Sound))] {
		return s, errors.New("The sound must be an audio file.")
	}
	// the media may reach far out of the picture: a tall picture made as wide as the screen is more than 300% high
	out.MX, out.MY = clampF(s.MX, -600, 600), clampF(s.MY, -600, 600)
	out.MW, out.MH = clampF(s.MW, 1, 600), clampF(s.MH, 1, 600)
	out.Fit = oneOf(s.Fit, "contain", "cover", "fill")
	out.Volume = clampI(s.Volume, 0, 100)
	out.Duration = clampI(s.Duration, 1000, 60000)
	out.Text = plainText(s.Text, 200)
	out.TX, out.TY = clampF(s.TX, -50, 150), clampF(s.TY, -50, 150)
	out.TW, out.TH = clampF(s.TW, 1, 200), clampF(s.TH, 1, 200)
	if reFont.MatchString(s.Font) {
		out.Font = s.Font
	} else {
		out.Font = d.Font
	}
	out.Size = clampI(s.Size, 8, 400)
	out.Weight = clampI(s.Weight/100*100, 400, 900)
	out.Color = goodColor(s.Color, d.Color)
	out.HL = goodColor(s.HL, d.HL)
	out.Align = oneOf(s.Align, "center", "left", "right")
	out.Outline = clampI(s.Outline, 0, 30)
	out.OutlineColor = goodColor(s.OutlineColor, d.OutlineColor)
	out.BoxColor = goodColor(s.BoxColor, d.BoxColor)
	out.BoxOpacity = clampI(s.BoxOpacity, 0, 100)
	out.BoxRadius = clampI(s.BoxRadius, 0, 200)
	out.BoxPad = clampI(s.BoxPad, 0, 200)
	out.BorderStyle = oneOf(s.BorderStyle, "none", "solid", "multi", "animated")
	out.BorderW = clampI(s.BorderW, 0, 40)
	out.BorderColors = nil
	for _, c := range s.BorderColors {
		if len(out.BorderColors) < 4 && reColor.MatchString(c) {
			out.BorderColors = append(out.BorderColors, strings.ToLower(c))
		}
	}
	if len(out.BorderColors) == 0 {
		out.BorderColors = d.BorderColors[:1]
	}
	out.BorderSpeed = clampF(s.BorderSpeed, 0.5, 30)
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
	if e.Kind == "tip" && e.Currency != "" {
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
	ins := map[string]interface{}{"v": 1, "platform": e.Platform, "kind": e.Kind, "dur": s.Duration, "endWithMedia": s.EndWithMedia, "volume": s.Volume,
		"box":    map[string]interface{}{"color": s.BoxColor, "opacity": s.BoxOpacity, "radius": s.BoxRadius, "pad": s.BoxPad},
		"border": map[string]interface{}{"style": s.BorderStyle, "w": s.BorderW, "colors": s.BorderColors, "speed": s.BorderSpeed},
		"anim":   map[string]interface{}{"in": s.AnimIn, "out": s.AnimOut, "ms": s.AnimMs}}
	if s.Media != "" && hasMedia(s.Media) {
		ins["media"] = map[string]interface{}{"name": s.Media, "type": mediaKindOf(s.Media), "x": s.MX, "y": s.MY, "w": s.MW, "h": s.MH, "fit": s.Fit}
	} else {
		ins["endWithMedia"] = false
	}
	if s.Sound != "" && hasMedia(s.Sound) {
		ins["sound"] = map[string]interface{}{"name": s.Sound}
	}
	if parts := fillText(s.Text, e); len(parts) > 0 {
		ins["text"] = map[string]interface{}{"parts": parts, "x": s.TX, "y": s.TY, "w": s.TW, "h": s.TH, "font": s.Font, "size": s.Size, "weight": s.Weight,
			"italic": s.Italic, "color": s.Color, "hl": s.HL, "align": s.Align, "outline": s.Outline, "outlineColor": s.OutlineColor, "shadow": s.Shadow}
	}
	return ins
}

// sampleEvent is what the editor's preview and the test button show.
func sampleEvent(platform, kind string) alertEvent {
	e := alertEvent{Platform: platform, Kind: kind, Name: "ViewerName", Test: true}
	switch kind {
	case "tip":
		e.Amount, e.Currency, e.Message = 5, "USD", "Great stream, keep it up!"
		switch platform {
		case "twitch":
			e.Amount, e.Currency = 500, "bits"
		case "kick":
			e.Amount, e.Currency = 100, "kicks"
		}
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
	a := &alerts{path: path, hub: h, mediaOK: mediaOK, seen: map[string]time.Time{}, buckets: map[string]*bucket{}, now: time.Now}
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
		if s.Media == media || s.Sound == media {
			out = append(out, strings.ToUpper(s.Platform[:1])+s.Platform[1:]+": "+s.Name)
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
		if a.data.Styles[i].Media == old {
			a.data.Styles[i].Media, changed = now, true
		}
		if a.data.Styles[i].Sound == old {
			a.data.Styles[i].Sound, changed = now, true
		}
	}
	if changed {
		a.saveLocked()
	}
}

// pick chooses the style for an event: enabled, same platform and event, the amount in range; of several, the one
// with the highest lowest-amount (the most specific).
func (a *alerts) pick(e alertEvent) (alertStyle, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var best alertStyle
	found := false
	for _, s := range a.data.Styles {
		if !s.Enabled || s.Platform != e.Platform || s.Event != e.Kind || e.Amount < s.Min || (s.Max > 0 && e.Amount > s.Max) {
			continue
		}
		if !found || s.Min > best.Min {
			best, found = s, true
		}
	}
	return best, found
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
