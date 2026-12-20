// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) eikira

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mlxByID(list []compInfo) *compInfo {
	for k := range list {
		if list[k].ID == "mlx" {
			return &list[k]
		}
	}
	return nil
}

// The MLX engine is the default engine on a Mac: it is offered there only, is part of "everything" there, and
// counts toward the sizes only when ticked.
func TestMlxIsAnOptionalMacComponent(t *testing.T) {
	i := testInstaller(t)
	if list, _ := i.components(); mlxByID(list) != nil {
		t.Fatal("MLX must not be offered outside a Mac")
	}
	if i.selected().MLX {
		t.Fatal("no list sent outside a Mac must not install MLX")
	}
	asMac(t)
	list, _ := i.components()
	c := mlxByID(list)
	if c == nil || c.Required || c.Installed {
		t.Fatalf("MLX on a Mac: %+v", c)
	}
	d0, l0 := i.planned(selection{CPU: true, GPU: true, ASR: true})
	d1, l1 := i.planned(selection{CPU: true, GPU: true, ASR: true, MLX: true})
	if d1-d0 != mlxDiskMB || l1-l0 != mlxLoadMB {
		t.Fatalf("MLX adds %d/%d MB, want %d/%d", d1-d0, l1-l0, mlxDiskMB, mlxLoadMB)
	}
	if !i.selected().MLX {
		t.Fatal("no list sent on a Mac must install the MLX engine, the default there")
	}

	for _, p := range i.owned(false) {
		if p == i.extraDir() {
			return
		}
	}
	t.Fatal("uninstall would leave the MLX folder behind")
}

func TestMlxInstallPutsPackagesAndModelInTheirOwnFolders(t *testing.T) {
	asMac(t)
	i := testInstaller(t)
	var calls []string
	var envs [][]string
	i.exec = func(ctx context.Context, env []string, logf func(string), name string, args ...string) error {
		joined := strings.Join(args, " ")
		calls = append(calls, joined)
		envs = append(envs, env)
		switch {
		case strings.Contains(joined, "--target"):
			os.MkdirAll(filepath.Join(i.mlxSite(), "mlx_audio-0.6.9.dist-info"), 0o755)
		case strings.Contains(joined, mlxRepo):
			snap := filepath.Join(i.mlxHome(), "hub", "models--mlx-community--OmniVoice-bf16", "snapshots", "abc")
			os.MkdirAll(snap, 0o755)
			os.WriteFile(filepath.Join(snap, "config.json"), []byte("{}"), 0o644)
		}
		return nil
	}
	// an older, half-finished install must not leave its records behind
	os.MkdirAll(i.mlxSite(), 0o755)
	stale := filepath.Join(i.mlxSite(), "stale-1.0.dist-info")
	os.MkdirAll(stale, 0o755)

	if err := i.installMLX(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := i.downloadMLX(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the old records of the MLX folder were kept")
	}
	if len(calls) != 2 || !strings.Contains(calls[0], "--target "+i.mlxSite()) {
		t.Fatalf("calls: %q", calls)
	}
	for _, pin := range []string{"mlx-audio==0.6.9", "torchaudio==2.11.1", "torch==2.15.0", "transformers==5.25.1"} { // the versions that ran on a Mac
		if !strings.Contains(calls[0], pin) {
			t.Errorf("pip call lacks %s: %s", pin, calls[0])
		}
	}
	env := strings.Join(envs[1], "\n")
	if !strings.Contains(env, "HF_HOME="+i.mlxHome()) || !strings.Contains(env, "PYTHONPATH="+i.mlxSite()) {
		t.Errorf("the model must be fetched into the folder the engine reads from:\n%s", env)
	}
	if !i.mlxDone() {
		t.Fatal("MLX should count as installed")
	}
	list, _ := i.components()
	if c := mlxByID(list); c == nil || !c.Installed {
		t.Fatalf("component after install: %+v", c)
	}
	// a second run installs and downloads nothing
	calls = nil
	if err := i.installMLX(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := i.downloadMLX(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("rerun: %q", calls)
	}
}

func TestMlxIncompleteInstallIsAnError(t *testing.T) {
	asMac(t)
	i := testInstaller(t)
	i.retries = 0
	i.exec = func(ctx context.Context, env []string, logf func(string), name string, args ...string) error {
		return nil
	}
	if err := i.installMLX(context.Background()); err == nil {
		t.Error("packages that did not land must fail the step")
	}
	if err := i.downloadMLX(context.Background()); err == nil {
		t.Error("a model that did not land must fail the step")
	}
}

// Ticking MLX on the page reaches the installer, and without a usable Apple GPU it is dropped.
func TestMlxTickReachesTheInstaller(t *testing.T) {
	asMac(t)
	_, ts := testServer(t, func(context.Context) error { return nil })
	gotSel = nil
	if got := post(t, ts.URL+"/start", `{"accepted":true,"components":["cpu","gpu","mlx"]}`, true, ""); got != 200 {
		t.Fatalf("start: %d", got)
	}
	if gotSel == nil || !gotSel.MLX || !gotSel.GPU {
		t.Fatalf("selection: %+v", gotSel)
	}
}
