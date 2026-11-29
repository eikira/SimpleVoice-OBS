# AGENTS.md: rebuild and maintenance guide

Read this first if you are an AI assistant (or a developer) taking over SimpleVoice OBS with only this repository.
Together with the source, this file is enough to continue the project. Details of the design are in `docs/ARCHITECTURE.md`.

## 1. What the product is
**SimpleVoice OBS** lets a streamer type text and have it spoken in a chosen voice into OBS. An installer (Setup; Windows, Linux, macOS) installs a
background program (the Relay) and an engine (Python, PyTorch, OmniVoice for the graphics card, Kokoro for the processor, Whisper for transcribing).
Owner: eikira. Licence: GPL-3.0. Version 1.0.0 is the first production release; 1.0.9 (test build) is the current one; 1.0.4 is the last published one.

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
- No AMD support (parked; could not be tested). No graphics card older than GTX 16 series (see section 5).

## 4. Version scheme
First production release is 1.0.0. Updates go in 0.0.1 steps: 1.0.1 … 1.0.9, then 1.1.0. Update `const version` in `relay/main.go`
and `setupBuild` in `setup/app.go`, add a `CHANGELOG.md` entry, run `./test.sh`, then `./build.sh`.
Test builds before 1.0.0 are not supported: there is no migration code, testers uninstall them first.

## 5. Decisions and the reasons for them
- **Graphics card**: PyTorch 2.8.0+cu128 supports compute capability 7.0 and up (GTX 16, RTX 20 and newer). GTX 10 (Pascal) is unsupported; wheels for cu126 would support it but are not built. Without a usable card, Setup installs the processor engine only (about 0.5 GB on disk instead of 11.4 GB).
- **Speed floor 0.8 for imported voices**: below it OmniVoice repeats parts of the recording (found by the owner testing at 0.5 and 0.7; 0.8 was clean). Applies by voice name: sample voice names are exempt (`isSampleVoice`, `minCloneSpeed` in `relay/speech.go`). Renaming a sample voice makes it count as imported.
- **No stdin pipe to the worker on Windows**: see the deadlock section of `docs/ARCHITECTURE.md`.
- **Own number-to-words** (`spoken_numbers`): English only, GPU engine only, off by default.
- **Inventory**: Setup only removes what it recorded itself. See `docs/ARCHITECTURE.md`.
- **Sample voice list** exists in three places that must match: `STARTERS` in `relay/worker.py`, `sampleVoiceNames` in the relay, `sampleVoices` in Setup. Drift tests guard it.
- **Setup lifetime**: the page asks `/state` every second (heartbeat) and sends `POST /bye` (sendBeacon, host check only) on `pagehide`. `presence` (setup/presence.go): bye + 4 s without a page request = window closed = cancel (a running install is reversed, as before); 150 s of silence = lost = leave when idle, finish a running install first. At start, only when the exe is called `SimpleVoice-OBS-Setup.exe`, `endOtherSetups()` (PowerShell, Windows) ends other copies, their browser processes and old `simplevoice-obs-setup-*` temp folders. On exit `closeBrowser(profile)` ends the app window processes that use the temp profile.
- **Browser window for Setup**: works, but the browser's translate popup can appear. A native Win32 wizard would fix that; parked.

## 6. How to build and check
Needs Go 1.24+, Node 18+, Python 3 (for syntax check), bash. Nothing else.
```
./test.sh     # gofmt, vet (Linux + Windows), go test -race (relay, setup), node protocol tests. Must end with ALL CHECKS PASSED
./build-linux.sh  # dist/SimpleVoice-OBS-Setup-linux-amd64
./build-mac.sh    # dist/SimpleVoice-OBS-Setup-macOS-arm64
./build.sh    # dist/SimpleVoice-OBS-Setup.exe (Windows amd64, windowsgui, -trimpath -ldflags "-s -w -H windowsgui")
```
`build.sh` builds the relay exe into `setup/payload/`, copies `worker.py`, `LICENSE`, `THIRD-PARTY-NOTICES.txt` there, then builds Setup which embeds `payload/` (`//go:embed all:payload`).
The `.syso` files carry the icon and manifest; they are committed. Run Node tests one file at a time with `RELAY_BIN=<path of a test build of the relay>` (running the directory fails).
Release zips: `SimpleVoice-OBS-Setup-<version>.zip` containing the exe; the source zip contains no binaries and no `setup/payload` contents.

