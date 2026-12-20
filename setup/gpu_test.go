// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useCards makes Setup see exactly these cards (instead of looking at the real computer) for one test.
func useCards(t *testing.T, nv, in []card) {
	t.Helper()
	oldDetect := detectHW
	detectHW = func() hardware { h := pickGPU(nv, in); h.OS = "windows"; return h }
	hwMu.Lock()
	hwCache = nil
	hwMu.Unlock()
	t.Cleanup(func() {
		detectHW = oldDetect
		hwMu.Lock()
		hwCache = nil
		hwMu.Unlock()
	})
}

func TestNvidiaPolicy(t *testing.T) {
	for _, c := range []struct {
		name string
		cc   float64
		want bool
	}{
		{"NVIDIA GeForce RTX 2070", 7.5, true}, // 7.5 stays allowed: the name says RTX
		{"NVIDIA GeForce RTX 2060", 7.5, true},
		{"NVIDIA GeForce RTX 3050", 8.6, true},
		{"NVIDIA GeForce RTX 5070", 12.0, true},
		{"NVIDIA GeForce RTX 3070", 0, true}, // an old driver does not say the capability
		{"NVIDIA RTX A2000", 8.6, true},
		{"Quadro RTX 4000", 7.5, true},
		{"NVIDIA A100-SXM4-40GB", 8.0, true}, // no RTX in the name, capability 8.0
		{"NVIDIA H100", 9.0, true},
		{"NVIDIA GeForce GTX 1660", 7.5, false},
		{"NVIDIA GeForce GTX 1650", 7.5, false},
		{"NVIDIA GeForce GTX 1060", 6.1, false},
		{"NVIDIA GeForce MX450", 7.5, false},
		{"NVIDIA GeForce MX150", 6.1, false},
		{"Tesla T4", 7.5, false},
		{"NVIDIA GeForce GTX 1080 Ti", 0, false},
	} {
		if got := nvidiaAllowed(c.name, c.cc); got != c.want {
			t.Errorf("%s (%.1f): %v, want %v", c.name, c.cc, got, c.want)
		}
	}
}

func TestIntelPolicyByDeviceNumberOnly(t *testing.T) {
	allowed := []int{0x56A0, 0x56A1, 0x56A2, 0x5690, 0x5691, 0x5692, 0xE202, 0xE20B, 0xE20C, 0xE211, 0xE220, 0xE223}
	refused := []int{0x569F, 0x56A3, 0x56A4, 0x56A5, 0x56A6, 0x5693, 0x5694, 0x5695, 0x5696, 0x5697, 0x56B0, 0x56BA, 0x56BE, 0x56BF, // smaller Alchemist chips and the others
		0x56C0, 0x56C1, // Flex data-centre cards
		0x4680, 0x4626, 0xA780, 0x9A49, 0x7D55, 0x64A0, // integrated graphics
		0xE201, 0xE224, 0x0000, 0x8086}
	for _, d := range allowed {
		if !intelAllowed(d) {
			t.Errorf("0x%04X must be allowed", d)
		}
	}
	for _, d := range refused {
		if intelAllowed(d) {
			t.Errorf("0x%04X must be refused", d)
		}
	}
	// the name does not matter: an "Arc A380" with a refused number is refused
	h := pickGPU(nil, []card{{name: "Intel(R) Arc(TM) A380 Graphics", dev: 0x56A5}})
	if h.Usable || h.Kind != "" || !strings.Contains(h.Refusal, "A380") || !strings.Contains(h.Refusal, "processor engine") {
		t.Fatalf("A380: %+v", h)
	}
}

