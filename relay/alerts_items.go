// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Alerts, part 3: the items of a style. A style holds any number of pictures or videos, texts and sounds, in the
// order of the editor's "Layers" list: the first item is in front. Styles saved before 1.3.0 had exactly one of
// each in fields of the style itself; migrateStyle turns those into items, so they look as they did.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	maxItems     = 24
	maxTextLines = 10
	maxTextRunes = 400
	maxInto      = 20
	maxPlays     = 50
	maxGiftSteps = 12
)

// giftStep says how often a gift alert plays for From to To gifts (To 0 = no upper limit). Plays 0 = as often as
// there were gifts.
type giftStep struct {
	From  int `json:"from"`
	To    int `json:"to"`
	Plays int `json:"plays"`
}

func defaultGiftSteps() []giftStep {
	return []giftStep{{1, 5, 0}, {6, 10, 6}, {11, 20, 7}, {21, 50, 8}, {51, 0, 10}}
}

func goodGiftSteps(in []giftStep) []giftStep {
	if len(in) == 0 {
		return defaultGiftSteps()
	}
	var out []giftStep
	for i := 0; i < len(in) && i < maxGiftSteps; i++ {
		s := giftStep{From: clampI(in[i].From, 1, 1000000), To: clampI(in[i].To, 0, 1000000), Plays: clampI(in[i].Plays, 0, maxPlays)}
		if s.To != 0 && s.To < s.From {
			s.To = s.From
		}
		out = append(out, s)
	}
	return out
}

// plays is how often the videos and sounds of an alert play.
func plays(s alertStyle, e alertEvent) int {
	if s.PerGift && e.Kind == "gift" {
		n := int(e.Amount)
		for _, x := range s.GiftSteps {
			if n >= x.From && (x.To == 0 || n <= x.To) {
				if x.Plays == 0 {
					return clampI(n, 1, maxPlays)
				}
				return x.Plays
			}
		}
		return 1
	}
	if s.Loop {
		return clampI(s.Loops, 1, maxPlays)
	}
	return 1
}

var alertShapes = []string{"rect", "circle", "oval", "squircle", "capsule", "triangle", "diamond", "pentagon", "hexagon", "octagon",
	"parallelogram", "cut", "star", "burst", "heart", "shield", "bubble", "cloud", "blob", "ticket"}

var moveDirs = []string{"lr", "rl", "tb", "bt", "cw", "ccw"}

var fadeCurves = []string{"smooth", "linear", "easein", "easeout", "none"}

// boxFill is the fill behind a text.
type boxFill struct {
	Style   string   `json:"style"` // none, one, several, moving
	Colors  []string `json:"colors"`
	Opacity int      `json:"opacity"`
	Radius  int      `json:"radius"`
	Pad     int      `json:"pad"`
	Speed   float64  `json:"speed"` // seconds for one round
	Dir     string   `json:"dir"`
}

// edgeFx is the border around a text box or a picture: only its own width is colored.
type edgeFx struct {
	Style  string   `json:"style"` // none, one, several, animated
	W      int      `json:"w"`
	Colors []string `json:"colors"`
	Speed  float64  `json:"speed"`
	Dir    string   `json:"dir"`
}

// glowFx is the light around a text box or a picture.
type glowFx struct {
	On       bool     `json:"on"`
	W        int      `json:"w"`
	Strength int      `json:"strength"`
	Colors   []string `json:"colors"`
	Pulse    bool     `json:"pulse"`
	Move     bool     `json:"move"` // several colors travel (speed and direction)
	Speed    float64  `json:"speed"`
	Dir      string   `json:"dir"`
}