## 7. Test conventions
- Use `httptest` and the fake engine (`OMNIVOICE_FAKE=1`; variants `_NOGPU`, `_FAIL`, `_SLOW`). Do not run real models in tests.
- After adding a safeguard, do a mutation check: break it, confirm a test fails, restore it.
- Never print huge strings from tests.

## 8. Environment limits of an AI sandbox
No Windows, no GPU, no access to Hugging Face. So these can **not** be tested there: the installer on real Windows, real model loading and speech quality, the tray icon and autostart, the browser window. The owner tests on an RTX 3050 (4 GB). Always list untested items in the release notes.
Verified by the owner on test builds: the graphics card engine loads and speaks, voice import and cloning work, the processor engine and its speed changes work, the uninstaller worked. Not verified: see `CHANGELOG.md`.

## 9. Pinned versions
Python 3.11.9 embeddable, torch and torchaudio 2.8.0+cu128, `omnivoice==0.2.1`, `kokoro-onnx==0.6.1`, Whisper large-v3-turbo, imageio-ffmpeg. Size figures in Setup (`components.go`) are estimates; update them when versions change.

## 9a. Feature map (as of 1.0.9)
- **Soundbites** (`relay/soundbites.go`, `soundbites_http.go`, `speechWithClips` in `speech.go`): a clip keeps its own rate (up to 48 kHz) and channels (mono or stereo; `toClipWAV` in `audio.go`). A message with clips is made as ONE WAV: all spoken pieces first, then everything is joined in the written order with 90 ms gaps. Output format = highest rate and most channels of its pieces; mono speech is repeated in both channels next to a stereo clip (`toStereo`); different rates are fixed with ffmpeg (`resamplePCM`). A clip-only message plays in the clip's own format. Test: `TestSoundbitesStereoStaysStereo`. Parked on purpose (they change how voices are stored): FLAC storage for clips and voices.
- **Pairing** (all remote calls are behind `paired`): `Authorization: Bearer <secret>`; secret in `pairing-secret.txt`, shown to the panel only by `/api/pair` and `/api/pair/new`. The pairing code is `SVOBS1-<base64url JSON {"a":address,"s":secret}>-<4 check chars>` (`pairInfo`, `pairCode`, `pairCheck` in `soundbites_http.go`; test `TestPairingCodeFormat`, the same vector is in the extension tests). `guard()` allows the extension origin and the Authorization header; `/api/soundbites/add` stays panel-only. Names may start with `r+` (`sbNameRe`).
- **Remote manage:** soundbites `add`, `play` (GET), `rename`, `delete` (shared cores `deleteSoundbite`, `renameSoundbite`). Voices: `GET /v1/voices/upload`, `POST /v1/voices/draft`, `GET /v1/voices/draft/state`, `POST /v1/voices/save`, `POST /v1/voices/discard` (`voices_remote.go`; one job at a time in `job`, transcription in a goroutine; graphics card engine only). The panel's draft/save code is shared (`prepareDraft`, `transcribeDraft`, `saveDraft`, `saveUpload`, `speechFailed`, `writeOK` in `speech.go`). Upload limit from the network: `maxRemoteUpload` = 50 MB. Tests: `remote_test.go`.
- **Soundbites only:** Setup allows no engine ticked (`handleStart` in `main.go` has no engine check; `planned()` then counts only the basic program). `engine.supervise` reports "Soundbites only" instead of "Engine files not found" when neither model folder exists. The licence box in `ui.html` shows only when the graphics card engine is ticked or installed.
- **Setup quick choices** (`quick()` in `setup/ui.html`): without a usable graphics card EVERYTHING is grayed out and ignored, PROCESSOR ENGINE ONLY is marked. Guarded by a source test (`setup/quick_test.go`).
- **GTX 16 series** is tier "low" in `rate()` (`components.go`): works, very slow, not recommended. The text is in Setup, the component list and the README.
- **Linux and macOS** share one code path in Setup (`isUnix`, `macapp.go`, `platform.go`); Linux is 64 bit Intel/AMD only, macOS Apple Silicon only.

## 10. Parked work
1. The extension could read `min_speed` and limit its speed choices (not done). Protocol: protocolVersion is 2 and `relay/tests` document the protocol.
2. Native Win32 setup wizard.
3. cu126 build for GTX 10 cards. AMD support (needs a tester).

## 11. Release procedure
1. Change code, run `./test.sh`.
2. Bump versions (section 4), update `CHANGELOG.md` and, if behaviour changed, `docs/ARCHITECTURE.md`, `README.md` and this file.
3. `./build.sh`, zip the exe, zip the source, give both to the owner. The owner tests, then publishes to GitHub as a release (tag `v<version>`, attach the Setup zip).
