# SimpleVoice OBS

Read your stream chat aloud in a cloned voice and show stream alerts in OBS, on your own computer. Free and open source (GPL-3.0-or-later).

One installer sets up a small background program (the **SimpleVoice OBS Relay**), a voice engine and a control panel in your browser. It works together with the **VoiceStudio+SimpleVoice OBS Connector** extension (Chrome, Firefox) and OBS browser sources.

> **Non-commercial use only.** The voice model (OmniVoice) is licensed CC-BY-NC. Only clone voices you are allowed to clone.

## What you get

- **Voice cloning** from a short recording (3 to 10 seconds works best) on a supported graphics card, or built-in voices on any PC.
- **Sample voices**, a test section, and saving speech as MP3, WAV, FLAC or AAC.
- **Soundbites:** sound clips for emotes such as `:choppa:`.
- **Alerts** for Rumble, YouTube, Twitch and Kick, with your own design.
- **Media manager** for alert videos, pictures and sounds, with transparency support.
- **Chat overlay, emoji overlay and credits roll** for OBS, set up in the extension.
- **Backup & restore** of settings, voices, soundbites and media.

## Requirements

| | |
|---|---|
| System | Windows 10/11 (64 bit), Linux (64 bit Intel/AMD with a desktop), macOS on Apple Silicon (**mostly untested**) |
| Voice cloning | NVIDIA RTX (or a data-centre card such as A100/H100), Intel Arc A750/A770/A580/B-series, or a Mac (16 GB memory recommended) |
| Other PCs | Processor engine: built-in voices, no cloning |
| Disk / download | about 11.4 / 8.3 GB for everything, 0.5 / 0.26 GB processor engine only, 0.25 / 0.1 GB soundbites only |

## Install

1. Download the zip for your system from the releases page and unzip it.
2. Start the Setup (Windows: `SimpleVoice-OBS-Setup.exe`; Linux and macOS: `chmod +x` the file and run it), choose what to install and click **Install**. No administrator rights needed.
3. In the control panel that opens, copy the **pairing code** (*Settings*).
4. In the extension, open *Settings*, paste it under *Pairing with Speechrelay* and click **Connect**. Use extension **0.5.4**.
5. In OBS, add a Browser Source with the address shown for what you want to see.

Allow the program and `python.exe` if Windows or your firewall asks. On macOS, the first start may need right-click, *Open*.

## Voices and soundbites

Page *Voices & Soundbites*. A new recording is transcribed for you; the transcription model only runs while it is needed. Voice quality can be Fast, Normal or High. Imported voices can be slowed to 0.8 at most.

A soundbite has an emote name, a sound of up to 15 seconds and a volume. When a chat message contains the emote, the clip plays in its place in the sentence. You can also manage soundbites from the extension, also from another computer.

*Settings, Engine, None* runs no voice engine and no soundbites; your files stay.

## Alerts

Each platform page has a **Connection** tab (login or API key, OBS addresses) and an **Alerts** tab. Switch on *Alerts from this platform in OBS* (off by default).

| Platform | Connect with | Alerts |
|---|---|---|
| Rumble | Live Stream API key | follows, subscriptions, gifted subscriptions, rants, raids |
| YouTube | your own Google Cloud login key (Client ID and secret; the YouTube page shows how, step by step) | new subscribers (only public subscriptions, checked once a minute), new members, member milestones, gifted memberships, Super Chats, Super Stickers |
| Twitch | your own application's Client ID | follows, subscriptions, gifts, cheers, raids |
| Kick | OAuth and a webhook (needs a public address) | follows, subscriptions, gifts, kicks |

**Rumble raids** are not in Rumble's API: the extension sees them in the chat, so keep the Rumble chat open in that browser. Rumble gives no viewer count.

**Follows in the chat:** the extension's *Shout-outs* (0.5.4) can greet every new follower in your chat. SimpleVoice OBS passes the follows of the connected platforms to it; nothing to set up here.

Add one **global** address to OBS for all platforms, or one address per platform.

**Alert styles**

- Several styles per event, each with an amount range; a **randomizer** can pick between them.
- Any number of videos or pictures, texts and sounds, arranged in **layers** (hide, duplicate, rename).
- Text with `{name}`, `{amount}`, `{message}`; fonts, outline, shadow and a box behind the text.
- Borders and glow (also animated), shapes, in/out animations, duration and looping. Gift alerts can repeat by the number of gifts.
- **Voice starts with the alert:** tick it, or leave it off to use the *before* or *after* choice of the extension.
- **Test** shows a style in OBS, **Delete** removes it (your media files stay).
- A style needs a name to be saved.

## Media manager

Drop files in, check them, and confirm. They are converted once so OBS plays them smoothly; nothing is upscaled. Used files can be renamed (alerts follow) and deleting one asks first.

| You add | You get |
|---|---|
| Video | WebM (VP9), up to 1920x1080, 60 fps, 5 Mbit/s |
| Sound | M4A (AAC), up to 192 kbit/s stereo |
| Picture / GIF | WebP / animated WebP |

**Transparency is kept:** if the source has an alpha channel, it stays transparent in the WebM or WebP (for example a VP8 or VP9 WebM or a MOV with alpha, a PNG or a GIF). A VP8 WebM lost its transparency before 1.3.5.

A large animated WebP may fail to convert; use the GIF or video instead.

## Chat, emojis and credits

These are designed in the extension, which shows their OBS addresses:

- **Chat overlay** with presets and layouts, and a **Chat controls** page to pin or delete messages (add it in OBS under *Docks, Custom Browser Docks*).
- **Emoji overlay:** the chat's emojis on your stream.
- **Credits roll** of everyone who took part. The list empties 6 hours after the last chat message unless you set otherwise.

## OBS or the extension on another computer

Only this PC can reach the relay until you pick an address on the **network page** (link in the control panel). Choose your real home network, not a VPN adapter, then paste the new pairing code into the extension. The control panel itself stays on this PC only.

Use this only on a network you trust: without the pairing secret, others there can still have audio made, and someone who knows your OBS ID can see what your OBS page gets.

## Privacy

Everything runs on your PC. The relay connects out only to the platforms you connect and never checks for updates. Setup downloads Python, the packages and the models from python.org, pypi.org, pytorch.org, huggingface.co and github.com. Platform keys are never given to the extension or OBS.

## Backup & restore

Choose what to save and download it as zip. **Secrets** (pairing secret, platform logins) are only included if you tick them and set a password; without that password they cannot be recovered. A restore first saves a safety copy.

## Update and remove

Run the newer Setup; voices and settings are kept. To remove, use **Uninstall** in the Setup or Windows *Apps*. On Windows the tray icon opens the panel, voices folder, log, port and network settings.

SimpleVoice OBS and the standalone **VoiceStudio OBS Connector Relay** both use port 8787, so run only one at a time.

## Not tested

Live accounts on Twitch, YouTube and Kick, Rumble gifted subscriptions, the chat overlay in OBS's own browser, and most of macOS. Please report what breaks. Details: [CHANGELOG.md](CHANGELOG.md).

## Build from source

Go 1.24 or newer and a POSIX shell (tests also need ffmpeg; Node.js 18+ is optional).

```
sh test.sh        # checks and tests
sh package.sh     # the three download zips into dist/
```

The two GitHub workflows (self-hosted and GitHub-hosted runner) are started by hand and create a draft release. More: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [AGENTS.md](AGENTS.md).

## License

GPL-3.0-or-later, see [LICENSE](LICENSE) and [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt). Inspired by Social Stream Ninja. Not affiliated with k2-fsa (OmniVoice), hexgrad (Kokoro) or OpenAI (Whisper).
