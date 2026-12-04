# AGENTS.md: rebuild and maintenance guide

Read this first if you are an AI assistant (or a developer) taking over SimpleVoice OBS with only this repository.
Together with the source, this file is enough to continue the project. Details of the design are in `docs/ARCHITECTURE.md`.

## 1. What the product is
**SimpleVoice OBS** lets a streamer type text and have it spoken in a chosen voice into OBS. An installer (Setup; Windows, Linux, macOS) installs a
background program (the Relay) and an engine (Python, PyTorch, OmniVoice for the graphics card, Kokoro for the processor, Whisper for transcribing). OmniVoice runs on an NVIDIA card, an Apple GPU, and (test variant only) an Intel Arc card.
Owner: eikira. Licence: GPL-3.0. Version 1.0.0 is the first production release; 1.1.0 is the current one (prepared; not yet published); 1.0.4 is the last published one.

## 2. Names (use exactly these)
| Thing | Name |
|---|---|
| Product | SimpleVoice OBS |
| Background program | SimpleVoice OBS Relay (`SimpleVoiceOBSRelay.exe`, tray tooltip) |
| Installer | `SimpleVoice-OBS-Setup.exe` (`SimpleVoice-OBS-Setup-<version>-Windows.zip`), `SimpleVoice-OBS-Setup-linux-amd64` (`...-Linux.zip`), `SimpleVoice-OBS-Setup-macOS-arm64` (`...-macOS.zip`) |
| Chrome extension | VoiceStudio+SimpleVoice OBS Connector (formerly "VoiceStudio OBS Connector") |
| Standalone relay for VoiceStudio | VoiceStudio OBS Connector Relay |
| Voice model | OmniVoice (this stays the engine name) |
| Install folder | `%LOCALAPPDATA%\SimpleVoice-OBS` |
| Data folder | `%LOCALAPPDATA%\SimpleVoiceOBS` (`relay.log`) |
| Registry | `...\Uninstall\SimpleVoiceOBS`, Run value `SimpleVoiceOBS` |
| Shortcut | `SimpleVoice OBS.lnk` |

## 3. Owner rules (follow these)
- Standard library only for Go. No frameworks, no bloat. Manual updates only: the relay and Setup never contact the internet by themselves (`updateCheck:false`).
- User-facing text: short and plain. Say plainly what is untested.
- Do exactly what is asked. "note" or "don't do anything yet" means acknowledge only. Do not add unrequested files or features.
- Do not ask the same question twice. Reply in English.
- Imported voices must not go below 0.8x speed; the 13 sample voices keep 0.5x. This was asked for explicitly.
- Setup is delivered as a zip. The source goes to GitHub with documentation.
- Intel Arc is supported in the one installer (section 5). No AMD support (parked; could not be tested).
- **All downloads go through Setup**, so a firewall needs one entry (`setup.exe`; its local proxy is the only program that talks to the internet). Since 1.1.0 this includes the Intel wheels (`installTorchIntel`). The only exception is the documented CUDA `pipDownload` fallback, which runs inside `python.exe`.
- Show proposed handover or documentation text to the owner and wait for approval before writing it. A "question first" means: answer, change nothing.

## 4. Version scheme
First production release is 1.0.0. Updates go in 0.0.1 steps: 1.0.1 … 1.0.9, then 1.1.0. Update `const version` in `relay/main.go`
and `setupBuild` in `setup/app.go`, add a `CHANGELOG.md` entry, run `./test.sh`, then `./build.sh`.
Test builds before 1.0.0 are not supported: there is no migration code, testers uninstall them first.

## 5. Decisions and the reasons for them
- **Graphics card policy (1.1.0, in `setup/gpu.go`, tests in `gpu_test.go`; one installer, no variants):**
  - NVIDIA: allowed when the name contains "RTX" or the compute capability is 8.0 or higher (GTX 16 and RTX 20 both report 7.5, so the name decides). GTX 16 and older, MX: refused. No video memory minimum (an RTX 3050 4 GB stays allowed).
  - Intel: by PCI device number only (names fail: the iGPU of the Core Ultra 7 155H is called "Intel(R) Arc(TM) Graphics"). Allowed: 0x56A0 to 0x56A2 (desktop A770/A750/A580), 0x5690 to 0x5692 (mobile A770M/A730M/A550M) and Battlemage as one block 0xE202 to 0xE223. Everything else is refused: the small chip (A310, A380, ...), the middle chip, all integrated graphics. 0x56BE/0x56BF are excluded per the owner's list although the kernel list shows them as the same large chip in its workstation version.
  - Owner's findings: Arc iGPUs work but are slow; the A380 works but is not good enough for near-real-time speech. Nothing above the A380 was tested.
  - `pickGPU` takes the best allowed card. A refused card gets a short message in Setup (`hw.refusal`) and the processor engine is installed (about 0.5 GB instead of 11.4 GB).
  - Intel install: Setup downloads the wheels through its own proxy and gives pip only local files (`installTorchIntel`, `intelWheelWanted`, `wheelRequiresTriton`), with checksum checks.
  - **Open:** on a PC with two graphics devices `relay/worker.py` still picks `cuda:0`, else `mps`, else `xpu:0`; it does not follow the policy. The Intel `device_id` property is unverified.
  - The disk and download figures for Intel in `ui.html` are estimates from the owner's install log.
