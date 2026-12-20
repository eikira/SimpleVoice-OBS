// Copyright (C) 2026 eikira.
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Graphics cards. One Setup for every PC: it looks at the cards at run time and installs the PyTorch build that
// fits the card it will use (NVIDIA: CUDA build, Intel Arc: build for Intel GPUs "XPU", Mac: Apple GPU).
//
// Which cards the graphics card engine accepts:
//   - NVIDIA: the name has "RTX" in it, or the compute capability is 8.0 or higher. That keeps the RTX 20 series
//     (7.5) and refuses GTX 16 and older and the MX cards. There is no minimum of video memory.
//   - Intel: by PCI device number only (names are not reliable): the large Alchemist chip (desktop 0x56A0 to 0x56A2,
//     mobile 0x5690 to 0x5692) and the Battlemage block 0xE202 to 0xE223. Every other Intel number is refused
//     (smaller Alchemist chips, all integrated graphics, the Flex data-centre cards, numbers that are not known).
//
// With several allowed cards the one with the most video memory is used (NVIDIA before Intel).

var isWindows = runtime.GOOS == "windows"

const (
	kindNVIDIA = "nvidia"
	kindIntel  = "intel"
	kindApple  = "apple"
)

// intelTorchVersion is the PyTorch build for Intel GPUs that Setup installs.
const intelTorchVersion = "2.8.0+xpu"

const intelTorchScript = `import torch; ok = hasattr(torch, "xpu") and torch.xpu.is_available(); print("torch", torch.__version__, "- Intel GPU available:", ok); ok or print("No Intel GPU is available to PyTorch. Install the Intel graphics compute driver (level-zero and the compute runtime), then run Setup again. The processor engine will be used.")`

type hardware struct {
	GPU     bool   `json:"gpuFound"`  // a card was found
	Usable  bool   `json:"gpuUsable"` // and the graphics card engine accepts it
	Name    string `json:"gpuName"`   // the card that will be used, or the best card that was refused
	Kind    string `json:"kind"`      // "nvidia", "intel", "apple", or "" when no card is usable
	Vendor  string `json:"vendor"`    // the word shown next to the card: NVIDIA, Intel, Apple
	Engine  string `json:"engineName"`
	Refusal string `json:"refusal"` // one short line when a card was found but refused
	Info    string `json:"info"`    // shown on mouseover
	VRAMMB  int    `json:"vramMB"`
	OS      string `json:"os"`
	FreeMB  int    `json:"freeMB"`
}

// card is one graphics card as the system describes it.
type card struct {
	name  string
	memMB int
	cc    float64 // NVIDIA compute capability, 0 when the driver does not say
	dev   int     // Intel PCI device number, 0 when not known
}

// nvidiaAllowed: "RTX" in the name, or compute capability 8.0 or higher.
func nvidiaAllowed(name string, cc float64) bool {
	return strings.Contains(strings.ToUpper(name), "RTX") || cc >= 8.0
}

// intelAllowed: the large Alchemist chip (desktop, mobile) and the Battlemage block, by PCI device number.
func intelAllowed(dev int) bool {
	return (dev >= 0x56A0 && dev <= 0x56A2) || (dev >= 0x5690 && dev <= 0x5692) || (dev >= 0xE202 && dev <= 0xE223)
}

func engineName(kind string) string {
	switch kind {
	case kindNVIDIA:
		return "Graphics card engine (NVIDIA)"
	case kindIntel:
		return "Graphics card engine (Intel Arc)"
	case kindApple:
		return "Cloning engine (Apple GPU)"
	}
	return "Graphics card engine"
}

// pickGPU applies the policy to the cards that were found.
func pickGPU(nv, in []card) hardware {
	h := hardware{Info: "No supported graphics card was found.", Refusal: "No supported graphics card was found."}
	var best *card
	for k := range nv {
		if nvidiaAllowed(nv[k].name, nv[k].cc) && (best == nil || nv[k].memMB > best.memMB) {
			best = &nv[k]
		}
	}
	if best != nil {
		h.GPU, h.Usable, h.Kind, h.Vendor, h.Name, h.VRAMMB, h.Refusal = true, true, kindNVIDIA, "NVIDIA", best.name, best.memMB, ""
		h.Engine = engineName(kindNVIDIA)
		h.Info = best.name
		if best.memMB > 0 {
			h.Info += fmt.Sprintf(", %.0f GB video memory", float64(best.memMB)/1024)
		}
		return h
	}
	for k := range in {
		if intelAllowed(in[k].dev) && (best == nil || in[k].memMB > best.memMB) {
			best = &in[k]
		}
	}
	if best != nil {
		h.GPU, h.Usable, h.Kind, h.Vendor, h.Name, h.VRAMMB, h.Refusal = true, true, kindIntel, "Intel", best.name, best.memMB, ""
		h.Engine = engineName(kindIntel)
		h.Info = best.name + ". Needs the current Intel graphics driver (on Linux: level-zero and the compute runtime) on this computer."
		return h
	}
	// refused: name the best one so the message says which card it is. An integrated Intel chip is not worth a message.
	var refused *card
	for k := range nv {
		if refused == nil || nv[k].memMB > refused.memMB {
			refused = &nv[k]
		}
	}
	if refused == nil {
		for k := range in {
			if strings.Contains(strings.ToLower(in[k].name), "arc") || strings.Contains(strings.ToLower(in[k].name), "flex") {
				refused = &in[k]
				break
			}
		}
	}
	h.Engine = engineName("")
	if refused != nil {
		h.GPU, h.Name = true, refused.name
		h.Vendor = pickStr(strings.Contains(strings.ToLower(refused.name), "intel"), "Intel", "NVIDIA")
		h.Refusal = refused.name + ": this card cannot be used by the graphics card engine. The processor engine will be used."
		h.Info = h.Refusal
	}
	return h
}

