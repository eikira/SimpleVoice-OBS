/*
 * Emoji overlay: the settings and the rules. Loaded by the background script, the settings page and the overlay page
 * (the relays hold a copy); also loadable in Node for the tests. Nothing here touches a page or the network.
 */
(function (root) {
  'use strict';

  var MOVES = [['float', 'Float up like bubbles'], ['rain', 'Rain down'], ['right', 'Fly left to right'], ['left', 'Fly right to left'], ['down', 'Fly top to bottom'], ['up', 'Fly bottom to top'],
    ['bounce', 'Bounce off the edges'], ['gravity', 'Drop and pile up'], ['gather', 'Gather on one side'], ['burst', 'Burst from a point'], ['fountain', 'Fountain'],
    ['swirl', 'Swirl'], ['orbit', 'Orbit'], ['zigzag', 'Zigzag'], ['drift', 'Drift at random'], ['pop', 'Pop in place']];
  var WHO = [['all', 'Everyone'], ['subs', 'Subscribers, VIPs, mods and owner'], ['mods', 'Mods and channel owner'], ['rants', 'Only who sent a rant or Super Chat']];
  var SIDES = [['bottom', 'Bottom'], ['top', 'Top'], ['left', 'Left'], ['right', 'Right'], ['bl', 'Bottom left corner'], ['br', 'Bottom right corner']];
  var REGIONS = [['all', 'The whole page'], ['left', 'Left half'], ['right', 'Right half'], ['top', 'Top half'], ['bottom', 'Bottom half']];
  var EDGES = [['bounce', 'Bounce off'], ['hide', 'Pass behind'], ['fade', 'Fade out']];

  var DEFAULTS = {
    platformEmotes: true, unicode: true, allow: '', block: '', who: 'all', command: '!burst', commandOn: true, commandSet: '🎉',
    move: 'float', side: 'bottom', point: 'bottom', speed: 100, life: 7, sizeMin: 48, sizeMax: 96, grow: false,
    spin: false, wobble: true, pulse: false, fade: true, opacity: 100, shadow: true, outline: 0, outlineColor: '#000000', glow: 0, glowColor: '#5cb3ff', trail: false,
    region: 'all', edge: 'bounce', masks: [], mask: '',
    maxScreen: 150, perMessage: 6, perViewer: 0, cooldown: 0,
    combo: true, comboCount: 6, comboSeconds: 4,
    onFollow: true, onSub: true, onRant: true, onGift: true, eventCount: 30, eventSet: '🎉✨',
    groups: [], own: [], preset: ''
  };
  var RANGES = { speed: [20, 400], life: [1, 60], sizeMin: [16, 320], sizeMax: [16, 320], opacity: [10, 100], outline: [0, 6], glow: [0, 40],
    maxScreen: [5, 300], perMessage: [1, 20], perViewer: [0, 100], cooldown: [0, 120], comboCount: [2, 30], comboSeconds: [1, 30], eventCount: [1, 120] };
  var PRESETS = {
    float: { name: 'Floating', s: { move: 'float', sizeMin: 48, sizeMax: 96, speed: 100, life: 7, spin: false, wobble: true } },
    confetti: { name: 'Confetti', s: { move: 'rain', sizeMin: 24, sizeMax: 48, speed: 160, life: 8, spin: true, wobble: true, perMessage: 12, commandSet: '🎊🎉✨' } },
    snow: { name: 'Snow', s: { move: 'rain', sizeMin: 20, sizeMax: 56, speed: 50, life: 20, spin: true, wobble: true, opacity: 90 } },
    balls: { name: 'Bouncing balls', s: { move: 'bounce', sizeMin: 56, sizeMax: 80, speed: 140, life: 12, spin: true, wobble: false } },
    pile: { name: 'Pile-up', s: { move: 'gravity', sizeMin: 48, sizeMax: 72, speed: 100, life: 30, spin: false, wobble: false } }
  };

  function choice(v, list, d) { return list.some(function (x) { return x[0] === v; }) ? v : d; }
  function num(v, k, d) { var n = parseFloat(v), r = RANGES[k]; return isFinite(n) ? Math.max(r[0], Math.min(r[1], n)) : d; }
  function str(v, max, d) { return typeof v === 'string' ? v.replace(/[\u0000-\u001f]/g, '').slice(0, max) : d; }
  function color(v, d) { return /^#[0-9a-fA-F]{6}$/.test(v) ? v : d; }
  function pct(v, d) { var n = parseFloat(v); return isFinite(n) ? Math.max(0, Math.min(100, Math.round(n * 10) / 10)) : d; }

  function cleanShapes(list) {
    return (Array.isArray(list) ? list : []).slice(0, 20).map(function (s) {
      s = s && typeof s === 'object' ? s : {};
      return { t: s.t === 'ellipse' ? 'ellipse' : 'rect', m: s.m === 'allow' ? 'allow' : 'block', x: pct(s.x, 0), y: pct(s.y, 0), w: pct(s.w, 20), h: pct(s.h, 20) };
    });
  }
  function cleanMasks(list) {
    var seen = {};
    return (Array.isArray(list) ? list : []).slice(0, 8).map(function (m, i) {
      m = m && typeof m === 'object' ? m : {};
      var name = str(m.name, 24, '').trim() || 'Mask ' + (i + 1);
      while (seen[name.toLowerCase()]) name += ' 2';
      seen[name.toLowerCase()] = true;
      return { name: name, shapes: cleanShapes(m.shapes) };
    });
  }
  // A group: chosen emotes behave their own way. What a group leaves empty follows the general settings.
  function cleanGroups(list) {
    return (Array.isArray(list) ? list : []).slice(0, 12).map(function (g, i) {
      g = g && typeof g === 'object' ? g : {};
      var out = { name: str(g.name, 24, '') || 'Group ' + (i + 1), emotes: str(g.emotes, 600, '') };
      if (g.move && choice(g.move, MOVES, '')) out.move = g.move;
      if (g.who && choice(g.who, WHO, '')) out.who = g.who;
      ['sizeMin', 'sizeMax', 'speed', 'life'].forEach(function (k) { if (g[k] !== '' && g[k] !== null && g[k] !== undefined && isFinite(parseFloat(g[k]))) out[k] = num(g[k], k, DEFAULTS[k]); });
      if (typeof g.spin === 'boolean') out.spin = g.spin;
      if (typeof g.glow === 'number') out.glow = num(g.glow, 'glow', 0);
      if (g.mask !== undefined && g.mask !== '') out.mask = str(g.mask, 24, '');
      return out;
    });
  }
  // own pictures: small files kept inside the look
  function cleanOwn(list) {
    var total = 0;
    return (Array.isArray(list) ? list : []).slice(0, 12).map(function (o) {
      o = o && typeof o === 'object' ? o : {};
      var data = typeof o.data === 'string' && /^data:image\/(png|gif|webp|jpeg);base64,[A-Za-z0-9+/=]+$/.test(o.data) ? o.data : '';
      total += data.length;
      return { name: str(o.name, 24, '').replace(/[^\p{L}\p{N}_-]/gu, ''), data: total > 360000 ? '' : data };
    }).filter(function (o) { return o.name && o.data; });
  }

  function sanitizeStyle(raw) {
    raw = raw && typeof raw === 'object' && !Array.isArray(raw) ? raw : {};
    var out = {};
    Object.keys(DEFAULTS).forEach(function (k) {
      var d = DEFAULTS[k], v = raw[k];
      if (typeof d === 'boolean') out[k] = typeof v === 'boolean' ? v : d;
      else if (typeof d === 'number') out[k] = num(v, k, d);
    });
    out.allow = str(raw.allow, 600, ''); out.block = str(raw.block, 600, '');
    out.command = str(raw.command, 20, DEFAULTS.command).trim(); out.commandSet = str(raw.commandSet, 80, DEFAULTS.commandSet); out.eventSet = str(raw.eventSet, 80, DEFAULTS.eventSet);
    out.who = choice(raw.who, WHO, 'all'); out.move = choice(raw.move, MOVES, 'float'); out.side = choice(raw.side, SIDES, 'bottom'); out.point = choice(raw.point, SIDES.concat([['center', '']]), 'bottom');
    out.region = choice(raw.region, REGIONS, 'all'); out.edge = choice(raw.edge, EDGES, 'bounce');
    out.outlineColor = color(raw.outlineColor, DEFAULTS.outlineColor); out.glowColor = color(raw.glowColor, DEFAULTS.glowColor);
    out.masks = cleanMasks(raw.masks); out.mask = str(raw.mask, 24, '');
    out.groups = cleanGroups(raw.groups); out.own = cleanOwn(raw.own);
    out.preset = PRESETS[raw.preset] ? raw.preset : '';
    return out;
  }
  function cleanSettings(v) {
    v = v && typeof v === 'object' ? v : {};
    var id = typeof v.id === 'string' && /^[A-Za-z0-9_-]{8,64}$/.test(v.id) ? v.id : '';
    return { on: v.on === true, id: id, global: v.global === true, s: sanitizeStyle(v.s) };
  }

  var EMOJI = /(?:\p{Regional_Indicator}{2}|[#*0-9]️?⃣|\p{Extended_Pictographic}(?:️|\p{Emoji_Modifier})?(?:‍\p{Extended_Pictographic}(?:️|\p{Emoji_Modifier})?)*)/gu;
  // the emojis of a text, in their order ("©" and "®" alone are letters here, not emojis)
  function emojisIn(text) { return (String(text || '').match(EMOJI) || []).filter(function (e) { return e !== '©' && e !== '®' && e !== '™'; }); }
  function words(list) { return String(list || '').split(/[\s,;]+/).filter(Boolean); }
  // does a list (emoji characters and emote names, with or without colons) hold this emote?
  function listed(list, emote) {
    var name = String(emote.n || '').toLowerCase().replace(/^:|:$/g, '').replace(/^r\+/, '');
    return words(list).some(function (w) {
      if (emote.c) return w === emote.c || emojisIn(w).indexOf(emote.c) !== -1;
      return name && w.toLowerCase().replace(/^:|:$/g, '').replace(/^r\+/, '') === name;
    });
  }
  function groupOf(style, emote) { return style.groups.filter(function (g) { return listed(g.emotes, emote); })[0] || null; }
  function whoMay(who, sender) {
    var roles = sender.roles || [];
    var has = function (r) { return roles.indexOf(r) !== -1; };
    if (who === 'mods') return has('moderator') || has('broadcaster');
    if (who === 'subs') return has('moderator') || has('broadcaster') || has('subscriber') || has('founder') || has('vip') || has('supporter');
    if (who === 'rants') return !!sender.ranted;
    return true;
  }
  // The emotes of one chat line that may be shown, each with the settings it moves by.
  function pickEmotes(style, sender, emotes) {
    var out = [];
    (emotes || []).forEach(function (e) {
      if (out.length >= style.perMessage) return;
      if (e.c ? !style.unicode : !style.platformEmotes) return;
      if (style.block && listed(style.block, e)) return;
      if (style.allow && !listed(style.allow, e)) return;
      var g = groupOf(style, e);
      if (!whoMay(g && g.who ? g.who : style.who, sender)) return;
      out.push({ emote: e, look: lookFor(style, g) });
    });
    return out;
  }
  function lookFor(style, group) {
    var look = Object.assign({}, style);
    if (group) ['move', 'sizeMin', 'sizeMax', 'speed', 'life', 'spin', 'glow', 'mask'].forEach(function (k) { if (group[k] !== undefined) look[k] = group[k]; });
    return look;
  }
  function shapesOf(style, name) {
    var m = style.masks.filter(function (x) { return x.name === name; })[0] || (name ? null : style.masks[0]);
    return m ? m.shapes : [];
  }
  function inShape(s, x, y) {
    if (s.t === 'ellipse') { var rx = s.w / 2, ry = s.h / 2; if (!rx || !ry) return false; var dx = (x - s.x - rx) / rx, dy = (y - s.y - ry) / ry; return dx * dx + dy * dy <= 1; }
    return x >= s.x && x <= s.x + s.w && y >= s.y && y <= s.y + s.h;
  }
  // may an emoji be at this place? x and y in percent of the page
  function allowedAt(region, shapes, x, y) {
    if (region === 'left' && x > 50 || region === 'right' && x < 50 || region === 'top' && y > 50 || region === 'bottom' && y < 50) return false;
    var allow = shapes.filter(function (s) { return s.m === 'allow'; });
    if (allow.length && !allow.some(function (s) { return inShape(s, x, y); })) return false;
    return !shapes.some(function (s) { return s.m === 'block' && inShape(s, x, y); });
  }

  var api = { MOVES: MOVES, WHO: WHO, SIDES: SIDES, REGIONS: REGIONS, EDGES: EDGES, DEFAULTS: DEFAULTS, RANGES: RANGES, PRESETS: PRESETS,
    sanitizeStyle: sanitizeStyle, cleanSettings: cleanSettings, emojisIn: emojisIn, listed: listed, groupOf: groupOf, whoMay: whoMay, pickEmotes: pickEmotes, lookFor: lookFor, shapesOf: shapesOf, allowedAt: allowedAt };
  root.VSEmoji = api;
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
})(typeof self !== 'undefined' ? self : globalThis);
