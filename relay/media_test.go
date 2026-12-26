// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// testFFmpeg finds an ffmpeg for the tests that really convert files (SV_TEST_FFMPEG, then the PATH).
// The media manager writes WebP, VP9 and Opus, so an ffmpeg without those encoders (for example a Homebrew build
// without libwebp) makes the test skip with the names that are missing instead of failing for a reason that is not in the code.
func testFFmpeg(t *testing.T) string {
	t.Helper()
	p := os.Getenv("SV_TEST_FFMPEG")
	if p == "" {
		var err error
		if p, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("no ffmpeg for this test (set SV_TEST_FFMPEG)")
		}
	}
	out, err := exec.Command(p, "-hide_banner", "-encoders").CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg -encoders: %v", err)
	}
	var missing []string
	for _, enc := range []string{"libwebp", "libvpx-vp9", "libopus"} {
		if !strings.Contains(string(out), " "+enc+" ") {
			missing = append(missing, enc)
		}
	}
	if len(missing) > 0 {
		t.Skip("this ffmpeg lacks the encoder(s) " + strings.Join(missing, ", ") + " that the media manager needs (the ffmpeg that Setup installs has them)")
	}
	return p
}

func mkFixture(t *testing.T, ff, name string, args ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	full := append([]string{"-v", "error", "-y"}, args...)
	full = append(full, p)
	if out, err := exec.Command(ff, full...).CombinedOutput(); err != nil {
		t.Fatalf("fixture %s: %v\n%s", name, err, out)
	}
	return p
}

func TestFitSize(t *testing.T) {
	cases := []struct{ w, h, ow, oh int }{
		{2880, 2160, 1440, 1080}, // 4:3, from the owner's own example
		{640, 480, 640, 480},     // smaller stays
		{3840, 2160, 1920, 1080},
		{4096, 2160, 1920, 1012},
		{1080, 1920, 606, 1080}, // portrait
		{1921, 1081, 1918, 1080},
		{641, 481, 640, 480}, // made even
	}
	for _, c := range cases {
		w, h := fitSize(c.w, c.h, true)
		if w != c.ow || h != c.oh {
			t.Errorf("fitSize(%d,%d) = %dx%d, want %dx%d", c.w, c.h, w, h, c.ow, c.oh)
		}
		if w%2 != 0 || h%2 != 0 {
			t.Errorf("not even: %dx%d", w, h)
		}
	}
	if w, h := fitSize(641, 481, false); w != 641 || h != 481 {
		t.Errorf("picture sizes must not be rounded: %dx%d", w, h)
	}
	if w, h := cropSize(2880, 2160); w != 2880 || h != 1620 {
		t.Errorf("crop 4:3 -> %dx%d", w, h)
	}
	if w, h := cropSize(3000, 1000); w != 1776 || h != 1000 {
		t.Errorf("crop wide -> %dx%d", w, h)
	}
}

func TestChannelCount(t *testing.T) {
	for in, want := range map[string]int{"mono": 1, "stereo": 2, "5.1": 6, "5.1(side)": 6, "7.1": 8, "quad": 4, "3 channels": 3, "2.1": 3, "": 0} {
		if got := channelCount(in); got != want {
			t.Errorf("channelCount(%q) = %d, want %d", in, got, want)
		}
	}
}

const probeBig = `Input #0, matroska,webm, from 'big43.mkv':
  Metadata:
    ENCODER         : Lavf62.3.100
  Duration: 00:00:01.01, start: 0.000000, bitrate: 16001 kb/s
  Stream #0:0: Video: h264 (High), yuv420p(tv, progressive), 2880x2160 [SAR 1:1 DAR 4:3], 25 fps, 25 tbr, 1k tbn
  Stream #0:1: Audio: aac (LC), 96000 Hz, 5.1, fltp
At least one output file must be specified
`