- **Linux and macOS** share one code path in Setup (`isUnix`, `macapp.go`, `platform.go`); Linux is 64 bit Intel/AMD only, macOS Apple Silicon only.

## 9b. Graphics cards and Intel (1.1.0)
- See section 5. The old `arc` build variant is gone (`VARIANT`, `-X main.variant`, `arc.go`, `rate()`, the 6 GB warning). The Windows Setup's CUDA fallback `pipDownload` stays.
- Verified by the owner on test builds before 1.1.0: the Arc iGPU and the A380 install and speak. **Not tested:** any card on the allow-list, Linux Arc, two graphics devices in one PC, the 1.1.0 Intel download through the proxy on real hardware. The sandbox cannot reach `download.pytorch.org`.

## 9c. Emote and voice timing
- Measured with the extension's "Debug timing" (extension 0.3.2 beta 8 or newer, Settings, Debug timing): an emote alone through the page reader (no Rumble key) takes 0.39 to 0.54 s from chat to first sound (Rumble page wait 350 ms, extension 5 to 20 ms, relay about 2 ms, OBS page 80 to 110 ms). A voice line takes about 2.0 s without an emote (relay 1.55 s) and about 3.9 s with `:nein:` (relay 3.4 s). The extra 1.9 s is unexplained. Suspects (neither confirmed): ffmpeg resampling when a clip's rate differs from the engine's, and a slow first speech after a pause (engine warm-up): on 2 December a short line with an emote took 3.3 s in the relay after about 100 s without speech. Test on relay 1.0.11 or newer (the owner's relay was still 1.0.10, which cannot split the time): plain line after 2 minutes idle; the same line again; the same line with an emote; the emote line after another 2 minutes idle; then the extension's Debug log and the last `relay.log` lines. Slow only after idle means warm-up (fix: keep the engine warm); slow with the emote means the emote path.
- Relay side (`relay/timing.go`): messages with a `dbg` part (`{n, t{key: ms}}`, keys `^[a-z][a-z0-9]{0,3}$`) get relay times `rs` (received) and `rb` (passed on) in `send()`; the audio answer carries `X-Relay-Recv`, `X-Relay-Done`, `X-Relay-Speech` (exposed through CORS); the OBS page (`relay/overlay.js`) adds its own marks and posts the record. Records: `GET /dbg?id=`, `POST /dbg`, `POST /dbg/clear` (200 per id, 20 ids, in memory). Other messages are untouched. `speechWithClips` logs "message with N soundbite(s), M piece(s), voice ...: X s (speech Y s, joining and resampling Z s[, resampled])". Tests: `timing_test.go`.
- The relay's clock can differ from the browser's (660 to 680 ms seen); the extension corrects the relay times from the answer time. All times are comparable only when OBS and the extension run on one computer.
- The order of text and emotes must stay as written. The full note is `NOTE-emote-delay.md` (part of the handover, not in this repository).

## 10. Parked work
1. The extension could read `min_speed` and limit its speed choices (not done). Protocol: protocolVersion is 2 and `relay/tests` document the protocol.
2. Native Win32 setup wizard.
3. AMD support (needs a tester). A cu126 build for GTX 10 cards is no longer wanted (those cards are refused).

## 10a. Open items (in this order)
1. Pick the best allowed device on a PC with several (worker, needs a Python test).
2. Find why a voice line with an emote is slower (the four-step test in section 9c; resampling or engine warm-up).
3. Test on real hardware: an allowed Intel card, Linux Arc, the Intel proxy download, Windows behaviour.

## 11. Release procedure
1. Change code, run `./test.sh`.
2. Bump versions (section 4), update `CHANGELOG.md` and, if behaviour changed, `docs/ARCHITECTURE.md`, `README.md` and this file.
3. `./build.sh`, zip the exe, zip the source, give both to the owner. The owner tests, then publishes to GitHub as a release (tag `v<version>`, attach the Setup zip).
