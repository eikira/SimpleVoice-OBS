# Changelog

Version numbers: the first production release is 1.0.0. Updates go up by 0.0.1 (1.0.1, 1.0.2, ... 1.0.9), then 1.1.0.
Each entry says what changed and what is **not verified**.

## 1.3.5
Use it with extension 0.5.4 (0.5.3 works too).

- **Fixed:** YouTube connected but then showed "YouTube answered 400": the relay asked YouTube for the running broadcast with two filters at once, which YouTube refuses. YouTube alerts never worked before this fix.
- **New:** the YouTube page explains step by step how to get the Client ID and secret in Google Cloud (*How to get it*, with links), the login starts by itself once both are pasted, and the code shows at once, big, with a button for google.com/device. The page follows the login while *How to get it* is open.
- **New: YouTube alerts of their own:** *Super Sticker* (before shown with the Super Chat style), *Member milestone* (before with the New member style; `{amount}` is the number of months) and *New subscriber* (YouTube has no chat event for it: the list of recent subscribers is asked once a minute, and it only holds people whose subscriptions are public). The Alerts page names the YouTube events in YouTube's words ("Every new member", not "subscription").
- **Fixed:** a donation voice waits for its alert also when that alert is a Super Sticker or member milestone (the voice names the group: tip, subscription).
- **New:** the follows of the platform connections go to the extension's *Shout-outs* (extension 0.5.4), so it can greet a new follower in the chat (signed `GET /v1/follows`).
- **Fixed:** a **VP8** WebM with a transparent background became solid in the media manager: ffmpeg's built-in VP8 decoder dropped the transparent part. VP8 is now read with the libvpx decoder, as VP9 already was.

