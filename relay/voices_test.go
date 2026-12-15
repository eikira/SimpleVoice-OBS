// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// testWAV makes a silent 16 kHz mono 16 bit WAV of the given length.
func testWAV(secs int) []byte {
	n := 16000 * 2 * secs
	b := make([]byte, 44+n)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n))
	return b
}

// A voice copied in by hand as Name.WAV is listed, so it must also be readable (a case-sensitive file system
// must not look for Name.wav), and a new voice of the same name is refused instead of silently doubled.
func TestUppercaseWavFileIsListedAndReadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Bob.WAV"), testWAV(3), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Bob.txt"), []byte("hello there\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := voiceStore{dir: dir}
	list := s.list()
	if len(list) != 1 || list[0].Name != "Bob" {
		t.Fatalf("list: %+v", list)
	}
	if !list[0].Usable || list[0].Note != "" {
		t.Fatalf("an uppercase .WAV must be usable: %+v", list[0])
	}
	if _, err := os.ReadFile(s.wavPath("Bob")); err != nil {
		t.Fatalf("the path must lead to the real file: %v", err)
	}
	// a voice with a lowercase file keeps the lowercase path
	if err := os.WriteFile(filepath.Join(dir, "Ann.wav"), testWAV(3), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := s.wavPath("Ann"); filepath.Base(p) != "Ann.wav" {
		t.Fatalf("path leads to %s", p)
	}
	// a name that does not exist yet gets the normal new path
	if p := s.wavPath("New"); filepath.Base(p) != "New.wav" {
		t.Fatalf("path leads to %s", p)
	}
}