func TestPickTheBestAllowedCard(t *testing.T) {
	rtx3050 := card{name: "NVIDIA GeForce RTX 3050", memMB: 4096, cc: 8.6}
	rtx3090 := card{name: "NVIDIA GeForce RTX 3090", memMB: 24576, cc: 8.6}
	gtx := card{name: "NVIDIA GeForce GTX 1660", memMB: 6144, cc: 7.5}
	a770 := card{name: "Intel Arc A770", memMB: 16384, dev: 0x56A0}
	igpu := card{name: "Intel(R) UHD Graphics 770", dev: 0x4680}

	h := pickGPU([]card{rtx3050, rtx3090}, nil)
	if !h.Usable || h.Kind != kindNVIDIA || h.Name != rtx3090.name || h.Refusal != "" || h.Engine != "Graphics card engine (NVIDIA)" {
		t.Errorf("two NVIDIA cards: %+v", h)
	}
	h = pickGPU([]card{gtx, rtx3050}, nil)
	if h.Name != rtx3050.name || !h.Usable {
		t.Errorf("an allowed card beats a refused one: %+v", h)
	}
	h = pickGPU([]card{rtx3050}, []card{a770, igpu})
	if h.Kind != kindNVIDIA {
		t.Errorf("NVIDIA before Intel: %+v", h)
	}
	h = pickGPU([]card{gtx}, []card{a770})
	if h.Kind != kindIntel || h.Name != a770.name || h.Vendor != "Intel" || h.Engine != "Graphics card engine (Intel Arc)" {
		t.Errorf("a refused NVIDIA card does not hide an allowed Intel card: %+v", h)
	}
	h = pickGPU(nil, []card{igpu})
	if h.Usable || h.GPU || h.Refusal != "No supported graphics card was found." {
		t.Errorf("integrated graphics only: %+v", h)
	}
	h = pickGPU([]card{gtx}, []card{igpu})
	if h.Usable || !h.GPU || h.Name != gtx.name || !strings.HasPrefix(h.Refusal, gtx.name+":") || len(h.Refusal) > 140 {
		t.Errorf("GTX 1660 is refused with one short line: %+v", h)
	}
	if h := pickGPU(nil, nil); h.Usable || h.Refusal == "" {
		t.Errorf("no card: %+v", h)
	}
}

func TestNoMemoryMinimum(t *testing.T) {
	h := pickGPU([]card{{name: "NVIDIA GeForce RTX 3050", memMB: 2048, cc: 8.6}}, nil)
	if !h.Usable || strings.Contains(strings.ToLower(h.Info), "less than") || strings.Contains(h.Info, "6 GB") {
		t.Fatalf("%+v", h)
	}
}

func TestParseNvidiaAndIntelReaders(t *testing.T) {
	cs := parseNvidia([]string{"NVIDIA GeForce RTX 2070, 8192, 7.5", "NVIDIA GeForce GTX 1060, 6144", "broken"})
	if len(cs) != 2 || cs[0].cc != 7.5 || cs[0].memMB != 8192 || cs[1].cc != 0 || cs[1].name != "NVIDIA GeForce GTX 1060" {
		t.Fatalf("%+v", cs)
	}
	lspci := "00:02.0 VGA compatible controller [0300]: Intel Corporation Alder Lake-P GT2 [Iris Xe Graphics] [8086:46a6] (rev 0c)\n" +
		"03:00.0 VGA compatible controller [0300]: Intel Corporation DG2 [Arc A770] [8086:56a0] (rev 08)\n" +
		"01:00.0 VGA compatible controller [0300]: NVIDIA Corporation GA106 [GeForce RTX 3060] [10de:2503]\n" +
		"04:00.0 Display controller [0380]: Intel Corporation Battlemage G21 [Intel Arc B580] [8086:e20b]\n"
	in := intelFromLspci(lspci)
	if len(in) != 3 || in[0].dev != 0x46a6 || in[1].dev != 0x56a0 || !strings.Contains(in[1].name, "Arc A770") || in[2].dev != 0xe20b {
		t.Fatalf("lspci: %+v", in)
	}
	win := "Intel(R) UHD Graphics 770|PCI\\VEN_8086&DEV_4680&SUBSYS_00000000&REV_0C\\3&11583659&0&10\r\n" +
		"NVIDIA GeForce RTX 3060|PCI\\VEN_10DE&DEV_2503&SUBSYS_00000000&REV_A1\\4&1&0&0008\r\n" +
		"Intel(R) Arc(TM) B580 Graphics|PCI\\VEN_8086&DEV_E20B&SUBSYS_1&REV_00\\4&2&0&0008\r\n"
	wi := intelFromWindows(win)
	if len(wi) != 2 || wi[0].dev != 0x4680 || wi[1].dev != 0xe20b || !strings.Contains(wi[1].name, "B580") {
		t.Fatalf("windows: %+v", wi)
	}
	// a name that says "Arc" with no Intel number is not allowed by itself
	if got := pickGPU(nil, intelFromWindows("Intel(R) Arc(TM) Fake|PCI\\VEN_10DE&DEV_56A0\\1")); got.Usable {
		t.Errorf("only VEN_8086 counts: %+v", got)
	}
}

