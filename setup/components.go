// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// selection is what the user ticked on the setup page. A nil selection means everything.
type selection struct {
	CPU, GPU, ASR bool
	MLX           bool     // Mac only: the MLX engine, the default there next to the regular engine (ticked unless the user unticks it)
	Voices        []string // sample voices to carry over to the graphics card engine; nil means all
}

func (i *installer) selected() selection {
	if i.sel == nil {
		return selection{CPU: true, GPU: true, ASR: true, MLX: isMac}
	}
	return *i.sel
}

// needLibs: PyTorch and the OmniVoice code are used by the graphics card engine and also by the
// transcription model, so either one needs them.
func (s selection) needLibs() bool { return s.GPU || s.ASR }

// Sizes are estimates in MB (PyTorch with its CUDA libraries is most of it). They are shown
// before installing; the real files can differ by a few percent.
type compInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Detail    string `json:"detail"`
	Required  bool   `json:"required"`
	DiskMB    int    `json:"diskMB"`
	LoadMB    int    `json:"downloadMB"`
	Installed bool   `json:"installed"`
}

func (i *installer) libsDone() bool {
	if gpuKind() == kindIntel {
		return i.pkgDone("torch", intelTorchVersion) && i.pkgDone("omnivoice", "0.2.1")
	}
	return i.pkgDone("torch", pickStr(isUnix, "2.8.0", "2.8.0+cu128")) && i.pkgDone("omnivoice", "0.2.1")
}

func (i *installer) components() (list []compInfo, libs compInfo) {
	libs = compInfo{ID: "libs", Name: "PyTorch and OmniVoice code", DiskMB: 6300, LoadMB: 3400, Installed: i.libsDone()}
	switch {
	case isMac: // the Mac build of PyTorch has no CUDA libraries; it and its Python packages are smaller
		libs.DiskMB, libs.LoadMB = 2600, 900
	case gpuKind() == kindIntel:
		// Download measured: PyTorch for Intel GPUs about 1.8 GB plus the OmniVoice packages about 0.2 GB.
		// The size on disk was not measured; this is an estimate.
		libs.DiskMB, libs.LoadMB = 4500, 2000
	}
	list = []compInfo{
		{ID: "base", Name: "Basic program", Detail: "SimpleVoice OBS Relay with soundbites (sound clips for emotes), Python, audio conversion (ffmpeg). Always installed. On its own it plays sound clips but does not read text aloud.",
			Required: true, DiskMB: 250, LoadMB: 100, Installed: i.pkgDone("imageio_ffmpeg", "0.8.1") && has(i.dir, appExeName)},
		{ID: "cpu", Name: "Processor engine", Detail: "Works on any PC. Built-in voices, no cloning. Also makes the sample voices you tick below for the graphics card engine.",
			DiskMB: 220, LoadMB: 160, Installed: i.kokoroDone()},
		{ID: "gpu", Name: engineName(gpuKind()), Detail: "Best quality and voice cloning. Works with NVIDIA RTX cards (RTX 20 series and newer) and with the larger Intel Arc cards (A580, A750, A770 and the B-series). Older NVIDIA cards (GTX) and smaller Intel cards cannot use it. Includes PyTorch.",
			DiskMB: libs.DiskMB + 3000, LoadMB: libs.LoadMB + 3000, Installed: i.libsDone() && i.modelDone()},
		{ID: "asr", Name: "Transcription", Detail: "Writes down the words of a new voice recording for you. Needs PyTorch: adds about 6.3 GB if the graphics card engine is not ticked.",
			DiskMB: 1600, LoadMB: 1600, Installed: i.libsDone() && i.asrDone()},
	}
	if isMac {
		list = append(list, compInfo{ID: "mlx", Name: "Apple GPU through MLX (default engine)",
			Detail: "Recommended. Voice cloning through Apple's MLX: the same OmniVoice voices and quality, faster in a test on one Mac. The control panel uses it by default (Automatic) and falls back to the regular engine if it cannot start. Installs its own packages and a second copy of the voice model.",
			DiskMB: mlxDiskMB, LoadMB: mlxLoadMB, Installed: i.mlxDone()})
		for k := range list {
			switch list[k].ID {
			case "cpu":
				list[k].Detail = "Built-in voices, no cloning. Also makes the sample voices you tick below for the cloning engine."
			case "gpu":
				list[k].Name = engineName(kindApple)
				list[k].Detail = "Best quality and voice cloning, runs on the Apple GPU of your M-series chip. Needs 16 GB of memory or more to be comfortable."
			case "asr":
				list[k].Detail = "Writes down the words of a new voice recording for you. Needs PyTorch: adds about 2.6 GB if the cloning engine is not ticked."
			}
		}
	}
	if gpuKind() == kindIntel {
		for k := range list {
			if list[k].ID == "asr" {
				list[k].Detail = "Writes down the words of a new voice recording for you. Runs on the processor with an Intel card. Needs PyTorch: adds about 4.5 GB if the graphics card engine is not ticked."
			}
		}
	}
	return list, libs
}

// planned adds up what a selection would still download and write, leaving out what is installed.
func (i *installer) planned(s selection) (diskMB, loadMB int) {
	list, libs := i.components()
	add := func(c compInfo) {
		if !c.Installed {
			diskMB += c.DiskMB
			loadMB += c.LoadMB
		}
	}
	for _, c := range list {
		switch {
		case c.ID == "base", c.ID == "cpu" && s.CPU, c.ID == "asr" && s.ASR, c.ID == "gpu" && s.GPU, c.ID == "mlx" && s.MLX:
			if c.ID == "gpu" {
				// the graphics card engine line includes the libraries; count them once
				m := compInfo{DiskMB: 3000, LoadMB: 3000, Installed: i.modelDone()}
				add(m)
				add(libs)
			} else if c.ID == "asr" {
				add(compInfo{DiskMB: 1600, LoadMB: 1600, Installed: i.asrDone()})
				if !s.GPU {
					add(libs)
				}
			} else {
				add(c)
			}
		}
	}
	return
}

// detectMac: an Apple Silicon Mac always has a GPU that PyTorch can use (Metal). Memory is shared
// with the system, so the hint follows the installed memory.
func detectMac() hardware {
	h := hardware{OS: "darwin", Engine: engineName(kindApple)}
	if macCheckMachine() != nil {
		h.Refusal = "This Mac has no Apple Silicon chip (M1 or newer)."
		h.Info = h.Refusal
		return h
	}
	h.GPU, h.Usable, h.Kind, h.Vendor, h.Name = true, true, kindApple, "Apple", "Apple Silicon"
	if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		h.Name = strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
		if b, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			h.VRAMMB = int(b >> 20)
		}
	}
	if h.VRAMMB > 0 && h.VRAMMB < 12000 {
		h.Info = fmt.Sprintf("%s, %.0f GB memory. That is not much: the cloning engine may be slow or run out of memory. The processor engine is the safe choice.", h.Name, float64(h.VRAMMB)/1024)
	} else {
		h.Info = fmt.Sprintf("%s, %.0f GB memory. Should work.", h.Name, float64(h.VRAMMB)/1024)
	}
	return h
}
