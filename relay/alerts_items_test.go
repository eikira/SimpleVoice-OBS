// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// A style saved by 1.2.5 (one picture, text and sound in fields of the style) must come out as items that draw the same.
func TestOldStyleBecomesItems(t *testing.T) {
	old := `{"id":"abcdef012345","platform":"rumble","event":"tip","name":"Big","enabled":true,"min":20,"max":0,
	"media":"party.webm","mx":25,"my":22.2,"mw":50,"mh":50,"fit":"contain","sound":"ding.m4a","volume":70,"duration":8000,"endWithMedia":true,
	"text":"{name} FOR {amount}! {message}","tx":10,"ty":72,"tw":80,"th":18,"font":"Georgia","size":48,"weight":800,"italic":true,
	"color":"#ff0000","hl":"#00ff00","align":"left","outline":5,"outlineColor":"#0000ff","shadow":true,
	"boxColor":"#123456","boxOpacity":40,"boxRadius":20,"boxPad":8,"borderStyle":"animated","borderW":9,"borderColors":["#aaaaaa","#bbbbbb"],"borderSpeed":6,
	"animIn":"zoom","animOut":"fade","animMs":700}`
	var s alertStyle
	if err := json.Unmarshal([]byte(old), &s); err != nil {
		t.Fatal(err)
	}
	c, err := sanitizeStyle(s, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != 3 || c.Items[0].Type != "text" || c.Items[1].Type != "media" || c.Items[2].Type != "sound" {
		t.Fatalf("items: %+v", c.Items)
	}
	x, m, a := c.Items[0], c.Items[1], c.Items[2]
	if x.Name != "Text 001" || m.Name != "Media 001" || a.Name != "Sound 001" {
		t.Fatal("names")
	}
	if x.Text != "{name} FOR {amount}! {message}" || x.Y != 72 || x.Font != "Georgia" || x.Size != 48 || x.Weight != 800 || !x.Italic || x.Color != "#ff0000" || x.Align != "left" || x.Outline != 5 {
		t.Fatalf("text: %+v", x)
	}
	if x.Box.Style != "one" || x.Box.Colors[0] != "#123456" || x.Box.Opacity != 40 || x.Box.Radius != 20 || x.Box.Pad != 8 {
		t.Fatalf("box: %+v", x.Box)
	}
	if x.Border.Style != "animated" || x.Border.W != 9 || len(x.Border.Colors) != 2 || x.Border.Speed != 6 {
		t.Fatalf("border: %+v", x.Border)
	}
	if m.File != "party.webm" || m.Y != 22.2 || m.W != 50 || m.Volume != 70 || m.Border.Style != "none" || m.Glow.On || a.File != "ding.m4a" || a.Volume != 70 {
		t.Fatalf("media and sound: %+v %+v", m, a)
	}
	// saved again, nothing of the old fields is left, and reading it back changes nothing
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), `"boxColor"`) || strings.Contains(string(b), `"mx"`) {
		t.Fatalf("old fields written: %s", b)
	}
	var again alertStyle
	json.Unmarshal(b, &again)
	d, _ := sanitizeStyle(again, func(string) bool { return true })
	if b2, _ := json.Marshal(d); string(b2) != string(b) {
		t.Fatalf("not stable:\n%s\n%s", b, b2)
	}
}

