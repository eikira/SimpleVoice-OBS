# AGENTS.md: rebuild and maintenance guide

Read this first if you are an AI assistant (or a developer) taking over SimpleVoice OBS with only this repository.
Together with the source, this file is enough to continue the project. Details of the design are in `docs/ARCHITECTURE.md`.

## 1. What the product is
**SimpleVoice OBS** lets a streamer type text and have it spoken in a chosen voice into OBS. An installer (Setup; Windows, Linux, macOS) installs a
background program (the Relay) and an engine (Python, PyTorch, OmniVoice for the graphics card, Kokoro for the processor, Whisper for transcribing). OmniVoice runs on an NVIDIA card, an Apple GPU, and the Intel Arc cards that Setup accepts.
Owner: eikira. Licence: GPL-3.0-or-later. Version 1.0.0 is the first production release; 1.3.5 is the current release (prepared; not yet published; the VP8 transparency fix on top of 1.3.4; 1.3.0 was prepared without the Rumble raid alert); 1.2.2, 1.2.1, 1.2.0 and 1.1.0 were prepared in December 2026; 1.0.4 is the last published one.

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
- Standard library only for Go. No frameworks, no bloat. **One documented exception:** `relay/internal/aeszip`, a small vendored copy of an AES zip library (MIT + BSD, notices in `THIRD-PARTY-NOTICES.txt`) for encrypted backups; nothing is downloaded to build. Manual updates only: the relay and Setup never check for updates or contact the internet by themselves (`updateCheck:false`); the only outgoing connections of the running relay are the platform connections (Rumble, YouTube, Twitch, Kick) that the user connects and disconnects in the panel.
- User-facing text: short and plain. Say plainly what is untested.
- Do exactly what is asked. "note" or "don't do anything yet" means acknowledge only. Do not add unrequested files or features.
- Do not ask the same question twice. Reply in English.
- Imported voices must not go below 0.8x speed; the 13 sample voices keep 0.5x. This was asked for explicitly.
- Setup is delivered as a zip. The source goes to GitHub with documentation. The three repositories (this one, the standalone relay and the extension) are one work project and are released together; each has its own release text.
- Intel Arc is supported in the one installer (section 5). No AMD support (parked; could not be tested).
- **All downloads go through Setup**, so a firewall needs one entry (`setup.exe`; its local proxy is the only program that talks to the internet). Since 1.1.0 this includes the Intel wheels (`installTorchIntel`). The only exception is the documented CUDA `pipDownload` fallback, which runs inside `python.exe`.
- Show proposed handover or documentation text to the owner and wait for approval before writing it. A "question first" means: answer, change nothing.

## 4. Version scheme
First production release is 1.0.0. Updates go in 0.0.1 steps: 1.0.1 … 1.0.9, then 1.1.0, 1.2.0, 1.2.1, 1.2.2, and 1.2.5 (the owner rounded 1.2.2 up to .5 for the release with the chat overlay). Update `const version` in `relay/main.go`
and `setupBuild` in `setup/app.go` (the tests read the relay version from `main.go`), add a `CHANGELOG.md` entry, run `sh test.sh`, then `sh package.sh` (it calls `windows/build.sh`, `linux/build.sh` and `macos/build.sh`).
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
- **Apple GPU through MLX (Mac only):** a second engine (`MlxBackend` in `relay/worker.py`, component `mlx` in `setup/components.go`, ticked by default on a Mac). Its packages and its copy of the model (`mlx-community/OmniVoice-bf16`) live in their own folder (`extra/mlx`, `extra/hf`) so they cannot disturb the main engine; the panel's Automatic mode uses it and falls back to the regular engine. Disk figures are estimates. Not tested here beyond the owner's first Mac install.
- **OS-specific files live in OS folders** (`windows/`, `linux/`, `macos/`): the build scripts are there. Keep that for anything new that exists for one system only.
- **Linux and macOS** share one code path in Setup (`isUnix`, `macapp.go`, `platform.go`); Linux is 64 bit Intel/AMD only, macOS Apple Silicon only.

## 6. Graphics cards and Intel (1.1.0)
- See section 5. The old `arc` build variant is gone (`VARIANT`, `-X main.variant`, `arc.go`, `rate()`, the 6 GB warning). The Windows Setup's CUDA fallback `pipDownload` stays.
- Verified by the owner on test builds before 1.1.0: the Arc iGPU and the A380 install and speak. **Not tested:** any card on the allow-list, Linux Arc, two graphics devices in one PC, the 1.1.0 Intel download through the proxy on real hardware. The sandbox cannot reach `download.pytorch.org`.