func TestParseProbe(t *testing.T) {
	in, err := parseProbe(probeBig)
	if err != nil {
		t.Fatal(err)
	}
	if in.Kind != "video" || in.W != 2880 || in.H != 2160 || in.FPS != 25 || in.VCodec != "h264" || in.PixFmt != "yuv420p" ||
		!in.HasAudio || in.Rate != 96000 || in.Channels != 6 || in.ACodec != "aac" || in.Bitrate != 16001 || in.Duration < 1 {
		t.Fatalf("unexpected: %+v", in)
	}
	mp4 := `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'h264.mp4':
  Duration: 00:00:01.00, start: 0.000000, bitrate: 3111 kb/s
  Stream #0:0[0x1](und): Video: h264 (High) (avc1 / 0x31637661), yuv420p(progressive), 1280x720 [SAR 1:1 DAR 16:9], 3026 kb/s, 30 fps, 30 tbr, 15360 tbn (default)
  Stream #0:1[0x2](und): Audio: mp3 (mp3float) (mp4a / 0x6134706D), 44100 Hz, mono, fltp, 65 kb/s (default)`
	in, err = parseProbe(mp4)
	if err != nil || in.VBitrate != 3026 || in.Channels != 1 || in.ABitrate != 65 || in.FPS != 30 || in.Rate != 44100 {
		t.Fatalf("mp4: %+v %v", in, err)
	}
	gif := `Input #0, gif, from 'anim.gif':
  Duration: 00:00:02.00, start: 0.000000, bitrate: 477 kb/s
  Stream #0:0: Video: gif, bgra, 320x240 [SAR 64:64 DAR 4:3], 10 fps, 10 tbr, 100 tbn`
	in, err = parseProbe(gif)
	if err != nil || in.Kind != "anim" || !in.Alpha || in.FPS != 10 {
		t.Fatalf("gif: %+v %v", in, err)
	}
	cover := `Input #0, mp3, from 'x.mp3':
  Duration: 00:03:00.00, start: 0.025057, bitrate: 320 kb/s
  Stream #0:0: Audio: mp3, 44100 Hz, stereo, fltp, 320 kb/s
  Stream #0:1: Video: mjpeg (Baseline), yuvj420p(pc, bt470bg/unknown/unknown), 500x500 [SAR 1:1 DAR 1:1], 90k tbr, 90k tbn (attached pic)`
	in, err = parseProbe(cover)
	if err != nil || in.Kind != "audio" || in.Channels != 2 {
		t.Fatalf("cover: %+v %v", in, err)
	}
	alpha := `Input #0, matroska,webm, from 'a.webm':
  Duration: 00:00:01.00, start: 0.000000, bitrate: 4226 kb/s
  Stream #0:0: Video: vp9 (Profile 0), yuv420p(tv, progressive), 640x480, SAR 1:1 DAR 4:3, 120 fps, 120 tbr, 1k tbn
    Metadata:
      alpha_mode      : 1`
	in, err = parseProbe(alpha)
	if err != nil || !in.Alpha || in.FPS != 120 || in.W != 640 {
		t.Fatalf("alpha: %+v %v", in, err)
	}
	for _, bad := range []string{"", "Input #0, hls, from 'x.m3u8':\n  Duration: N/A\n  Stream #0:0: Video: h264, yuv420p, 100x100, 25 fps", "Input #0, concat, from 'x.txt':\n  Stream #0:0: Video: h264, yuv420p, 100x100, 25 fps",
		"Input #0, wav, from 'x.wav':\n  Duration: N/A"} {
		if _, err := parseProbe(bad); err == nil {
			t.Errorf("must be refused: %q", bad)
		}
	}
}

