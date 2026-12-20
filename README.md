# SimpleVoice OBS

Read your stream chat aloud in a cloned voice, on your own computer, with OBS. Free and open source (GPL-3.0-or-later).

SimpleVoice OBS is one installer that sets up everything: a small background program (the **SimpleVoice OBS Relay**), a
voice engine, and a control panel in your browser where you add voices and test them. It works together with the
**VoiceStudio+SimpleVoice OBS Connector** Chrome or Firefox extension and the OBS Browser Source, exactly as the VoiceStudio setup
does, so nothing else has to change.

> **Non-commercial use only.** The voice model (OmniVoice) is licensed CC-BY-NC. Only clone voices you are allowed to clone.

## What you get

- **Voice cloning** from a short recording (3 to 10 seconds works best, up to 20 seconds is accepted), on a supported graphics card (NVIDIA RTX or newer, Intel Arc).
- **Processor engine** that runs on any PC, with built-in voices (no cloning).
- **13 sample voices** made during setup (you choose which), usable for cloning-quality speech right away.
- **Control panel** with a voice list, adding and renaming voices, automatic transcription of a new recording, a Test section
  (Generate, Play/Stop, Save as MP3, WAV, FLAC or AAC), voice quality, language and "write numbers as words".
- **Works with the extension you already use.** The relay answers the same requests as VoiceStudio:
  `/overlay.html`, `/events`, `/poll`, `/send`, `/status`, `/info`, `/open-folder`, `/shutdown` and
  `/v1/audio/speech`, `/v1/audio/voices`, `/v1/models`. This relay serves SimpleVoice OBS only; the standalone VoiceStudio relay serves VoiceStudio only. Both use port 8787, so run only one at a time (each says so when the other holds the port).
- **Left menu.** *SimpleVoice* (Settings, Voices & Soundbites, Backup & restore), *Media manager*, then *Platforms and alerts* (Rumble, YouTube, Twitch, Kick) (each with a status dot). Dark by default, with a small light/dark switch; the version is shown under the name. Settings holds only the pairing and the engine, as two tabs; Voices & Soundbites has its parts as tabs. Each platform page opens on its first tab, *Connection* (the API and the OBS address); the second tab, *Alerts*, has the alert rows (name and rule, style, an on/off switch, *Edit style*, *Test*) and *New event style*; the style editor is a page of its own.
- **Media manager.** Your pictures, clips and sounds for alerts, kept in one folder, each with a small player on the left and its details on the right. Every file is checked, then converted once into a size OBS plays smoothly (see below).
- **Alerts for four platforms.** Follows, subscriptions, gifts, donations and raids (what each platform gives) become on-screen alerts with your own look per platform and event, played in an OBS Browser Source. One address for all platforms together, or one per platform.
- **Backup & restore.** Settings, voices, soundbites and media files in one zip (or one zip per part), optionally with an AES-256 password for the secrets.
- **Mandatory pairing.** The relay makes and shows the secret and a pairing code (control panel, section Pairing). The extension needs it for everything it asks; the OBS page needs only its ID. The extension can never read or reset the secret.
- **Private.** Everything runs on your PC. The relay listens on `127.0.0.1` (this PC only) unless you choose a network address for OBS or the extension on another computer (see below). The internet is used while installing (see below).

## Requirements

| | |
|---|---|
| System | Windows 10 or 11 (64 bit); Linux (64 bit Intel/AMD, with a desktop and a web browser); macOS on Apple Silicon (M1 or newer; **mostly untested**, see below) |
| Voice cloning | NVIDIA graphics card with "RTX" in its name, or a data-centre card of compute capability 8.0 or newer (A100, H100 and similar); Intel Arc A770, A750, A580 and the B-series (Intel cards are recognised by their PCI device number); on a Mac the Apple GPU, 16 GB of memory or more recommended. No video memory minimum |
| Any other PC | The processor engine is installed instead: built-in voices, no cloning, no transcription |
| Disk space | about 11.4 GB for everything, about 0.5 GB for the processor engine only, about 0.25 GB for soundbites only (estimates) |
| Download | about 8.3 GB for everything, about 0.26 GB for the processor engine only, about 0.1 GB for soundbites only (estimates) |