func TestComponentsFollowTheCard(t *testing.T) {
	i := testInstaller(t) // an RTX 3050
	list, libs := i.components()
	if libs.LoadMB != 3400 || libs.DiskMB != 6300 {
		t.Errorf("NVIDIA libraries: %+v", libs)
	}
	for _, c := range list {
		if c.ID == "gpu" && (c.Name != "Graphics card engine (NVIDIA)" || strings.Contains(c.Detail, "6 GB") || strings.Contains(c.Detail, "slow")) {
			t.Errorf("NVIDIA engine line: %+v", c)
		}
	}
	useCards(t, nil, []card{{name: "Intel Arc A770", memMB: 16384, dev: 0x56A0}})
	list, libs = i.components()
	if libs.LoadMB != 2000 {
		t.Errorf("Intel download is about 2 GB: %+v", libs)
	}
	for _, c := range list {
		if c.ID == "gpu" && (c.Name != "Graphics card engine (Intel Arc)" || c.LoadMB != libs.LoadMB+3000) {
			t.Errorf("Intel engine line: %+v", c)
		}
	}
}

func TestCheckGPULogsTheDecision(t *testing.T) {
	var logs []string
	i := testInstaller(t)
	i.logf = func(l string) { logs = append(logs, l) }
	useCards(t, []card{{name: "NVIDIA GeForce GTX 1660", memMB: 6144, cc: 7.5}}, nil)
	if err := i.checkGPU(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "GTX 1660") || !strings.Contains(logs[0], "processor engine") {
		t.Fatalf("%q", logs)
	}
}

func TestIntelWheelChoiceAndTritonRequirement(t *testing.T) {
	old := isWindows
	defer func() { isWindows = old }()
	isWindows = true
	w := intelWheelWanted("torch", "2.8.0+xpu")
	for name, want := range map[string]bool{
		"torch-2.8.0+xpu-cp311-cp311-win_amd64.whl":             true,
		"torch-2.8.0+xpu-cp312-cp312-win_amd64.whl":             false,
		"torch-2.8.0+xpu-cp311-cp311-manylinux_2_28_x86_64.whl": false,
		"torch-2.8.0+cu128-cp311-cp311-win_amd64.whl":           false,
		"torch-2.9.0+xpu-cp311-cp311-win_amd64.whl":             false,
		"torchaudio-2.8.0+xpu-cp311-cp311-win_amd64.whl":        false,
		"torch-2.8.0+xpu-cp311-cp311-win_amd64.whl.metadata":    false,
	} {
		if w(name) != want {
			t.Errorf("windows %s: %v", name, !want)
		}
	}
	isWindows = false
	if !intelWheelWanted("torch", "2.8.0+xpu")("torch-2.8.0+xpu-cp311-cp311-manylinux_2_28_x86_64.whl") || intelWheelWanted("torch", "2.8.0+xpu")("torch-2.8.0+xpu-cp311-cp311-win_amd64.whl") {
		t.Error("linux choice")
	}
	if !intelWheelWanted("pytorch_triton_xpu", "3.4.0")("pytorch_triton_xpu-3.4.0-cp311-cp311-linux_x86_64.whl") {
		t.Error("triton on linux")
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "torch.whl")
	os.WriteFile(p, wheelWith(t, "torch-2.8.0+xpu.dist-info/METADATA", "Name: torch\nRequires-Dist: sympy>=1.13\nRequires-Dist: pytorch-triton-xpu==3.4.0; platform_system == \"Linux\"\n"), 0o644)
	if v := wheelRequiresTriton(p); v != "3.4.0" {
		t.Errorf("triton requirement: %q", v)
	}
	os.WriteFile(p, wheelWith(t, "torch-2.8.0+xpu.dist-info/METADATA", "Name: torch\n"), 0o644)
	if v := wheelRequiresTriton(p); v != "" {
		t.Errorf("none named: %q", v)
	}
	if v := wheelRequiresTriton(filepath.Join(dir, "missing.whl")); v != "" {
		t.Errorf("missing file: %q", v)
	}
}

func wheelWith(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create(name)
	f.Write([]byte(body))
	zw.Close()
	return buf.Bytes()
}