func TestPlanRules(t *testing.T) {
	in, _ := parseProbe(probeBig)
	p, _ := planMedia(in, ".mkv", false)
	if p.Mode != "encode" || p.OutW != 1440 || p.OutH != 1080 || p.OutFPS != 25 || p.OutExt != ".webm" || !p.CanCrop {
		t.Fatalf("plan: %+v", p)
	}
	p, _ = planMedia(in, ".mkv", true)
	if !p.Crop || p.OutW != 1920 || p.OutH != 1080 {
		t.Fatalf("crop plan: %+v", p)
	}
	// 640x480 at 120 fps: only the frame rate changes (and the size stays)
	hi := mediaInfo{Containers: []string{"matroska", "webm"}, Kind: "video", VCodec: "vp9", PixFmt: "yuv420p", W: 640, H: 480, FPS: 120, Bitrate: 2000}
	p, _ = planMedia(hi, ".webm", false)
	if p.Mode != "encode" || p.OutW != 640 || p.OutH != 480 || p.OutFPS != 60 || p.CanCrop {
		t.Fatalf("fast cat: %+v", p)
	}
	// already fine: stays
	ok := mediaInfo{Containers: []string{"matroska", "webm"}, Kind: "video", VCodec: "vp9", PixFmt: "yuv420p", W: 1280, H: 720, FPS: 30, Bitrate: 2500, HasAudio: true, ACodec: "opus", Rate: 48000, Channels: 2, ABitrate: 128}
	if p, _ = planMedia(ok, ".webm", false); p.Mode != "keep" || len(p.Reasons) != 0 {
		t.Fatalf("keep: %+v", p)
	}
	// same streams in a .mkv: container only
	if p, _ = planMedia(ok, ".mkv", false); p.Mode != "remux" || !p.VCopy || !p.ACopy {
		t.Fatalf("remux: %+v", p)
	}
	// bitrate is not raised: a 1.2 Mbit/s source gets at most that
	low := ok
	low.Bitrate = 1300
	low.HasAudio, low.ACodec = false, ""
	if p, _ = planMedia(low, ".webm", false); p.VKbps != 1300 {
		t.Fatalf("cap %d", p.VKbps)
	}
	// the cap follows the height: 5000 above 720 lines, 3000 up to 720, 1500 up to 480
	for _, c := range []struct{ h, w, want int }{{1080, 1920, 5000}, {722, 1284, 5000}, {720, 1280, 3000}, {482, 856, 3000}, {480, 854, 1500}, {240, 426, 1500}} {
		big := mediaInfo{Containers: []string{"matroska", "webm"}, Kind: "video", VCodec: "vp9", PixFmt: "yuv420p", W: c.w, H: c.h, FPS: 30, VBitrate: 9000}
		if p, _ = planMedia(big, ".webm", false); p.VKbps != c.want || p.Mode != "encode" {
			t.Fatalf("%dp: cap %d mode %s, want %d", c.h, p.VKbps, p.Mode, c.want)
		}
	}
	if videoCapKbps(0) != 1500 || videoCapKbps(2160) != 5000 {
		t.Fatal("videoCapKbps")
	}
	// audio: 96 kHz -> 48 kHz; 24 kHz with 5.1 -> 24 kHz stereo (the rate stays)
	a := mediaInfo{Containers: []string{"wav"}, Kind: "audio", HasAudio: true, ACodec: "pcm_s16le", Rate: 96000, Channels: 2}
	p, _ = planMedia(a, ".wav", false)
	if p.Mode != "encode" || p.OutExt != ".m4a" {
		t.Fatalf("audio: %+v", p)
	}
	args := strings.Join(buildArgs(a, p, "in.wav", "out.m4a"), " ")
	if !strings.Contains(args, "-ar 48000") || !strings.Contains(args, "-ac 2") || !strings.Contains(args, "-b:a 192k") {
		t.Fatalf("audio args: %s", args)
	}
	b := mediaInfo{Containers: []string{"flac"}, Kind: "audio", HasAudio: true, ACodec: "flac", Rate: 24000, Channels: 6}
	p, _ = planMedia(b, ".flac", false)
	args = strings.Join(buildArgs(b, p, "in.flac", "out.m4a"), " ")
	if strings.Contains(args, "-ar ") || !strings.Contains(args, "-ac 2") {
		t.Fatalf("5ch args: %s", args)
	}
	m := mediaInfo{Containers: []string{"mov", "mp4", "m4a"}, Kind: "audio", HasAudio: true, ACodec: "aac", Rate: 44100, Channels: 2, ABitrate: 192}
	if p, _ = planMedia(m, ".m4a", false); p.Mode != "keep" {
		t.Fatalf("m4a keep: %+v", p)
	}
	if p, _ = planMedia(m, ".mp4", false); p.Mode != "remux" || !p.ACopy {
		t.Fatalf("m4a remux: %+v", p)
	}
}

