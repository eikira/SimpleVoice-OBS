package main

import (
	"strings"
	"testing"
)

// Without a usable graphics card EVERYTHING must be grayed out and never marked or applied, and PROCESSOR ENGINE ONLY
// is the one marked when the processor engine alone is chosen (it used to be the other way round).
func TestQuickChoicesWithoutGraphicsCard(t *testing.T) {
	ui := string(uiHTML)
	for _, want := range []string{
		`$("pAll").classList.toggle("off", !usable());`,
		`$("pAll").classList.toggle("sel", usable() && chosen.cpu && chosen.gpu && chosen.asr);`,
		`$("pCpu").classList.toggle("sel", chosen.cpu && !chosen.gpu && !chosen.asr);`,
		`if (!usable()) return; Object.assign(chosen, {cpu: true, gpu: true, asr: true, mlx: !!$("c_mlx")});`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html lost: %s", want)
		}
	}
}
