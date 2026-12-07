// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Many ffmpeg builds (6.x) cannot read ANIMATED WebP files: they find no picture size. The library writes animated
// WebP itself (from GIF), so the size, frame rate and transparency are read here straight from the file header.

import (
	"encoding/binary"
	"io"
	"os"
)

// webpAnimInfo returns the facts of an animated WebP, ok=false for anything else.
func webpAnimInfo(path string) (info mediaInfo, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return info, false
	}
	defer f.Close()
	var h [12]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[0:4]) != "RIFF" || string(h[8:12]) != "WEBP" {
		return info, false
	}
	var flags byte
	var w, hh int
	frames, totalMs := 0, 0
	for chunks := 0; chunks < 100000; chunks++ {
		var ch [8]byte
		if _, err := io.ReadFull(f, ch[:]); err != nil {
			break
		}
		id, size := string(ch[0:4]), int64(binary.LittleEndian.Uint32(ch[4:8]))
		pad := size & 1
		switch id {
		case "VP8X":
			if size < 10 {
				return info, false
			}
			b := make([]byte, 10)
			if _, err := io.ReadFull(f, b); err != nil {
				return info, false
			}
			flags = b[0]
			w = int(b[4]) | int(b[5])<<8 | int(b[6])<<16 + 1
			hh = int(b[7]) | int(b[8])<<8 | int(b[9])<<16 + 1
			if _, err := f.Seek(size-10+pad, io.SeekCurrent); err != nil {
				return info, false
			}
		case "ANMF":
			b := make([]byte, 16)
			if _, err := io.ReadFull(f, b); err != nil {
				return info, false
			}
			frames++
			totalMs += int(b[12]) | int(b[13])<<8 | int(b[14])<<16
			if _, err := f.Seek(size-16+pad, io.SeekCurrent); err != nil {
				return info, false
			}
		default:
			if _, err := f.Seek(size+pad, io.SeekCurrent); err != nil {
				return info, false
			}
		}
	}
	if flags&0x02 == 0 || w <= 0 || hh <= 0 || frames == 0 {
		return info, false
	}
	fps := 10.0
	if totalMs > 0 {
		fps = float64(frames) * 1000 / float64(totalMs)
	}
	return mediaInfo{Containers: []string{"webp_anim"}, Kind: "anim", VCodec: "webp", W: w, H: hh, FPS: fps, PixFmt: "yuva420p", Alpha: flags&0x10 != 0,
		Duration: float64(totalMs) / 1000}, true
}
