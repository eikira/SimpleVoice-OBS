// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Media manager, part 1: reading what a file is (from "ffmpeg -i", there is no ffprobe) and deciding what has to
// change so that it plays well in the OBS browser source. The rules, in one place:
//
//	video  : WebM, VP9, at most 1920x1080 (fitted inside, same aspect ratio, even sizes), at most 60 fps,
//	         at most 5 Mbit/s (3 Mbit/s up to 720 lines high, 1.5 Mbit/s up to 480 lines high),
//	         8 bit 4:2:0 (4:2:0 with alpha if the source has alpha)
//	sound in a video: Opus 160 kbit/s, at most 2 channels, at most 48 kHz
//	audio  : M4A (AAC) 192 kbit/s, at most 2 channels, at most 48 kHz
//	picture: WebP quality 95, at most 1920x1080 (fitted inside)
//	GIF    : animated WebP, same frame rate, same size limits
//
// Lower values stay as they are: nothing is enlarged and no bitrate is raised.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxMediaW    = 1920
	maxMediaH    = 1080
	maxMediaFPS  = 60
	maxVideoKbps = 5000
	videoKbps720 = 3000 // for pictures up to 720 lines high
	videoKbps480 = 1500 // for pictures up to 480 lines high
	videoCRF     = 24
	opusKbps     = 160
	aacKbps      = 192
	maxAudioRate = 48000
)

// mediaInfo is what ffmpeg says about a file.
type mediaInfo struct {
	Containers  []string `json:"containers"`
	Duration    float64  `json:"duration"` // seconds, 0 if unknown
	Bitrate     int      `json:"bitrate"`  // kbit/s of the whole file, 0 if unknown
	Kind        string   `json:"kind"`     // video, audio, image, anim
	VCodec      string   `json:"vcodec"`
	W           int      `json:"w"`
	H           int      `json:"h"`
	FPS         float64  `json:"fps"`
	VBitrate    int      `json:"vbitrate"`
	PixFmt      string   `json:"pixfmt"`
	Alpha       bool     `json:"alpha"`
	HasAudio    bool     `json:"hasAudio"`
	ACodec      string   `json:"acodec"`
	Rate        int      `json:"rate"`
	Channels    int      `json:"channels"`
	ABitrate    int      `json:"abitrate"`
	AttachedPic bool     `json:"-"`
}

// videoCapKbps is the highest video bitrate for a picture of this height: smaller pictures do not need 5 Mbit/s.
func videoCapKbps(h int) int {
	switch {
	case h <= 480:
		return videoKbps480
	case h <= 720:
		return videoKbps720
	}
	return maxVideoKbps
}

// allowedContainers: only real media containers are read. ffmpeg can also read playlists and "concat" lists that
// point at other files or addresses; those are refused here.
var allowedContainers = map[string]bool{
	"matroska": true, "webm": true, "mov": true, "mp4": true, "m4a": true, "3gp": true, "3g2": true, "mj2": true,
	"avi": true, "flv": true, "mpegts": true, "mpeg": true, "mpegvideo": true, "asf": true, "ogg": true, "wav": true,
	"flac": true, "mp3": true, "aac": true, "ac3": true, "eac3": true, "caf": true, "aiff": true, "gif": true,
	"image2": true, "png_pipe": true, "jpeg_pipe": true, "webp_pipe": true, "webp_anim": true, "bmp_pipe": true,
	"tiff_pipe": true, "apng": true, "ivf": true, "amr": true, "au": true, "w64": true, "opus": true, "gsm": true,
	"ape": true, "wv": true, "tta": true, "mpc": true, "dsf": true, "matroska,webm": true,
}

var (
	reInput    = regexp.MustCompile(`^Input #\d+, (.+), from '`)
	reDuration = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	reBitrate  = regexp.MustCompile(`bitrate: (\d+) kb/s`)
	reStream   = regexp.MustCompile(`^\s*Stream #\d+:\d+[^:]*: (Video|Audio|Subtitle|Data|Attachment): (.*)$`)
	reSize     = regexp.MustCompile(`^(\d{1,5})x(\d{1,5})`)
	reNumUnit  = regexp.MustCompile(`^(\d+(?:\.\d+)?) (fps|tbr|Hz|kb/s)`)
	reLayoutN  = regexp.MustCompile(`^(\d+)\.(\d)`)
	reChannels = regexp.MustCompile(`^(\d+) channels`)
	reAlphaFmt = regexp.MustCompile(`yuva|rgba|bgra|argb|abgr|gbrap|^ya8|^ya16|pal8`)
)