## 7. Emote and voice timing
- Measured with the extension's "Debug timing" (extension 0.3.2 beta 8 or newer, Settings, Debug timing): an emote alone through the page reader (no Rumble key) takes 0.39 to 0.54 s from chat to first sound (Rumble page wait 350 ms, extension 5 to 20 ms, relay about 2 ms, OBS page 80 to 110 ms). A voice line takes about 2.0 s without an emote (relay 1.55 s) and about 3.9 s with `:nein:` (relay 3.4 s). The extra 1.9 s is unexplained. Suspects (neither confirmed): ffmpeg resampling when a clip's rate differs from the engine's, and a slow first speech after a pause (engine warm-up): on 2 December a short line with an emote took 3.3 s in the relay after about 100 s without speech. Test on relay 1.0.11 or newer (the owner's relay was still 1.0.10, which cannot split the time): plain line after 2 minutes idle; the same line again; the same line with an emote; the emote line after another 2 minutes idle; then the extension's Debug log and the last `relay.log` lines. Slow only after idle means warm-up (fix: keep the engine warm); slow with the emote means the emote path.
- Relay side (`relay/timing.go`): messages with a `dbg` part (`{n, t{key: ms}}`, keys `^[a-z][a-z0-9]{0,3}$`) get relay times `rs` (received) and `rb` (passed on) in `send()`; the audio answer carries `X-Relay-Recv`, `X-Relay-Done`, `X-Relay-Speech` (exposed through CORS); the OBS page (`relay/overlay.js`) adds its own marks and posts the record. Records: `GET /dbg?id=`, `POST /dbg`, `POST /dbg/clear` (200 per id, 20 ids, in memory). Other messages are untouched. `speechWithClips` logs "message with N soundbite(s), M piece(s), voice ...: X s (speech Y s, joining and resampling Z s[, resampled])". Tests: `timing_test.go`.
- The relay's clock can differ from the browser's (660 to 680 ms seen); the extension corrects the relay times from the answer time. All times are comparable only when OBS and the extension run on one computer.
- The order of text and emotes must stay as written. The details of that measurement are in the project handover (`handover/handover.md`), not in this repository.

