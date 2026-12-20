package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Mac MLX engine cannot run in the test environment, so this runs the real worker class against a small
// stand-in package that behaves as the documented API does.
func TestMlxBackendAgainstStandIn(t *testing.T) {
	py := needPython(t)
	if exec.Command(py, "-c", "import numpy").Run() != nil {
		t.Skip("numpy not installed")
	}
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// stand-in mlx_audio: generate() yields results with .audio, takes ref_audio/ref_text/language
	write("extra/mlx/site/mlx_audio/__init__.py", "")
	write("extra/mlx/site/mlx_audio/tts/__init__.py", "")
	write("extra/mlx/site/mlx_audio/tts/utils.py", `
import numpy as np
CALLS = []
class R:
    def __init__(self, a): self.audio = a
class M:
    sample_rate = 24000
    def generate(self, **kw):
        CALLS.append(kw)
        yield R(np.full(100, 0.5, dtype=np.float32))
        yield R(np.full(50, -2.0, dtype=np.float32))
def load_model(repo):
    CALLS.append({"repo": repo})
    return M()
`)
	write("ref.wav", "x")
	script := `
import sys, os, importlib.util
spec = importlib.util.spec_from_file_location("worker", sys.argv[1])
w = importlib.util.module_from_spec(spec); spec.loader.exec_module(w)
wav = os.path.join(sys.argv[2], "ref.wav")
# MLX
b = w.MlxBackend()
assert w.status["device"] == "Apple GPU (MLX)", w.status
pcm, rate = b.synth("Hello there", "Anna", wav, "the words", 1.0, 32, "english")
import mlx_audio.tts.utils as u
assert u.CALLS[0] == {"repo": "mlx-community/OmniVoice-bf16"}, u.CALLS
last = u.CALLS[-1]
assert last["text"] == "Hello there" and last["ref_audio"] == wav and last["ref_text"] == "the words" and last["language"] == "english", last
assert rate == 24000 and len(pcm) == 150 * 2, (rate, len(pcm))
import struct
s = struct.unpack("<150h", pcm)
assert s[0] == 16383 and s[-1] == -32767, (s[0], s[-1])   # clipped to the 16-bit range
print("OK")
`
	run := func(extra string) (string, error) {
		cmd := exec.Command(py, "-c", script, "worker.py", dir)
		cmd.Dir = dir
		write("worker.py", string(workerPy))
		cmd.Args = []string{py, "-c", script, filepath.Join(dir, "worker.py"), dir}
		cmd.Env = append(os.Environ(), "OMNI_EXTRA_DIR="+extra)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	out, err := run(filepath.Join(dir, "extra"))
	if err != nil || !strings.Contains(out, "OK") {
		t.Fatalf("%v\n%s", err, out)
	}
	// Not installed: a clear message instead of a crash.
	out, err = run(filepath.Join(dir, "nothing-here"))
	if err == nil || !strings.Contains(out, "run Setup again") && !strings.Contains(out, "Run Setup again") {
		t.Fatalf("a missing MLX engine must say how to install it:\n%s", out)
	}
}

// With several graphics devices in one PC the worker follows the card policy of Setup: NVIDIA before Apple before
// Intel; an accepted NVIDIA card (RTX in the name, or compute capability 8 or more) before one that is not, then the
// most video memory. Run against stand-ins for the PyTorch calls.
func TestWorkerPicksTheGraphicsDeviceLikeSetup(t *testing.T) {
	py := needPython(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "worker.py")
	if err := os.WriteFile(script, workerPy, 0o644); err != nil {
		t.Fatal(err)
	}
	code := `
import sys, importlib.util
from types import SimpleNamespace as N
spec = importlib.util.spec_from_file_location("worker", sys.argv[1])
w = importlib.util.module_from_spec(spec); spec.loader.exec_module(w)
GB = 2**30
def cuda(*cards):
    return N(is_available=lambda: len(cards) > 0, device_count=lambda: len(cards),
             get_device_name=lambda i: cards[i][0],
             get_device_properties=lambda i: N(major=cards[i][1], total_memory=cards[i][2] * GB))
def xpu(*cards):  # (name, memory in GB, PCI device number or None)
    return N(is_available=lambda: len(cards) > 0, device_count=lambda: len(cards),
             get_device_name=lambda i: cards[i][0],
             get_device_properties=lambda i: N(total_memory=cards[i][1] * GB, **({"device_id": cards[i][2]} if len(cards[i]) > 2 else {})))
def torch(c=None, x=None, mps=False):
    return N(cuda=c or cuda(), xpu=x or xpu(), backends=N(mps=N(is_available=lambda: mps)))
def pick(**kw): return w.pick_device(torch(**kw))
assert pick() == (None, ""), pick()
assert pick(c=cuda(("NVIDIA GeForce RTX 2070", 7, 8))) == ("cuda:0", "NVIDIA GeForce RTX 2070")
# a card that Setup refuses (GTX, capability 7.5 without RTX in the name) never beats an accepted one, whatever its memory
assert pick(c=cuda(("NVIDIA GeForce GTX 1660", 7, 24), ("NVIDIA GeForce RTX 3060", 8, 12)))[0] == "cuda:1"
assert pick(c=cuda(("NVIDIA GeForce RTX 3060", 8, 12), ("NVIDIA GeForce RTX 4090", 8, 24)))[0] == "cuda:1", "more memory wins"
assert pick(c=cuda(("NVIDIA GeForce RTX 3060", 8, 12), ("NVIDIA GeForce RTX 3060 Ti", 8, 12)))[0] == "cuda:0", "a tie keeps the first"
assert pick(c=cuda(("Tesla T4", 7, 16), ("A10", 8, 24)))[0] == "cuda:1", "compute capability 8 counts without RTX"
# NVIDIA before Apple before Intel
A770 = "Intel(R) Arc(TM) A770 Graphics"
assert pick(c=cuda(("NVIDIA GeForce RTX 2070", 7, 8)), x=xpu((A770, 16)))[0] == "cuda:0"
assert pick(mps=True, x=xpu((A770, 16))) == ("mps", "Apple GPU (MPS)")
assert pick(x=xpu(("Intel(R) Arc(TM) A380 Graphics", 6), (A770, 16))) == ("xpu:1", A770)
assert pick(x=xpu(("Intel(R) Arc(TM) A750 Graphics", 8)))[0] == "xpu:0"
assert pick(x=xpu(("Intel(R) Arc(TM) B580 Graphics", 12)))[0] == "xpu:0"
# cards that Setup refuses are never used: the small chip, and integrated graphics (which are also called Arc)
assert pick(x=xpu(("Intel(R) Arc(TM) A380 Graphics", 6))) == (None, "")
assert pick(x=xpu(("Intel(R) Arc(TM) Graphics", 16))) == (None, "")
assert pick(x=xpu(("Intel(R) Arc(TM) Graphics", 16, 0x7D55))) == (None, "")
assert pick(x=xpu(("Intel(R) Arc(TM) A380 Graphics", 6, 0x56A5))) == (None, "")
assert pick(x=xpu(("Intel(R) Arc(TM) Graphics", 16), (A770, 8)))[0] == "xpu:1", "the iGPU has more memory but is refused"
# the PCI device number decides when PyTorch reports it, whatever the name says
assert pick(x=xpu(("Intel(R) Graphics", 16, 0x56A0)))[0] == "xpu:0"
assert pick(x=xpu(("Intel(R) Graphics", 16, 0xE20B)))[0] == "xpu:0"
assert pick(x=xpu((A770, 16, 0x7D55))) == (None, "")
# a card whose properties cannot be read does not stop the choice
bad = N(is_available=lambda: True, device_count=lambda: 2, get_device_name=lambda i: "RTX 2070" if i else "RTX 3060",
        get_device_properties=lambda i: (_ for _ in ()).throw(RuntimeError("no")) if i == 0 else N(major=7, total_memory=8 * GB))
assert w.pick_device(N(cuda=bad, xpu=xpu(), backends=N(mps=N(is_available=lambda: False))))[0] == "cuda:1"
print("OK")
`
	out, err := exec.Command(py, "-c", code, script).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "OK") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// needPython gives a Python that really runs, or skips the test.
func needPython(t *testing.T) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil || exec.Command(py, "-c", "").Run() != nil {
		t.Skip("python3 not installed")
	}
	return py
}