func TestItemNamesTakeTheLowestFreeNumber(t *testing.T) {
	items := []alertItem{{Type: "text", Name: "Text 001"}, {Type: "text", Name: "Text 003"}, {Type: "text"}, {Type: "text"}, {Type: "media"}}
	out, err := sanitizeItems(items, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if out[2].Name != "Text 002" || out[3].Name != "Text 004" || out[4].Name != "Media 001" {
		t.Fatalf("%q %q %q", out[2].Name, out[3].Name, out[4].Name)
	}
	if _, err := sanitizeItems(make([]alertItem, maxItems+1), nil); err == nil {
		t.Fatal("too many items")
	}
}

// The first in the list is in front, so it is drawn last.
func TestInstructionDrawsBackToFront(t *testing.T) {
	s := defaultStyle("twitch", "follow")
	m := newItem("media")
	m.ID, m.File = "m1", "a.webm"
	s.Items = append(s.Items, m)
	ins := instruction(s, sampleEvent("twitch", "follow"), func(string) bool { return true })
	items := ins["items"].([]map[string]interface{})
	if len(items) != 2 || items[0]["type"] != "media" || items[1]["type"] != "text" {
		t.Fatalf("%v", items)
	}
}

func TestRandomizer(t *testing.T) {
	a, _, _ := newTestAlerts(t)
	mk := func(name string, min float64, random bool) {
		s := defaultStyle("rumble", "tip")
		s.Name, s.Min, s.Random = name, min, random
		if _, err := a.saveStyle(s); err != nil {
			t.Fatal(err)
		}
	}
	mk("plain", 0, false)
	mk("r1", 0, true)
	mk("r2", 0, true)
	mk("r3", 0, true)
	mk("big", 20, false)
	mk("bigR1", 20, true)
	seen, last := map[string]int{}, ""
	for i := 0; i < 300; i++ {
		s, ok := a.pick(alertEvent{Platform: "rumble", Kind: "tip", Amount: 2})
		if !ok || s.Name == last {
			t.Fatalf("%v %q twice", ok, s.Name)
		}
		last = s.Name
		seen[s.Name]++
	}
	if len(seen) != 3 || seen["r1"] == 0 || seen["r2"] == 0 || seen["r3"] == 0 {
		t.Fatalf("%v", seen)
	}
	// the range comes first
	if s, _ := a.pick(alertEvent{Platform: "rumble", Kind: "tip", Amount: 25}); s.Name != "bigR1" {
		t.Fatalf("%q", s.Name)
	}
}

func TestChatNameGoesOnTheAlert(t *testing.T) {
	a, h, _ := newTestAlerts(t)
	a.saveStyle(defaultStyle("rumble", "tip"))
	a.setLocked("rumble", false)
	c := listen(h, a.snapshot().IDs["rumble"])
	if a.noteChat("sub", "x", "", 1) || a.noteChat("tip", "", "hi", 1) || a.noteChat("tip", "x", "hi", 0) {
		t.Fatal("bad notes accepted")
	}
	// the chat shows emotes as pictures and may write codes; emoji and punctuation do not count
	a.noteChat("tip", "The Channel", "Buy razor! :r+smile:", 2)
	a.noteChat("tip", "Other", "something else", 2)
	a.emit(alertEvent{Platform: "rumble", Kind: "tip", Name: "TheUser", Amount: 2, Message: "Buy razor. \U0001F33C", ID: "1"})
	if line := <-c.ch; !strings.Contains(line, "The Channel") || strings.Contains(line, "TheUser") {
		t.Fatal(line)
	}
	// used once: the same rant again keeps the API's name
	a.emit(alertEvent{Platform: "rumble", Kind: "tip", Name: "TheUser", Amount: 2, Message: "Buy razor", ID: "2"})
	if line := <-c.ch; !strings.Contains(line, "TheUser") {
		t.Fatal(line)
	}
	// another amount does not match
	a.emit(alertEvent{Platform: "rumble", Kind: "tip", Name: "Second", Amount: 3, Message: "something else", ID: "3"})
	if line := <-c.ch; !strings.Contains(line, "Second") {
		t.Fatal(line)
	}
}

func TestHowOftenAnAlertPlays(t *testing.T) {
	s := defaultStyle("rumble", "gift")
	gift := func(n float64) int { return plays(s, alertEvent{Kind: "gift", Amount: n}) }
	if gift(100) != 1 {
		t.Fatal("off: once")
	}
	s.PerGift = true
	for n, want := range map[float64]int{1: 1, 5: 5, 6: 6, 10: 6, 11: 7, 20: 7, 21: 8, 50: 8, 51: 10, 500: 10} {
		if got := gift(n); got != want {
			t.Fatalf("%v gifts: %d, want %d", n, got, want)
		}
	}
	s.PerGift, s.Loop = false, true
	if gift(100) != 2 || plays(s, alertEvent{Kind: "follow"}) != 2 {
		t.Fatal("loop: twice by default")
	}
	ins := instruction(withFiles("rumble", "gift", "a.webm", ""), alertEvent{Kind: "gift", Amount: 3}, func(string) bool { return true })
	if ins["loops"] != 1 || ins["endWithMedia"] != false {
		t.Fatalf("%v", ins)
	}
	x := withFiles("rumble", "gift", "a.webm", "")
	x.PerGift = true
	ins = instruction(x, alertEvent{Kind: "gift", Amount: 3}, func(string) bool { return true })
	if ins["loops"] != 3 || ins["endWithMedia"] != true {
		t.Fatalf("%v", ins)
	}
	// switched off with the eye: not drawn
	x.Items[1].Hidden = true
	if n := len(instruction(x, alertEvent{Kind: "gift", Amount: 3}, func(string) bool { return true })["items"].([]map[string]interface{})); n != 1 {
		t.Fatalf("%d items", n)
	}
}