Every other card (GTX series, AMD, other Intel graphics) is refused with a short message in Setup and the processor engine is installed instead, without downloading anything that only the graphics card engine needs. On a PC with several cards the best allowed one is used for the install.

## Install

1. Download the zip for your system from the releases page and unzip it: `SimpleVoice-OBS-Setup-<version>-Windows.zip`, `-Linux.zip` or `-macOS.zip`.
2. Start the Setup (Windows: double-click `SimpleVoice-OBS-Setup.exe`; Linux and macOS: make the file executable with `chmod +x` and run it), tick what you want (**Soundbites only (smallest)** unticks every voice engine: only sound clips for emotes will play, no speech), accept the licence note if the voice model is ticked, click **Install**. The size shown updates with what you tick.
3. When it finishes, the control panel opens. Add a voice and press **Generate** in the Test section.
4. In the **VoiceStudio+SimpleVoice OBS Connector** extension (0.5.0 recommended, needed for the credits roll and emoji overlay; 0.4.5 for the chat overlay; 0.4.0 or newer for speech; 0.3.5 still speaks but shows no OBS addresses) open Settings, paste the **pairing code** (or the secret) from the control panel (section Pairing) into "Pairing with Speechrelay" and click **Connect**. It loads the voices and soundbites. Keep your OBS Browser Source URL as it is.

Setup needs no administrator rights and does not send anything anywhere. Where it installs:

| System | Program and engine | Extras |
|---|---|---|
| Windows | `%LOCALAPPDATA%\SimpleVoice-OBS` | Start menu entry, optional desktop icon and start with Windows. If Windows or your firewall asks, click Allow for the program and for `python.exe`. |
| Linux | `~/.local/share/SimpleVoice-OBS` | Menu entry, desktop icon, start at login. If another computer cannot reach the relay, allow its port in the firewall (the control panel and the network page show the command). |
| macOS | `~/Applications/SimpleVoice OBS.app` | Launcher app, desktop shortcut where possible, start at login. macOS may refuse an unsigned program at first (right-click, Open). |

While running, the relay connects out only to the platforms you connect (Rumble, YouTube, Twitch, Kick). It never checks for updates by itself. During install, Setup downloads from python.org (Linux and macOS: github.com), pypi.org, files.pythonhosted.org, download.pytorch.org (NVIDIA on Windows; for Intel the files are fetched by Setup itself through its local proxy), huggingface.co, github.com and raw.githubusercontent.com (one small file, `resources.json`, that can pin the model versions). The relay is designed to work offline after install (not verified on every setup).

**macOS is mostly untested.** The owner installed it on an Apple Silicon Mac and the test voices worked. Not tested: voice cloning, the extension together with the relay, the desktop shortcut, a second Mac, and Intel Macs (not supported).

## Soundbites

Play a sound clip for an emote written like `:choppa:` (Rumble style). In the control panel, page *Voices & Soundbites*, section *Soundbites*, give the emote name (without colons), choose a sound file (up to 15 seconds) and set a volume. A chat message with `:choppa:` plays the clip; text before and after it is spoken in the written order (speech, clip, speech) as one piece. A stereo clip stays stereo. Needs extension 0.3.2 or newer.

**Add clips from the extension (also from another computer):** copy the *pairing secret* from the panel's Settings page into the extension's settings, paste the address of a Rumble or YouTube stream (or type the emote name), pick a sound, and press *Add as soundbite*. The extension can also play, rename and remove clips, and add a voice from a recording (graphics card engine only). Anyone who has the secret can add clips, so keep it to yourself; *New secret* replaces it.