// splitTop splits at commas that are not inside () or [].
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range s {
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

// channelCount turns ffmpeg's layout text ("stereo", "5.1(side)", "2 channels") into a number.
func channelCount(l string) int {
	l = strings.TrimSpace(l)
	switch {
	case strings.HasPrefix(l, "mono"):
		return 1
	case strings.HasPrefix(l, "stereo"):
		return 2
	case strings.HasPrefix(l, "quad"):
		return 4
	case strings.HasPrefix(l, "hexagonal"):
		return 6
	case strings.HasPrefix(l, "octagonal"):
		return 8
	}
	if m := reChannels.FindStringSubmatch(l); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if m := reLayoutN.FindStringSubmatch(l); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		return a + b
	}
	return 0
}

// parseProbe reads the text "ffmpeg -i FILE" prints.
func parseProbe(out string) (mediaInfo, error) {
	var in mediaInfo
	haveInput := false
	curVideo := false // the last stream line was the picture we use
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if m := reInput.FindStringSubmatch(line); m != nil && !haveInput {
			haveInput = true
			in.Containers = strings.Split(m[1], ",")
			continue
		}
		if !haveInput {
			continue
		}
		if m := reDuration.FindStringSubmatch(line); m != nil && in.Duration == 0 {
			h, _ := strconv.Atoi(m[1])
			mi, _ := strconv.Atoi(m[2])
			s, _ := strconv.ParseFloat(m[3], 64)
			in.Duration = float64(h*3600+mi*60) + s
			if b := reBitrate.FindStringSubmatch(line); b != nil {
				in.Bitrate, _ = strconv.Atoi(b[1])
			}
			continue
		}
		if m := reStream.FindStringSubmatch(line); m != nil {
			curVideo = false
			toks := splitTop(m[2])
			switch m[1] {
			case "Video":
				if strings.Contains(m[2], "(attached pic)") {
					in.AttachedPic = true
					continue
				}
				if in.VCodec != "" {
					continue // only the first picture stream is used
				}
				curVideo = true
				in.VCodec = strings.Fields(toks[0])[0]
				if len(toks) > 1 {
					pf := toks[1]
					if i := strings.Index(pf, "("); i > 0 {
						pf = pf[:i]
					}
					in.PixFmt = strings.TrimSpace(pf)
					in.Alpha = reAlphaFmt.MatchString(in.PixFmt)
				}
				for _, t := range toks[2:] {
					if sm := reSize.FindStringSubmatch(t); sm != nil && in.W == 0 {
						in.W, _ = strconv.Atoi(sm[1])
						in.H, _ = strconv.Atoi(sm[2])
						continue
					}
					if nm := reNumUnit.FindStringSubmatch(t); nm != nil {
						v, _ := strconv.ParseFloat(nm[1], 64)
						switch nm[2] {
						case "fps":
							in.FPS = v
						case "tbr":
							if in.FPS == 0 {
								in.FPS = v
							}
						case "kb/s":
							in.VBitrate = int(v)
						}
					}
				}
			case "Audio":
				if in.HasAudio {
					continue
				}
				in.HasAudio = true
				in.ACodec = strings.Fields(toks[0])[0]
				for i, t := range toks[1:] {
					if nm := reNumUnit.FindStringSubmatch(t); nm != nil {
						v, _ := strconv.ParseFloat(nm[1], 64)
						switch nm[2] {
						case "Hz":
							in.Rate = int(v)
							if i+2 < len(toks) {
								in.Channels = channelCount(toks[i+2])
							}
						case "kb/s":
							in.ABitrate = int(v)
						}
					}
				}
			}
			continue
		}
		if curVideo && strings.Contains(line, "alpha_mode") && strings.Contains(line, ": 1") {
			in.Alpha = true // VP8 or VP9 with a transparent background says so in its tags
		}
	}
	if !haveInput {
		return in, errors.New("This file could not be read as media.")
	}
	ok := false
	for _, c := range in.Containers {
		if allowedContainers[strings.TrimSpace(c)] {
			ok = true
		}
	}
	if !ok {
		return in, errors.New("This kind of file is not accepted (it is not a normal video, audio or picture file).")
	}
	set := map[string]bool{}
	for _, c := range in.Containers {
		set[strings.TrimSpace(c)] = true
	}
	switch {
	case in.VCodec != "" && (set["gif"] || set["webp_anim"] || set["apng"]):
		in.Kind = "anim"
	case in.VCodec != "" && (set["image2"] || set["png_pipe"] || set["jpeg_pipe"] || set["webp_pipe"] || set["bmp_pipe"] || set["tiff_pipe"]):
		in.Kind = "image"
	case in.VCodec != "":
		in.Kind = "video"
	case in.HasAudio:
		in.Kind = "audio"
	default:
		return in, errors.New("No picture or sound was found in this file.")
	}
	if in.Kind != "audio" && (in.W <= 0 || in.H <= 0) {
		return in, errors.New("The size of the picture could not be read.")
	}
	return in, nil
}