type alertItem struct {
	ID   string `json:"id"`
	Type string `json:"type"` // media, text, sound
	Name string `json:"name"` // the label in the Layers list

	// where it is, in percent of the 16:9 stage (media and text)
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`

	File   string `json:"file,omitempty"` // media and sound: a file of the media library
	Volume int    `json:"volume"`         // media (a video) and sound

	Fit       string `json:"fit,omitempty"` // contain, cover, fill
	Shape     string `json:"shape,omitempty"`
	Round     int    `json:"round"` // rounded corners of the rectangle shape
	KeepShape bool   `json:"keepShape"`
	Into      int    `json:"into"` // how far border and glow reach into the picture, 0 to 20 pixels
	Fade      string `json:"fade,omitempty"`

	Text         string `json:"text,omitempty"` // with {name}, {amount}, {message}; may have several lines
	Font         string `json:"font,omitempty"`
	Size         int    `json:"size"`
	Weight       int    `json:"weight"`
	Italic       bool   `json:"italic"`
	Color        string `json:"color,omitempty"`
	HL           string `json:"hl,omitempty"`
	Align        string `json:"align,omitempty"`
	Outline      int    `json:"outline"`
	OutlineColor string `json:"outlineColor,omitempty"`
	Shadow       bool   `json:"shadow"`

	Box       boxFill `json:"box"`
	Border    edgeFx  `json:"border"`
	Glow      glowFx  `json:"glow"`
	GlowFirst bool    `json:"glowFirst"` // border and glow both start at the edge; true: the glow lies on top
	Hidden    bool    `json:"hidden"`    // switched off with the eye in the Layers list: kept, but not shown or played
}

var typeLabel = map[string]string{"media": "Media", "text": "Text", "sound": "Sound"}

// newItem is an item of one type with every setting at its default.
func newItem(typ string) alertItem {
	it := alertItem{Type: typ, Volume: 80, Fit: "contain", Shape: "rect", Fade: "smooth",
		Box:    boxFill{Style: "none", Colors: []string{"#000000"}, Opacity: 70, Radius: 16, Pad: 12, Speed: 4, Dir: "lr"},
		Border: edgeFx{Style: "none", W: 6, Colors: []string{"#5cb3ff", "#ff5c8a", "#ffd25c"}, Speed: 4, Dir: "cw"},
		Glow:   glowFx{W: 30, Strength: 60, Colors: []string{"#5cb3ff"}, Speed: 4, Dir: "cw"}}
	switch typ {
	case "media":
		it.X, it.Y, it.W, it.H = 30, 5, 40, 60
	case "text":
		it.X, it.Y, it.W, it.H = 10, 72, 80, 18
		it.Font, it.Size, it.Weight, it.Color, it.HL, it.Align = "Arial", 64, 700, "#ffffff", "#5cb3ff", "center"
		it.Outline, it.OutlineColor, it.Shadow = 3, "#000000", true
	}
	return it
}

// cleanLines is plainText for the streamer's own template: the line breaks stay.
func cleanLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n")
	if len(lines) > maxTextLines {
		lines = lines[:maxTextLines]
	}
	left := maxTextRunes
	for i := range lines {
		if left <= 0 {
			lines = lines[:i]
			break
		}
		lines[i] = plainText(lines[i], left)
		left -= len([]rune(lines[i]))
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func goodColors(in []string, def []string) []string {
	var out []string
	for _, c := range in {
		if len(out) < 4 && reColor.MatchString(c) {
			out = append(out, strings.ToLower(c))
		}
	}
	if len(out) == 0 {
		out = append(out, def[0])
	}
	return out
}

func sanitizeItem(it alertItem, mediaOK func(string) bool) (alertItem, error) {
	if typeLabel[it.Type] == "" {
		return it, errors.New("Unknown item in the style.")
	}
	d := newItem(it.Type)
	out := it
	out.Name = plainText(it.Name, 40)
	out.Volume = clampI(it.Volume, 0, 100)
	out.File = strings.TrimSpace(it.File)
	if it.Type == "text" {
		out.File = ""
	}
	if out.File != "" {
		if out.File != filepath.Base(out.File) || strings.HasPrefix(out.File, ".") || !mediaOK(out.File) {
			return it, fmt.Errorf("The %s file \"%s\" is not in the media manager.", strings.ToLower(typeLabel[it.Type]), plainText(out.File, 60))
		}
		isAudio := audioExts[strings.ToLower(filepath.Ext(out.File))]
		if it.Type == "sound" && !isAudio {
			return it, errors.New("The sound must be an audio file.")
		}
	}
	switch it.Type {
	case "media": // may reach far out of the picture: a tall picture made as wide as the screen is more than 300% high
		out.X, out.Y = clampF(it.X, -600, 600), clampF(it.Y, -600, 600)
		out.W, out.H = clampF(it.W, 1, 600), clampF(it.H, 1, 600)
	case "text":
		out.X, out.Y = clampF(it.X, -50, 150), clampF(it.Y, -50, 150)
		out.W, out.H = clampF(it.W, 1, 200), clampF(it.H, 1, 200)
	default:
		out.X, out.Y, out.W, out.H = 0, 0, 0, 0
	}
	out.Fit = oneOf(it.Fit, "contain", "cover", "fill")
	out.Shape = oneOf(it.Shape, alertShapes...)
	out.Round = clampI(it.Round, 0, 400)
	out.Into = clampI(it.Into, 0, maxInto)
	out.Fade = oneOf(it.Fade, fadeCurves...)
	out.Text = cleanLines(it.Text)
	if it.Type != "text" {
		out.Text = ""
	}
	if reFont.MatchString(it.Font) {
		out.Font = it.Font
	} else {
		out.Font = d.Font
	}
	out.Size = clampI(it.Size, 8, 400)
	out.Weight = clampI(it.Weight/100*100, 400, 900)
	out.Color = goodColor(it.Color, d.Color)
	out.HL = goodColor(it.HL, d.HL)
	out.Align = oneOf(it.Align, "center", "left", "right")
	out.Outline = clampI(it.Outline, 0, 30)
	out.OutlineColor = goodColor(it.OutlineColor, d.OutlineColor)

	b := &out.Box
	b.Style = oneOf(it.Box.Style, "none", "one", "several", "moving")
	b.Colors = goodColors(it.Box.Colors, d.Box.Colors)
	b.Opacity, b.Radius, b.Pad = clampI(it.Box.Opacity, 0, 100), clampI(it.Box.Radius, 0, 200), clampI(it.Box.Pad, 0, 200)
	b.Speed, b.Dir = clampF(it.Box.Speed, 0.5, 30), oneOf(it.Box.Dir, moveDirs...)

	e := &out.Border
	e.Style = oneOf(it.Border.Style, "none", "one", "several", "animated")
	e.W = clampI(it.Border.W, 0, 80)
	e.Colors = goodColors(it.Border.Colors, d.Border.Colors)
	e.Speed, e.Dir = clampF(it.Border.Speed, 0.5, 30), oneOf(it.Border.Dir, moveDirs...)

	g := &out.Glow
	g.W, g.Strength = clampI(it.Glow.W, 0, 150), clampI(it.Glow.Strength, 0, 100)
	g.Colors = goodColors(it.Glow.Colors, d.Glow.Colors)
	g.Speed, g.Dir = clampF(it.Glow.Speed, 0.5, 30), oneOf(it.Glow.Dir, moveDirs...)
	return out, nil
}

// defaultName gives the lowest free "Media 001", "Text 001", "Sound 001" of a type.
func defaultName(items []alertItem, typ string) string {
	used := map[string]bool{}
	for _, it := range items {
		used[it.Name] = true
	}
	for n := 1; ; n++ {
		name := typeLabel[typ] + " " + strconv.Itoa(1000 + n)[1:]
		if !used[name] {
			return name
		}
	}
}

// sanitizeItems checks every item, gives each an ID and a name, and keeps the order.
func sanitizeItems(items []alertItem, mediaOK func(string) bool) ([]alertItem, error) {
	if len(items) > maxItems {
		return nil, fmt.Errorf("A style can have at most %d items.", maxItems)
	}
	var out []alertItem
	ids := map[string]bool{}
	for _, it := range items {
		c, err := sanitizeItem(it, mediaOK)
		if err != nil {
			return nil, err
		}
		if !reItemID.MatchString(c.ID) || ids[c.ID] {
			c.ID = randomHex(4)
		}
		ids[c.ID] = true
		out = append(out, c)
	}
	for i := range out {
		if out[i].Name == "" {
			out[i].Name = defaultName(out, out[i].Type)
		}
	}
	return out, nil
}

// migrateStyle turns the single picture, text and sound of an older style into items. The text was drawn in front
// of the picture, so it comes first. A style that already has items is left alone.
func migrateStyle(s alertStyle) alertStyle {
	if len(s.Items) == 0 {
		if strings.TrimSpace(s.Text) != "" {
			it := newItem("text")
			it.Name, it.Text = "Text 001", s.Text
			it.X, it.Y, it.W, it.H = s.TX, s.TY, s.TW, s.TH
			it.Font, it.Size, it.Weight, it.Italic = s.Font, s.Size, s.Weight, s.Italic
			it.Color, it.HL, it.Align = s.Color, s.HL, s.Align
			it.Outline, it.OutlineColor, it.Shadow = s.Outline, s.OutlineColor, s.Shadow
			it.Box.Opacity, it.Box.Radius, it.Box.Pad = s.BoxOpacity, s.BoxRadius, s.BoxPad
			it.Box.Colors = []string{s.BoxColor}
			if s.BoxOpacity > 0 {
				it.Box.Style = "one"
			}
			it.Border.Style = map[string]string{"solid": "one", "multi": "several", "animated": "animated"}[s.BorderStyle]
			it.Border.W, it.Border.Colors, it.Border.Speed, it.Border.Dir = s.BorderW, s.BorderColors, s.BorderSpeed, "rl"
			s.Items = append(s.Items, it)
		}
		if strings.TrimSpace(s.Media) != "" {
			it := newItem("media")
			it.Name, it.File, it.Fit, it.Volume = "Media 001", s.Media, s.Fit, s.Volume
			it.X, it.Y, it.W, it.H = s.MX, s.MY, s.MW, s.MH
			s.Items = append(s.Items, it)
		}
		if strings.TrimSpace(s.Sound) != "" {
			it := newItem("sound")
			it.Name, it.File, it.Volume = "Sound 001", s.Sound, s.Volume
			s.Items = append(s.Items, it)
		}
	}
	s.legacyFields = legacyFields{}
	return s
}

// legacyFields are what a style saved before 1.3.0 held. They are only read (and turned into items).
type legacyFields struct {
	Media  string  `json:"media,omitempty"`
	MX     float64 `json:"mx,omitempty"`
	MY     float64 `json:"my,omitempty"`
	MW     float64 `json:"mw,omitempty"`
	MH     float64 `json:"mh,omitempty"`
	Fit    string  `json:"fit,omitempty"`
	Sound  string  `json:"sound,omitempty"`
	Volume int     `json:"volume,omitempty"`

	Text         string  `json:"text,omitempty"`
	TX           float64 `json:"tx,omitempty"`
	TY           float64 `json:"ty,omitempty"`
	TW           float64 `json:"tw,omitempty"`
	TH           float64 `json:"th,omitempty"`
	Font         string  `json:"font,omitempty"`
	Size         int     `json:"size,omitempty"`
	Weight       int     `json:"weight,omitempty"`
	Italic       bool    `json:"italic,omitempty"`
	Color        string  `json:"color,omitempty"`
	HL           string  `json:"hl,omitempty"`
	Align        string  `json:"align,omitempty"`
	Outline      int     `json:"outline,omitempty"`
	OutlineColor string  `json:"outlineColor,omitempty"`
	Shadow       bool    `json:"shadow,omitempty"`

	BoxColor   string `json:"boxColor,omitempty"`
	BoxOpacity int    `json:"boxOpacity,omitempty"`
	BoxRadius  int    `json:"boxRadius,omitempty"`
	BoxPad     int    `json:"boxPad,omitempty"`

	BorderStyle  string   `json:"borderStyle,omitempty"`
	BorderW      int      `json:"borderW,omitempty"`
	BorderColors []string `json:"borderColors,omitempty"`
	BorderSpeed  float64  `json:"borderSpeed,omitempty"`
}

// itemInstructions is what the OBS page draws, back to front. A text is already filled in.
func itemInstructions(items []alertItem, e alertEvent, hasMedia func(string) bool) []map[string]interface{} {
	out := []map[string]interface{}{}
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.Hidden {
			continue
		}
		m := map[string]interface{}{"id": it.ID, "type": it.Type}
		fx := func() {
			m["x"], m["y"], m["w"], m["h"] = it.X, it.Y, it.W, it.H
			m["border"], m["glow"], m["glowFirst"] = it.Border, it.Glow, it.GlowFirst
		}
		switch it.Type {
		case "media":
			if it.File == "" || !hasMedia(it.File) {
				continue
			}
			fx()
			m["name"], m["kind"], m["fit"], m["volume"] = it.File, mediaKindOf(it.File), it.Fit, it.Volume
			m["shape"], m["round"], m["keepShape"], m["into"], m["fade"] = it.Shape, it.Round, it.KeepShape, it.Into, it.Fade
		case "sound":
			if it.File == "" || !hasMedia(it.File) {
				continue
			}
			m["name"], m["volume"] = it.File, it.Volume
		default:
			parts := fillText(it.Text, e)
			if len(parts) == 0 {
				continue
			}
			fx()
			m["parts"], m["box"] = parts, it.Box
			m["font"], m["size"], m["weight"], m["italic"] = it.Font, it.Size, it.Weight, it.Italic
			m["color"], m["hl"], m["align"] = it.Color, it.HL, it.Align
			m["outline"], m["outlineColor"], m["shadow"] = it.Outline, it.OutlineColor, it.Shadow
		}
		out = append(out, m)
	}
	return out
}