## Media manager

Open *Media manager* in the left menu. Add files with the button or by dragging them in (several at once). Before anything is converted you see a check: what each file contains, which attributes are above the limits, and which platforms you tagged it for. Platform tags only help you filter and sort; they never restrict where a file can be used. Press the confirm button to start; you may rename the result first. One file is converted at a time, each with a progress bar and a cancel button; the others wait in line. A finished file gets a notice (*Done*) that fades away by itself after a few seconds; every notice also has an **X** to close it, and *Clear all* closes them all.

**The list of files.** Every file has a player on the left: video and sound have start, pause, stop, a progress bar and a volume slider (one file plays at a time); a picture is simply shown big. A double click on the picture or video enters full screen; another double click or ESC returns. The details on the right show the type, size, picture size and frame rate, length, the codecs, the sound track, the bit rate, the change date and which alert styles use the file. *Show:* Rumble / YouTube / Twitch / Kick are the platform tags (they only filter), the row below it, *Type:* Video / Audio / Pictures, filters by kind. Sort by date, name, size or file type (video, sound, picture), up or down.

What the manager makes (it never upscales and never raises a bitrate; lower values stay as they are):

| Input | Result |
|---|---|
| Video | WebM (VP9), at most 1920x1080 (fitted inside, aspect ratio kept, even sizes), at most 60 frames per second and 5 Mbit/s (3 Mbit/s for videos up to 720 lines high, 1.5 Mbit/s up to 480 lines), 8-bit 4:2:0. Sound inside: Opus, 160 kbit/s at most, stereo, 48 kHz at most. A video that is not 16:9 and larger than the limit can be shrunk and cropped to 16:9. |
| Sound | M4A (AAC), 192 kbit/s at most, stereo, 48 kHz at most (96 kHz becomes 48 kHz; 24 kHz with five channels becomes 24 kHz stereo). |
| Picture | WebP, quality 95. A GIF becomes an animated WebP with the same frame rate and size limits. |

Encoding is by software only (no graphics card is used). The information comes from ffmpeg itself (the one Setup installs); no extra tool is added. Files keep their real names, which are unique in the manager; **Rename** (a button before *Delete*) gives a file a new name (the ending stays; a name that exists is refused) and every alert style that uses the file follows. Deleting a file that a style uses asks first. Only the managed folder is ever served to OBS, and you can choose another folder (existing files are moved or left where they are, as you decide).

Known limit: an animated WebP that you add and that is larger than the limits cannot be converted on ffmpeg builds that cannot read animated WebP (ffmpeg 6.x); use the GIF or video instead.

## Platforms and alerts

Each platform has its own page under *Platforms and alerts*: API connection, OBS addresses, and the alert styles. The relay connects **out** to a platform; keys and logins stay in a file only your user can read, are never given to the extension, to the panel pages or to OBS, and are only in a backup when you include the Secrets part (with a password). What a platform sends becomes an alert event; nothing can send a fake alert to the relay from outside, and a viewer's text is shown as plain text, never as code.