## 8. Version 1.2.0: panel, media manager, alerts, platforms, backup
Files (all in `relay/`): panel `panel.html` + `panel.css` + `panel_main.js` (settings, voices, test, soundbites) + `panel_nav.js` (helpers, tabs, theme), `panel_media.js`, `panel_platform.js`, `panel_alerts.js`, `panel_backup.js` (embedded as `panelScripts`, served as `/panel/<name>.js` and `/panel/panel.css`); media `media.go` (what a file is and what must change), `media_run.go` (queue, one ffmpeg at a time, progress, cancel, folder, API `/api/media/*`), `media_webp.go` (animated WebP header reader); alerts `alerts.go` (styles, IDs, limits, randomizer), `alerts_items.go` (items of a style: media, text, sound; order = front first; `migrateStyle` for styles of 1.2.5 and older), `alerts_chat.go` (the name seen in the Rumble chat; the API stays the trigger), `alerts_http.go` (`/api/alerts*`, signed `/v1/alerts/*`, OBS pages `/overlay.html?id=` global and `/alerts?id=` per platform, `/alerts/media/<name>?id=`), `alerts.html`, `alert.js`; platforms `platforms.go` (keys file, loops), `platforms_oauth.go` (device login, refresh), `platform_twitch.go`, `platform_youtube.go`, `platform_kick.go`, `platforms_http.go` (`/api/platform*`, Kick webhook), `ws.go` (small WebSocket client); backup `backup.go`, `backup_http.go`; `internal/aeszip`.
- **Whisper** is never loaded in the engine process: `worker.py` starts `--asr-server` for an import, which ends when idle.
- **No page scroll only where there is a side column** (the style editor; the extension's preview pages): the rules at the end of `panel.css`; target 1536x730 (Full HD at 125 %). Ordinary pages stay ordinary: the owner rejected putting them in the same frame (1.3.2).
- **One look (1.3.0):** the panel, the relay's network page and the extension share colours and layout (`.cols` two columns; the alert editor side by side like the Chatmaker from 900 px). Alerts: `loop`, `loops`, `perGift`, `giftSteps` in a style, `hidden` on an item.
- **Design:** the approved mockups, one of the owner's four screenshots (the other three show private data and are not in the repository) and a checklist are in `docs/design/`. A panel change must still match them (`MOCKUP-CONFORMANCE.md`).
- **1.2.0 panel details added 6 Dec:** media manager list = player (left, `panel_media.js`) + details (right, from `mediaMeta` with the Detail flag; `usedBy` comes from the styles); one player at a time; `POST /api/media/jobs/clear` removes finished notices (the panel fades them after 6 s). Platform pages: `SV.tabs` picks the first tab; `New event style` only on the Alerts tab; no Test-all. Style editor (`panel_alerts.js` `placement()`): % or px (stage 1920x1080); symbol buttons (`ICON`, `ibtn`, `itoggle`; hover text in `title`) for centre, Fit width/height (keep the aspect: `hFromW`/`wFromH`), keep proportions (chain) and session-only axis locks (padlocks); the layer buttons are one row `Style (Settings)` ... ; `Save style` only saves, `Back` closes to the Alerts tab; the scrolling-text option is removed everywhere (no `scroll` in the style, instruction or OBS page). Media rename: `POST /api/media/rename` -> `mediaMgr.rename` (extension stays, case-insensitive collision refused) -> `alerts.renameMedia` updates styles. Spelling in all texts: "color". Limits (also in `sanitizeStyle`): media box x/y -600..600, w/h 1..600; text box x/y -50..150, w/h 1..200.
- **Rumble gifted subs** (`rumbleGift`, kind `gift`): fields from the API description (`purchased_by`, `gift_type`, `total_gifts`, `remaining_gifts`, `video_id`); the time key is unknown, so every `*_on`/`*_at` key is read into `When`; the dedupe key leaves out `remaining_gifts`. Replace with the real field once the owner supplies a live API sample.
- **GitHub Actions** (`.github/workflows/build-self-hosted.yml` and `build-github-hosted.yml`, generated from one template, so they differ only in the runner and in a tool check): manual start only (`workflow_dispatch`; never add a push, tag or schedule trigger, and never pre-select a runner, job or tick box). The self-hosted one uses the default label (`runs-on: [self-hosted]`): the owner's own machines (Ubuntu VM, Mac mini, a Windows PC) are the runners. One run builds all three zips with `sh package.sh` (it cross-compiles; a `zip` program is needed, 7-Zip does not keep the executable flags), uploads them as one artifact, then looks for a DRAFT release titled `SimpleVoice OBS <version>`, creates it when there is none (REST API `POST /releases`, id read from the answer; description = the CHANGELOG entry of the version) and uploads each zip, replacing one of the same name. `run_tests` (off by default) runs `sh test.sh`; the GitHub-hosted job installs ffmpeg first (the media tests need it). Earlier (1.2.0) there were three per-OS workflows; the lookup of a draft by tag found nothing there (reason not established), hence the lookup by title. When the owner reports a log, read the failed step first.
- **Role checks** (`POST /v1/roles/check` `{platform,user}` gives `{known,subscriber,owner}`, code in `platforms_roles.go`, cached 5 minutes per platform and name): Rumble owner and subscribers; Twitch owner (the logged-in login) and subscribers (Helix, scope `channel:read:subscriptions`); YouTube owner only, by channel title (members need a scope that is not requested); Kick owner only (no public subscriber list). The keys stay in the relay.
- **Rules that must not break:** (1) events come only from the relay's own outgoing connections; the only inbound event paths are Kick's signed webhook and the signed test alert. (2) The OBS page gets a finished instruction and draws it; viewer text goes in with `textContent`; media is chosen by the style, never by event data; only files of the media folder are served. (3) Keys and tokens live in `platform-keys.json` (0600) and leave the process only inside an encrypted backup; never in logs, the panel, the extension or OBS. (4) Media is referenced by its real file name; names are unique; rename updates styles; delete warns. (5) A backup with secrets needs a password (10+ characters, capital, digit, special); the download is refused until the password was confirmed a second time; a restore checks everything, makes a safety backup, then replaces.
- **Media rules** (in `media.go`; never upscale, never raise a bitrate): video WebM VP9 max 1920x1080 / 60 fps / 5 Mbit/s (3 up to 720 lines high, 1.5 up to 480; `videoCapKbps`) / 8-bit 4:2:0, VP9 `-cpu-used 2`, sound inside Opus 160 kbit/s stereo max 48 kHz; audio M4A AAC 192 kbit/s stereo max 48 kHz; pictures WebP 95; GIF to animated WebP. Software encoding only. Facts come from `ffmpeg -i` (no ffprobe ships). **Trap:** ffmpeg 6.x cannot read animated WebP (no picture size); `webpAnimInfo` reads the file header instead; do not "simplify" it away.
- **Signed calls:** `/v1/*` of the extension use SV4 signing (`sign.go`, identical in both relays). Protocol 5 adds `POST /v1/roles/check` and `GET /v1/alerts/urls`, `POST /v1/alerts/adopt|newid|test`. YouTube events: `follow` (new subscriber, from `subscriptions?myRecentSubscribers=true` once a minute, `ytNewSubscribers`; public subscriptions only, the first look is the baseline), `sub` (new member), `milestone`, `gift`, `tip` (Super Chat), `sticker`. `kindGroup` puts `sticker` with `tip` and `milestone` with `sub` for the credits roll and for a donation voice waiting for its alert (also in `overlay.js`). The panel's amount labels live once in `SV.amountLabel` (`panel_nav.js`). YouTube: `liveBroadcasts.list` takes exactly one filter (`broadcastStatus`, `id` or `mine`); two give 400 `incompatibleParameters` (the bug until 1.3.5, the fake YouTube in `platforms_test.go` now refuses it). The YouTube page (`panel_platform.js`) starts the device login by itself once a Client ID and a secret that can be right are pasted, and draws the code from the connect answer at once; a change of the connection state is drawn even while *How to get it* is open (`ui[p].sig`). 1.3.5 adds `GET /v1/follows?since=N` (`follows.go`): the follows the platform connections reported, numbered, the last 100 in memory, for the extension's shout-outs (no protocol change: an older relay answers 404). The first extension that connects keeps its own OBS ID (`adopt`, once); after "New ID" the relay decides. `/info` stays open.
- **Platforms:** Rumble polls every 4 s (the first poll only learns), Twitch uses EventSub over a WebSocket with a public client, YouTube reads the live chat no faster than every 10 s (quota), Kick needs a public webhook address and checks Kick's RSA signature (scheme from community documentation, never tried against Kick). The tests point the connectors at fake servers (`platforms_test.go`).
- **Not verified:** everything above against live accounts; 7-Zip opening a backup (Python's `pyzipper` does); backups over 4 GB; HDR tone mapping (not done); OBS's own browser playing the files; Mac and GPU hardware.
- **Open items kept from before:** the installer's folder field, soundbite storage and quality, the slow emote line, Kick.

## 9. Parked work
1. The extension could read `min_speed` and limit its speed choices (not done). Protocol: `protocolVersion` is 6 (`relay/server.go`) and `relay/tests` document the protocol.
2. Native Win32 setup wizard.
3. AMD support (needs a tester). A cu126 build for GTX 10 cards is no longer wanted (those cards are refused).

## 10. Open items (in this order)
1. `pick_device` in `relay/worker.py` takes the CUDA device with the most memory (even one that Setup would refuse), else MPS, else XPU; only Intel is refused there. It does not follow `setup/gpu.go`. Tested with fake devices in `relay/backends_test.go`; not tried on real hardware (item 3).
2. Find why a voice line with an emote is slower (the four-step test in section 7; resampling or engine warm-up).
3. Test on real hardware: an allowed Intel card, Linux Arc, the Intel proxy download, Windows behaviour.
4. Try the four platform connections with live accounts (section 8), Kick last; open an encrypted backup in 7-Zip; play the alert media in OBS's own browser.

## 11. Release procedure
1. Change code, run `sh test.sh` (on Linux or macOS; on Windows a few Unix-only checks are skipped).
2. Bump versions (section 4), update `CHANGELOG.md` and, if behaviour changed, `docs/ARCHITECTURE.md`, `README.md` and this file.
3. `sh package.sh` (or a build workflow), give the zips to the owner. The owner tests, then publishes the draft release on GitHub (tag `v<version>`).

## Chat lines (protocol 6)

The chat page draws every line with left, center and right sections (`rows` in the chat style, `a,b|c|d`).

The chat page draws donations like other messages (only box colour, opacity, glow); the extension cuts lines to its length limit before sending, so the relay needs no change for that.

Extension: `lib/chatmaker.js` (settings, presets, own presets, donations, random lines, the packed line), `chat/` (the overlay page), `chatmaker-ui.js`. Content scripts add `don` (donation), `lid` (line id) and report removed rows (`chatdel`). The orders `{v:1,x:[ids]}`, `{v:1,xa:1}`, `{v:1,pin:id}` and `{v:1,unpin:id}` travel as chat lines; `POST /chat/control {act,lid,id,k}` (`chat.go`; this computer or a private address inside one of the PC's own networks, with the chat ID's control key kept in `chat-styles.json`) sends them to every room for the page `chat/control.html`. Relays: `chat.go` (identical in both), `chat_glue.go`, `chatpage/` (copies of `extension/chat/*` and `extension/lib/chatmaker.js`; copy them again after any change: `sh tools/sync-chat.sh <relay folder>` in the extension repository), `chat_test.go`, the message kind `chatline`, `/v1/chat/style`, `chat-styles.json`, the event `chatstyle`, the field `gain`.

## Emoji overlay

`emoji.go` and `emoji_test.go` are identical in both relays; `emojipage/` is copied from the extension (`tools/sync-chat.sh`; `rules.js` = `lib/emoji.js`). The relay passes emojis on and keeps the looks; all choosing and moving happens in the page.

## Credits roll

`credits.go` and `credits_test.go` are identical in both relays; `creditspage/` is copied from the extension (`tools/sync-chat.sh`). Signed calls `/v1/credits/*` feed the list; `/credits/credits.html?id=` draws it and starts again when OBS makes its source active.