// probeOut converts nothing: it probes a finished file.
func probeOut(t *testing.T, ff, path string) mediaInfo {
	t.Helper()
	in, err := probeMedia(context.Background(), ff, path)
	if err != nil {
		t.Fatalf("probe %s: %v", path, err)
	}
	return in
}

// alphaAverage is the mean of the alpha plane of the first frame (0 = transparent, 255 = solid). The tag alone says
// nothing: a re-encode to yuva420p is tagged transparent even when the decoder dropped the transparent part.
func alphaAverage(t *testing.T, ff, path, decoder string) float64 {
	t.Helper()
	out, err := exec.Command(ff, "-hide_banner", "-v", "error", "-c:v", decoder, "-i", path, "-frames:v", "1",
		"-vf", "alphaextract,signalstats,metadata=print:key=lavfi.signalstats.YAVG:file=-", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("alpha of %s: %v\n%s", path, err, out)
	}
	m := regexp.MustCompile(`YAVG=([0-9.]+)`).FindSubmatch(out)
	if m == nil {
		t.Fatalf("no alpha average for %s:\n%s", path, out)
	}
	v, _ := strconv.ParseFloat(string(m[1]), 64)
	return v
}

func convert(t *testing.T, ff, src string, crop bool) (mediaInfo, mediaInfo, mediaPlan) {
	t.Helper()
	in := probeOut(t, ff, src)
	p, err := planMedia(in, filepath.Ext(src), crop)
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode == "keep" {
		return in, in, p
	}
	out := filepath.Join(t.TempDir(), "out"+p.OutExt)
	args := buildArgs(in, p, src, out)
	if b, err := exec.Command(ff, args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, b)
	}
	return in, probeOut(t, ff, out), p
}

