# SimpleVoice OBS engine worker: keeps a voice engine loaded. The transcription model runs in a second process, only while needed.
# Started and stopped by the SimpleVoice OBS relay. It only listens on 127.0.0.1 and needs a token.
#
#   --backend omnivoice   graphics card (NVIDIA, Apple MPS or MLX, Intel Arc), clones voices from a reference recording
#   --backend kokoro      CPU only, built-in voices (no cloning), for computers without a GPU
#
# Copyright (C) 2026 eikira.
# SPDX-License-Identifier: GPL-3.0-or-later
# OmniVoice (k2-fsa): code Apache-2.0, model weights CC-BY-NC (non-commercial).
# Kokoro-82M: Apache-2.0. kokoro-onnx: MIT. Whisper (OpenAI): MIT.
import argparse
import faulthandler
import hmac
import http.client
import io
import json
import math
import os
import re
import socket
import struct
import subprocess
import sys
import threading
import time
import wave
from http.server import BaseHTTPRequestHandler, HTTPServer, ThreadingHTTPServer

if sys.platform == "darwin":
    os.environ.setdefault("PYTORCH_ENABLE_MPS_FALLBACK", "1")  # operations the Apple GPU lacks run on the CPU instead

status = {"state": "loading", "error": "", "reason": "", "device": "", "asr": "loading", "asr_error": "", "asr_device": ""}
speak_lock = threading.Lock()  # one speech at a time
backend = None
transcriber = None
token = os.environ.get("OMNIVOICE_TOKEN", "")
FAKE = os.environ.get("OMNIVOICE_FAKE") == "1"

# Built-in voices of the CPU engine: shown name -> Kokoro voice. Names match the starter voices
# that setup makes for the GPU engine, so a voice name works with either engine.
KOKORO_VOICES = {
    "Heart": "af_heart", "Bella": "af_bella", "Nicole": "af_nicole", "Aoede": "af_aoede", "Kore": "af_kore", "Sarah": "af_sarah",
    "Michael": "am_michael", "Fenrir": "am_fenrir", "Puck": "am_puck",
    "Emma": "bf_emma", "Isabella": "bf_isabella", "George": "bm_george", "Fable": "bm_fable",
}
STARTERS = list(KOKORO_VOICES)  # every processor voice also becomes a sample voice for the graphics card engine
STARTER_TEXT = "Hello, and welcome to the stream. Thanks for being here, I hope you enjoy the show and have a great time."


_ONES = ["zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve",
         "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"]
