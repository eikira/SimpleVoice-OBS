/*
 * Chatmaker: the pure logic of the chat overlay (settings, presets, the line that travels through the relay, the
 * address). Loaded by the chat page (chat/chat.html), the settings page and the background script; also loadable in
 * Node for tests (module.exports at the bottom). No browser APIs are needed here.
 *
 * How a chat line reaches OBS: the chat page of a platform -> content script -> background.js -> relay POST /send?id=<chat id>
 * -> relay event "chat" (lib/link.js) -> chat/chat.html. The relay only forwards the fields text, voice, model,
 * user, platform, command and kind, and the text may be 2000 characters, so everything else (colour, avatar, badges,
 * emotes) is packed into the text as a small JSON object (packLine) and unpacked by the chat page (unpackLine).
 */
(function (root) {
  'use strict';

  var ELEMENTS = ['avatar', 'amount', 'badges', 'name', 'time', 'platform', 'text'];
  var ELEMENT_NAMES = { avatar: 'Avatar', amount: 'Amount', badges: 'Badges', name: 'Name', time: 'Time', platform: 'Platform', text: 'Message' };
  var MAX_TEXT = 1900; // the relay accepts 2000 characters

  function L() { return Array.prototype.map.call(arguments, function (x) { return Array.isArray(x) ? x : [x, x]; }); }

  /*
   * Every setting of the look. k = key, d = default, t = type (sel, range, tog, color, text, rows), tab = where the
   * settings page shows it, show(s) = only relevant when true (keeps the page short).
   */
  var FIELDS = [
    // ---- Look
    { k: 'theme', d: 'clean', t: 'sel', tab: 'look', label: 'Theme', o: [['clean', 'Clean cards'], ['glass', 'Frosted glass'], ['minimal', 'Minimal (text only)'], ['irc', 'IRC log'], ['terminal', 'Terminal'], ['neon', 'Neon'], ['bubble', 'Chat bubbles'], ['comic', 'Comic balloons'], ['sticky', 'Sticky notes'], ['rpg', 'RPG dialogue'], ['pixel', 'Pixel / 8-bit'], ['hud', 'Sci-fi HUD'], ['news', 'News lower-third'], ['vapor', 'Vaporwave'], ['receipt', 'Receipt']] },
    { k: 'fs', d: 28, t: 'range', tab: 'look', label: 'Text size', min: 10, max: 90, step: 1, unit: ' px' },
    { k: 'radius', d: -1, t: 'range', tab: 'look', label: 'Corner radius (-1 = theme)', min: -1, max: 60, step: 1 },
    { k: 'emote', d: 1.4, t: 'range', tab: 'look', label: 'Emote size', min: 0.8, max: 4, step: 0.1, unit: ' x' },
    { k: 'font', d: '', t: 'text', tab: 'look', label: 'Font (empty = theme)', ph: 'e.g. Impact, sans-serif' },
    { k: 'gfont', d: '', t: 'text', tab: 'look', label: 'Google font (needs internet in OBS)', ph: 'e.g. Press Start 2P' },
    { k: 'fg', d: '', t: 'color', tab: 'look', label: 'Text colour' },
    { k: 'bg', d: '', t: 'color', tab: 'look', label: 'Message background' },
    { k: 'bga', d: 0.75, t: 'range', tab: 'look', label: 'Background opacity', min: 0, max: 1, step: 0.05, show: function (s) { return !!s.bg; } },
    { k: 'accent', d: '', t: 'color', tab: 'look', label: 'Accent colour' },

    // ---- Lines: what is shown, in which order, and where it sits. Nothing about looks.
    { k: 'rows', d: 'amount/badges,name,text', t: 'rows', tab: 'lines' },
    { k: 'mdir', d: 'stack', t: 'sel', tab: 'lines', label: 'Lines go', o: [['stack', 'Top to bottom'], ['side', 'Side by side']] },
    { k: 'lgap', d: 2, t: 'range', tab: 'lines', label: 'Space between lines', min: 0, max: 40, step: 1, unit: ' px', show: function (s) { return s.mdir === 'stack'; } },
    { k: 'align', d: 'left', t: 'sel', tab: 'lines', group: 'Alignment', label: 'Chat: left, center or right (for lines you have not arranged)', o: L(['left', 'Left'], ['center', 'Center'], ['right', 'Right']) },
    { k: 'runOff', d: true, t: 'tog', tab: 'lines', group: 'Alignment', label: 'Fill the whole box (the oldest message runs off the edge)', show: function (s) { return s.layout === 'list' || s.layout === 'spotlight'; } },
    { k: 'av', d: 'off', t: 'sel', tab: 'lines', inRows: true, group: 'Avatar', label: 'Avatar', o: [['off', 'Not shown'], ['row', 'In the lines'], ['left', 'Left of the message'], ['right', 'Right of the message']] },
    { k: 'bmax', d: 3, t: 'range', tab: 'lines', group: 'Badges', label: 'Most badges per message', min: 1, max: 6, step: 1 },
    { k: 'bshow', d: '', t: 'text', tab: 'lines', group: 'Badges', label: 'Only these (empty = all)', ph: 'broadcaster, moderator, vip, subscriber' },

    // top / middle / bottom of every single item, against its line (an avatar beside the message: against the whole box)
    { k: 'v_avatar', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Avatar', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_amount', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Amount', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_badges', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Badges', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_name', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Name', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_platform', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Platform', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_time', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Time', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },
    { k: 'v_text', d: 'middle', t: 'sel', tab: 'lines', inRows: true, label: 'Message', o: L(['top', 'Top'], ['middle', 'Middle'], ['bottom', 'Bottom']) },

    // ---- Look: the parts of a message
    { k: 'avSize', d: 56, t: 'range', tab: 'look', group: 'Avatar', label: 'Avatar size (switch the avatar on under Lines)', min: 16, max: 400, step: 1, unit: ' px' },
    { k: 'avShape', d: 'circle', t: 'sel', tab: 'look', group: 'Avatar', label: 'Shape', o: L(['circle', 'Circle'], ['round', 'Rounded square'], ['square', 'Square']) },
    { k: 'avBorder', d: 0, t: 'range', tab: 'look', group: 'Avatar', label: 'Outline size', min: 0, max: 16, step: 1, unit: ' px' },
    { k: 'avLine', d: '', t: 'color', tab: 'look', group: 'Avatar', label: 'Outline colour' },
    { k: 'avMissing', d: 'initial', t: 'sel', tab: 'look', group: 'Avatar', label: 'When a viewer has no picture', o: [['initial', 'Circle with the first letter'], ['blank', 'Keep the space empty'], ['hide', 'Show nothing']] },
    { k: 'bstyle', d: 'pic', t: 'sel', tab: 'look', group: 'Badges', label: 'Badge style', o: [['pic', 'Pictures from the chat page'], ['icon', 'Drawn icons'], ['text', 'Text pills (MOD, SUB)'], ['letter', 'Round letters'], ['dot', 'Glowing dots']] },
    { k: 'bsize', d: 1, t: 'range', tab: 'look', group: 'Badges', label: 'Badge size', min: 0.5, max: 3, step: 0.1, unit: ' x' },
    { k: 'ts', d: 'clock', t: 'sel', tab: 'look', group: 'Time', label: 'Time shows', o: [['clock', 'Clock'], ['clocksec', 'Clock with seconds'], ['rel', 'Relative (12s, 3m)']] },
    { k: 'tsFmt', d: '24', t: 'sel', tab: 'look', group: 'Time', label: 'Clock', o: [['24', '24 hour'], ['12', '12 hour']], show: function (s) { return s.ts !== 'rel'; } },
    { k: 'nameColor', d: 'auto', t: 'sel', tab: 'look', group: 'Name', label: 'Colour comes from', o: [['auto', 'Theme, else the viewer\'s colour'], ['user', 'The viewer\'s colour'], ['role', 'By role'], ['fixed', 'One colour']] },
    { k: 'nameFixed', d: '#ffffff', t: 'color', tab: 'look', group: 'Name', label: 'The colour', show: function (s) { return s.nameColor === 'fixed'; }, noAuto: true },
    { k: 'fixContrast', d: true, t: 'tog', tab: 'look', group: 'Name', label: 'Lighten colours that are too dark' },
    { k: 'caps', d: false, t: 'tog', tab: 'look', group: 'Name', label: 'Uppercase names' },
    { k: 'sep', d: ':', t: 'text', tab: 'look', group: 'Name', label: 'After the name (when the message follows on the same line)' },

    // ---- Motion (where messages go, how they move, how long they stay)
    { k: 'layout', d: 'list', t: 'sel', tab: 'motion', label: 'Layout', o: [['list', 'List'], ['spotlight', 'Spotlight (newest big)'], ['grid', 'Grid'], ['stack', 'Card deck'], ['rain', 'Rain (falls through the screen)'], ['danmaku', 'Danmaku (flies across)'], ['ticker', 'Ticker (one scrolling line)'], ['bubbles', 'Floating bubbles']] },
    { k: 'flow', d: 'down', t: 'sel', tab: 'motion', label: 'New messages enter', o: [['down', 'At the top, older ones move down'], ['up', 'At the bottom, older ones move up']] },
    { k: 'cw', d: 0, t: 'range', tab: 'motion', label: 'Page width in pixels (0 = the size of the OBS source)', min: 0, max: 7680, step: 10, unit: ' px' },
    { k: 'ch', d: 0, t: 'range', tab: 'motion', label: 'Page height in pixels (0 = fills the height)', min: 0, max: 4320, step: 10, unit: ' px', show: function (s) { return s.cw > 0; } },
    { k: 'fill', d: false, t: 'tog', tab: 'motion', label: 'Messages fill the whole width (no gap at the side)' },
    { k: 'width', d: '', t: 'text', tab: 'motion', label: 'Width (px or %, empty = full)', ph: 'e.g. 600 or 40%' },
    { k: 'cols', d: 2, t: 'range', tab: 'motion', label: 'Grid columns', min: 1, max: 6, step: 1, show: function (s) { return s.layout === 'grid'; } },
    { k: 'maxMsgs', d: 0, t: 'range', tab: 'motion', label: 'Most messages on screen (0 = automatic)', min: 0, max: 60, step: 1 },
    { k: 'gap', d: 10, t: 'range', tab: 'motion', label: 'Space between messages', min: 0, max: 60, step: 1, unit: ' px' },
    { k: 'margin', d: 6, t: 'range', tab: 'motion', label: 'Margin at the edge', min: 0, max: 80, step: 1, unit: ' px' },
    { k: 'fall', d: 9, t: 'range', tab: 'motion', label: 'Seconds to fall', min: 3, max: 30, step: 1, unit: ' s', show: function (s) { return s.layout === 'rain'; } },
    { k: 'speed', d: 140, t: 'range', tab: 'motion', label: 'Speed', min: 40, max: 600, step: 10, unit: ' px/s', show: function (s) { return s.layout === 'danmaku' || s.layout === 'ticker'; } },
    { k: 'tickerPos', d: 'bottom', t: 'sel', tab: 'motion', label: 'Ticker at', o: L('bottom', 'top'), show: function (s) { return s.layout === 'ticker'; } },
    { k: 'animIn', d: 'slide', t: 'sel', tab: 'motion', group: 'Animation', label: 'Message enters', o: [['none', 'No animation'], ['fade', 'Fade'], ['slide', 'Slide in'], ['side', 'Slide from the side'], ['pop', 'Pop'], ['zoom', 'Zoom blur'], ['flip', 'Flip'], ['bounce', 'Bounce'], ['drop', 'Drop from far away'], ['blur', 'Blur focus'], ['glitch', 'Glitch'], ['swing', 'Swing'], ['unfold', 'Unfold'], ['wipe', 'Wipe'], ['flicker', 'Neon flicker'], ['type', 'Typewriter']] },
    { k: 'animOut', d: 'fade', t: 'sel', tab: 'motion', group: 'Animation', label: 'Message leaves', o: [['none', 'Instantly'], ['fade', 'Fade'], ['slide', 'Slide out'], ['shrink', 'Shrink'], ['dissolve', 'Dissolve'], ['fall', 'Fall off'], ['rise', 'Float up'], ['wipe', 'Wipe'], ['collapse', 'Collapse'], ['glitch', 'Glitch']] },
    { k: 'animMs', d: 500, t: 'range', tab: 'motion', group: 'Animation', label: 'Entering takes', min: 100, max: 2500, step: 50, unit: ' ms' },
    { k: 'flip', d: true, t: 'tog', tab: 'motion', group: 'Animation', label: 'Other messages glide to make room' },
    { k: 'moveMs', d: 350, t: 'range', tab: 'motion', group: 'Animation', label: 'Gliding takes', min: 0, max: 1500, step: 25, unit: ' ms', show: function (s) { return s.flip; } },
    { k: 'life', d: 0, t: 'range', tab: 'motion', group: 'How long', label: 'Remove after (0 = until pushed out)', min: 0, max: 180, step: 1, unit: ' s' },
    { k: 'outMs', d: 500, t: 'range', tab: 'motion', group: 'How long', label: 'Leaving takes', min: 0, max: 3000, step: 50, unit: ' ms' },
    { k: 'agefade', d: 0, t: 'range', tab: 'motion', group: 'How long', label: 'Older messages get fainter', min: 0, max: 0.3, step: 0.01 },

    // ---- Filters
    { k: 'hideCmd', d: true, t: 'tog', tab: 'filters', label: 'Hide !commands' },
    { k: 'ignore', d: 'nightbot,streamelements,streamlabs,moobot,fossabot,wizebot', t: 'text', tab: 'filters', label: 'Hide these names (bots): no message, no beep' },
    { k: 'block', d: '', t: 'text', tab: 'filters', label: 'Hide messages containing', ph: 'word1, word2' },
    { k: 'only', d: '', t: 'text', tab: 'filters', label: 'Only these roles (empty = everyone)', ph: 'mod, vip, sub, broadcaster' },
    { k: 'plat', d: '', t: 'text', tab: 'filters', label: 'Only these platforms (empty = all)', ph: 'twitch, youtube, rumble, kick' },
    { k: 'hl', d: '', t: 'text', tab: 'filters', label: 'Highlight messages containing', ph: 'giveaway, hello' },

    // ---- Sound (a beep for every line that is shown; lines hidden by the filters above are silent too)
    { k: 'snd', d: 'off', t: 'sel', tab: 'filters', group: 'Sound', label: 'Sound for a new message', o: [['off', 'Off'], ['soft', 'Soft beep'], ['beep', 'Beep'], ['custom', 'My own sound']] },
    { k: 'sndVol', d: 60, t: 'range', tab: 'filters', group: 'Sound', label: 'Volume', min: 0, max: 100, step: 5, unit: ' %', show: function (s) { return s.snd !== 'off'; } },
    { k: 'sndLoud', d: false, t: 'tog', tab: 'filters', group: 'Sound', label: 'Twice as loud', show: function (s) { return s.snd !== 'off'; } },
    { k: 'sndData', d: '', t: 'data', tab: 'filters', group: 'Sound', label: 'Your sound file', show: function (s) { return s.snd === 'custom'; } },

    // ---- Donations (rants, Super Chats, bits, gifts, subscriptions)
    { k: 'donOn', d: true, t: 'tog', tab: 'donations', label: 'Make donations stand out' },
    { k: 'donType', d: false, t: 'tog', tab: 'donations', label: 'Show the type name (Rant, Super Chat, Super Sticker)' },
    { k: 'donSubValue', d: 5, t: 'num', tab: 'donations', label: 'A subscription or gift without a price counts as (per piece)', min: 0, max: 1000, step: 1 },
    { k: 'donPos', d: 'top', t: 'sel', tab: 'donations', label: 'Pinned donations sit', o: L(['top', 'At the top'], ['bottom', 'At the bottom']) },
    { k: 'donMax', d: 3, t: 'range', tab: 'donations', label: 'Most pinned at once', min: 1, max: 6, step: 1 },
    { k: 'donSnd', d: 'off', t: 'sel', tab: 'donations', group: 'Donation sound', label: 'Extra sound for a donation (only you, if the OBS source is monitor only)', o: [['off', 'Off'], ['chime', 'Chime'], ['fanfare', 'Fanfare'], ['custom', 'My own sound']] },
    { k: 'donVol', d: 60, t: 'range', tab: 'donations', group: 'Donation sound', label: 'Volume', min: 0, max: 100, step: 5, unit: ' %', show: function (s) { return s.donSnd !== 'off'; } },
    { k: 'donSndData', d: '', t: 'data', tab: 'donations', group: 'Donation sound', label: 'Your sound file', show: function (s) { return s.donSnd === 'custom'; } }
  ];

  // ---- links: who may post one. Everything starting with http://, https:// or www. counts.
  FIELDS.push(
    { k: 'linkNone', d: false, t: 'tog', tab: 'look', group: 'Links', label: 'No links from anybody (they show as [Link])' },
    { k: 'linkMods', d: true, t: 'tog', tab: 'look', group: 'Links', label: 'Mods and the channel owner may post links', show: function (s) { return !s.linkNone; } },
    { k: 'linkAll', d: false, t: 'tog', tab: 'look', group: 'Links', label: 'Everyone may post links', show: function (s) { return !s.linkNone; } });

  // Four amount ranges. A donation uses the highest range whose "from" it reaches.
  var GLOWS = [['none', 'No glow'], ['soft', 'Soft glow'], ['strong', 'Strong glow'], ['pulse', 'Pulsing glow']];
  [[1, '#1f9d55', 'none', 30], [5, '#2f6fed', 'soft', 60], [10, '#e8740c', 'strong', 120], [20, '#d7263d', 'pulse', 300]].forEach(function (t, i) {
    var n = i + 1, g = 'Amount range ' + n;
    FIELDS.push(
      { k: 't' + n + 'From', d: t[0], t: 'num', tab: 'donations', group: g, label: 'From amount', min: 0, max: 10000, step: 1 },
      { k: 't' + n + 'Color', d: t[1], t: 'color', tab: 'donations', group: g, label: 'Box colour', noAuto: true },
      { k: 't' + n + 'Alpha', d: 90, t: 'range', tab: 'donations', group: g, label: 'Opacity', min: 10, max: 100, step: 5, unit: ' %' },
      { k: 't' + n + 'Glow', d: t[2], t: 'sel', tab: 'donations', group: g, label: 'Glow', o: GLOWS },
      { k: 't' + n + 'Stay', d: t[3], t: 'num', tab: 'donations', group: g, label: 'Stays pinned, seconds, then joins the chat (0 = not pinned)', min: 0, max: 3600, step: 5 },
      { k: 't' + n + 'Link', d: false, t: 'tog', tab: 'donations', group: g, label: 'May post links' });
  });

  // Manual styling of one part of a message. Empty / 0 = as the theme draws it.
  var PARTS = [['name', 'Name', '.e-name'], ['text', 'Message', '.e-text'], ['badges', 'Badges', '.e-badges'], ['time', 'Time', '.e-time'], ['don', 'Donation amount', '.don-amt']];
  PARTS.forEach(function (p) {
    var k = 'p_' + p[0], g = p[1];
    // the badges have "Badge size" already
    if (p[0] !== 'badges') FIELDS.push({ k: k + 'Size', d: 1, t: 'range', tab: 'look', group: g, label: 'Size', min: 0.5, max: 3, step: 0.05, unit: ' x' });
    FIELDS.push(
      { k: k + 'Font', d: '', t: 'text', tab: 'look', group: g, label: 'Font', ph: 'empty = theme' },
      { k: k + 'Weight', d: 'auto', t: 'sel', tab: 'look', group: g, label: 'Weight', o: L(['auto', 'Theme'], ['400', 'Normal'], ['700', 'Bold'], ['900', 'Extra bold']) },
      { k: k + 'Color', d: '', t: 'color', tab: 'look', group: g, label: p[0] === 'name' ? 'Colour override' : 'Colour' },
      { k: k + 'Line', d: 0, t: 'range', tab: 'look', group: g, label: 'Outline size', min: 0, max: 8, step: 0.5, unit: ' px' },
      { k: k + 'LineColor', d: '#000000', t: 'color', tab: 'look', group: g, label: 'Outline colour', noAuto: true });
  });
  // An outline that follows the letters: the same shadow all the way round. Works in old and new OBS browsers.
  function ring(w, color) {
    var out = [];
    for (var i = 0; i < 16; i++) {
      var x = Math.round(Math.cos(i * Math.PI / 8) * w * 100) / 100, y = Math.round(Math.sin(i * Math.PI / 8) * w * 100) / 100;
      out.push(x + 'px ' + y + 'px 0 ' + color);
    }
    return out.join(',');
  }
  // The CSS for the manual styling (values are already cleaned by sanitizeStyle).
  function partCss(s) {
    var out = '';
    PARTS.forEach(function (p) {
      var k = 'p_' + p[0], r = [], font = String(s[k + 'Font'] || '').replace(/[;{}<>\\]/g, ''), w = s[k + 'Line'], c = s[k + 'LineColor'];
      if (s[k + 'Size'] > 0 && s[k + 'Size'] !== 1) r.push('font-size:' + s[k + 'Size'] + 'em');
      if (font) r.push('font-family:' + font);
      if (s[k + 'Weight'] !== 'auto') r.push('font-weight:' + s[k + 'Weight']);
      if (s[k + 'Color']) r.push('color:' + s[k + 'Color'], '-webkit-text-fill-color:' + s[k + 'Color']);
      // badges are mostly pictures: their outline follows the shape of the picture
      if (w > 0) r.push(p[0] === 'badges' ? 'filter:' + [[w, 0], [-w, 0], [0, w], [0, -w]].map(function (d) { return 'drop-shadow(' + d[0] + 'px ' + d[1] + 'px 0 ' + c + ')'; }).join(' ') : 'text-shadow:' + ring(w, c));
      if (r.length) out += 'body .msg ' + p[2] + '{' + r.join(' !important;') + ' !important}';
    });
    return out;
  }
  // Nothing is shown longer than "Max characters per message" (6. Behavior). Parts are text or emotes; an emote counts as
  // long as its name. A cut message ends in "…", which is counted too.
  function cutParts(parts, max) {
    function textOf(p) { return typeof p === 'string' ? p : p && p.t === 't' ? p.v : String((p && p.a) || ' '); }
    var list = Array.isArray(parts) ? parts : [];
    if (!(max > 0) || list.reduce(function (n, p) { return n + Array.from(textOf(p)).length; }, 0) <= max) return list;
    var room = max - 1, out = [];
    for (var i = 0; i < list.length && room > 0; i++) {
      var p = list[i], c = Array.from(textOf(p)), isText = typeof p === 'string' || (p && p.t === 't');
      if (c.length <= room) { out.push(p); room -= c.length; continue; }
      if (isText) { var s = c.slice(0, room).join(''); out.push(typeof p === 'string' ? s : { t: 't', v: s }); }
      break;
    }
    var last = out[out.length - 1];
    if (typeof last === 'string') out[out.length - 1] = last.replace(/\s+$/, '') + '…';
    else if (last && last.t === 't') out[out.length - 1] = { t: 't', v: last.v.replace(/\s+$/, '') + '…' };
    else out.push(out.length && typeof out[0] !== 'string' && out[0].t ? { t: 't', v: '…' } : '…');
    return out;
  }

  var LINK_ALL_RE = /(?:https?:\/\/|www\.)\S+/gi;
  function hideLinks(text) { return String(text == null ? '' : text).replace(LINK_ALL_RE, '[Link]'); }
  // May this message show its links? "No links from anybody" beats everything else.
  function linksAllowed(s, m) {
    if (s.linkNone) return false;
    if (s.linkAll) return true;
    if (s.linkMods && (m.badges || []).some(function (b) { var t = typeof b === 'string' ? b : b && b.type; return t === 'broadcaster' || t === 'moderator'; })) return true;
    return !!(m.don && s['t' + tierOf(s, m.don).n + 'Link']);
  }

  // ---- amounts in words, for the donation voice: a voice reads "$19.99" badly
  var ONES = 'zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen'.split(' ');
  var TENS = ' x twenty thirty forty fifty sixty seventy eighty ninety'.split(' ').slice(1);
  function numberWords(n) {
    n = Math.floor(n);
    if (!(n >= 0) || n >= 1e12) return String(n);
    if (n < 20) return ONES[n];
    if (n < 100) return TENS[Math.floor(n / 10) - 1] + (n % 10 ? ' ' + ONES[n % 10] : '');
    if (n < 1000) return ONES[Math.floor(n / 100)] + ' hundred' + (n % 100 ? ' ' + numberWords(n % 100) : '');
    var units = [[1e9, 'billion'], [1e6, 'million'], [1e3, 'thousand']];
    for (var i = 0; i < units.length; i++) {
      var u = units[i][0];
      if (n >= u) return numberWords(n / u) + ' ' + units[i][1] + (n % u ? ' ' + numberWords(n % u) : '');
    }
  }
  // [one, many, one hundredth, many hundredths]
  var MONEY = {
    USD: ['dollar', 'dollars', 'cent', 'cents'], EUR: ['euro', 'euros', 'cent', 'cents'], GBP: ['pound', 'pounds', 'penny', 'pence'],
    CHF: ['franc', 'francs', 'centime', 'centimes'], JPY: ['yen', 'yen', 'sen', 'sen'], CNY: ['yuan', 'yuan', 'fen', 'fen'],
    INR: ['rupee', 'rupees', 'paisa', 'paise'], BRL: ['real', 'reais', 'centavo', 'centavos'], CAD: ['Canadian dollar', 'Canadian dollars', 'cent', 'cents'],
    AUD: ['Australian dollar', 'Australian dollars', 'cent', 'cents'], NZD: ['New Zealand dollar', 'New Zealand dollars', 'cent', 'cents'],
    HKD: ['Hong Kong dollar', 'Hong Kong dollars', 'cent', 'cents'], TWD: ['Taiwan dollar', 'Taiwan dollars', 'cent', 'cents'],
    MXN: ['Mexican peso', 'Mexican pesos', 'centavo', 'centavos'], KRW: ['won', 'won', 'jeon', 'jeon'], SEK: ['Swedish krona', 'Swedish kronor', 'öre', 'öre'],
    NOK: ['Norwegian krone', 'Norwegian kroner', 'øre', 'øre'], DKK: ['Danish krone', 'Danish kroner', 'øre', 'øre'], PLN: ['zloty', 'zlotys', 'grosz', 'groszy'],
    PHP: ['peso', 'pesos', 'centavo', 'centavos'], RUB: ['ruble', 'rubles', 'kopek', 'kopeks'], TRY: ['lira', 'lira', 'kurus', 'kurus']
  };
  // longest first: "CA$" before "$"
  var SIGNS = [['CA$', 'CAD'], ['C$', 'CAD'], ['AU$', 'AUD'], ['A$', 'AUD'], ['NZ$', 'NZD'], ['HK$', 'HKD'], ['NT$', 'TWD'], ['MX$', 'MXN'], ['US$', 'USD'], ['R$', 'BRL'],
    ['$', 'USD'], ['€', 'EUR'], ['£', 'GBP'], ['¥', 'JPY'], ['₹', 'INR'], ['₩', 'KRW'], ['₱', 'PHP'], ['₽', 'RUB'], ['₺', 'TRY']];
  // "19.99" -> "nineteen point nine nine"; a last group of one or two digits is the decimal part, the rest are thousands
  function splitNumber(text) {
    var m = /^(.*?)(?:[.,](\d{1,2}))?$/.exec(String(text));
    return { whole: parseInt(m[1].replace(/\D/g, '') || '0', 10), part: m[2] ? parseInt((m[2] + '0').slice(0, 2), 10) : 0 };
  }
  function moneyWords(text) {
    var t = String(text || '').trim(), num = /\d(?:[\d.,'\u00a0 ]*\d)?/.exec(t);
    if (!num) return t;
    var rest = (t.slice(0, num.index) + ' ' + t.slice(num.index + num[0].length)).trim(), code = '';
    for (var i = 0; i < SIGNS.length && !code; i++) if (rest.indexOf(SIGNS[i][0]) !== -1) code = SIGNS[i][1];
    if (!code) { var c = /\b[A-Z]{3}\b/.exec(rest); code = c ? c[0] : ''; }
    var n = splitNumber(num[0].replace(/['\u00a0 ]/g, '')), names = MONEY[code];
    if (!names) return numberWords(n.whole) + (n.part ? ' point ' + numberWords(n.part) : '') + (rest ? ' ' + rest : '');
    var out = numberWords(n.whole) + ' ' + names[n.whole === 1 ? 0 : 1];
    if (!n.part) return out;
    var small = numberWords(n.part) + ' ' + names[n.part === 1 ? 2 : 3];
    return n.whole ? out + ' and ' + small : small;
  }
  // donLabel as it is said: the amount and any other number in words
  function donSpoken(d, platform) {
    var label = donLabel(d, platform);
    if ((d.kind === 'rant' || d.kind === 'superchat' || d.kind === 'sticker') && d.text) label = label.split(d.text).join(moneyWords(d.text));
    return label.replace(/\d+/g, function (x) { return numberWords(+x); });
  }

  // The amount range of a donation: 1 to 4, or 1 when it is below all of them.
  function tierOf(s, don) {
    var value = don.amount > 0 ? don.amount : s.donSubValue * Math.max(1, don.count || 1), best = 1, from = -1;
    for (var n = 1; n <= 4; n++) if (value >= s['t' + n + 'From'] && s['t' + n + 'From'] >= from) { best = n; from = s['t' + n + 'From']; }
    return { n: best, color: s['t' + best + 'Color'], alpha: s['t' + best + 'Alpha'], glow: s['t' + best + 'Glow'], stay: s['t' + best + 'Stay'] };
  }
  var BYKEY = {};
  FIELDS.forEach(function (f) { BYKEY[f.k] = f; });

  function defaults() { var s = {}; FIELDS.forEach(function (f) { s[f.k] = f.d; }); return s; }

  // ---- the arrangement of one message: lines, each with a left, a center and a right section ----
  // A line is written "left|center|right" ("amount||time"); a line without | has not been arranged: it sits where the
  // chat's alignment says. ("name,time@c", the older form, is read as that whole line in one section.)
  var SECTIONS = ['l', 'c', 'r'];
  function parseRows(str) {
    function items(part) { return (part || '').split(',').map(function (x) { return x.trim(); }).filter(function (x) { return ELEMENTS.indexOf(x) !== -1; }); }
    var out = [];
    String(str || '').split('/').forEach(function (ln) {
      var m = /^(.*?)(?:@([lcr]))?$/.exec(ln.trim()), r = { auto: false, l: [], c: [], r: [] };
      if (m[1].indexOf('|') !== -1) { var p = m[1].split('|'); SECTIONS.forEach(function (k, i) { r[k] = items(p[i]); }); }
      else if (m[2]) r[m[2]] = items(m[1]);
      else { r.auto = true; r.l = items(m[1]); }   // an unarranged line keeps its items in l
      if (r.l.length + r.c.length + r.r.length) out.push(r);
    });
    return out;
  }
  function rowItems(r) { return r.l.concat(r.c, r.r); }
  function rowsToString(rows) {
    return rows.filter(function (r) { return rowItems(r).length; }).map(function (r) {
      return r.auto ? rowItems(r).join(',') : SECTIONS.map(function (k) { return r[k].join(','); }).join('|');
    }).join('/');
  }
  // Each element at most once, the message and the amount (drawn on donations only) always there, the avatar in the lines only when av is "row".
  function cleanRows(str, av) {
    var seen = {}, rows = parseRows(str);
    function once(e) { if (seen[e] || (e === 'avatar' && av !== 'row')) return false; seen[e] = true; return true; }
    function alone(e) { return { auto: true, l: [e], c: [], r: [] }; }
    rows.forEach(function (r) { SECTIONS.forEach(function (k) { r[k] = r[k].filter(once); }); });
    rows = rows.filter(function (r) { return rowItems(r).length; });
    if (!seen.text) rows.push(alone('text'));
    if (!seen.amount) rows.unshift(alone('amount'));
    if (av === 'row' && !seen.avatar) rows.unshift(alone('avatar'));
    return rowsToString(rows);
  }

  function isHex6(v) { return typeof v === 'string' && /^#[0-9a-fA-F]{6}$/.test(v); }
  function round2(n) { return Math.round(n * 100) / 100; }

  // Anything (saved settings, an imported file, an address) -> a clean style object. Unknown keys are dropped.
  function sanitizeStyle(raw) {
    raw = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {};
    var s = {};
    FIELDS.forEach(function (f) {
      var v = raw[f.k];
      if (f.t === 'sel') s[f.k] = f.o.some(function (o) { return o[0] === v; }) ? v : f.d;
      else if (f.t === 'range') { var n = typeof v === 'number' ? v : parseFloat(v); s[f.k] = isFinite(n) ? round2(Math.max(f.min, Math.min(f.max, n))) : f.d; }
      else if (f.t === 'num') { var q = typeof v === 'number' ? v : parseFloat(v); s[f.k] = isFinite(q) ? round2(Math.max(f.min, Math.min(f.max, q))) : f.d; }
      else if (f.t === 'tog') s[f.k] = typeof v === 'boolean' ? v : f.d;
      else if (f.t === 'color') s[f.k] = isHex6(v) ? v.toLowerCase() : (f.noAuto ? f.d : '');
      else if (f.t === 'text') s[f.k] = typeof v === 'string' ? v.replace(/[\u0000-\u001f]/g, '').trim().slice(0, 300) : f.d;
      else if (f.t === 'rows') s[f.k] = typeof v === 'string' ? v.slice(0, 200) : f.d;
      else if (f.t === 'data') s[f.k] = typeof v === 'string' && v.length <= 9000 && /^data:audio\/wav;base64,[A-Za-z0-9+\/]+={0,2}$/.test(v) ? v : '';
    });
    if (raw.av === 'free') s.av = 'left';
    // the badges have one size setting
    if (typeof raw.p_badgesSize === 'number') s.bsize = round2(Math.max(0.5, Math.min(3, s.bsize * raw.p_badgesSize)));
    s.rows = cleanRows(s.rows, s.av);
    return s;
  }

  // ---- the chat setting in the extension's config ----
  var PLATFORMS = ['twitch', 'youtube', 'rumble', 'kick'];
  var MAX_MINE = 20;
  // Sound stays as it is when a look is chosen, unless the preset was saved with its sound.
  var SOUND_KEYS = ['snd', 'sndVol', 'sndLoud', 'sndData', 'donSnd', 'donVol', 'donSndData'];

  function randomChatId() {
    var chars = 'abcdefghijklmnopqrstuvwxyz0123456789', out = 'chat', a = new Uint8Array(20), c = root.crypto || (typeof globalThis !== 'undefined' ? globalThis.crypto : null);
    if (c && c.getRandomValues) c.getRandomValues(a); else for (var i = 0; i < a.length; i++) a[i] = Math.floor(Math.random() * 256);
    for (var j = 0; j < a.length; j++) out += chars[a[j] % chars.length];
    return out;
  }
  // the key of the Chat controls address (22 letters and digits); the relay checks it
  function randomControlKey() {
    var chars = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789', out = '', a = new Uint8Array(22), c = root.crypto || (typeof globalThis !== 'undefined' ? globalThis.crypto : null);
    if (c && c.getRandomValues) c.getRandomValues(a); else for (var i = 0; i < a.length; i++) a[i] = Math.floor(Math.random() * 256);
    for (var j = 0; j < a.length; j++) out += chars[a[j] % chars.length];
    return out;
  }
  function validControlKey(v) { return typeof v === 'string' && /^[A-Za-z0-9]{16,40}$/.test(v); }
  function validChatId(v) { return typeof v === 'string' && /^[A-Za-z0-9_-]{8,64}$/.test(v); }

  function sanitizeChat(raw) {
    raw = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {};
    var plats = {};
    PLATFORMS.forEach(function (p) { plats[p] = !(raw.plats && typeof raw.plats === 'object' && raw.plats[p] === false); });
    return {
      on: typeof raw.on === 'boolean' ? raw.on : false,
      id: validChatId(raw.id) ? raw.id : '',
      ck: validControlKey(raw.ck) ? raw.ck : '',
      global: raw.global === true,   // also show the chat on the global OBS address
      plats: plats,
      preset: typeof raw.preset === 'string' && /^[a-z0-9-]{1,40}$/.test(raw.preset) ? raw.preset : 'classic',
      s: sanitizeStyle(raw.s),
      mine: cleanMine(raw.mine),
      removeDeleted: raw.removeDeleted !== false,
      dv: cleanVoice(raw.dv),
      cr: cleanCreditsSettings(raw.cr),
      em: emojiRules() ? emojiRules().cleanSettings(raw.em) : raw.em
    };
  }
  // lib/emoji.js, where it is loaded (the background, the settings pages and the tests)
  function emojiRules() { return root.VSEmoji || (typeof require === 'function' ? require('./emoji.js') : null); }
  function cleanVoice(v) {
    v = v && typeof v === 'object' ? v : {};
    var vol = parseFloat(v.vol);
    return { on: v.on === true, voice: typeof v.voice === 'string' ? v.voice.slice(0, 200) : '', voiceName: typeof v.voiceName === 'string' ? v.voiceName.slice(0, 200) : '',
      vol: isFinite(vol) ? round2(Math.max(0.1, Math.min(1.5, vol))) : 1, order: v.order === 'before' ? 'before' : 'after' };
  }
  function cleanMine(list) {
    var seen = {};
    return (Array.isArray(list) ? list : []).filter(function (p) {
      if (!p || typeof p !== 'object' || !/^my-[a-z0-9]{4,30}$/.test(p.id) || seen[p.id]) return false;
      return (seen[p.id] = true);
    }).slice(0, MAX_MINE).map(function (p) {
      return { id: p.id, name: String(p.name || '').replace(/[\u0000-\u001f]/g, '').trim().slice(0, 40) || 'My preset', sound: p.sound === true, s: styleDiff(p.s) };
    });
  }
  // Saves the look as an own preset. The same name (any case) replaces the one that is there.
  function saveMine(chat, name, style, withSound) {
    name = String(name || '').trim().slice(0, 40);
    if (!name) return { ok: false, error: 'Give the preset a name.' };
    var at = -1;
    chat.mine.forEach(function (p, i) { if (p.name.toLowerCase() === name.toLowerCase()) at = i; });
    if (at < 0 && chat.mine.length >= MAX_MINE) return { ok: false, error: 'There are already ' + MAX_MINE + ' own presets. Delete one first.' };
    var diff = styleDiff(style);
    if (!withSound) SOUND_KEYS.forEach(function (k) { delete diff[k]; });
    var id = at < 0 ? 'my-' + randomChatId().slice(4, 16) : chat.mine[at].id;
    var entry = { id: id, name: name, sound: !!withSound, s: diff };
    if (at < 0) chat.mine.push(entry); else chat.mine[at] = entry;
    return { ok: true, id: id, replaced: at >= 0 };
  }
  // The look after choosing a preset (built-in or own). Filters stay; for built-ins also fonts, donation settings and
  // the sound stays unless an own preset was saved with its sound.
  function applyPresetTo(current, chat, id) {
    var mine = (chat && chat.mine || []).filter(function (p) { return p.id === id; })[0];
    var base = mine ? mine.s : presetStyle(id);
    if (!base) return null;
    var out = Object.assign(defaults(), base);
    FIELDS.forEach(function (f) {
      // who may post links is moderation, not looks: no preset changes it
      var keep = /^(link|t\dLink$)/.test(f.k) ? true : SOUND_KEYS.indexOf(f.k) !== -1 ? !(mine && mine.sound)
        : f.tab === 'filters' || (!mine && (f.tab === 'donations' || f.k === 'font' || f.k === 'gfont'));
      if (keep) out[f.k] = current[f.k];
    });
    return sanitizeStyle(out);
  }

  // ---- the credits roll ----
  var CREDITS_GROUPS = [['rants', 'Rants', 'hRants', 'showRants'], ['gifts', 'Gifted subs', 'hGifts', 'showGifts'], ['subs', 'New subscribers', 'hSubs', 'showSubs'], ['follows', 'New followers', 'hFollows', 'showFollows'], ['chat', 'In the chat', 'hChat', 'showChat']];
  var CREDITS_DEFAULTS = {
    title: 'Thanks for being here', closing: 'Thanks for watching!', font: '', size: 40, headSize: 56, color: '#ffffff', headColor: '#5cb3ff', titleColor: '#5cb3ff', closingColor: '#5cb3ff',
    titleFont: '', headFont: '', nameFont: '', amountFont: '', closingFont: '', loops: 3, time: '',
    bg: '#000000', bgOpacity: 0, align: 'center', columns: 3, speed: 90, outline: 2,
    showRants: true, showGifts: true, showSubs: true, showFollows: true, showChat: true, showAmounts: true,
    hRants: 'Rants', hGifts: 'Gifted subs', hSubs: 'New subscribers', hFollows: 'New followers', hChat: 'In the chat',
    exclude: 'nightbot,streamelements,streamlabs,moobot,fossabot,wizebot'
  };
  var CREDITS_RANGES = { size: [14, 120], headSize: [16, 160], bgOpacity: [0, 100], columns: [1, 4], speed: [20, 400], outline: [0, 8], loops: [1, 20] };
  function sanitizeCredits(raw) {
    raw = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {};
    var out = {};
    Object.keys(CREDITS_DEFAULTS).forEach(function (k) {
      var d = CREDITS_DEFAULTS[k], v = raw[k];
      if (typeof d === 'boolean') out[k] = typeof v === 'boolean' ? v : d;
      else if (typeof d === 'number') { var n = parseFloat(v), r = CREDITS_RANGES[k]; out[k] = isFinite(n) ? Math.max(r[0], Math.min(r[1], n)) : d; }
      else if (/olor$|^bg$/.test(k)) out[k] = /^#[0-9a-fA-F]{6}$/.test(v) ? v : d;
      else if (k === 'align') out[k] = v === 'left' || v === 'right' ? v : 'center';
      else if (/[Ff]ont$/.test(k)) out[k] = typeof v === 'string' && /^[A-Za-z0-9 _-]{0,60}$/.test(v) ? v : d;
      else if (k === 'time') out[k] = typeof v === 'string' && /^[0-9:]{0,8}$/.test(v) ? v : d;
      else out[k] = typeof v === 'string' ? v.replace(/[\u0000-\u001f]/g, '').slice(0, k === 'exclude' ? 600 : 80) : d;
    });
    return out;
  }
  // "hh:mm:ss" (or mm:ss, or seconds) as seconds; 0 when there is no usable time
  function timeSeconds(text) {
    var m = /^(?:(\d{1,2}):)?(?:(\d{1,2}):)?(\d{1,2})$/.exec(String(text || '').trim());
    if (!m) return 0;
    var parts = String(text).trim().split(':').map(Number);
    return parts.reduce(function (sum, x) { return sum * 60 + x; }, 0);
  }
  // made-up names for the preview and the test roll
  var CREDITS_DEMO = [
    { name: 'QuietPanda', rant: 50, chat: true }, { name: 'NeonFox', rant: 5, chat: true }, { name: 'IronOwl', gifts: 10, chat: true }, { name: 'PixelCat', gifts: 2 },
    { name: 'SaltyMoose', sub: true, chat: true }, { name: 'CoffeeAddict', sub: true }, { name: 'NightWizard', follow: true }, { name: 'TurboMouse', follow: true, chat: true },
    { name: 'DragonPotato', chat: true }, { name: 'GlitchQueen', chat: true }, { name: 'SirReadsALot', chat: true }, { name: 'BananaBread', chat: true },
    { name: 'CaptainSnack', chat: true }, { name: 'MidnightRider', chat: true }, { name: 'ZeroCool', chat: true }, { name: 'LunaBee', chat: true }
  ];
  function cleanCreditsSettings(v) {
    v = v && typeof v === 'object' ? v : {};
    var h = parseInt(v.hours, 10);
    return { on: v.on === true, id: validChatId(v.id) ? v.id : '', hours: h >= 1 && h <= 24 ? h : 6, s: sanitizeCredits(v.s) };
  }
  // The list as the page shows it: rants and gifts biggest first, the others in the order people appeared.
  function creditGroups(s, people) {
    var skip = {};
    String(s.exclude || '').split(/[,;\n]+/).forEach(function (n) { n = n.trim().replace(/^@/, '').toLowerCase(); if (n) skip[n] = true; });
    var list = (Array.isArray(people) ? people : []).filter(function (p) { return p && p.name && !skip[String(p.name).toLowerCase()]; });
    var pick = {
      rants: list.filter(function (p) { return p.rant > 0; }).sort(function (a, b) { return b.rant - a.rant; }),
      gifts: list.filter(function (p) { return p.gifts > 0; }).sort(function (a, b) { return b.gifts - a.gifts; }),
      subs: list.filter(function (p) { return p.sub; }),
      follows: list.filter(function (p) { return p.follow; }),
      chat: list.filter(function (p) { return p.chat; })
    };
    return CREDITS_GROUPS.filter(function (g) { return s[g[3]] && pick[g[0]].length; }).map(function (g) {
      return { key: g[0], head: s[g[2]] || g[1], list: pick[g[0]].map(function (p) {
        var note = '';
        if (s.showAmounts && g[0] === 'rants') note = '$' + (Math.round(p.rant * 100) / 100);
        if (s.showAmounts && g[0] === 'gifts') note = '×' + p.gifts;
        return { name: String(p.name), note: note };
      }) };
    });
  }
  function creditsUrl(chat, relayUrl) { return String(relayUrl || '').replace(/\/+$/, '') + '/credits/credits.html?id=' + encodeURIComponent((chat.cr && chat.cr.id) || ''); }

  // ---- the address of the chat overlay ----
  // the page that pins, unpins and deletes messages (the relay shows it on its own computer only)
  function controlUrl(chat, relayUrl) { return String(relayUrl || '').replace(/\/+$/, '') + '/chat/control.html?id=' + encodeURIComponent(chat.id) + '&k=' + encodeURIComponent(chat.ck || ''); }
  function b64urlEncode(text) {
    var bytes = new TextEncoder().encode(text), bin = '';
    for (var i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
    return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  function b64urlDecode(str) {
    var b = String(str || '').replace(/-/g, '+').replace(/_/g, '/'); while (b.length % 4) b += '=';
    var bin = atob(b), bytes = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new TextDecoder().decode(bytes);
  }
  // Only what differs from the defaults goes into the address, so it stays short.
  function encodeStyle(s) {
    var d = defaults(), diff = {};
    s = sanitizeStyle(s);
    Object.keys(d).forEach(function (k) { if (JSON.stringify(s[k]) !== JSON.stringify(d[k])) diff[k] = s[k]; });
    return Object.keys(diff).length ? b64urlEncode(JSON.stringify(diff)) : '';
  }
  function decodeStyle(str) {
    try { return sanitizeStyle(JSON.parse(b64urlDecode(str))); } catch (e) { return sanitizeStyle({}); }
  }
  // The relay shows the chat page itself. Each address is one room (an ID): all platforms together, or one platform.
  // The global address is the relay's own overlay address (its ID is config.overlayId); the chat appears there too when chat.global is on.
  function roomId(chat, which) {
    chat = sanitizeChat(chat);
    return !which || which === 'all' ? chat.id : chat.id + '-' + which;
  }
  function chatUrl(chat, relayUrl, which) {
    var id = roomId(chat, which);
    return String(relayUrl || '').replace(/\/+$/, '') + '/chat/chat.html?id=' + encodeURIComponent(id);
  }
  // What the relay keeps as the look of the chat: only what differs from the defaults.
  function styleDiff(s) {
    var d = defaults(), diff = {};
    s = sanitizeStyle(s);
    Object.keys(d).forEach(function (k) { if (JSON.stringify(s[k]) !== JSON.stringify(d[k])) diff[k] = s[k]; });
    return diff;
  }

  // ---- one chat line through the relay ----
  var BADGE_WORDS = [
    ['broadcaster', /broadcaster|channel.?owner|\bowner\b|streamer|\badmin\b|\bhost\b/], ['staff', /\bstaff\b/], ['moderator', /moderator|\bmod\b/], ['vip', /\bvip\b/],
    ['founder', /founder/], ['subscriber', /subscriber|\bsub\b|member|locals|tier/], ['premium', /prime|premium/], ['partner', /partner|verified/],
    ['turbo', /turbo/], ['bits', /\bbits?\b|cheer/], ['supporter', /supporter|whale/]
  ];
  var BADGE_TYPES = ['broadcaster', 'staff', 'moderator', 'vip', 'founder', 'subscriber', 'premium', 'partner', 'turbo', 'bits', 'supporter', 'other'];
  function badgeType(label, src) {
    var t = (String(label || '') + ' ' + String(src || '').split('/').pop()).toLowerCase();
    for (var i = 0; i < BADGE_WORDS.length; i++) if (BADGE_WORDS[i][1].test(t)) return BADGE_WORDS[i][0];
    return 'other';
  }

  // Emote pictures are written short when the address is a known pattern, the chat page writes them out again.
  function shortEmote(url) {
    var m;
    if ((m = /^https:\/\/static-cdn\.jtvnw\.net\/emoticons\/v2\/([\w-]+)\//.exec(url))) return 'tw:' + m[1];
    if ((m = /^https:\/\/cdn\.7tv\.app\/emote\/(\w+)\//.exec(url))) return '7:' + m[1];
    if ((m = /^https:\/\/cdn\.betterttv\.net\/emote\/(\w+)\//.exec(url))) return 'bt:' + m[1];
    return url;
  }
  function longEmote(ref) {
    var m;
    if ((m = /^tw:([\w-]+)$/.exec(ref))) return 'https://static-cdn.jtvnw.net/emoticons/v2/' + m[1] + '/default/dark/2.0';
    if ((m = /^7:(\w+)$/.exec(ref))) return 'https://cdn.7tv.app/emote/' + m[1] + '/2x.webp';
    if ((m = /^bt:(\w+)$/.exec(ref))) return 'https://cdn.betterttv.net/emote/' + m[1] + '/2x.webp';
    return /^https?:\/\//i.test(ref) ? ref : '';
  }
  function safeUrl(u, max) { u = String(u || ''); return /^https:\/\//i.test(u) && u.length <= (max || 220) ? u : ''; }

  /*
   * raw = what the content script saw: { text, rich: { c, a, p: [string | {u, a}], b: [{l, u}] }, id }.
   * Returns the text to put into the relay message (a JSON string, at most MAX_TEXT characters).
   */
  function packLine(raw) {
    raw = raw || {}; var r = raw.rich || {};
    var o = { v: 1 };
    if (isHex6('#' + String(r.c || '').replace('#', ''))) o.c = String(r.c).replace('#', '').toLowerCase();
    var av = safeUrl(r.a, 260); if (av) o.a = av;
    o.b = (Array.isArray(r.b) ? r.b : []).slice(0, 5).map(function (b) { return [badgeType(b && b.l, b && b.u), safeUrl(b && b.u, 200)]; });
    var budget = 600, parts = [];
    (Array.isArray(r.p) && r.p.length ? r.p : [String(raw.text || '')]).forEach(function (p) {
      if (budget <= 0) return;
      if (typeof p === 'string') { var t = p.replace(/\s+/g, ' '); if (!t) return; if (t.length > budget) t = t.slice(0, budget); budget -= t.length; parts.push(t); }
      else if (p && p.u) { var u = safeUrl(p.u, 200); var alt = String(p.a || '').slice(0, 30); if (u) { parts.push([shortEmote(u), alt]); budget -= 8; } else if (alt) { parts.push(alt); budget -= alt.length; } }
    });
    o.p = parts;
    var don = cleanDon(raw.don);
    if (don) o.d = [don.kind, don.amount, don.text, don.count];
    if (raw.lid || raw.id) o.i = String(raw.lid || raw.id).slice(0, 40);
    var s = JSON.stringify(o);
    if (s.length > MAX_TEXT) { o.b = o.b.map(function (b) { return [b[0], '']; }); s = JSON.stringify(o); }
    if (s.length > MAX_TEXT) { delete o.a; s = JSON.stringify(o); }
    while (s.length > MAX_TEXT && o.p.length > 1) { o.p.pop(); s = JSON.stringify(o); }
    if (s.length > MAX_TEXT) { o.p = [String(o.p[0] && typeof o.p[0] === 'string' ? o.p[0] : '').slice(0, 300)]; s = JSON.stringify(o); }
    return s;
  }

  // The chat page: the relay's event { text, user, platform, ts, ... } -> a line to draw, or null.
  function unpackLine(ev) {
    if (!ev || typeof ev.text !== 'string') return null;
    var o; try { o = JSON.parse(ev.text); } catch (e) { return null; }
    if (!o || o.v !== 1) return null;
    if (o.xa) return { ctl: 'clear' };
    if (Array.isArray(o.x)) return { ctl: 'delete', ids: o.x.slice(0, 50).map(String) };
    if (typeof o.pin === 'string') return { ctl: 'pin', id: o.pin.slice(0, 40) };
    if (typeof o.unpin === 'string') return { ctl: 'unpin', id: o.unpin.slice(0, 40) };
    var parts = [];
    (Array.isArray(o.p) ? o.p : []).slice(0, 80).forEach(function (p) {
      if (typeof p === 'string') parts.push({ t: 't', v: p });
      else if (Array.isArray(p)) { var u = longEmote(String(p[0] || '')); parts.push(u ? { t: 'e', u: u, a: String(p[1] || '') } : { t: 't', v: String(p[1] || '') }); }
    });
    var badges = (Array.isArray(o.b) ? o.b : []).slice(0, 6).map(function (b) {
      return { type: BADGE_TYPES.indexOf(b && b[0]) !== -1 ? b[0] : 'other', url: safeUrl(b && b[1], 200) };
    });
    return {
      user: String(ev.user || 'someone').slice(0, 60), platform: String(ev.platform || '').toLowerCase().slice(0, 20),
      color: o.c && /^[0-9a-f]{6}$/i.test(o.c) ? '#' + o.c : '', avatar: safeUrl(o.a, 260), badges: badges, parts: parts,
      don: Array.isArray(o.d) ? cleanDon({ kind: o.d[0], amount: o.d[1], text: o.d[2], count: o.d[3] }) : null,
      id: String(o.i || ''), ts: typeof ev.ts === 'number' ? ev.ts : Date.now()
    };
  }

  // ---- donations ----
  var DON_KINDS = ['rant', 'superchat', 'sticker', 'bits', 'sub', 'gifted', 'raid'];
  function cleanDon(d) {
    if (!d || DON_KINDS.indexOf(d.kind) === -1) return null;
    var a = parseFloat(d.amount), n = parseInt(d.count, 10);
    return { kind: d.kind, amount: isFinite(a) && a > 0 ? round2(Math.min(a, 1e6)) : 0, text: String(d.text || '').slice(0, 24), count: isFinite(n) && n > 0 ? Math.min(n, 10000) : 0 };
  }
  // What happened, in the words of the platform. Used by the donation voice and for donations without money.
  function donLabel(d, platform) {
    var n = d.count > 1 ? d.count : 1, yt = platform === 'youtube';
    if (d.kind === 'gifted') return 'gifted ' + n + ' ' + (yt ? 'membership' : 'subscription') + (n > 1 ? 's' : '');
    // YouTube: a paid membership; a milestone brings its own words ("Member for 6 months")
    if (d.kind === 'sub') return yt ? d.text || 'new member' : 'subscribed';
    if (d.kind === 'raid') return 'raided the stream';
    if (d.kind === 'bits') return 'cheered ' + d.text;
    return 'donated' + (d.text ? ' ' + d.text : '');
  }
  var TYPE_NAMES = { rant: 'Rant', superchat: 'Super Chat', sticker: 'Super Sticker' };
  // The "Amount" item of a donation: "for $5", with the type name in front when that is switched on ("Rant for $5").
  function donTitle(d, platform, showType) {
    var type = TYPE_NAMES[d.kind];
    if (!type) return donLabel(d, platform);
    if (!d.text) return showType ? type : 'donated';
    return (showType ? type + ' ' : '') + 'for ' + d.text;
  }
  // "$5.00", "5,00 EUR", "CA$1,000" -> the number. 0 when there is none.
  function amountOf(text) {
    var m = /\d[\d.,\s]*/.exec(String(text || ''));
    if (!m) return 0;
    var t = m[0].replace(/\s/g, '').replace(/[.,]$/, '');
    var dec = /[.,](\d{1,2})$/.exec(t);
    var whole = (dec ? t.slice(0, -dec[0].length) : t).replace(/[.,]/g, '');
    return parseFloat(whole + (dec ? '.' + dec[1] : '')) || 0;
  }

  // Made-up chat for the preview and the test buttons: other names, platforms, ranks and lengths every time.
  var T_FIRST = ['Pixel', 'Night', 'Coffee', 'Turbo', 'Quiet', 'Glitch', 'Luna', 'Iron', 'Salty', 'Cosmic', 'Old', 'xX_Dragon', 'The', 'Mc', 'Captain', 'Sir'];
  var T_LAST = ['Panda', 'Owl', 'Addict', 'Tim', 'Mouse', 'Queen', 'Wolf', 'Potato', 'Viking', 'Gamer', '42', '_Xx', 'Wizard', 'Badger', 'Fox', 'OfTheNorthernLightsForever'];
  var T_TEXT = ['hi', 'GG', 'pog', 'wait what', 'that was INSANE', 'hello everyone :Kappa:', 'LUL LUL LUL :LUL:', 'first time here, loving the vibe <3', 'can we get a GG in chat?', 'did you see that?! :Kreygasm:',
    'how long have you been streaming today?', 'I have been waiting all week for this stream :4Head:', 'mods are asleep, post emotes :Kappa: :Kappa: :Kappa:',
    'a much longer message to see how wrapping behaves when somebody decides to write a small essay in the chat box during the stream, with a second sentence, and a third one that keeps going until the card is really tall',
    'this one is meant to be two lines long on a normal width, so you can see where it breaks',
    'three lines or so: I joined late, what did I miss? somebody please catch me up, because the last thing I saw was the intro screen and now everyone is losing their minds about something',
    'a really long one for testing: first of all thank you for the stream, I have been watching for a while and never wrote anything before. Second, the setup you showed last week worked for me on the first try. Third, could you go over the settings again at the end? I think a lot of people here would like to see it one more time, and I would happily wait for it. Keep doing what you are doing, it is great company in the evening. :Kappa:',
    'short and sweet', 'W', '?????????', 'numbers 1234567890 and symbols !?&%$ (brackets) [square] {curly}', 'ÄÖÜ äöü ß éèê ñ 日本語 한글 🎉🔥💜',
    'Supercalifragilisticexpialidocioussupercalifragilisticexpialidocious', 'https://example.com/a/very/long/link/that/does/not/have/any/spaces/at/all'];
  var T_BADGES = [[], [], [], ['subscriber'], ['moderator'], ['vip'], ['broadcaster'], ['supporter'], ['staff'], ['partner'], ['premium'], ['founder'],
    ['moderator', 'subscriber'], ['supporter', 'subscriber'], ['founder', 'subscriber'], ['premium', 'turbo'], ['partner', 'vip'], ['subscriber', 'bits'],
    ['broadcaster', 'partner'], ['broadcaster', 'supporter', 'premium'], ['moderator', 'vip', 'subscriber'], ['moderator', 'supporter', 'bits'],
    ['vip', 'founder', 'turbo'], ['staff', 'moderator'], ['subscriber', 'premium', 'bits', 'supporter'], ['moderator', 'founder', 'subscriber', 'partner', 'turbo', 'bits']];
  var T_COLOR = ['#FF69B4', '#1E90FF', '#FF4500', '#9ACD32', '#DAA520', '#3a1c8f', '#00CED1', '#8A2BE2', '#7f7f7f', ''];
  var T_EMOTE = { Kappa: 25, LUL: 425618, Kreygasm: 41, '4Head': 354 };
  var T_AMOUNTS = [1, 1.5, 2, 3, 4.99, 5, 7, 8.5, 9.99, 10, 12, 15, 19.99, 20, 25, 33, 50, 75, 100, 250];
  var T_MONEY = { twitch: 'bits', youtube: 'superchat', rumble: 'rant' };
  var T_OTHER = { twitch: ['sub', 'gifted', 'raid'], youtube: ['sub', 'gifted'], rumble: ['sub', 'gifted'], kick: ['sub', 'gifted'] };
  // Mostly money (about 9 of 10); Kick has none. Subscriptions, gifts and raids now and then.
  function randomDon(platform, r) {
    var a = T_AMOUNTS[Math.floor(r() * T_AMOUNTS.length)], money = T_MONEY[platform] && r() < 0.9;
    var kinds = T_OTHER[platform] || ['sub'], kind = money ? T_MONEY[platform] : kinds[Math.floor(r() * kinds.length)];
    if (kind === 'rant' || kind === 'superchat') return { kind: kind, amount: a, text: '$' + (a % 1 ? a.toFixed(2) : a), count: 0 };
    if (kind === 'bits') return { kind: kind, amount: a, text: Math.round(a * 100) + ' bits', count: 0 };
    return { kind: kind, amount: 0, text: '', count: kind === 'gifted' ? [1, 5, 10, 25][Math.floor(r() * 4)] : 0 };
  }
  // opts: { donation: true = always one, false = never; platform; random = Math.random }
  function randomLine(opts) {
    opts = opts || {};
    var r = opts.random || Math.random, pick = function (list) { return list[Math.floor(r() * list.length)]; };
    var wantDon = opts.donation === true || (opts.donation !== false && r() < 0.18);
    // donations come mostly from Rumble, and never from Kick unless it is asked for
    var platform = opts.platform || pick(wantDon ? ['rumble', 'rumble', 'rumble', 'youtube', 'twitch'] : PLATFORMS), text = pick(T_TEXT), parts = [];
    var don = wantDon ? randomDon(platform, r) : null;
    if (don && (don.kind === 'sub' || don.kind === 'gifted' || don.kind === 'raid') && r() < 0.6) text = '';
    text.split(/(:\w+:)/).forEach(function (s) {
      var k = /^:(\w+):$/.exec(s);
      if (k && T_EMOTE[k[1]]) parts.push({ t: 'e', a: k[1], u: 'https://static-cdn.jtvnw.net/emoticons/v2/' + T_EMOTE[k[1]] + '/default/dark/2.0' }); else if (s) parts.push({ t: 't', v: s });
    });
    var name = pick(T_FIRST) + pick(T_LAST) + (r() < 0.3 ? String(Math.floor(r() * 1000)) : '');
    return { user: name.slice(0, 60), platform: platform, color: pick(T_COLOR), badges: pick(T_BADGES).map(function (t) { return { type: t, url: '' }; }), parts: parts, don: don };
  }

  // ---- presets: a name, a sentence and the settings that differ from the defaults ----
  var P = function (id, name, desc, s) { return { id: id, name: name, desc: desc, s: s }; };
  var PRESETS = [
    P('classic', 'Classic top-down', 'Newest message drops in at the top and pushes the rest down.', { theme: 'clean', flow: 'down', animIn: 'slide', agefade: 0.06 }),
    P('two-lines', 'Name above text', 'Badges and name on the first line, the message on its own line, with the time.', { rows: 'badges,name,time/text', theme: 'clean', animIn: 'slide' }),
    P('avatar-left', 'Avatar on the left', 'A round picture beside two lines: name above, message below.', { av: 'left', avSize: 64, rows: 'badges,name,time/text', theme: 'clean', animIn: 'slide' }),
    P('own-lines', 'Everything on its own line', 'Avatar, badges, name, time and message each on a separate centred line.', { av: 'row', rows: '|avatar|/|badges|/|name|/|time|/|text|', align: 'center', theme: 'glass', avSize: 72, animIn: 'zoom', width: '60%' }),
    P('talk-cards', 'Talk-show cards', 'Tiles in a grid: avatar on top, name, message.', { av: 'row', rows: '|avatar|/|name|/|text|', layout: 'grid', cols: 3, theme: 'clean', avSize: 64, animIn: 'pop', maxMsgs: 6, fs: 24 }),
    P('platform-tag', 'Platform tag', 'A small TW / YT / RB / KK tag in front, for chat from several sites.', { rows: 'platform,badges,name,text', theme: 'minimal', bstyle: 'icon', animIn: 'fade' }),
    P('terminal', 'Hacker terminal', 'Green phosphor, the text types itself, new lines at the bottom.', { theme: 'terminal', flow: 'up', animIn: 'type', rows: 'time,badges,name,text', ts: 'clocksec', bstyle: 'text', animOut: 'glitch', life: 25 }),
    P('neon', 'Neon night', 'Alternating pink and cyan glow tubes that flicker on.', { theme: 'neon', animIn: 'flicker', animMs: 900, rows: 'name,badges,text', bstyle: 'dot' }),
    P('hud', 'Sci-fi HUD', 'Targeting brackets, glitch in, small caps.', { theme: 'hud', animIn: 'glitch', bstyle: 'text', rows: 'time/badges,name/text', animOut: 'glitch' }),
    P('bubbles-phone', 'Phone bubbles', 'Messaging-app bubbles, coloured by role, with the avatar beside them.', { theme: 'bubble', flow: 'up', animIn: 'pop', av: 'left', avSize: 48, rows: 'name/text', width: '75%' }),
    P('comic', 'Comic balloons', 'Speech balloons with a thick outline, two columns.', { theme: 'comic', layout: 'grid', cols: 2, animIn: 'pop', rows: 'name/text', maxMsgs: 6, life: 30, gap: 22 }),
    P('sticky', 'Sticky-note wall', 'Tilted notes dropped from the top onto a wall.', { theme: 'sticky', layout: 'grid', cols: 3, animIn: 'drop', rows: 'name/text', maxMsgs: 9, fs: 24 }),
    P('rpg', 'RPG dialogue box', 'The newest line is big and types out like a cutscene; older ones fade.', { theme: 'rpg', layout: 'spotlight', animIn: 'type', agefade: 0.2, maxMsgs: 4, rows: 'name/text', av: 'left', avSize: 72, avShape: 'square' }),
    P('rain', 'Chat rain', 'Messages fall through the whole screen in free columns.', { theme: 'glass', layout: 'rain', fall: 11, fs: 26, rows: 'name,text' }),
    P('danmaku', 'Danmaku', 'Comments fly across the video from right to left.', { theme: 'minimal', layout: 'danmaku', speed: 170, fs: 30, rows: 'text' }),
    P('ticker', 'News ticker', 'One scrolling line along the bottom edge.', { theme: 'news', layout: 'ticker', speed: 110, rows: 'name,text', bg: '#111111', bga: 0.9 }),
    P('news-side', 'News lower-third', 'A red name tag with the message beside it.', { theme: 'news', mdir: 'side', rows: 'badges,name,time/text', animIn: 'side', width: '80%' }),
    P('deck', 'Card deck', 'The newest card on top, older ones peek out behind it.', { theme: 'clean', layout: 'stack', animIn: 'slide', width: '620', maxMsgs: 6, rows: 'name/text' }),
    P('floating', 'Floating bubbles', 'Messages appear at random spots and drift away.', { theme: 'vapor', layout: 'bubbles', life: 9, animIn: 'pop', fs: 24, rows: 'name/text' }),
    P('receipt', 'Receipt printer', 'Thermal-paper slips that unfold downward.', { theme: 'receipt', animIn: 'unfold', animMs: 700, rows: 'time/name/text', ts: 'clocksec', width: '520' }),
    P('pixel', 'Pixel quest', 'Chunky 8-bit boxes, bouncing in, two columns.', { theme: 'pixel', layout: 'grid', cols: 2, animIn: 'bounce', bstyle: 'letter', fs: 22, maxMsgs: 8, rows: 'badges,name/text' }),
    P('whisper', 'Whisper glass', 'Frosted glass, one big line, older lines fade to nothing.', { theme: 'glass', layout: 'spotlight', animIn: 'blur', animOut: 'dissolve', agefade: 0.22, maxMsgs: 5, rows: 'name,text' }),
    P('subtitles', 'Cinema subtitles', 'Only the latest line, centred at the bottom like captions.', { theme: 'minimal', layout: 'spotlight', flow: 'up', align: 'center', maxMsgs: 1, fs: 40, rows: 'text', animIn: 'fade', life: 8 }),
    P('irc', 'IRC log', 'Plain monospace lines with the time, no decoration.', { theme: 'irc', flow: 'up', animIn: 'none', animOut: 'none', rows: 'time,badges,name,text', bstyle: 'text', gap: 2, fs: 22 }),
    P('compact', 'Compact side log', 'Small text for a narrow bar on the side of the scene.', { theme: 'minimal', flow: 'up', animIn: 'fade', rows: 'name,text', fs: 20, gap: 4, width: '420', agefade: 0.05 }),
    P('vapor', 'Vaporwave', 'Pink-to-cyan slabs with a hard shadow, sliding in from the side.', { theme: 'vapor', animIn: 'side', rows: 'name,badges/text', ts: 'rel' }),
    P('team-only', 'Mods and subs only', 'Only people you trust, with role-coloured names.', { theme: 'clean', only: 'mod,sub,vip,broadcaster', nameColor: 'role', rows: 'badges,name,text', animIn: 'slide' }),
    P('sidebar', 'Vertical sidebar', 'Narrow column for a tall scene, avatar on top of each message.', { theme: 'bubble', flow: 'up', animIn: 'pop', fs: 30, av: 'row', rows: 'avatar/name/text', avSize: 56, width: '100%' }),
    P('bold', 'Big and bold', 'Large uppercase names and big text, for a stream watched from far away.', { theme: 'clean', fs: 40, caps: true, rows: 'name/text', animIn: 'pop', gap: 14 }),
    P('amber', 'Amber CRT', 'An old amber monitor: orange text that types itself, new lines at the bottom.', { theme: 'terminal', flow: 'up', animIn: 'type', fg: '#ffb000', accent: '#ffb000', bstyle: 'text', rows: 'time,badges,name,text', ts: 'clocksec', life: 30 }),
    P('blueprint', 'Blueprint', 'Pale lines on blueprint blue, wiping in, with small technical type.', { theme: 'hud', animIn: 'wipe', fg: '#cfe8ff', accent: '#4da3ff', bg: '#0b2a4a', bga: 0.85, font: 'Consolas, monospace', bstyle: 'text', rows: 'time/badges,name/text', fs: 24 }),
    P('matrix', 'Matrix terminal', 'Bright green on black, typed out, glitching away after a while.', { theme: 'terminal', flow: 'up', animIn: 'type', animOut: 'glitch', fg: '#00ff66', accent: '#00ff66', bg: '#000000', bga: 0.6, bstyle: 'text', rows: 'badges,name,text', life: 20 }),
    P('glass-cards', 'Glass cards', 'Frosted cards in two columns, avatar on top.', { theme: 'glass', layout: 'grid', cols: 2, av: 'row', rows: '|avatar|/|name|/|text|', avSize: 56, animIn: 'blur', maxMsgs: 6, fs: 24 }),
    P('polaroid', 'Polaroid wall', 'Square photos with a white frame and the message under them, swinging in.', { theme: 'sticky', layout: 'grid', cols: 3, av: 'row', avShape: 'square', avBorder: 6, avLine: '#ffffff', avSize: 90, rows: '|avatar|/|name|/|text|', animIn: 'swing', maxMsgs: 6, fs: 22 }),
    P('speech-tags', 'Speech tags', 'Round avatar and a bubble, sliding in from the side, newest at the bottom.', { theme: 'bubble', flow: 'up', av: 'left', avShape: 'round', avSize: 44, rows: 'name/text', animIn: 'side', width: '70%', fs: 24 }),
    P('drift', 'Slow drift', 'Soft glass bubbles that appear anywhere, fade in slowly and stay a long time.', { theme: 'glass', layout: 'bubbles', life: 14, animIn: 'fade', animMs: 1200, fs: 22, rows: 'name/text' }),
    P('danmaku-fast', 'Fast danmaku', 'Short, fast comments racing across the video.', { theme: 'minimal', layout: 'danmaku', speed: 320, fs: 26, rows: 'text' }),
    P('matrix-rain', 'Matrix rain', 'Green letters falling through the screen.', { theme: 'terminal', layout: 'rain', fall: 8, fs: 22, fg: '#00ff66', accent: '#00ff66', rows: 'text' }),
    P('amount-right', 'Amount on the right', 'Name and message on the left, the donation amount in the right corner.', { theme: 'clean', rows: 'badges,name||amount/text', animIn: 'zoom', maxMsgs: 6 }),
    P('mod-board', 'Mod announcements', 'Only mods and the channel owner, big, one or two at a time.', { theme: 'news', layout: 'spotlight', only: 'mod,broadcaster', rows: 'badges,name/text', animIn: 'side', maxMsgs: 2, life: 20 }),
    P('breaking', 'Breaking-news banner', 'A red banner along the top edge with the chat scrolling through it.', { theme: 'news', layout: 'ticker', tickerPos: 'top', speed: 130, rows: 'name,text', bg: '#b00020', bga: 0.92 }),
    P('karaoke', 'Karaoke', 'Big centred line in yellow; the line before it fades.', { theme: 'minimal', layout: 'spotlight', flow: 'up', align: 'center', fs: 52, accent: '#ffe066', fg: '#ffe066', rows: 'name/text', animIn: 'blur', maxMsgs: 2, agefade: 0.2 }),
    P('corner', 'Corner box', 'A small frosted box for a corner of the scene.', { theme: 'glass', flow: 'up', width: '380', fs: 22, maxMsgs: 5, margin: 24, rows: 'name,text', animIn: 'fade' }),
    P('strip', 'Narrow strip', 'Very narrow and small, for the edge of the scene.', { theme: 'minimal', flow: 'up', width: '260', fs: 18, gap: 3, rows: 'name/text', animIn: 'fade' }),
    P('outline', 'Text with outline', 'No boxes: white text with a dark outline that reads on any video.', { theme: 'minimal', fs: 30, fg: '#ffffff', rows: 'name,text', animIn: 'fade', p_nameLine: 3, p_textLine: 3 }),
    P('second-monitor', 'Second monitor', 'Dense lines with time, platform and badges, to watch the chat yourself.', { theme: 'clean', flow: 'up', animIn: 'none', animOut: 'none', rows: 'time,platform,badges,name,text', ts: 'clocksec', fs: 22, gap: 4 }),
    P('ghost', 'Ghost fade', 'Plain text that dissolves after a few seconds.', { theme: 'minimal', life: 12, animOut: 'dissolve', outMs: 1200, agefade: 0.12, rows: 'name,text', animIn: 'fade' }),
    P('quiet', 'Quiet minimal', 'Platform tag, name and message in one calm line, relative time.', { theme: 'minimal', bstyle: 'icon', rows: 'platform,name,text||time', ts: 'rel', fs: 26, animIn: 'fade' })
  ];
  // The groups the Presets tab shows, in this order. Every preset is in exactly one group.
  var PRESET_GROUPS = [
    ['classic', 'Classic lists', ['classic', 'two-lines', 'avatar-left', 'platform-tag', 'team-only', 'sidebar', 'compact', 'bold']],
    ['retro', 'Retro and tech', ['terminal', 'irc', 'neon', 'hud', 'pixel', 'receipt', 'rpg', 'amber', 'blueprint', 'matrix']],
    ['cards', 'Cards and bubbles', ['talk-cards', 'deck', 'bubbles-phone', 'comic', 'sticky', 'glass-cards', 'polaroid', 'speech-tags']],
    ['moving', 'Moving chat', ['rain', 'danmaku', 'ticker', 'floating', 'drift', 'danmaku-fast', 'matrix-rain']],
    ['broadcast', 'Broadcast and focus', ['news-side', 'subtitles', 'whisper', 'own-lines', 'vapor', 'amount-right', 'mod-board', 'breaking', 'karaoke']],
    ['corner', 'Corner and minimal', ['corner', 'strip', 'outline', 'second-monitor', 'ghost', 'quiet']]
  ];
  // the list follows the groups
  PRESETS = [].concat.apply([], PRESET_GROUPS.map(function (g) { return g[2].map(function (id) { return PRESETS.filter(function (p) { return p.id === id; })[0]; }); }));
  function presetStyle(id) {
    for (var i = 0; i < PRESETS.length; i++) if (PRESETS[i].id === id) return sanitizeStyle(Object.assign({}, PRESETS[i].s));
    return null;
  }

  var api = {
    ELEMENTS: ELEMENTS, ELEMENT_NAMES: ELEMENT_NAMES, FIELDS: FIELDS, MAX_TEXT: MAX_TEXT, PRESETS: PRESETS, PRESET_GROUPS: PRESET_GROUPS, PLATFORMS: PLATFORMS,
    sanitizeCredits: sanitizeCredits, creditGroups: creditGroups, timeSeconds: timeSeconds, CREDITS_DEMO: CREDITS_DEMO, creditsUrl: creditsUrl, CREDITS_GROUPS: CREDITS_GROUPS, outline: ring, hideLinks: hideLinks, linksAllowed: linksAllowed, defaults: defaults, sanitizeStyle: sanitizeStyle, sanitizeChat: sanitizeChat, parseRows: parseRows, rowsToString: rowsToString, cleanRows: cleanRows, rowItems: rowItems, SECTIONS: SECTIONS,
    randomChatId: randomChatId, validChatId: validChatId, encodeStyle: encodeStyle, decodeStyle: decodeStyle, chatUrl: chatUrl, controlUrl: controlUrl, randomControlKey: randomControlKey, validControlKey: validControlKey, roomId: roomId, styleDiff: styleDiff, badgeType: badgeType, packLine: packLine, unpackLine: unpackLine, presetStyle: presetStyle,
    MAX_MINE: MAX_MINE, saveMine: saveMine, applyPresetTo: applyPresetTo, partCss: partCss, tierOf: tierOf, cleanDon: cleanDon, donLabel: donLabel, donSpoken: donSpoken, moneyWords: moneyWords, cutParts: cutParts, donTitle: donTitle, amountOf: amountOf, randomLine: randomLine
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else root.VSChat = api;
})(typeof self !== 'undefined' ? self : this);
