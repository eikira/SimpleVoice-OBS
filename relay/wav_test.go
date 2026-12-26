// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/binary"
	"testing"
)

func TestWAVChunks(t *testing.T) {
	pcm := []byte{1, 0, 2, 0, 3, 0, 4} // an odd byte at the end
	w := buildWAVn(16000, 1, pcm[:6])
	list := append(append(append([]byte{}, w[:12]...), "LIST\x03\x00\x00\x00abc\x00"...), w[12:]...) // an odd chunk before fmt
	for _, b := range [][]byte{w, list} {
		rate, ch, got, err := parseWAVn(b)
		if err != nil || rate != 16000 || ch != 1 || len(got) != 6 {
			t.Fatalf("%v %d %d %d", err, rate, ch, len(got))
		}
	}
	long := append([]byte{}, w...)
	binary.LittleEndian.PutUint32(long[40:], 1<<30) // a streamed file claims more than it holds
	if secs, err := wavSeconds(long); err != nil || secs != 6.0/32000 {
		t.Fatalf("streamed: %v %v", secs, err)
	}
	if _, _, _, err := parseWAVn(append([]byte("RIFF\x00\x00\x00\x00WAVEdata\x02\x00\x00\x00ab"), 0)); err == nil {
		t.Fatal("data before fmt accepted")
	}
	if _, err := wavSeconds([]byte("not a wav at all")); err == nil {
		t.Fatal("not a WAV accepted")
	}
}