// Intel wheels: Setup itself finds the files and checksums in the PyTorch file list, downloads them, checks
// them, and hands pip only local files. python.exe is never asked to download anything from the internet.
func TestInstallTorchIntelGoesThroughSetup(t *testing.T) {
	oldWin := isWindows
	isWindows = true
	defer func() { isWindows = oldWin }()
	useCards(t, nil, []card{{name: "Intel Arc A770", memMB: 16384, dev: 0x56A0}})
	torchBody := wheelWith(t, "torch-2.8.0+xpu.dist-info/METADATA", "Name: torch\nRequires-Dist: pytorch-triton-xpu==3.4.0\n")
	bodies := map[string][]byte{
		"torch-2.8.0+xpu-cp311-cp311-win_amd64.whl":          torchBody,
		"torchaudio-2.8.0+xpu-cp311-cp311-win_amd64.whl":     []byte("audio wheel"),
		"pytorch_triton_xpu-3.4.0-cp311-cp311-win_amd64.whl": []byte("triton wheel"),
	}
	shas := map[string]string{} // the checksums as listed; the files may change after that
	for n, b := range bodies {
		shas[n] = sum(b)
	}
	var base string
	var hits []string
	mux := http.NewServeMux()
	listing := func(dir string, names ...string) {
		mux.HandleFunc("/whl/xpu/"+dir+"/", func(w http.ResponseWriter, r *http.Request) {
			hits = append(hits, r.URL.Path)
			for _, n := range names {
				// the other Python versions and systems are listed too; only the right one may be chosen
				w.Write([]byte(`<a href="` + base + `/files/` + strings.ReplaceAll(n, "+", "%2B") + `#sha256=` + shas[n] + `">` + n + `</a>`))
			}
			w.Write([]byte(`<a href="` + base + `/files/other-cp312.whl#sha256=` + strings.Repeat("0", 64) + `">x</a>`))
		})
	}
	listing("torch", "torch-2.8.0+xpu-cp311-cp311-win_amd64.whl")
	listing("torchaudio", "torchaudio-2.8.0+xpu-cp311-cp311-win_amd64.whl")
	listing("pytorch-triton-xpu", "pytorch_triton_xpu-3.4.0-cp311-cp311-win_amd64.whl")
	mux.HandleFunc("/files/{f}", func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		w.Write(bodies[r.PathValue("f")])
	})
	mux.HandleFunc("/whl/xpu/{f}", func(w http.ResponseWriter, r *http.Request) { // the direct address that is tried after the list
		hits = append(hits, r.URL.Path)
		w.Write(bodies[r.PathValue("f")])
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	base = srv.URL

	i := testInstaller(t)
	i.torchHosts = []string{srv.URL}
	i.proxy = newProxy(i.client, func(string) {})
	var pipArgs []string
	i.exec = func(ctx context.Context, env []string, logf func(string), name string, args ...string) error {
		joined := strings.Join(args, " ")
		if len(args) > 2 && args[2] == "download" {
			t.Errorf("python.exe must not download anything: %s", joined)
		}
		if len(args) > 2 && args[2] == "install" {
			pipArgs = args
		}
		return nil
	}
	if err := i.installTorchIntel(context.Background()); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(pipArgs, " ")
	for n := range bodies {
		if !strings.Contains(joined, n) {
			t.Errorf("pip was not given %s: %s", n, joined)
		}
	}
	if strings.Contains(joined, "http") || strings.Contains(joined, "--index-url") || strings.Contains(joined, "--extra-index-url") {
		t.Errorf("pip must only get local files and use the proxy from the environment: %s", joined)
	}
	if len(hits) < 6 {
		t.Errorf("the file lists and the files were read: %v", hits)
	}
	if left, _ := filepath.Glob(filepath.Join(i.tmpDir(), "*.whl")); len(left) != 0 {
		t.Errorf("downloaded wheels were not cleaned up: %v", left)
	}

	// a wrong checksum is refused and nothing is handed to pip
	bodies["torchaudio-2.8.0+xpu-cp311-cp311-win_amd64.whl"] = []byte("changed after listing")
	pipArgs = nil
	i2 := testInstaller(t)
	i2.torchHosts, i2.exec, i2.retries = []string{srv.URL}, i.exec, 1
	i2.proxy = newProxy(i2.client, func(string) {})
	err := i2.installTorchIntel(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checksum") || pipArgs != nil {
		t.Fatalf("err=%v pip=%v", err, pipArgs)
	}
}

func TestInstallTorchIntelNeedsTheProxy(t *testing.T) {
	useCards(t, nil, []card{{name: "Intel Arc A770", dev: 0x56A0}})
	i := testInstaller(t)
	i.proxy = nil
	i.exec = func(context.Context, []string, func(string), string, ...string) error {
		t.Error("nothing may run without the proxy")
		return nil
	}
	if err := i.installTorchIntel(context.Background()); err == nil || !strings.Contains(err.Error(), "proxy") {
		t.Fatalf("err=%v", err)
	}
}
