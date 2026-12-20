// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Alerts, part 4: the name seen in the chat. A rant or a gift can be posted under a channel name, and the chat shows
// it before the Live Stream API lists it. The extension tells the relay what it saw (POST /v1/alerts/chatname,
// signed); when the API's event arrives, the alert takes that name. The API stays the only thing that triggers an
// alert. A rant is recognised by its amount and message, a gift by its number; each chat entry is used once.

import (
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	chatNoteKeep = 15 * time.Minute
	chatNoteMax  = 100
)

type chatNote struct {
	Kind   string  // tip or gift
	Name   string  // as the chat shows it
	Amount float64 // money of a rant, or the number of gifted subs
	Text   string  // the message, reduced to what both sides write the same way
	at     time.Time
}

var reEmoteCode = regexp.MustCompile(`:[^:\s]{1,40}:`)

// matchText drops everything that the chat page and the API may write differently: emote codes, pictures, emoji,
// punctuation, spaces and case.
func matchText(s string) string {
	s = reEmoteCode.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// noteChat remembers one rant or gift of the Rumble chat.
func (a *alerts) noteChat(kind, name, text string, amount float64) bool {
	name = plainText(name, 40)
	if (kind != "tip" && kind != "gift") || name == "" || !(amount > 0) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.chat = append(a.chat, &chatNote{Kind: kind, Name: name, Amount: amount, Text: matchText(plainText(text, 200)), at: a.now()})
	if len(a.chat) > chatNoteMax {
		a.chat = a.chat[len(a.chat)-chatNoteMax:]
	}
	return true
}

// peekName is the event with the name seen in the chat, without using up the chat entry (the alert still needs it).
func (a *alerts) peekName(e alertEvent) alertEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	keep := append([]*chatNote(nil), a.chat...)
	e = a.chatNameLocked(e)
	a.chat = keep
	return e
}

// chatNameLocked gives a Rumble rant or gift the name seen in the chat, if one fits. Call with a.mu held.
func (a *alerts) chatNameLocked(e alertEvent) alertEvent {
	if e.Platform != "rumble" || (e.Kind != "tip" && e.Kind != "gift") {
		return e
	}
	now, text := a.now(), matchText(e.Message)
	for i, n := range a.chat { // the oldest first: two like rants are taken in the order they came
		if n.Kind != e.Kind || now.Sub(n.at) > chatNoteKeep || math.Abs(n.Amount-e.Amount) > 0.005 || e.Kind == "tip" && n.Text != text {
			continue
		}
		e.Name = n.Name
		a.chat = append(a.chat[:i], a.chat[i+1:]...)
		return e
	}
	return e
}
