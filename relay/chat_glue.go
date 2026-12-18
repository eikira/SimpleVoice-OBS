// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"path/filepath"
)

// The parts of the chat feature (chat.go) that differ between the two relays.

func chatV1JSON(w http.ResponseWriter, status int, v interface{}) { writeJSONNoCORS(w, status, v) }

func chatStylePath() string { return filepath.Join(dataDir(), "chat-styles.json") }

func emojiPath() string { return filepath.Join(dataDir(), "emoji-looks.json") }

func creditsPath() string { return filepath.Join(dataDir(), "credits.json") }