| Platform | How it connects | What becomes an alert |
|---|---|---|
| Rumble | your Live Stream API key (the relay asks every 4 seconds) | follows, subscriptions, gifted subscriptions, tips (rants); raids, which the API does not have, are reported by the browser extension (0.5.1) from the chat, so the Rumble chat must be open in that browser |
| YouTube | your own Google Cloud OAuth client (Client ID and secret), device login; the live chat is read every 10 seconds or slower (YouTube's daily quota applies) | new members, gifted memberships, Super Chats and Super Stickers |
| Twitch | your own application's Client ID (public client), device login, EventSub | follows, subscriptions, gifts, cheers, raids |
| Kick | OAuth with PKCE and a webhook that needs a PUBLIC address (for example a tunnel) | follows, subscriptions, gifts, kicks |

A small mark next to each platform name shows red *no API* or a green link. *Alerts from this platform in OBS* is a master switch per platform (off by default); switching it on without a connection first warns and links to the connection. For the extension the relay can also check a chat name (signed call, the extension never receives a key): on Rumble and Twitch whether it is a subscriber or the channel's own account, on YouTube and Kick only whether it is the channel's own account (neither offers a public list of members or subscribers). Twitch needs the extra scope `channel:read:subscriptions`; connect again if it was missing.

**Alert styles.** Per platform and event you can make several styles with a lowest and highest amount (for example bits from 1000). A style holds **any number of pictures or videos, texts and sounds** (24 items), placed on a 16:9 stage, with an animation in and out and a duration. The alert starts when all its files are ready, then everything starts together. An unnamed style is **not saved** (the editor says so loudly); a named one is saved by itself, and *Save style* saves and stays.

- **Layers.** *Add media*, *Add text* and *Add sound* put a new item in front. The **Layers** button lists them, the top one in front: drag or use the arrows, double-click for its settings, *Rename* gives it a name of your own (default *Media 001*, *Text 001*, *Sound 001*, ...). The buttons *Style*, *Media*, *Text* and *Sound* under the list mean the item you chose there.
- **Eye and Duplicate.** The eye in the Layers list switches an item off without removing it. *Duplicate* copies it with all its settings, just in front and a little aside.
- **Loop.** *Loop the videos and sounds* plays them a number of times (2 to begin with); the alert stays until the last round is over. On gift alerts, *Play as often as the number of gifted subs says* takes the number from a table you can change (to begin with: 1-5 gifts once per gift, 6-10: 6, 11-20: 7, 21-50: 8, 51 and more: 10); text and picture stay up while it repeats.
- **Text.** {name}, {amount}, {message}; **Enter** starts a new line. Font (installed on the OBS PC), size, weight, colors, outline, shadow, and a **box behind the text** (none, one color, several, moving), with opacity, rounded corners and padding.
- **Border and glow** (texts and pictures/videos). The **border** colors only its own width: one color, several, or animated. The **glow** has its own colors, width, strength, *Pulsating* and *Moving colors*. Moving things have a speed and a direction (clockwise, counterclockwise, left, right, up, down). Both start at the edge and overlap; you choose which lies on top.
- **Pictures and videos.** 20 shapes (rounded rectangle, circle, hexagon, star, heart, speech bubble, ...), *Keep shape proportions*; border and glow follow the shape. **Into the media** lets border and glow reach up to 20 pixels over the picture, with a fade (smooth, linear, ease in, ease out) or solid 50 %.
- **Position and size** in **%** of the stage or **px** (1920x1080), symbol buttons to centre and to fit width or height, *Keep proportions*, and padlocks against moving on one axis (for this editing session).
- **Randomizer.** A switch next to *Alert: On* on the platform page: of the styles in it that fit an event (the amount ranges apply first), one is picked by chance, not the same one twice in a row.
- **Names from the chat (Rumble).** A rant or a gift can be posted under a channel name. The extension tells the relay the name the chat shows; when the Live Stream API then reports it, the alert shows that name (matched by amount and message, gifts by their number). The API stays what triggers the alert.

Styles made with 1.2.5 or older open with their picture, text and sound as three items. Their border no longer tints the box behind the text.

**OBS addresses.** Add a Browser Source with the **global** address (all platforms) or one **platform** address. The addresses hold only an ID. The extension shows them too (after pairing) and *New ID* there asks the relay for a new one; you must paste the new address into your OBS sources again.

**Rumble gifted subscriptions** come from the `gifted_subs` list of the Live Stream API (who bought, how many, which stream). Rumble's description does not name the time field of these entries, so the relay accepts any field that ends in `_on` or `_at`, and without a time it still recognises an entry by buyer, stream, total count and gift type. This was never tried against a real Rumble channel.

**Not tested by the author:** Twitch, YouTube and Rumble against live accounts (for Rumble in particular the gifted subscriptions); Kick (including its webhook signature check, taken from community documentation). All four are tested against fake servers only. Please report what breaks.

## Chat on stream

The extension's page **2. Chatmaker** draws the live chat of Twitch, YouTube, Rumble and Kick as an OBS Browser Source: presets, layouts, avatars, badges, donations, and in every line a left, center and right section. The relay shows the page (`/chat/chat.html?id=...`); copy a **Chat** address from section 1 of the extension. Needs extension 0.4.5 or newer (relay protocol 6). Messages are pinned, unpinned and deleted on the **Chat controls** page (`/chat/control.html?id=...&k=...`, from this PC or your own network; copy the address from the extension): add it in OBS under *Docks -> Custom Browser Docks*. Not tried against any live chat or in OBS's own browser.

## Emoji overlay

The extension's *Emojis* tab (4. Soundbites + Emojis) shows the chat's emojis on your stream. SimpleVoice OBS serves the OBS page `/emoji/emoji.html?id=...` (address shown by the extension), passes the emojis on, keeps the look, and adds follows from the platforms connected in this panel.

## Credits roll

The extension's *Credits* tab (2. Chatmaker + Credits) rolls the names of everyone who took part. SimpleVoice OBS keeps the list, serves the OBS page `/credits/credits.html?id=...` (the address is shown by the extension) and adds followers, subscribers, gifts and tips from the platforms connected in this panel. The list empties 6 hours after the last chat message unless the extension says otherwise.

## Engine: None

*Settings -> Engine -> None* keeps everything installed but runs no voice engine, and soundbites are neither played nor added. The extension then grays its voice and soundbite settings, as with a relay that has no voice program. Voices and clips stay on disk; choose another engine to use them again.

## Backup & restore

Open *Backup & restore*. Tick what to save: Settings, Voices, Soundbites, Media manager files (all ticked by default) and, separately, **Secrets** (pairing secret, platform logins and keys). A rough total size is shown, and a small warning appears if you leave media out (styles would point to nothing). Download one zip or one zip per part. Everything is compressed.

If Secrets are included you must enter a password twice (at least 10 characters with a capital letter, a digit and a special character) and press *Create*; the download button appears only after you confirm the password again. Every file in a zip made with a password is encrypted with AES-256 (the WinZip method, which 7-Zip and most zip programs open; not verified with 7-Zip by the author); only a small manifest stays readable so a restore knows what it is looking at. **Without the password nothing can restore the secrets; there is no recovery.** Passwords with letters outside plain ASCII may not open in other zip programs.

*Restore* takes such a zip, checks it (names, sizes, version), makes an automatic safety backup of what you have now, and then overwrites same-named files and settings. A backup holds the OBS addresses (in Settings); an unencrypted backup therefore shows them.

## Another computer: listening address

By default only this PC can reach the relay. To use OBS or the extension on another computer, open the **network page** (link in the control panel, or tray menu *Listening address (network)...*). The page, which opens only on this PC:

- lists the addresses of this PC with the **adapter name** of each; private ranges are offered, VPN-looking adapters and 100.64.x.x are marked red,
  other addresses need a confirmation;
- says: **choose your real home or office network, not a VPN adapter**, and **after a change paste the new pairing code into the extension**;
- shows the address to enter in the extension, with a Copy button.

Saving restarts the relay. After the restart it makes one short connection attempt to the gateway of that network so that Windows Firewall or
simplewall can ask about the program; allow it for your private network. Sending anything to your OBS page needs the pairing
secret; without it, anyone on that network can still have the voice engine make audio for themselves, and someone who knows your OBS ID can see what
is sent to your OBS page. Use it only on a network you trust. The control panel and the `/api/` calls stay reachable from this PC only.

## Using it

- Tray icon: double-click opens the control panel. The menu has: control panel, voices folder, log, change port, listening address (network), exit.
- **Imported voices** go down to speed 0.8 only. Slower speeds make the model repeat parts of the recording.
  The sample voices and the processor engine's built-in voices go from 0.5 to 1.5.
- **Voice quality** (graphics card engine): Fast 16 steps, Normal 32 steps (default), High 48 steps.
- Text for one message can be up to 4000 characters. Very long text is not tested.

## Updating and removing

Updates are manual: run the newer Setup. It keeps your voices and settings, replaces the program, and removes files
the new version no longer ships (it keeps a list of what it installed in `inventory.json`).
If the relay is still running, Setup asks it to close and waits a few seconds. Files are replaced by writing a new file and renaming it, so a relay that
cannot be closed does not stop the install; Setup then says so, and you close that relay and start SimpleVoice OBS again to use the new version.
To remove everything, open the Setup again and use **Uninstall**, or use Windows *Apps*. Your voices are kept unless you choose to delete them.

## Names

| Name | What it is |
|---|---|
| **SimpleVoice OBS** | this whole product |
| **SimpleVoice OBS Relay** | the background program (`SimpleVoiceOBSRelay.exe`) |
| **VoiceStudio+SimpleVoice OBS Connector** | the Chrome/Firefox extension, version 0.5.0 recommended |
| **VoiceStudio OBS Connector Relay** | the separate standalone relay for VoiceStudio. SimpleVoice OBS is a replacement for it that also brings its own voices. |
| **OmniVoice**, **Kokoro** | the voice models used by the graphics card and processor engine |

## Build from source

You need Go 1.24 or newer and a POSIX shell (Linux, macOS, or Git Bash on Windows). Node.js 18+ is optional (extension tests).

```
sh test.sh               # vet, tests with the race detector, Windows compile check, extension protocol tests
sh windows/build.sh      # the Windows Setup (dist/SimpleVoice-OBS-Setup.exe)
sh linux/build.sh        # the Linux Setup
sh macos/build.sh        # the macOS Setup (Apple Silicon)
sh package.sh            # all three download zips into dist/ (also: sh package.sh windows | linux | mac)
```
The test run needs ffmpeg (the media tests convert sound and video) and, for `-race`, a C compiler. The Go tests assume Linux or macOS file modes; on Windows a few checks are skipped.

### Build on GitHub (Actions)

Under *Actions* in the repository there are two workflows: `SimpleVoice OBS build (self-hosted runner)` (a machine of your own registered as a runner with the default label) and `SimpleVoice OBS build (GitHub-hosted runner)`. **Neither starts by itself** (no push, tag or schedule starts anything, and nothing is pre-selected); open one in the left list and press *Run workflow*. One run builds all three downloads (Windows, Linux, macOS) from the source in the repository and attaches them to the run (*Artifacts*). Then a **draft** release `v<version>` appears on the *Releases* page (or is filled, if a draft of that version exists; a zip of the same name is replaced) with the matching entry of `CHANGELOG.md` as its description; nothing is published until you press *Publish release*. The tick box *Run the tests before building* is off until you tick it; the run then installs ffmpeg first on a GitHub-hosted runner (a self-hosted one must have it). If a run fails, the log of the failed step says why.

The code uses only the Go standard library and Python for the engine worker, with one exception: a small vendored copy of an AES zip writer and reader (`internal/aeszip`, MIT and BSD licences, see the notices) for the encrypted backup. Nothing is downloaded when you build. The layout, design decisions and the hard-won
lessons are in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [AGENTS.md](AGENTS.md).
The tests cannot run the real voice models: they use a fake engine. What was verified on real hardware is listed in [CHANGELOG.md](CHANGELOG.md).

## License

GPL-3.0-or-later (GNU General Public License v3.0 or any later version), see [LICENSE](LICENSE). Third-party components and their licences: [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
Inspired by Social Stream Ninja. Not affiliated with k2-fsa (OmniVoice), hexgrad (Kokoro) or OpenAI (Whisper).
