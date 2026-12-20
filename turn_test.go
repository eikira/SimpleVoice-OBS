// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

func TestTheVoiceWaitsOnlyWhenAnAlertWillCome(t *testing.T) {
	a, h, _ := newTestAlerts(t)
	r := &relay{hub: h, alerts: a}
	snap := a.snapshot()
	id := snap.Global
	a.mu.Lock()
	a.data.Locked["rumble"] = false
	s := defaultStyle("rumble", "gift")
	s.ID, s.Enabled = "g1", true
	a.data.Styles = []alertStyle{s}
	a.mu.Unlock()
	if !r.expectsAlert(id, "rumble", "gift") {
		t.Fatal("a style for gifts: the voice waits")
	}
	if r.expectsAlert(id, "rumble", "tip") || r.expectsAlert("someoneelse123", "rumble", "gift") {
		t.Fatal("no style for tips, or an address that gets no alerts: no waiting")
	}
	a.mu.Lock()
	a.data.Locked["rumble"] = true
	a.mu.Unlock()
	if r.expectsAlert(id, "rumble", "gift") {
		t.Fatal("a locked platform shows no alert")
	}
}

func TestAStyleCanStartTheVoiceWithItsAlert(t *testing.T) {
	s := defaultStyle("rumble", "gift")
	s.ID, s.VoiceWith = "0123456789ab", true
	c, err := sanitizeStyle(s, func(string) bool { return true })
	if err != nil || !c.VoiceWith {
		t.Fatalf("saved: %v %v", c.VoiceWith, err)
	}
	e := alertEvent{Platform: "rumble", Kind: "gift", Name: "Rich", Amount: 5}
	if instruction(c, e, func(string) bool { return false })["voiceWith"] != true {
		t.Fatal("the OBS page is not told")
	}
}

func TestTheVoiceLineCarriesItsTurn(t *testing.T) {
	p := validate(map[string]interface{}{"text": "hi", "voice": "v", "turn": map[string]interface{}{"kind": "gift", "name": "Rich", "amount": 5.0, "order": "before"}})
	if p == nil || p.Turn == nil || p.Turn.Kind != "gift" || p.Turn.Name != "Rich" || p.Turn.Amount != 5 || p.Turn.Order != "before" {
		t.Fatalf("turn: %+v", p)
	}
	p = validate(map[string]interface{}{"text": "hi", "voice": "v", "turn": map[string]interface{}{"kind": "tip", "order": "nonsense"}})
	if p == nil || p.Turn == nil || p.Turn.Order != "after" {
		t.Fatal("after is the default")
	}
	ins := instruction(defaultStyle("rumble", "gift"), alertEvent{Platform: "rumble", Kind: "gift", Name: "Rich", Amount: 5}, func(string) bool { return false })
	if ins["who"] != "Rich" || ins["amount"] != 5.0 {
		t.Fatalf("the alert says whose it is: %v %v", ins["who"], ins["amount"])
	}
}