**Not verified:** a real new YouTube subscriber, Super Sticker or member milestone; YouTube alerts during a real live broadcast (the Google login was confirmed by the owner, the request is checked against YouTube's documented rules), a real follow reaching the extension (tried with a stand-in), the ffmpeg of the macOS download, and a VP8 alert in OBS. Checked with the ffmpeg that Setup installs on Windows and on Linux: a half transparent VP8 WebM stays half transparent.

## 1.3.4
Use it with extension 0.5.3 (unchanged).

- **New:** alert styles can be deleted: a *Delete* button on every style in the Alerts tab and in the style editor (beside *Discard*, *Save style*, *Back*). It asks first; media files stay.
- **Fixed:** *Discard* right after a change could still save it (the pending automatic save ran afterwards).

## 1.3.3
Use it with extension 0.5.3.

- **Fixed:** the alert lists, media manager and other pages look as in 1.3.1 again; only the open style editor keeps to the screen (1.3.2 had put every page into that layout).
- **Fixed:** *Copy log* (and the pairing copy buttons) work over a network address too, and say what happened.
- **New:** the engine log says how much memory the engine uses after each loading step.

**Not verified:** the memory lines on Windows and macOS (macOS shows "unknown"), and copying from a second PC.

## 1.3.2
Use it with extension 0.5.2.

- **Less memory:** the transcription model (Whisper) is no longer loaded at start. It runs in its own process when a voice is imported and ends after three idle minutes, which gives its memory back.
- **New:** alert styles have *Voice starts with the alert*. Unticked, the before / after choice of the extension applies.
- **Fixed:** the panel's pages stay on the screen again; only the part that does not fit scrolls (in the style editor: the settings column). Media manager: folder, upload and filters on the left, the files on the right.

**Not verified:** the memory saved on a real PC, and the new checkbox with a real voice in OBS.

## 1.3.1
Adds the Rumble raid alert. Use it with extension 0.5.1.

- **New:** Rumble has a **Raid** alert style (default text "{name} raided the stream!"; Rumble gives no viewer count). Rumble's API has no raids, so the browser extension reports the raid it sees in the chat (`POST /v1/alerts/event`, signed). At most one raid alert a minute.

**Not verified:** a real raid on Rumble.

## 1.3.0
Alerts rebuilt, plus what the extension 0.5.0 needs for its credits roll and emoji overlay. Use it with extension 0.5.0.

- **New alert editor:** any number of pictures or videos, texts and sounds per style, arranged in a **Layers** list with names of your own; an eye switches an item off, **Duplicate** copies it; text with several lines; 20 shapes for pictures and videos; a **border** and a **glow** for texts and media, with moving colors and six directions, which can reach into the picture with a fade; box styles behind a text; a loud warning while a style has no name.
- **New:** a **randomizer** for alert styles; **loop** the videos and sounds a number of times; gift alerts can play as often as the number of gifted subs says, with rows you can change.
- **New:** Rumble rant and gift alerts show the name seen in the chat.
- **New:** the donation voice of the extension and the alert of the same donation take turns, after or before, never at once. Without an alert within 20 seconds the voice speaks on its own.
- **New: credits roll** and **emoji overlay** for the extension, each on an OBS address of its own. The credits list empties some hours after the last chat message; followers, subscribers, gifts and tips come from the platforms you connected.
- **Changed:** an alert waits until its files are ready, then starts everything together. Saved styles are converted to items; a border no longer tints the box behind the text. One look for the control panel and the network page.
- **Fixed:** with several OBS sources on one relay, pictures, videos and sounds could stop loading. The pages no longer keep a connection open (a browser allows six to one address); they ask the relay ten times a second.

**Not verified:** a real rant or gift, a live stream on two PCs, the drag and drop of the Layers list with a real mouse, a full Setup install to the end.

## 1.2.5
Works with the VoiceStudio+SimpleVoice OBS Connector extension 0.4.5 (relay protocol 6, was 5). Numbered 1.2.5 (1.2.2 rounded up). Setup and the engine are unchanged.

- **New: Engine: None** (Settings, Engine). No voice engine runs and soundbites are neither played nor added; voices and clips stay on disk. `/info` reports `"engine": "off"`, and the extension then grays its voice and soundbite settings, as with a relay that has no voice program. Choose another engine to use them again.
- **New: chat overlay support.** The extension sends chat lines (`chatline` in `/send`); the relay shows them on the pages under `/chat/` and keeps the look per chat ID (`POST /v1/chat/style`, signed, up to 32 KB, saved in `chat-styles.json`).
- **New: chat controls.** `/chat/control.html?id=&k=` and `POST /chat/control` pin, unpin and delete messages on every open overlay. They work from this PC and from devices in the relay's own network (never from the internet), and only with the chat ID and its control key, which the extension sets with the look.
- **New:** `gain` (0.1 to 1.5) for one spoken message; the chat inside the global OBS page makes no sound.
- **Changed:** the network page, the README and the start-up warning say what others on your network can do without the pairing secret (have audio made for themselves; see what your OBS page gets if they know your ID). Sending to your OBS page needs the secret.
- **Docs:** the README and the architecture notes describe the chat overlay, the chat controls and Engine: None; the third-party notices list the MLX packages.

**Tested:** the Go tests (the new ones cover Engine: None, the chat pages and the chat controls with their network and key checks), vet and gofmt clean, the protocol tests against the extension, on Linux; a real relay on Windows with the chat page and the controls in a browser. **Not verified:** the control panel with Engine: None on a real install, live Rumble, YouTube, Twitch and Kick accounts, real graphics-card hardware, OBS's own browser, a full Setup install to the end, the chat controls from a second PC.

## 1.2.2
Works with the VoiceStudio+SimpleVoice OBS Connector extension 0.4.2 (relay protocol 5). Fix release for Setup; the relay itself is unchanged.

- **Fixed: Setup could not be run over a relay that was still running (Linux: "text file busy").** The first real install of 1.2.1 on Ubuntu stopped at *Installing SimpleVoice OBS Relay* with `open ...SimpleVoiceOBSRelay: text file busy` and left the earlier files in place. Setup wrote the new program into the old file, which Linux refuses while the program runs. Setup now writes the new program to a new file next to it and renames it into place (this also replaces the uninstaller copy); a running program keeps running from its old file. On Windows, where a running program cannot be replaced, the old file is renamed aside (`.old`) first.
- **Changed: Setup waits up to 5 seconds after asking the relay to close** and, if the earlier relay is still running afterwards (for example because it listens on another port than the default), says so in the log: the new version is installed anyway; close the running relay and start SimpleVoice OBS again to use it. Uninstall says the same when it cannot close the relay.
- **Tests:** new tests run a real program from the file that is replaced (the test binary copied under another name): replacing under a running program, install over a running relay, uninstall with a running relay, a failed write keeps the old file, install twice. On Linux they first check that a plain write fails with "text file busy".
- **Tested:** `go vet` and `go test -race` of Setup on Linux (Ubuntu); the built Linux Setup was run in an empty home folder on Ubuntu against an earlier relay that was running on another port: the 1.2.1 Setup stopped with "Setup did not work", this one passed the relay step with the notice and went on. Clean install and uninstall (with a running relay) also ran in that sandbox. Only the first steps of an install were run (the Python and ffmpeg downloads were not waited for). **Not verified:** macOS (the same code path; no test of its own for a running program, since macOS lets a running file be written), Windows (compile and `go vet` only; the rename-aside path was not run), a full install to the end, everything in the 1.2.0 and 1.2.1 *Not verified* lists.

## 1.2.1
Works with the VoiceStudio+SimpleVoice OBS Connector extension 0.4.2 (relay protocol 5). Fix release; no new features.

- **Fixed: a platform that is locked still showed alerts.** The switch *Alerts from this platform in OBS* (off by default) only blocked the platform's own address; real events of a locked platform still reached the global address and the platform address. A locked platform now delivers nothing. The *Test* buttons still work.
- **Fixed: a voice recording from the extension could not be larger than 4 MB.** The big-body limit was set on the status path instead of `POST /v1/voices/draft`.
- **Fixed: an encrypted-looking backup zip with no password could crash the relay** (the zip reader panicked); it now answers "password needed".
- **Fixed: the safety backup before a restore** could hide an earlier write error behind a later success.
- **Fixed: voice files with an upper-case ending (`Name.WAV`)** were listed but could not be read back.
- **Fixed: the media boxes of an alert** were clamped to the text box limits in the OBS page (x/y -50..150, size up to 200 %) instead of the media limits (x/y -600..600, size 1..600) that the relay enforces. The OBS page now uses the same numbers. Tested only by reading the code, not in OBS.
- **Fixed (Setup):** a data race at start-up (the presence list was set after the web server started); the memory message now says "not much" below 12 GB instead of an unrelated figure.
- **Fixed (engine worker):** a pairing token with letters outside plain ASCII made the token check raise an error instead of refusing. Not run (no Python on the machine that made this release); read and compared only.
- **Text:** "too short" messages for a voice recording now say "Use at least 1 second (3 to 10 seconds work best)".
- **Documentation:** the README said the relay checks GitHub for updates and that fonts can be uploaded; neither is true (updates are manual, fonts come from the computer). The graphics card rules, the menu, the workflows and the script names were corrected in README, AGENTS.md and docs/ARCHITECTURE.md.
- **Licence:** GPL-3.0-or-later everywhere (it said GPL-3.0-only in some files and GPL-3.0 in the texts). The AES zip library keeps its own MIT/BSD notices.
- **Repository:** the build scripts moved into `windows/`, `linux/` and `macos/` (`sh windows/build.sh` etc.); `docs/handover/design-20261205` is now `docs/design`; three private screenshots were removed from it. Three per-system workflows became two: self-hosted runner and GitHub-hosted runner, each builds all three zips and makes a draft release.
- **Tests:** they no longer write into the home folder (a temporary one is used), run on Windows as far as Unix-only checks allow, and use neutral test addresses. New tests: a locked platform delivers nothing, an upper-case `.WAV`, the encrypted-without-password zip, the 4 MB limit paths.
- **Tested:** `sh test.sh` (gofmt, vet, `go test -race`, the Node protocol tests, the Windows compile check) passes on Linux (Ubuntu) and on macOS (Apple Silicon). On the Mac the media conversion tests are skipped because that machine's ffmpeg has no WebP encoder; they ran on Linux. On Windows only compile and `go vet`. The media tests now skip (with the missing encoder named) when ffmpeg lacks WebP, VP9 or Opus. **Not verified:** everything in 1.2.0's *Not verified* list (live platform accounts, real hardware, OBS's own browser), the Python worker change (compiled, not run), the media box limits in a real OBS page, the new workflows on GitHub (read and parsed only).

## 1.2.0
Works with the VoiceStudio+SimpleVoice OBS Connector extension 0.4.0 (relay protocol 5). Extension 0.3.5 still speaks, but it cannot show the OBS addresses. Soundbites are no longer called beta anywhere.

- **New control panel with a left menu:** SimpleVoice (Settings, Voices & Soundbites, Backup & restore), Media manager, Platforms and alerts (Rumble, YouTube, Twitch, Kick; each with a status dot). Dark by default with a light/dark switch. Settings holds only the pairing and the engine, as tabs; Voices & Soundbites has its parts as tabs; every platform page has Connection and Alerts tabs, event rows (Style, Alert on/off, Edit style, Test) and its OBS address. The style editor is a separate page with the stage on the left and the controls on the right, no autoplay for media from the manager, and autosave once a name is entered. The panel scripts moved out of the page into `panel.css` and `panel_main.js`.
- **New: media manager list.** Each file has a small player on the left (video and sound: start, pause, stop, progress bar, volume; a picture shown big; a double click or ESC for full screen) and its details on the right (type, size, picture size, frame rate, length, codecs, sound track, bit rate, date, which alert styles use it). Sorting by date, name, size or file type; a quick filter Video / Audio / Pictures under the platform tags. A finished conversion leaves a *Done* notice that fades by itself, with an X per notice and *Clear all*.
- **New: media manager.** Add several files by button or drag and drop; a check step shows what is above the limits; you confirm, may rename the result, and one file at a time is converted (progress bar, cancel). Video becomes WebM (VP9, at most 1920x1080, 60 fps, 5 Mbit/s, or 3 Mbit/s up to 720 lines high and 1.5 Mbit/s up to 480 lines high, Opus 160 kbit/s, 48 kHz; one speed step faster than first planned: `-cpu-used 2`), sound becomes M4A (AAC 192 kbit/s, stereo, 48 kHz), pictures WebP 95, a GIF an animated WebP. Nothing is upscaled and no bitrate is raised. Files keep their real names; names are unique; renaming updates the styles; deleting a used file asks first. Platform tags only filter. Software encoding only. Information comes from ffmpeg itself. You can choose the folder; only that folder is served.
- **New: alerts for four platforms.** Per platform and event any number of styles with a minimum amount, media on a 16:9 stage, text with placeholders, fonts (by name; the font must be installed on the computer that shows the OBS page; there is no font upload), colors, box, outline, multicolor border, animations, duration, sound, queue. One global OBS address and one per platform; the relay owns the IDs; the extension shows them and asks for a new one with a signed call (`GET /v1/alerts/urls`, `POST /v1/alerts/newid`; `POST /v1/alerts/adopt` lets the first extension keep the address it already uses). Events leave this program only as finished instructions; nothing outside can post an event; the test alert needs the signed secret.
- **New: platform connections (the relay connects out).** Rumble (Live Stream API key, every 4 seconds; follows, subscriptions, **gifted subscriptions**, rants), YouTube (your own Google Cloud client, device login, live chat every 10 seconds or slower), Twitch (your application's Client ID, device login, EventSub over a WebSocket), Kick (OAuth with PKCE and a webhook that needs a public address). Keys and logins are in `platform-keys.json` (only this user can read it); they never go to the extension, the panel or OBS. Each platform shows a red "no API" or a green link mark; a section can be locked and unlocking warns when no API is connected.
- **New: role check for the extension (`POST /v1/roles/check`, signed).** The relay says whether a chat name is a subscriber or the channel's own account on Rumble and Twitch, and whether it is the channel's own account on YouTube and Kick (answer cached for 5 minutes per platform and name). The extension never receives a key. Twitch needs the extra scope `channel:read:subscriptions`: connect Twitch again if you connected it before.
- **New: backup and restore.** Settings, voices, soundbites, media and (separately) secrets, as one zip or one per part, compressed. With secrets a password is required (10 or more characters, a capital, a digit, a special character, entered twice; the download button appears only after a second confirmation). Files are encrypted with AES-256 through a small vendored copy of an AES zip library (`relay/internal/aeszip`, the one place where code from outside is used; see THIRD-PARTY-NOTICES.txt). A restore checks everything first (names, sizes, version, password), saves a safety backup of the current state, then overwrites.
- **Panel, 7 Dec:** media manager: *Rename* before *Delete* (the ending stays, a name that exists is refused, alert styles follow). Style editor: *Back* after *Save style* (*Save style* now only saves); no "Layers" title, one row of four layer buttons *Style / Media / Text / Sound* with the contents in thin brackets; position buttons are symbols with hover texts (centre, Fit width/height, keep proportions, padlocks; one row of four for text); the scrolling-text option is removed from the style, the instruction and the OBS page; shorter, aligned labels (*Color*, *Color of {name}*, *Speed*); the spelling is "color" everywhere; dropdown lists get the page's colors so names stay readable in dark mode. Media boxes may be up to 600 % of the stage.
- **Cleaned:** unused code removed (`getPending`, `kindText`, two unused `SV` exports, four unused CSS rules); checked with own scans for unused Go names, JS functions and variables, CSS classes and HTML ids.
- **Panel: selected text can be copied.** The refresh every few seconds replaced text that was selected (also folded info arrows closed again). The panel now leaves a box alone while text in it is selected, an info arrow is open or a field has the cursor, and writing the same text again is skipped.
- **Panel: platform pages and the style editor.** A platform page always opens on its first tab; *New event style* is only on the Alerts tab; the *Test all alerts* button is gone (each row keeps its own *Test*). In the style editor the controls column is narrower with its own scroll bar; positions and sizes switch between % and px; buttons centre media and text horizontally and vertically; *Fit width* / *Fit height* keep the media's proportions (boxes up to 600% of the stage, so a tall picture can fill the width); *Keep the proportions* is on by default; horizontal and vertical movement locks.
- **Fix: the graphics card list in the voice engine.** Only the Intel Arc cards that Setup accepts (A770, A750, A580, A770M, A730M, A550M and the B-series) are used; integrated Intel graphics ("Intel(R) Arc(TM) Graphics" in notebooks) never are. With several allowed devices the one with the most memory runs the model.
- **Fix: Setup's local download proxy** passed on `Content-Encoding` and `Vary` of the download server, so compressed files arrived readable. Before, a compressed answer reached PyTorch's installer as unreadable bytes.
- **Fix:** an animated WebP that this program wrote itself could not be read back on ffmpeg builds without animated WebP support (ffmpeg 6.x: no picture size found). The size, frame rate and transparency are now read from the file header.
- **Documentation:** the earlier changelog entries that said "Bearer" and "protocol 3" for 1.1.0 were wrong: since 1.1.0 every call of the extension is signed (`Authorization: SV4 ...`, protocol 4); the text is corrected. Protocol 5 adds the role check and the address calls.
- **Tested:** `go vet` and `gofmt` for Linux, Windows and macOS; the Go tests with the race detector (fake platform servers, a fake engine, real ffmpeg conversions); the panel scripts and protocol tests in Node; the extension's tests against the real relays; a real Chrome with the real extension and the real relay; a backup made and restored with a password and read back with another program (Python `pyzipper`).
- **Not verified:** the new symbol buttons, the layer row and dark dropdowns only in headless Chrome, not on real screens or in OBS's own browser; Rumble gifted subscriptions (the `gifted_subs` time field is not documented, so any `_on`/`_at` field is accepted), Twitch, YouTube, Rumble and Kick against live accounts and real events (fake servers only; for Kick also its webhook signature, taken from community documentation, and a public address); opening an encrypted backup in 7-Zip; backups larger than 4 GB; HDR videos are not tone mapped; playback in OBS's own browser (the formats are standard; not tried); real hardware and macOS (the sandbox has no GPU, Mac or Windows); fetching `resources.json` from GitHub; zip passwords with letters outside plain ASCII in other zip programs; a YouTube daily quota that is used up. The unencrypted parts of a backup contain the OBS addresses.
- **Open (unchanged from before):** the installer's folder field, the soundbite storage and quality, the slow emote line, and Kick, which is the least checked platform.

## 1.1.0
Needs the VoiceStudio+SimpleVoice OBS Connector extension 0.3.5 or newer. The test builds 1.0.5 to 1.0.13 were never released; 1.1.0 contains all of them.

- **Mandatory pairing (protocol 4, signed calls).** The relay makes, shows and resets the secret (control panel, section Pairing); the extension can never pull or reset it. Every call of the extension is signed with the secret (`Authorization: SV4 t=... n=... s=...`, an HMAC of method, path, time, a one-time number and the body; the secret itself never travels); `/info` stays open and now reports `kind: "simplevoice"`; the OBS page needs only its ID.
- **This relay serves SimpleVoice OBS only.** The `/tts` proxy and the overlay `endpoint` are removed. Port 8787 is shared with the VoiceStudio relay, so one runs at a time; a clear message appears in both directions.
- **One installer for every PC** (no Arc variant). NVIDIA is allowed with "RTX" in its name or compute capability 8.0 or higher, with no memory minimum. Intel is allowed by PCI device number only: 0x56A0 to 0x56A2, 0x5690 to 0x5692, 0xE202 to 0xE223. Any other card gets a short message and the processor engine is installed.
- **Intel downloads go through Setup's local proxy** (one firewall entry). The Windows CUDA `pipDownload` fallback remains.
- Setup text for the graphics card box is new (NVIDIA RTX or Ampere+ data-centre, Intel Arc A770/A750/A580/B-series).
- **Tested:** `./test.sh` (relay and Setup unit tests, a fake PyTorch host for the Intel path, 8 mutation checks of the card policy), cross-vet for Windows, Linux, macOS arm64, and a real Chrome with the real extension against this relay. **Not verified:** real graphics cards of any make; the Intel download and install on real hardware (the sandbox cannot reach download.pytorch.org); Windows behaviour and tray entries; the Intel disk and download size estimates; on a PC with two graphics devices the worker still picks `cuda:0` first (not policy-aware); the Intel device-number list is from kernel lists and the owner's findings, and 0x56BE/0x56BF (the workstation version of the large chip) are excluded per the owner's list; macOS is mostly untested.

## 1.0.13 (test build, not released)

**The Intel Arc test variant now also exists for Windows** (`VARIANT=arc ./build.sh` gives `dist/SimpleVoice-OBS-Setup-arc-test.exe`). On Windows it finds the card through Windows' own list of graphics adapters (name containing "Intel" and "Arc", or an Intel device number of the Arc series) and installs PyTorch 2.8.0 for Intel GPUs with pip from `download.pytorch.org/whl/xpu`. Everything else is as in 1.0.12. **Not verified:** all of it on a real Arc card and on a real Windows PC; that the Windows Intel-GPU wheels of this version exist for Python 3.11 and install cleanly (the sandbox cannot reach the PyTorch site); the PowerShell adapter query; and whether OmniVoice runs correctly and fast enough on `xpu`.

## 1.0.12 (test build, not released)

**New: Intel Arc test variant of the Linux Setup** (`SimpleVoice-OBS-Setup-linux-amd64-arc-test`, built with `VARIANT=arc ./build-linux.sh`). A normal build is unchanged. The variant looks for an Intel Arc card (`lspci`, then the card's device number) instead of an NVIDIA card, installs PyTorch 2.8.0 for Intel GPUs (`+xpu`, from `download.pytorch.org/whl/xpu`, with its Intel libraries from PyPI), and checks `torch.xpu.is_available()`. The worker (`worker.py`) now also uses an Intel GPU (`xpu:0`) when PyTorch has one; OmniVoice itself already knows the `xpu` device. Transcription runs on the processor in this variant. Linux only in this version (Windows follows in 1.0.13).

- **Not verified:** everything on a real Intel Arc card. Not tried: whether the PyTorch Intel wheels of that version exist for this Python and install cleanly (the sandbox cannot reach `download.pytorch.org`), whether OmniVoice produces correct audio and a usable speed on `xpu`, and the card detection (device numbers are from memory; `lspci` is tried first). The Intel graphics compute driver (level-zero and the compute runtime) must already be on the computer; Setup does not install it.
- Message text "No NVIDIA graphics card was found" in the engine fallback is now "No supported graphics card was found".
- Tests: `setup/arc_test.go`.

## 1.0.11 (test build, not released)

Works with extension 0.3.2 beta 10. A message with speech and soundbites now logs how long the speech took and how long joining and resampling took ("speech X s, joining and resampling Y s, resampled"), and the answer carries the time the speech was done (`X-Relay-Speech`) for the extension's "Debug timing". Nothing else changed. **Not verified:** whether resampling is what makes a voice line with an emote slower; this build only measures it.

## 1.0.10 (test build, not released)

Works with extension 0.3.2 beta 8 (its "Debug timing"). Everything else is as in 1.0.9.

- **New: timing records for the extension's "Debug timing".** Only for messages that carry a `dbg` part (the extension adds it when the debug switch is on); other messages are not touched. The relay adds the time it received the message and the time it passed it on, and stamps the audio answer (`X-Relay-Recv`, `X-Relay-Done`). The OBS page adds its steps (event received, started, audio asked, answer, downloaded, `play()`, sound really started, ended) and posts the record to `/dbg`. The extension reads `GET /dbg?id=` and `POST /dbg/clear`. Records live in memory only (200 per OBS id), hold no chat text and are gone when the relay stops.
- Tests: `timing_test.go`.
- **Not verified:** a real stream, a real Windows PC and OBS's own browser (the page was only run in Chrome); the times assume OBS and the browser run on one computer. The cause of the slow soundbites is not known yet; this build only measures it.

## 1.0.9 (test build, not released)

Works with extension 0.3.2 (beta 7 or newer). Everything since 1.0.4 is in this entry.

- **New: the extension adds soundbites and voices, also from another computer.** Everything needs the pairing secret; without it nothing of an upload is read and the answer comes after half a second. Other web pages are refused. The secret is kept in `pairing-secret.txt` in the data folder. Only share it with your own extension.
  - Soundbites: `/v1/soundbites/add`, `play`, `rename`, `delete`. Uploads are limited to 50 MB. Names may start with `r+` for Rumble's own emotes (for example `r+rumbleheart`).
  - Voices (graphics card engine only): `GET /v1/voices/upload` says whether it is possible and whether the engine is busy. `POST /v1/voices/draft` takes the recording (3 to 10 seconds work best, up to 20 are accepted) and answers at once; the engine writes down the words in the background, the extension asks `GET /v1/voices/draft/state`. Then `POST /v1/voices/save` makes the voice (or `/v1/voices/discard`). One recording at a time (a second one gets 409). The processor engine refuses (409).
- **Pairing code.** The control panel has a "Pairing" section at the top with the secret and one line, the pairing code, that holds the secret and the relay's address. Each has its own Copy button. "New secret" replaces both. If the relay listens only on this PC, a warning says the code then works on this PC only.
- **Control panel:** Rename for soundbites (a name that another soundbite has is refused; only the case may change). Long notes are short lines folded behind an "Info" arrow. Add a voice is folded and grayed out (and says why) while the graphics card engine is not running and ready. The extension texts no longer mention the removed Detect.
- **Setup:** the three quick choices are stacked, bold and big; the chosen one is dark green, the others dark red. Without a usable graphics card, EVERYTHING is grayed out and cannot be clicked; PROCESSOR ENGINE ONLY is marked.
- **Cleanup:** the upload check and the "speech failed" answer exist once instead of twice; a stray test program was removed from the connector relay folder. Unused code removed (a number helper, two helpers only tests used); the worker answers an unknown address instead of leaving the call open; texts that still said to set the Relay address after a port change now say to paste the new pairing code.
- Tests: `remote_test.go` (secret for every new address, rename rules, busy refusal, processor engine refusal), pairing code format (the same test code is in the extension tests), Setup source test.
- **Not verified:** the Windows run of this exact build and the panel and Setup in the real windows (checked in Chrome only); the pairing code from a second computer; a voice upload with the real graphics card engine (tests use the fake engine) and how long the first transcription takes after the engine starts (the extension waits 2 minutes); Setup on a real PC without a graphics card; macOS voice cloning; soundbite storage is unchanged (see 1.0.4).

## 1.0.4

Works with extension 0.3.1 (soundbites need it), and 0.3.0 / 0.2.0 for everything else. Installers for Windows, Linux and macOS (Apple Silicon).

- **New: Soundbites.** Control panel section "Soundbites". Add a sound file under an emote name (for example `choppa` for `:choppa:`) with a volume; Play and Remove for each. A message that contains `:choppa:` plays the clip. A message with clips is answered as ONE audio file: every spoken piece is made first, then pieces and clips are joined with short gaps, so the order is always as written. A message of only clips needs no valid voice. An unknown `:name:` is spoken as text as before.
- **Soundbites keep their format:** a clip keeps its sample rate (up to 48 kHz) and its channels (mono or stereo; more than 2 channels become stereo). A message of only clips plays in the clip's own format. In a message with speech and a stereo clip the file is stereo: the speech is repeated in both channels, the clip keeps left and right.
- Limits: a clip is at most 15 seconds, at most 6 clips are played from one message (further ones are dropped), at most 30 seconds of clips per message, at most 300 clips. Names: letters, digits, `-` and `_`, up to 40 characters, not case sensitive. Clips are stored in the program's data folder (`soundbites/`; Windows `%LOCALAPPDATA%\SimpleVoiceOBS`, Linux `~/.config/SimpleVoiceOBS`). An update keeps them. New address `/v1/soundbites` lists the clip names (the extension uses it).
- **New: Setup choice "Soundbites only":** untick every engine (or click "Soundbites only (smallest)") to install just the relay, Python and ffmpeg: about 0.1 GB download, 0.25 GB on disk. Sound clips play; text is not read aloud. The control panel says "Soundbites only" until an engine is added by running Setup again. The licence box is shown only when the voice model is ticked.
- **New: Linux Setup** (64 bit Intel/AMD): install folder `~/.local/share/SimpleVoice-OBS`, menu entry, desktop icon, start at login. The network page and the control panel show a firewall hint on Linux.
- **New: macOS Setup** (Apple Silicon): standalone Python, PyTorch with the Apple GPU (MPS), launcher app in `~/Applications`, start at login.
- **GTX 16 series:** Setup, the component list and the README say that these cards work but are very slow and not recommended. Setup marks such a card as "low".
- **Fixed: the Copy button on the "Listening address" page** copied nothing when the page was opened over a network address (the browser only allows its copy function on secure pages). It now uses a fallback, shows "Copied" only when it worked, otherwise selects the address and shows "Press Ctrl+C".
- **Setup:** Copy log button (for error reports).
- **Not verified:** Windows run of this exact build; Linux Setup on a real Linux computer (never run on one); **macOS is mostly untested** (the owner's install and test voices worked; voice cloning, the extension with the relay and the desktop shortcut were not tried); soundbites with real voices in OBS and how OBS plays a 2-channel file; what Uninstall does with the clips; Rumble messages with several emotes; the Copy button in a real browser.

## 1.0.3

- **Firewall question:** when the relay starts on a network address, it makes one short connection attempt from that address to the gateway of that network (port 80; the answer does not matter, and nothing goes to the internet). A firewall such as Windows Firewall or simplewall only asks about a program when it sees its traffic; listening alone shows nothing. The log says what happened ("Firewall check: ..."). Never done in "this PC only" mode. The page `/network` says that the firewall may ask and to allow it for the private network. Same change as in the standalone relay 0.1.0.
- **Not verified:** that Windows Firewall and simplewall really show their question because of this attempt (tested here that the attempt leaves from the chosen address and that the gateway is found on Linux; the Windows gateway lookup compiles but was not run on Windows).

## 1.0.2

Works with extension 0.2.0 and newer.

- **Listening address:** choose which network address the relay answers on, for OBS or the extension on another computer. The page `/network` (only this computer can open it) lists the addresses of this computer with the adapter name of each. Private ranges (192.168.x.x, 10.x.x.x, 172.16-31.x.x) are offered; adapters that look like a VPN or a virtual adapter, and the 100.64.x.x range, are marked in red; other (not private) addresses are hidden in a section with a red warning and a confirmation box. Two prominent notices: choose your real network, not a VPN; and the extension's Detect looks on one port only, so the port must match. Open it from the tray menu "Listening address (network)...", from the control panel, or with `--open-network`. Without a browser: `--list-addresses` and `--set-host ADDRESS` (`--yes-not-private` confirms a not-private address). Saving restarts the relay. If the saved address is gone (the network changed), the relay starts on this PC only and says why.
- **The control panel stays on this computer.** The panel page, `/api/*` and the shutdown call answer only this computer (loopback or one of its own addresses), also when the relay listens on a network address. Only the extension calls (`/v1/...`) and the OBS source are open to the network.
- **Firefox:** the relay now also accepts calls from the Firefox version of the extension (`moz-extension://` origin).
- `GET /info` also reports `name`, `listening` (the address it listens on) and `adapter`, so the extension can recognise this relay when it searches the network and show where it listens.
- **Not verified:** Windows tray entry and restart on Windows (built and `go vet` checked only); macOS and Linux builds (this relay is Windows-only in practice); real LAN and VPN adapters (tested with simulated lists and on a machine with one network card); Firefox.

## 1.0.1

Fixes and small changes. Works with extension 0.2.0 (which has the SimpleVoice OBS choice and reads the new `min_speed`) and still with 0.1.1.

- **Setup closes properly.** Closing the Setup window used to leave `SimpleVoice-OBS-Setup.exe` (and the browser window's processes) running in Task Manager when the window could not be watched. Now the page says goodbye when it closes (and asks every second while it is open); setup then ends, and ends the app window's helper processes so the temporary profile folder is removed. Closing the window still stops and reverses a running install. A page that only falls silent (a sleeping computer, a hidden window) never cancels an install: setup finishes it and then closes.
- **Setup ends earlier Setup runs.** When `SimpleVoice-OBS-Setup.exe` starts, other running copies of it, their leftover browser windows and old temporary profile folders are ended. Only under the real program name (a test build or a renamed copy never ends anything).
- **Slowest speed per voice.** `GET /v1/audio/voices` now has a `min_speed` number for every voice: 0.8 for imported voices, 0.5 for the sample voices and the built-in voices. It is what speech already did; the extension can now limit its speed choices to it.
- **Last word no longer swallowed.** On the graphics card engine a text that ends in a letter or a digit gets a comma at the end ("...stream ever" was spoken as "...stream e"). Texts that already end in punctuation or an emoji are left as they are. The processor engine is untouched.
- Texts that told you to set *VoiceStudio address* to the SimpleVoice OBS address now say: choose SimpleVoice OBS in the extension (0.2.0 or newer).

**Not verified (needs real Windows):** closing the Setup window with Edge and with Chrome (the app window is the part that cannot be tested here); that no `SimpleVoice-OBS-Setup.exe` or browser process is left in Task Manager; the PowerShell commands that end other Setup runs and window processes (written carefully, not run here); the comma fixing the swallowed word with the real OmniVoice model (the fake worker only shows the comma is sent).

## 1.0.0

First production release of SimpleVoice OBS (earlier test builds 0.1 to 0.15 were called OmniVoice Relay).

### What it is
- One Windows installer (Setup) that installs the SimpleVoice OBS Relay, Python, the voice engines and models, shortcuts, and an uninstaller.
- Graphics card engine (OmniVoice, voice cloning) and processor engine (Kokoro, built-in voices).
- Control panel in the browser: voices (import, rename, edit words, delete), automatic transcription (Whisper), Test with
  Generate / Play-Stop / Save (MP3, WAV, FLAC, AAC), voice quality, language, numbers as words.
- Compatible with the VoiceStudio+SimpleVoice OBS Connector extension and the OBS Browser Source.
- Setup: component list with sizes, 13 selectable sample voices, no-NVIDIA-card path (processor engine only), an inventory file
  so updates remove files that a newer version no longer ships.

### Decisions worth knowing
- The graphics card engine needs a GTX 16 series, RTX 20 series or newer card. The bundled PyTorch (2.8.0, CUDA 12.8) has no code for older cards.
- Imported voices cannot go slower than speed 0.8 (the model repeats parts of the recording at 0.7 and below). Sample voices and built-in voices go to 0.5.
- Recordings longer than 20 seconds are refused (3 to 10 seconds works best).
- Updates are manual. The relay never contacts the internet by itself.

### Verified on real hardware (by the owner, on test builds before 1.0.0)
- The graphics card engine loads and speaks on an NVIDIA RTX 3050 (4 GB). 4 GB is below the 6 GB recommendation.
- Voice import with cloning, the processor engine, speed changes on the processor engine, the uninstaller.

### Not verified
- 1.0.0 itself on a clean PC, and an upgrade from a test build (1.0.0 does not touch test builds: uninstall them first).
- Cards with 6 GB or more, and the quality of the 32-step default on every voice.
- The new panel (Generate, Play/Stop, Save), language and numbers-as-words on real speech.
- The no-NVIDIA-card install path on a PC without such a card, and the Windows tray tooltip and shortcuts.
- Offline operation after install, very long texts, Windows free-space reading, downloads behind a strict firewall.