func TestConvertReal(t *testing.T) {
	ff := testFFmpeg(t)
	t.Run("4:3 big video with 5.1 at 96k", func(t *testing.T) {
		src := mkFixture(t, ff, "big43.mkv", "-f", "lavfi", "-i", "testsrc2=s=2880x2160:r=25:d=1", "-f", "lavfi", "-i", "sine=f=440:r=96000:d=1",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ac", "6")
		_, out, _ := convert(t, ff, src, false)
		if out.VCodec != "vp9" || out.W != 1440 || out.H != 1080 || out.ACodec != "opus" || out.Channels != 2 || out.PixFmt != "yuv420p" {
			t.Fatalf("%+v", out)
		}
		_, out, _ = convert(t, ff, src, true)
		if out.W != 1920 || out.H != 1080 {
			t.Fatalf("crop: %+v", out)
		}
	})
	t.Run("120 fps stays small and drops to 60", func(t *testing.T) {
		src := mkFixture(t, ff, "fast.mkv", "-f", "lavfi", "-i", "testsrc2=s=640x480:r=120:d=1", "-c:v", "libx264", "-pix_fmt", "yuv420p")
		_, out, _ := convert(t, ff, src, false)
		if out.W != 640 || out.H != 480 || out.FPS < 59 || out.FPS > 61 {
			t.Fatalf("%+v", out)
		}
	})
	t.Run("alpha is kept", func(t *testing.T) {
		src := mkFixture(t, ff, "alpha.webm", "-f", "lavfi", "-i", "color=c=red@0.5:s=320x240:r=25:d=1,format=yuva420p", "-c:v", "libvpx-vp9", "-pix_fmt", "yuva420p", "-auto-alt-ref", "0")
		in := probeOut(t, ff, src)
		if !in.Alpha {
			t.Fatalf("source alpha not seen: %+v", in)
		}
		// force a re-encode with a changed size so the alpha path is used
		p, _ := planMedia(in, ".webm", false)
		p.Mode, p.VCopy = "encode", false
		out := filepath.Join(t.TempDir(), "o.webm")
		if b, err := exec.Command(ff, buildArgs(in, p, src, out)...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		if o := probeOut(t, ff, out); !o.Alpha || o.VCodec != "vp9" {
			t.Fatalf("alpha lost: %+v", o)
		}
		if a := alphaAverage(t, ff, out, "libvpx-vp9"); a < 100 || a > 155 {
			t.Fatalf("half transparent source, alpha average %.0f", a)
		}
	})
	t.Run("alpha of a VP8 WebM is kept", func(t *testing.T) {
		src := mkFixture(t, ff, "alpha8.webm", "-f", "lavfi", "-i", "color=c=red@0.5:s=320x240:r=25:d=1,format=yuva420p", "-c:v", "libvpx", "-pix_fmt", "yuva420p", "-auto-alt-ref", "0")
		in := probeOut(t, ff, src)
		p, err := planMedia(in, ".webm", false)
		if err != nil || !in.Alpha || in.VCodec != "vp8" || p.Mode != "encode" || !p.Alpha {
			t.Fatalf("source %+v plan %+v %v", in, p, err)
		}
		out := filepath.Join(t.TempDir(), "o.webm")
		if b, err := exec.Command(ff, buildArgs(in, p, src, out)...).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
		if o := probeOut(t, ff, out); !o.Alpha || o.VCodec != "vp9" {
			t.Fatalf("alpha lost: %+v", o)
		}
		if a := alphaAverage(t, ff, out, "libvpx-vp9"); a < 100 || a > 155 {
			t.Fatalf("half transparent source, alpha average %.0f (255 = the transparency was dropped)", a)
		}
	})
	t.Run("audio", func(t *testing.T) {
		src := mkFixture(t, ff, "a96.wav", "-f", "lavfi", "-i", "sine=f=440:r=96000:d=1", "-ac", "2")
		_, out, _ := convert(t, ff, src, false)
		if out.ACodec != "aac" || out.Rate != 48000 || out.Channels != 2 || out.Kind != "audio" {
			t.Fatalf("%+v", out)
		}
		src = mkFixture(t, ff, "a24.flac", "-f", "lavfi", "-i", "sine=f=440:r=24000:d=1", "-ac", "6")
		_, out, _ = convert(t, ff, src, false)
		if out.Rate != 24000 || out.Channels != 2 {
			t.Fatalf("24k: %+v", out)
		}
	})
	t.Run("pictures", func(t *testing.T) {
		src := mkFixture(t, ff, "still.png", "-f", "lavfi", "-i", "testsrc2=s=3000x2000:r=1", "-frames:v", "1")
		_, out, _ := convert(t, ff, src, false)
		if out.Kind != "image" || out.W != 1620 || out.H != 1080 {
			t.Fatalf("png: %+v", out)
		}
		src = filepath.Join(t.TempDir(), "odd.png") // ffmpeg's own sources round to even sizes, so an odd one is written here
		{
			im := image.NewRGBA(image.Rect(0, 0, 321, 241))
			f, _ := os.Create(src)
			png.Encode(f, im)
			f.Close()
		}
		_, out, _ = convert(t, ff, src, false)
		if out.W != 321 || out.H != 241 {
			t.Fatalf("odd picture must keep its size: %+v", out)
		}
	})
	t.Run("gif becomes animated webp with the same fps", func(t *testing.T) {
		src := mkFixture(t, ff, "anim.gif", "-f", "lavfi", "-i", "testsrc2=s=320x240:r=10:d=2")
		_, out, _ := convert(t, ff, src, false)
		if out.Kind != "anim" || out.W != 320 || out.H != 240 || out.FPS < 9.5 || out.FPS > 10.5 {
			t.Fatalf("%+v", out)
		}
	})
	t.Run("h264 mp4 with mono mp3", func(t *testing.T) {
		src := mkFixture(t, ff, "h264.mp4", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=30:d=1", "-f", "lavfi", "-i", "sine=f=440:r=44100:d=1", "-c:v", "libx264", "-c:a", "mp3", "-ac", "1")
		_, out, _ := convert(t, ff, src, false)
		if out.VCodec != "vp9" || out.ACodec != "opus" || out.Channels != 1 || out.W != 1280 {
			t.Fatalf("%+v", out)
		}
	})
}