var (
	hwMu    sync.Mutex
	hwCache *hardware
	// detectHW is replaced in tests.
	detectHW = detectGPU
)

// currentGPU looks at the cards once and keeps the answer.
func currentGPU() hardware {
	hwMu.Lock()
	defer hwMu.Unlock()
	if hwCache == nil {
		h := detectHW()
		hwCache = &h
	}
	return *hwCache
}

// gpuKind is the kind of card the graphics card engine will use ("" when none).
func gpuKind() string {
	h := currentGPU()
	if !h.Usable {
		return ""
	}
	return h.Kind
}

// detectGPU looks at this computer's cards: NVIDIA through nvidia-smi (the NVIDIA driver installs it), Intel
// through the PCI numbers; on a Mac the Apple chip.
func detectGPU() hardware {
	if isMac {
		return detectMac()
	}
	h := pickGPU(detectNvidia(), detectIntel())
	h.OS = pickStr(isWindows, "windows", "linux")
	return h
}

func detectNvidia() []card {
	query := func(fields string) []string {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu="+fields, "--format=csv,noheader,nounits")
		hideWindow(c)
		out, err := c.Output()
		if err != nil || strings.TrimSpace(string(out)) == "" {
			return nil
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
	lines := query("name,memory.total,compute_cap")
	if lines == nil {
		lines = query("name,memory.total") // older drivers do not know compute_cap
	}
	return parseNvidia(lines)
}

// parseNvidia reads the csv lines of nvidia-smi. Older drivers do not say the compute capability (0).
func parseNvidia(lines []string) []card {
	var out []card
	for _, l := range lines {
		p := strings.Split(l, ",")
		if len(p) < 2 {
			continue
		}
		mem, _ := strconv.Atoi(strings.TrimSpace(p[1]))
		var cc float64
		if len(p) > 2 {
			cc, _ = strconv.ParseFloat(strings.TrimSpace(p[2]), 64)
		}
		out = append(out, card{name: strings.TrimSpace(p[0]), memMB: mem, cc: cc})
	}
	return out
}

var (
	lspciIntelRe = regexp.MustCompile(`(?i)\[8086:([0-9a-f]{4})\]`)
	pnpDevRe     = regexp.MustCompile(`(?i)VEN_8086&DEV_([0-9a-f]{4})`)
)

// intelFromLspci reads the output of "lspci -nn": every Intel display device with its number.
func intelFromLspci(out string) []card {
	var cs []card
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "VGA compatible controller") && !strings.Contains(l, "Display controller") && !strings.Contains(l, "3D controller") {
			continue
		}
		m := lspciIntelRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		dev, _ := strconv.ParseInt(m[1], 16, 32)
		name := l
		if k := strings.Index(l, "controller: "); k >= 0 {
			name = l[k+len("controller: "):]
		}
		cs = append(cs, card{name: strings.TrimSpace(name), dev: int(dev)})
	}
	return cs
}

// intelFromWindows reads lines "Name|PNPDeviceID" (one per graphics adapter, from Windows' own list).
func intelFromWindows(out string) []card {
	var cs []card
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		k := strings.LastIndex(l, "|")
		if k < 0 {
			continue
		}
		m := pnpDevRe.FindStringSubmatch(l[k+1:])
		if m == nil {
			continue
		}
		dev, _ := strconv.ParseInt(m[1], 16, 32)
		cs = append(cs, card{name: strings.TrimSpace(l[:k]), dev: int(dev)})
	}
	return cs
}

// intelFromSysfs is the fallback on Linux when lspci is not installed: the vendor and device files of the cards.
func intelFromSysfs() []card {
	var cs []card
	vendors, _ := filepath.Glob("/sys/class/drm/card?/device/vendor")
	for _, v := range vendors {
		vb, e1 := os.ReadFile(v)
		db, e2 := os.ReadFile(filepath.Join(filepath.Dir(v), "device"))
		if e1 != nil || e2 != nil || strings.TrimSpace(strings.ToLower(string(vb))) != "0x8086" {
			continue
		}
		dev, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(strings.ToLower(string(db))), "0x"), 16, 32)
		if err == nil {
			cs = append(cs, card{name: fmt.Sprintf("Intel graphics (device 0x%04X)", dev), dev: int(dev)})
		}
	}
	return cs
}

func detectIntel() []card {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if isWindows {
		c := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name + '|' + $_.PNPDeviceID }")
		hideWindow(c)
		if out, err := c.Output(); err == nil {
			return intelFromWindows(string(out))
		}
		return nil
	}
	if out, err := exec.CommandContext(ctx, "lspci", "-nn").Output(); err == nil {
		if cs := intelFromLspci(string(out)); len(cs) > 0 {
			return cs
		}
	}
	return intelFromSysfs()
}