// probeMedia asks ffmpeg about a file. Only plain files are opened (no network, no playlists).
func probeMedia(ctx context.Context, ffmpeg, path string) (mediaInfo, error) {
	if ffmpeg == "" {
		return mediaInfo{}, errNoFFmpeg
	}
	if in, ok := webpAnimInfo(path); ok {
		return in, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-protocol_whitelist", "file", "-i", path)
	hideWindow(c)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	_ = c.Run() // always ends with "At least one output file must be specified"; the text is what we want
	if ctx.Err() != nil {
		return mediaInfo{}, errors.New("Reading the file took too long.")
	}
	return parseProbe(stderr.String())
}

// ---- what has to change ------------------------------------------------------------

type mediaPlan struct {
	Kind    string   `json:"kind"`
	Mode    string   `json:"mode"` // keep (already fine), remux (only the container changes) or encode
	OutExt  string   `json:"outExt"`
	OutW    int      `json:"outW"`
	OutH    int      `json:"outH"`
	OutFPS  float64  `json:"outFps"`
	Reasons []string `json:"reasons"`
	CanCrop bool     `json:"canCrop"` // a tall picture that is larger than the limit: "crop to 16:9" can be offered
	Crop    bool     `json:"crop"`
	VKbps   int      `json:"vkbps"`
	Alpha   bool     `json:"alpha"`
	VCopy   bool     `json:"-"` // the picture is fine, only the sound (or the container) changes
	ACopy   bool     `json:"-"`
}

// fitSize makes a size fit inside 1920x1080 with the same aspect ratio. Smaller sizes stay. With even=true both
// numbers end up even (video with 4:2:0 needs that).
func fitSize(w, h int, even bool) (int, int) {
	if w > maxMediaW || h > maxMediaH {
		if w*maxMediaH > h*maxMediaW { // wider than 16:9: the width decides
			w, h = maxMediaW, h*maxMediaW/w
		} else {
			w, h = w*maxMediaH/h, maxMediaH
		}
	}
	if even {
		w, h = w&^1, h&^1
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

// cropSize is the largest 16:9 area inside w x h, centred (only the height shrinks for a 4:3 picture).
func cropSize(w, h int) (int, int) {
	if w*9 > h*16 { // wider than 16:9: cut the sides
		return (h * 16 / 9) &^ 1, h &^ 1
	}
	return w &^ 1, (w * 9 / 16) &^ 1
}

func planMedia(in mediaInfo, srcExt string, crop bool) (mediaPlan, error) {
	srcExt = strings.ToLower(srcExt)
	p := mediaPlan{Kind: in.Kind}
	if in.Kind != "audio" {
		// "can crop": noticeably taller than 16:9 and too big for the limits
		p.CanCrop = in.W*900 < in.H*16*95 && (in.W > maxMediaW || in.H > maxMediaH)
	}
	addR := func(s string, a ...interface{}) { p.Reasons = append(p.Reasons, fmt.Sprintf(s, a...)) }
	set := map[string]bool{}
	for _, c := range in.Containers {
		set[strings.TrimSpace(c)] = true
	}

	sizeFor := func(even bool) (int, int) {
		w, h := in.W, in.H
		if crop && p.CanCrop {
			p.Crop = true
			w, h = cropSize(w, h)
		}
		return fitSize(w, h, even)
	}

	switch in.Kind {
	case "image", "anim":
		p.OutExt = ".webp"
		p.OutW, p.OutH = sizeFor(false)
		p.OutFPS = in.FPS
		if in.Kind == "anim" && p.OutFPS > maxMediaFPS {
			p.OutFPS = maxMediaFPS
			addR("frame rate %.0f -> %d", in.FPS, maxMediaFPS)
		}
		if p.OutW != in.W || p.OutH != in.H {
			if p.Crop {
				addR("cropped to 16:9 and made smaller: %dx%d -> %dx%d", in.W, in.H, p.OutW, p.OutH)
			} else {
				addR("size %dx%d -> %dx%d", in.W, in.H, p.OutW, p.OutH)
			}
		}
		webp := (in.Kind == "image" && set["webp_pipe"]) || (in.Kind == "anim" && set["webp_anim"])
		if !webp {
			if in.Kind == "anim" {
				addR("animated picture -> animated WebP (same frame rate)")
			} else {
				addR("picture -> WebP, quality 95")
			}
		}
		if len(p.Reasons) == 0 {
			p.Mode = "keep"
		} else {
			p.Mode = "encode"
		}
		p.Alpha = in.Alpha
		return p, nil

	case "audio":
		p.OutExt = ".m4a"
		fits := in.ACodec == "aac" && in.Channels <= 2 && in.Rate <= maxAudioRate && (in.ABitrate == 0 || in.ABitrate <= aacKbps+8)
		if in.ACodec != "aac" {
			addR("audio %s -> AAC %d kbit/s", in.ACodec, aacKbps)
		}
		if in.Channels > 2 {
			addR("%d channels -> stereo", in.Channels)
		}
		if in.Rate > maxAudioRate {
			addR("%d Hz -> %d Hz", in.Rate, maxAudioRate)
		}
		if in.ACodec == "aac" && in.ABitrate > aacKbps+8 {
			addR("bitrate %d -> %d kbit/s", in.ABitrate, aacKbps)
		}
		switch {
		case fits && srcExt == ".m4a":
			p.Mode = "keep"
		case fits:
			p.Mode = "remux"
			p.ACopy = true
			addR("only the container changes (to M4A), the sound is not re-encoded")
		default:
			p.Mode = "encode"
		}
		return p, nil
	}

	// video
	p.OutExt = ".webm"
	p.Alpha = in.Alpha
	p.OutW, p.OutH = sizeFor(true)
	p.OutFPS = in.FPS
	vfit := true
	if p.OutW != in.W || p.OutH != in.H {
		vfit = false
		if p.Crop {
			addR("cropped to 16:9 and made smaller: %dx%d -> %dx%d", in.W, in.H, p.OutW, p.OutH)
		} else if in.W > maxMediaW || in.H > maxMediaH {
			addR("size %dx%d -> %dx%d", in.W, in.H, p.OutW, p.OutH)
		} else {
			addR("size %dx%d -> %dx%d (made even)", in.W, in.H, p.OutW, p.OutH)
		}
	}
	if in.FPS > maxMediaFPS+0.01 {
		vfit = false
		p.OutFPS = maxMediaFPS
		addR("frame rate %.0f -> %d", in.FPS, maxMediaFPS)
	}
	if in.VCodec != "vp9" {
		vfit = false
		addR("video %s -> VP9 (WebM)", in.VCodec)
	}
	if in.PixFmt != "" && in.PixFmt != "yuv420p" && in.PixFmt != "yuva420p" && in.PixFmt != "yuvj420p" {
		vfit = false
		addR("color format %s -> 8 bit 4:2:0", in.PixFmt)
	}
	vk := in.VBitrate
	if vk == 0 {
		vk = in.Bitrate
		if in.HasAudio && vk > opusKbps {
			vk -= opusKbps
		}
	}
	capKbps := videoCapKbps(p.OutH)
	p.VKbps = capKbps
	if vk > 0 && vk < capKbps {
		p.VKbps = vk // lower stays: the new file is not allowed to get a higher bitrate
		if p.VKbps < 300 {
			p.VKbps = 300 // a cap this low would only ruin the picture
		}
	}
	if vk > capKbps+capKbps/20 {
		vfit = false
		addR("bitrate %d -> %d kbit/s", vk, capKbps)
	}
	afit := true
	if in.HasAudio {
		if in.ACodec != "opus" {
			afit = false
			addR("sound %s -> Opus %d kbit/s", in.ACodec, opusKbps)
		}
		if in.Channels > 2 {
			afit = false
			addR("sound %d channels -> stereo", in.Channels)
		}
		if in.Rate > maxAudioRate {
			afit = false
			addR("sound %d Hz -> %d Hz", in.Rate, maxAudioRate)
		}
		if in.ACodec == "opus" && in.ABitrate > opusKbps+20 {
			afit = false
			addR("sound bitrate %d -> %d kbit/s", in.ABitrate, opusKbps)
		}
	}
	if p.Crop {
		vfit = false
	}
	webm := srcExt == ".webm" && (set["webm"] || set["matroska"])
	switch {
	case vfit && afit && webm:
		p.Mode = "keep"
	case vfit && afit:
		p.Mode = "remux"
		p.VCopy, p.ACopy = true, true
		addR("only the container changes (to WebM), nothing is re-encoded")
	default:
		p.Mode = "encode"
		p.VCopy = vfit
		p.ACopy = afit
	}
	return p, nil
}

// buildArgs makes the ffmpeg command line for a plan. in and out are file names; progress goes to stdout.
func buildArgs(in mediaInfo, p mediaPlan, inPath, outPath string) []string {
	a := []string{"-hide_banner", "-y", "-v", "error", "-nostats", "-progress", "pipe:1", "-protocol_whitelist", "file"}
	// ffmpeg's built-in VP8 and VP9 decoders drop the transparent part of a WebM; the libvpx decoders keep it
	if in.Kind == "video" && in.Alpha {
		switch in.VCodec {
		case "vp9":
			a = append(a, "-c:v", "libvpx-vp9")
		case "vp8":
			a = append(a, "-c:v", "libvpx")
		}
	}
	a = append(a, "-i", inPath, "-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn")

	var filters []string
	if p.Crop {
		cw, ch := cropSize(in.W, in.H)
		filters = append(filters, fmt.Sprintf("crop=%d:%d", cw, ch))
	}
	if p.OutW != in.W || p.OutH != in.H || p.Crop {
		filters = append(filters, fmt.Sprintf("scale=%d:%d:flags=lanczos", p.OutW, p.OutH))
	}
	if in.FPS > maxMediaFPS+0.01 {
		filters = append(filters, fmt.Sprintf("fps=%d", maxMediaFPS))
	}

	switch p.Kind {
	case "audio":
		a = append(a, "-map", "0:a:0", "-vn")
		if p.ACopy {
			a = append(a, "-c:a", "copy")
		} else {
			a = append(a, "-c:a", "aac", "-b:a", strconv.Itoa(aacKbps)+"k", "-ac", strconv.Itoa(minInt(in.Channels, 2)))
			if in.Rate > maxAudioRate {
				a = append(a, "-ar", strconv.Itoa(maxAudioRate))
			}
		}
		a = append(a, "-movflags", "+faststart", "-f", "ipod", outPath)
	case "image":
		a = append(a, "-map", "0:v:0", "-an", "-frames:v", "1")
		if len(filters) > 0 {
			a = append(a, "-vf", strings.Join(filters, ","))
		}
		a = append(a, "-c:v", "libwebp", "-quality", "95", "-compression_level", "4", "-f", "webp", outPath)
	case "anim":
		a = append(a, "-map", "0:v:0", "-an")
		if len(filters) > 0 {
			a = append(a, "-vf", strings.Join(filters, ","))
		}
		if in.FPS <= maxMediaFPS+0.01 {
			a = append(a, "-fps_mode", "passthrough") // every frame keeps its own time: same frame rate as the source
		}
		a = append(a, "-c:v", "libwebp", "-quality", "95", "-compression_level", "4", "-loop", "0", "-f", "webp", outPath)
	default: // video
		a = append(a, "-map", "0:v:0", "-map", "0:a:0?")
		if p.VCopy {
			a = append(a, "-c:v", "copy")
		} else {
			pf := "yuv420p"
			if p.Alpha {
				pf = "yuva420p"
			}
			filters = append(filters, "format="+pf)
			a = append(a, "-vf", strings.Join(filters, ","), "-c:v", "libvpx-vp9", "-pix_fmt", pf,
				"-deadline", "good", "-cpu-used", "2", "-row-mt", "1", "-tile-columns", "2",
				"-crf", strconv.Itoa(videoCRF), "-b:v", strconv.Itoa(p.VKbps)+"k", "-maxrate", strconv.Itoa(p.VKbps)+"k", "-g", "240")
			if p.Alpha {
				a = append(a, "-auto-alt-ref", "0")
			}
		}
		if in.HasAudio {
			if p.ACopy {
				a = append(a, "-c:a", "copy")
			} else {
				ch := minInt(in.Channels, 2)
				kb := opusKbps
				if ch == 1 {
					kb = 96
				}
				a = append(a, "-c:a", "libopus", "-b:a", strconv.Itoa(kb)+"k", "-ac", strconv.Itoa(ch))
			}
		}
		a = append(a, "-f", "webm", outPath)
	}
	return a
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
