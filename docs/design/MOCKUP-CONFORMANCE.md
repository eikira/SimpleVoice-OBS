# Panel: what must match the approved mockups

The owner approved the mockups in `mockups/` (open the `.dc.html` files in a browser; `generate-mockups.py` made them) and sent four screenshots. One of them (`owner-screenshots/owner-2.png`, the Twitch page) is in this repository; the other three show a channel name, real secrets or OBS addresses and are kept private in the project's `user/design-screenshots/` folder (Rumble alert styles, the Settings pairing page and the Rumble page, with red marks for the wanted changes). The panel (`relay/panel.html`, `panel.css`, `panel_*.js`) must keep this design. `TestPanelFollowsTheApprovedLayout` checks the markup; the look is checked by screenshots made with a headless browser against a running relay (write a throwaway helper; none is kept). The mockups are older than the panel: they still show version 1.1.0, extension 0.3.5, "(beta)", a "More" entry and "Test all alerts"; the checklist below lists what the owner changed afterwards.

Colors (dark default): text `#e9edf2`, muted `#a3adba`, page `#0f1216`, side `#151a20`, card `#1a2027`, border `#2b333d`, accent `#5cb3ff`, ok `#4ade80`, warn `#ffb454`. Font Inter. A small switch changes to light and back; the choice is kept in the browser.

## Shell and menu
- [ ] Left menu: brand "SimpleVoice OBS", below it the current version.
- [ ] Group SIMPLEVOICE: Settings, Voices & Soundbites, Backup & restore.
- [ ] Group PLATFORMS AND ALERTS: Media manager, Rumble, YouTube, Twitch, Kick; each platform has a status dot. No "More" entry.
- [ ] Status card at the bottom of the menu.
- [ ] Light/dark switch, dark by default.

## Settings, Voices & Soundbites, Backup
- [ ] Settings: Pairing and Speech engine are tabs. Secret and pairing code: label, value below; Copy and New secret stay.
- [ ] Voices & Soundbites: its parts are tabs in a top row.
- [ ] Backup & restore stays one page. The "everything" zip is named "complete backup"; the others are named by section.

## Platform pages (Rumble, YouTube, Twitch, Kick)
- [ ] Tabs below the header (Connection, Alerts); the page always opens on the first tab. "New event style" is on the Alerts tab only. There is no "Test all alerts" (changed 6 Dec by the owner; the mockups still show it).
- [ ] Event rows: name and rule, "Style: X", "Alert: On" switch, Edit style, Test. Test sends the current, unsaved edit.
- [ ] "New event style" asks for the alert type and opens the editor for it; every type has its add button; existing styles show rename and edit.
- [ ] The OBS page card is last; the global address sits directly under the platform address.

## Media manager (changed 6 Dec by the owner, newer than the mockups)
- [ ] Per file: player on the left (video/audio: start, pause, stop, progress bar, volume; picture shown big, no player; double click = full screen, double click or ESC = back), details on the right, no wasted space.
- [ ] Under the platform tags ("Show:") a second row "Type:" with Video / Audio / Pictures; sort also by file type; the sort row is aligned.
- [ ] "Done" notices fade by themselves, have an X each and "Clear all".

## Alert editor (separate page)
- [ ] Breadcrumb; buttons Test alert, Discard, Save style (saves and stays), Back (to the Alerts tab; added 7 Dec).
- [ ] 16:9 stage on the left with Add media, Add text, Add sound; one row of four layer buttons Style / Media / Text / Sound with the contents in thin brackets, no "Layers" title (changed 7 Dec; the mockup shows a Layers card); the controls on the RIGHT in grouped cards.
- [ ] Media added from the manager does not autoplay.
- [ ] Controls column narrower, own scroll; %/px switch; symbol buttons with hover texts (centre H/V, Fit width/height, keep proportions chain, two padlocks; text: one row of four); Fit width/height keep the aspect ratio; keep proportions on by default; no scrolling-text option (removed 7 Dec).
- [ ] Autosave starts once a name is entered; there is an easy way back without a refresh.

## Extension (same look; the `extension/` folder of the VoiceStudio-SimpleVoice-OBS-Connector repository)
- [ ] Every numbered section is its own page in the left menu; sections with several parts have tabs in a top row.
- [ ] Dark by default with the light/dark switch; popup in the same theme; no "(beta)" on "Add a voice".
- [ ] Save sits at the bottom of every page except Pairing.