_TENS = ["", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"]
_SCALES = [(10**9, "billion"), (10**6, "million"), (10**3, "thousand")]
_ORD = {"one": "first", "two": "second", "three": "third", "five": "fifth", "eight": "eighth", "nine": "ninth",
        "twelve": "twelfth"}


def _say_below_1000(n):
    out = []
    if n >= 100:
        out.append(_ONES[n // 100] + " hundred")
        n %= 100
    if n >= 20:
        t = _TENS[n // 10]
        out.append(t + ("-" + _ONES[n % 10] if n % 10 else ""))
    elif n > 0 or not out:
        out.append(_ONES[n])
    return " ".join(out)


def say_number(n):
    """English words for a whole number below one trillion (1234 -> one thousand two hundred thirty-four)."""
    if n < 1000:
        return _say_below_1000(n)
    out = []
    for size, name in _SCALES:
        if n >= size:
            out.append(_say_below_1000(n // size) + " " + name)
            n %= size
    if n:
        out.append(_say_below_1000(n))
    return " ".join(out)


def say_ordinal(n):
    words = say_number(n)
    cut = max(words.rfind(" "), words.rfind("-")) + 1  # the last word decides the ending
    head, last = words[:cut], words[cut:]
    if last in _ORD:
        last = _ORD[last]
    elif last.endswith("y"):
        last = last[:-1] + "ieth"
    else:
        last += "th"
    return head + last


_NUM = re.compile(
    r"(?P<time>\b(?P<h>\d{1,2}):(?P<m>\d{2})\b)"
    r"|(?P<cur>\$(?P<dol>\d{1,3}(?:,\d{3})+|\d+)(?:\.(?P<cents>\d{2}))?)"
    r"|(?P<ord>\b(?P<on>\d+)(?:st|nd|rd|th)\b)"
    r"|(?P<dec>(?P<di>\d{1,3}(?:,\d{3})+|\d+)\.(?P<df>\d+))(?P<pc1>\s*%)?"
    r"|(?P<int>\d{1,3}(?:,\d{3})+|\d+)(?P<pc2>\s*%)?"
)


def _num_sub(m):
    def whole(s):
        s = s.replace(",", "")
        if len(s) > 12:  # a huge digit string stays as it is (and is never turned into a huge integer)
            return None
        n = int(s)
        return say_number(n) if n < 10**12 else None

    if m.group("time"):
        h, mi = int(m.group("h")), int(m.group("m"))
        if h > 23 or mi > 59:
            return m.group(0)
        return say_number(h) + ("" if mi == 0 else " oh " + say_number(mi) if mi < 10 else " " + say_number(mi)) + (" o'clock" if mi == 0 else "")
    if m.group("cur"):
        d = whole(m.group("dol"))
        if d is None:
            return m.group(0)
        n = int(m.group("dol").replace(",", ""))
        out = d + (" dollar" if n == 1 else " dollars")
        if m.group("cents") and int(m.group("cents")):
            c = int(m.group("cents"))
            out += " and " + say_number(c) + (" cent" if c == 1 else " cents")
        return out
    if m.group("ord"):
        n = int(m.group("on")) if len(m.group("on")) <= 12 else 10**12
        return say_ordinal(n) if n < 10**12 else m.group(0)
    if m.group("dec"):
        d = whole(m.group("di"))
        if d is None:
            return m.group(0)
        out = d + " point " + " ".join(_ONES[int(c)] for c in m.group("df"))
        return out + (" percent" if m.group("pc1") else "")
    d = whole(m.group("int"))
    if d is None:
        return m.group(0)
    return d + (" percent" if m.group("pc2") else "")


def spoken_numbers(text):
    """Write the numbers in an English text as words, so the model reads them and plans the right length.
    Text in [brackets] (pronunciation hints, sound tags) is left alone."""
    parts = re.split(r"(\[[^\]]*\])", text)
    return "".join(p if p.startswith("[") else _NUM.sub(_num_sub, p) for p in parts)


def log(msg):
    print(msg, file=sys.stderr, flush=True)


def memory():
    """This process's memory in words: what is in RAM now and, on Windows, what is reserved for it."""
    try:
        if os.name == "nt":
            import ctypes

            class Counters(ctypes.Structure):  # PROCESS_MEMORY_COUNTERS_EX
                _fields_ = [("cb", ctypes.c_uint32), ("faults", ctypes.c_uint32)] + [(n, ctypes.c_size_t) for n in (
                    "peak_ws", "ws", "peak_paged", "paged", "peak_nonpaged", "nonpaged", "pagefile", "peak_pagefile", "private")]

            k32 = ctypes.WinDLL("kernel32")  # its own handle, so the argument types set here touch nothing else
            k32.GetCurrentProcess.restype = ctypes.c_void_p
            k32.K32GetProcessMemoryInfo.argtypes = [ctypes.c_void_p, ctypes.c_void_p, ctypes.c_uint32]
            c = Counters()
            c.cb = ctypes.sizeof(c)
            if not k32.K32GetProcessMemoryInfo(k32.GetCurrentProcess(), ctypes.byref(c), c.cb):
                return "unknown"
            return "%d MB in RAM, %d MB reserved" % (c.ws >> 20, c.private >> 20)
        with open("/proc/self/status") as f:  # Linux; elsewhere there is no such file
            for line in f:
                if line.startswith("VmRSS:"):
                    return "%d MB in RAM" % (int(line.split()[1]) >> 10)
    except Exception:
        pass
    return "unknown"


def log_memory(after):
    log("memory after %s: %s" % (after, memory()))


class NoGPU(RuntimeError):
    pass


# ---- speech engines ------------------------------------------------------------------------


def intel_allowed(props, name):
    """The Intel cards Setup accepts: the large Alchemist chip (A770, A750, A580 and the mobile A770M, A730M, A550M)
    and Battlemage. Everything else is refused: the small and middle chips (A310, A380, ...) and all integrated
    graphics, which are called "Intel(R) Arc(TM) Graphics". The PCI device number decides when PyTorch reports it;
    otherwise the name does."""
    dev = getattr(props, "device_id", None)
    if isinstance(dev, int) and dev > 0:
        return 0x56A0 <= dev <= 0x56A2 or 0x5690 <= dev <= 0x5692 or 0xE202 <= dev <= 0xE223
    return re.search(r"Arc\(TM\) (A(770|750|580)|A(730|550)M|B\d{3})\b", name or "") is not None


def pick_device(torch):
    """Which graphics device runs the voice model: (device, name), or (None, "") when there is none.
    With several cards: NVIDIA before Apple before Intel. Among NVIDIA cards one that Setup accepts (the name has
    RTX, or compute capability 8.0 or higher) comes first, then the one with the most video memory. If only cards
    that Setup would refuse are present, the best of them is still returned: Setup already decides at install time
    whether the graphics card engine is installed at all, so this function does not refuse a CUDA card again.
    Among the Intel cards only those that Setup accepts are considered (the one with the most video memory); an
    Intel card that Setup refuses is never used. The first one wins a tie."""
    if torch.cuda.is_available():
        best, best_key = 0, None
        for i in range(torch.cuda.device_count()):
            try:
                props = torch.cuda.get_device_properties(i)
                allowed = "RTX" in torch.cuda.get_device_name(i).upper() or props.major >= 8
                key = (allowed, props.total_memory)
            except Exception:
                key = (False, 0)
            if best_key is None or key > best_key:
                best, best_key = i, key
        return "cuda:%d" % best, torch.cuda.get_device_name(best)
    if getattr(torch.backends, "mps", None) is not None and torch.backends.mps.is_available():
        return "mps", "Apple GPU (MPS)"  # Apple Silicon Macs
    if hasattr(torch, "xpu") and torch.xpu.is_available():  # Intel Arc (PyTorch build for Intel GPUs)
        best, best_mem = None, -1
        for i in range(torch.xpu.device_count()):
            try:
                props = torch.xpu.get_device_properties(i)
                if not intel_allowed(props, torch.xpu.get_device_name(i)):
                    continue
                mem = props.total_memory
            except Exception:
                continue
            if mem > best_mem:
                best, best_mem = i, mem
        if best is not None:
            return "xpu:%d" % best, torch.xpu.get_device_name(best)
    return None, ""


class OmniBackend:
    kind = "gpu"

    def __init__(self, model_dir):
        log("loading PyTorch...")
        import torch

        log_memory("loading PyTorch")
        log("loading the OmniVoice code...")
        from omnivoice import OmniVoice

        log_memory("loading the OmniVoice code")

        dev, name = pick_device(torch)
        if dev is None:
            raise NoGPU("No NVIDIA GPU (or Apple GPU on a Mac, or Intel Arc GPU) is available to PyTorch.")
        self.torch = torch
        log("loading the voice model onto the graphics card...")
        self.model = OmniVoice.from_pretrained(model_dir, device_map=dev, dtype=torch.float16)
        self.prompts = {}  # reference voice -> prepared prompt, so each voice is analysed only once
        status["device"] = name
        log_memory("loading the voice model")
        log("warming up (the first sentence is slow)...")
        try:  # first run compiles GPU kernels; do it now, not during the first chat message
            with torch.inference_mode():
                self.model.generate(text="Hello.", num_step=4)
        except Exception as e:  # warm-up is optional
            log("warm-up skipped: %s" % e)

    def voices(self):
        return []

    def synth(self, text, voice, wav, ref_text, speed, steps, language=""):
        key = (wav, os.path.getmtime(wav), ref_text)
        prompt = self.prompts.get(key)
        if prompt is None:
            with self.torch.inference_mode():
                prompt = self.model.create_voice_clone_prompt(ref_audio=wav, ref_text=ref_text)
            if len(self.prompts) >= 16:
                self.prompts.pop(next(iter(self.prompts)))
            self.prompts[key] = prompt
        args = {"text": text, "voice_clone_prompt": prompt, "num_step": steps}
        if language:  # naming the language gives slightly better results than leaving it open
            args["language"] = language
        if abs(speed - 1.0) > 1e-6:
            args["speed"] = speed
        audio = self.model.generate(**args)[0]
        import numpy as np

        pcm = (np.clip(np.asarray(audio, dtype=np.float32), -1.0, 1.0) * 32767).astype("<i2").tobytes()
        return pcm, int(self.model.sampling_rate)


def _extra_site(name):
    """The MLX engine (macOS) lives in its own folder, so it cannot disturb the main engine's packages."""
    d = os.environ.get("OMNI_EXTRA_DIR", "")
    if not d:
        raise RuntimeError("The MLX engine is not installed. Run Setup again and tick \"Apple GPU through MLX\".")
    site = os.path.join(d, name, "site")
    if not os.path.isdir(site):
        raise RuntimeError("The MLX engine is not installed. Run Setup again and tick \"Apple GPU through MLX\".")
    sys.path.insert(0, site)


def _pcm16(audio):
    import numpy as np

    a = np.asarray(audio, dtype=np.float32).reshape(-1)
    return (np.clip(a, -1.0, 1.0) * 32767).astype("<i2").tobytes()


class MlxBackend:
    """Voice cloning on the Apple GPU through MLX (mlx-audio): the OmniVoice model, same voices and quality as the
    regular graphics card engine. Setup installs the packages into extra/mlx/site and the model into extra/hf."""

    kind = "gpu"
    REPO = "mlx-community/OmniVoice-bf16"
    LABEL = "Apple GPU (MLX)"

    def __init__(self):
        _extra_site("mlx")
        log("loading MLX...")
        from mlx_audio.tts.utils import load_model

        log("loading the voice model (MLX)...")
        self.model = load_model(self.REPO)
        status["device"] = self.LABEL
        log("warming up (the first sentence is slow)...")
        try:
            self._run("Hello.", "", "", "")
        except Exception as e:  # warm-up is optional (and needs a reference voice)
            log("warm-up skipped: %s" % e)

    def voices(self):
        return []

    def _run(self, text, wav, ref_text, language):
        import numpy as np

        args = {"text": text}
        if wav:
            args["ref_audio"], args["ref_text"] = wav, ref_text
        if language:
            args["language"] = language
        parts = [np.asarray(r.audio, dtype=np.float32).reshape(-1) for r in self.model.generate(**args)]
        if not parts:
            raise RuntimeError("the engine returned no audio")
        return np.concatenate(parts), int(getattr(self.model, "sample_rate", 24000) or 24000)

    def synth(self, text, voice, wav, ref_text, speed, steps, language=""):
        audio, rate = self._run(text, wav, ref_text, language)
        return _pcm16(audio), rate


class KokoroBackend:
    kind = "cpu"

    def __init__(self, kokoro_dir):
        from kokoro_onnx import Kokoro

        self.k = Kokoro(os.path.join(kokoro_dir, "kokoro-v1.0.int8.onnx"), os.path.join(kokoro_dir, "voices-v1.0.bin"))
        have = set(self.k.get_voices())
        self.ids = {n.lower(): (n, v) for n, v in KOKORO_VOICES.items() if v in have}
        status["device"] = "CPU"

    def voices(self):
        return [n for n, _ in self.ids.values()]

    def synth(self, text, voice, wav, ref_text, speed, steps, language=""):
        if voice.lower() not in self.ids:
            raise ValueError("The voice '%s' is not one of the built-in voices." % voice)
        _, vid = self.ids[voice.lower()]
        audio, sr = self.k.create(text, voice=vid, speed=speed, lang="en-gb" if vid[0] == "b" else "en-us")
        import numpy as np

        return (np.clip(audio, -1.0, 1.0) * 32767).astype("<i2").tobytes(), int(sr)


class FakeBackend:
    """For tests only (OMNIVOICE_FAKE=1): a tone whose length follows the text and the speed."""

    def __init__(self, kind):
        self.kind = kind
        if kind == "gpu" and os.environ.get("OMNIVOICE_FAKE_NOGPU") == "1":
            raise NoGPU("No NVIDIA GPU is available to PyTorch.")
        if kind == "gpu" and os.environ.get("OMNI_ENGINE", "") == "mlx" and os.environ.get("OMNIVOICE_FAKE_MLXFAIL") == "1":
            raise ImportError("No module named 'mlx_audio'")
        if kind == "gpu" and os.environ.get("OMNIVOICE_FAKE_FAIL") == "1":
            raise ImportError("cannot import name 'AutoFeatureExtractor' from 'transformers'")
        if os.environ.get("OMNIVOICE_FAKE_SLOW") == "1":
            time.sleep(1.5)
        status["device"] = "fake-mlx" if os.environ.get("OMNI_ENGINE", "") == "mlx" else "fake"

    def voices(self):
        return list(KOKORO_VOICES)[:4] if self.kind == "cpu" else []

    def synth(self, text, voice, wav, ref_text, speed, steps, language=""):
        log("fake synth asked for speed %.2f, language %r, text %r" % (speed, language, text))
        sr = 24000
        n = int(sr * max(0.2, len(text) * 0.05 / speed))
        return b"".join(struct.pack("<h", int(8000 * math.sin(i * 0.05))) for i in range(n)), sr


def to_wav(pcm, sr):
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(sr)
        w.writeframes(pcm)
    return buf.getvalue()


# ---- transcription (Whisper): only needed when a voice is imported, so it runs in its own short-lived process ----


def split_audio(a, sr, limit=28.0, search=4.0):
    """Whisper reads 30 s at a time. Cut a long recording at its quietest spot near each limit."""
    import numpy as np

    segs, start, size, frame = [], 0, int(limit * sr), int(0.2 * sr)
    while len(a) - start > size:
        lo, hi = start + size - int(search * sr), start + size
        best, cut = None, hi
        for p in range(lo, hi - frame, frame // 4):
            e = float(np.mean(np.square(a[p:p + frame])))
            if best is None or e < best:
                best, cut = e, p + frame // 2
        segs.append(a[start:cut])
        start = cut
    segs.append(a[start:])
    return segs


class Whisper:
    """The transcription model. It lives only in the transcription process (--asr-server)."""

    def __init__(self, asr_dir):
        self.dir = asr_dir
        self.pipe = None

    def load(self):
        if FAKE or self.pipe is not None:
            return
        import torch
        from transformers import pipeline

        # On a big GPU Whisper lives there too; otherwise it uses the CPU and leaves the video memory to the voices.
        picked, _ = pick_device(torch)  # the same card as the voice engine, when it is an NVIDIA card with room
        gpu = bool(picked) and picked.startswith("cuda:") and torch.cuda.get_device_properties(int(picked[5:])).total_memory >= 12 * 2**30
        self.pipe = pipeline("automatic-speech-recognition", model=self.dir, dtype=torch.float16 if gpu else torch.float32, device=picked if gpu else "cpu")
        log("transcription model loaded on %s" % ("GPU" if gpu else "CPU"))

    def transcribe(self, wav):
        self.load()
        if FAKE:
            return "This is a fake transcript."
        import numpy as np
        import torch
        import torchaudio

        with wave.open(wav, "rb") as w:
            sr, ch, raw = w.getframerate(), w.getnchannels(), w.readframes(w.getnframes())
        a = np.frombuffer(raw, dtype="<i2").astype(np.float32) / 32768.0
        if ch > 1:
            a = a.reshape(-1, ch).mean(axis=1)
        if sr != 16000:
            a = torchaudio.functional.resample(torch.from_numpy(a), sr, 16000).numpy()
        out = []
        for seg in split_audio(a, 16000):
            if len(seg) > 1600:
                out.append(self.pipe({"array": seg, "sampling_rate": 16000})["text"].strip())
        return " ".join(t for t in out if t)


def serve_transcription(a):
    """The transcription process: one request at a time, and it ends after some idle minutes, which gives
    all of its memory back to the system."""
    threading.Thread(target=watch_parent, args=(a.parent,), daemon=True).start()
    whisper = Whisper(a.asr)

    class One(Handler):
        def do_POST(self):
            if not self.allowed():
                return
            try:
                self.reply(200, {"text": whisper.transcribe(str(self.body()["wav"]))})
            except Exception as e:
                log("transcription failed: %r" % e)
                self.reply(500, {"error": str(e)})

    server = HTTPServer(("127.0.0.1", a.port), One)
    server.timeout = float(os.environ.get("OMNI_ASR_IDLE", "180"))
    idle = []
    server.handle_timeout = lambda: idle.append(True)
    while not idle:
        server.handle_request()
    log("transcription process ends: not used for a while")
    os._exit(0)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Transcriber:
    """The worker's side: starts the transcription process when a recording is imported."""

    def __init__(self, asr_dir):
        self.dir = asr_dir
        self.ready = threading.Event()
        self.lock = threading.Lock()
        self.proc = None
        self.port = 0

    def begin(self):
        """Runs after the voice engine has loaded (or failed)."""
        threading.Thread(target=self.load, daemon=True).start()

    def load(self):
        """Loads nothing: it only says whether transcription is installed."""
        if FAKE or os.path.isdir(self.dir):
            status["asr"] = "ready"
        else:
            status["asr"], status["asr_error"] = "error", "The transcription model is not installed. Run Setup again to add it."
            log("transcription is not available: the model is not installed")
        self.ready.set()

    def stop(self):
        if self.proc is not None:
            if self.proc.poll() is None:
                self.proc.kill()
            self.proc.wait()
            if self.proc.stdin:
                self.proc.stdin.close()
            self.proc = None

    def start(self):
        if self.proc is not None and self.proc.poll() is None:
            return
        self.stop()
        self.port = free_port()
        args = [sys.executable, os.path.abspath(__file__), "--asr-server", "--parent", str(os.getpid()), "--port", str(self.port), "--asr", self.dir]
        # The process watches its stdin to end with this one (not on Windows: there it watches the process itself).
        # Setting stdin also makes Windows hand over the log pipes.
        self.proc = subprocess.Popen(args, stdin=subprocess.DEVNULL if os.name == "nt" else subprocess.PIPE,
                                     creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))

    def ask(self, wav):
        self.start()
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=600)  # never through a proxy
        try:
            deadline = time.time() + 60
            while True:
                try:
                    conn.connect()
                    break
                except OSError:
                    if self.proc.poll() is not None or time.time() > deadline:
                        raise
                    time.sleep(0.1)
            conn.request("POST", "/transcribe", json.dumps({"wav": wav}), {"X-Worker-Token": token, "Content-Type": "application/json"})
            resp = conn.getresponse()
            return resp.status, json.loads(resp.read())
        finally:
            conn.close()

    def transcribe(self, wav):
        if not self.ready.wait(600):
            raise RuntimeError("The engine is still loading. Try again in a minute.")
        if status["asr"] != "ready":
            raise RuntimeError(status["asr_error"] or "The transcription model is not available.")
        with self.lock:
            for attempt in (1, 2):
                try:
                    code, out = self.ask(wav)
                    break
                except (OSError, http.client.HTTPException, ValueError) as e:
                    self.stop()  # it may just have ended for being idle: once more with a new one
                    if attempt == 2:
                        raise RuntimeError("The transcription process stopped (%s)." % e)
        if code != 200:
            raise RuntimeError(out.get("error", "transcription failed"))
        return out["text"]


# ---- HTTP ------------------------------------------------------------------------------------


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def reply(self, code, body, ctype="application/json"):
        if not isinstance(body, bytes):
            body = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def allowed(self):
        # compare as bytes: compare_digest raises on a str with non-ASCII characters
        if token and hmac.compare_digest(self.headers.get("X-Worker-Token", "").encode("utf-8", "replace"), token.encode("utf-8", "replace")):
            return True
        self.reply(403, {"error": "forbidden"})
        return False

    def body(self):
        n = int(self.headers.get("Content-Length", "0"))
        if n <= 0 or n > 65536:
            raise ValueError("bad request size")
        return json.loads(self.rfile.read(n))

    def do_GET(self):
        if not self.allowed():
            return
        if self.path == "/health":
            self.reply(200, status)
        elif self.path == "/voices":
            self.reply(200, {"voices": backend.voices() if backend else []})
        else:
            self.reply(404, {"error": "not found"})

    def do_POST(self):
        if not self.allowed():
            return
        try:
            req = self.body()
            if self.path == "/speak":
                text, voice = str(req["text"]), str(req.get("voice", ""))
                wav, ref_text = str(req.get("wav", "")), str(req.get("ref_text", ""))
                speed, steps = float(req.get("speed", 1.0)), int(req.get("steps", 16))
                language = str(req.get("language", ""))[:20]
                if status["state"] != "ready":
                    raise RuntimeError("engine is not ready")
                if req.get("numbers") and backend.kind == "gpu" and language in ("", "en", "English"):
                    text = spoken_numbers(text)
                with speak_lock:
                    t = time.time()
                    pcm, sr = backend.synth(text, voice, wav, ref_text, speed, steps, language)
                log("speech: %d characters, %.1f s audio, %.2f s to make (speed %.2f, %d steps, language %s)" % (len(text), len(pcm) / 2 / sr, time.time() - t, speed, steps, language or "automatic"))
                self.reply(200, to_wav(pcm, sr), "audio/wav")
            elif self.path == "/transcribe":
                t = time.time()
                text = transcriber.transcribe(str(req["wav"])).strip()  # no speech lock: it must not wait for speech
                log("transcribed in %.1f s" % (time.time() - t))
                self.reply(200, {"text": text})
            else:
                self.reply(404, {"error": "not found"})
        except Exception as e:
            log("%s failed: %r" % (self.path.strip("/"), e))
            self.reply(500, {"error": str(e)})


class Server(ThreadingHTTPServer):
    """While libraries are loading, requests are answered on this thread instead of a new one.
    Windows can deadlock a new thread against a library that is being loaded (seen on a real PC,
    where the relay's first status checks froze PyTorch's import for good)."""

    def busy_loading(self):
        return status["state"] == "loading" or status["asr"] == "loading"

    def process_request(self, request, client_address):
        if self.busy_loading():
            self.process_request_thread(request, client_address)
        else:
            super().process_request(request, client_address)


def watch_parent(pid):
    """Quit when the relay is gone, so no engine is left running without it."""
    if os.name == "nt":
        # Wait for the relay process itself. Never read stdin here: a thread blocked in a read on a
        # pipe froze the loading of NumPy on Windows (another thread waited for it for good).
        try:
            import ctypes

            k32 = ctypes.windll.kernel32
            k32.OpenProcess.restype = ctypes.c_void_p
            k32.WaitForSingleObject.argtypes = [ctypes.c_void_p, ctypes.c_uint32]
            handle = k32.OpenProcess(0x00100000, False, pid)  # SYNCHRONIZE
            if not handle:
                log("could not watch the relay process (error %d)" % k32.GetLastError())
                return
            k32.WaitForSingleObject(handle, 0xFFFFFFFF)
        except Exception as e:
            log("could not watch the relay process: %r" % e)
            return
        os._exit(0)
        return  # only reached when a test replaces os._exit
    # Elsewhere the relay holds our stdin open. When it closes (the program ended), so do we.
    try:
        sys.stdin.buffer.read()
    finally:
        os._exit(0)


def make_backend(kind, a):
    if FAKE:
        return FakeBackend(kind)
    if kind == "gpu":
        if os.environ.get("OMNI_ENGINE", "") == "mlx":
            return MlxBackend()
        return OmniBackend(a.model)
    return KokoroBackend(a.kokoro)


def load(a):
    global backend
    # If loading takes long, print where every thread is stuck, so the engine log shows the reason.
    wait = float(os.environ.get("OMNIVOICE_DUMP_AFTER", "45"))
    log("worker started (Python %s, process %d)" % (sys.version.split()[0], os.getpid()))
    log_memory("starting Python")
    faulthandler.dump_traceback_later(wait, repeat=True, file=sys.stderr)
    try:
        backend = make_backend("gpu" if a.backend == "omnivoice" else "cpu", a)
        status["state"] = "ready"
        log_memory("the warm-up" if backend.kind == "gpu" else "loading the engine")
        log("engine ready on %s" % status["device"])
    except Exception as e:
        status["state"], status["error"] = "error", str(e)
        status["reason"] = "no_gpu" if isinstance(e, NoGPU) else "error"
        log("engine failed to start: %r" % e)
    finally:
        faulthandler.cancel_dump_traceback_later()
        transcriber.begin()


def make_starters(a):
    """Setup runs this once: the CPU engine reads a short text in each of its built-in voices. They become the
    starter voices of the GPU engine (recording and exact words, free of any licence worries)."""
    os.makedirs(a.make_starters, exist_ok=True)
    b = KokoroBackend(a.kokoro)
    only = {n.strip().lower() for n in a.only.split(",") if n.strip()}
    for name in STARTERS:
        if name.lower() not in b.ids or (only and name.lower() not in only):
            continue
        wav = os.path.join(a.make_starters, name + ".wav")
        if os.path.exists(wav) and os.path.exists(os.path.join(a.make_starters, name + ".txt")):
            continue
        pcm, sr = b.synth(STARTER_TEXT, name, "", "", 1.0, 0)
        with open(wav, "wb") as f:
            f.write(to_wav(pcm, sr))
        with open(os.path.join(a.make_starters, name + ".txt"), "w", encoding="utf-8") as f:
            f.write(STARTER_TEXT + "\n")
        print("starter voice made: " + name, flush=True)


def main():
    global transcriber
    ap = argparse.ArgumentParser()
    ap.add_argument("--parent", type=int, default=0)
    ap.add_argument("--port", type=int)
    ap.add_argument("--backend", choices=["omnivoice", "kokoro"], default="omnivoice")
    ap.add_argument("--model", default="")
    ap.add_argument("--kokoro", default="")
    ap.add_argument("--asr", default="")
    ap.add_argument("--make-starters", default="")
    ap.add_argument("--only", default="")  # with --make-starters: comma separated names, default all
    ap.add_argument("--asr-server", action="store_true")  # the transcription process, started by the worker itself
    a = ap.parse_args()
    if a.make_starters:
        return make_starters(a)
    if not a.port:
        ap.error("--port is required")
    if a.asr_server:
        return serve_transcription(a)
    threading.Thread(target=watch_parent, args=(a.parent,), daemon=True).start()
    server = Server(("127.0.0.1", a.port), Handler)
    transcriber = Transcriber(a.asr)
    threading.Thread(target=load, args=(a,), daemon=True).start()
    server.serve_forever()


if __name__ == "__main__":
    main()
