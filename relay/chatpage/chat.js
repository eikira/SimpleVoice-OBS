/*
 * Chat overlay page. Draws chat lines that arrive from the relay (event stream /events?id=<chat id>), or demo chat.
 * Address: chat.html?relay=<relay>&id=<chat id>&c=<style>   (c holds only what differs from the defaults)
 * Extra: &demo=1 shows made-up chat, &debug=1 shows the connection state. The settings page embeds this page as the
 * live preview and sends it { type: 'style', s } while you change things. Everything a viewer wrote is put on the
 * page with textContent, never as HTML.
 */
(function () {
  'use strict';
  var V = window.VSChat;
  var Q = new URLSearchParams(location.search);
  var stage = document.getElementById('stage'), box = document.getElementById('list'), bar = document.getElementById('bar'), dbg = document.getElementById('dbg');
  var body = document.body;
  var AUTO_MAX = { list: 8, spotlight: 5, grid: 8, stack: 6, rain: 14, danmaku: 40, ticker: 30, bubbles: 8 };
  var CFG = null, ENGINE = null, MAXN = 8, ROWS = [];
  var lanes = [], pending = [], recentX = [];

  function setv(k, v) { body.style.setProperty(k, v); }
  function list(x) { return String(x || '').toLowerCase().split(/[,\s]+/).filter(Boolean); }
  function hexRgba(hex, a) {
    var n = parseInt(String(hex).replace('#', '').slice(0, 6), 16);
    return 'rgba(' + (n >> 16) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')';
  }

  /* ------------------------------------------------------------------ badges */
  var SVG = {
    broadcaster: '<circle cx="12" cy="12" r="4.2"/><circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="2.6"/>',
    moderator: '<path d="M12 2l8 3v6c0 5-3.5 9-8 11-4.5-2-8-6-8-11V5l8-3z"/>',
    vip: '<path d="M6 3h12l4 6-10 12L2 9l4-6z"/>',
    subscriber: '<path d="M12 2l3 7 7 .6-5.3 4.7L18.2 22 12 18.3 5.8 22l1.5-7.7L2 9.6 9 9l3-7z"/>',
    founder: '<path d="M5 2h14v8l-7 4-7-4V2zm3 14l-2 6 6-3 6 3-2-6-4 2-4-2z"/>',
    premium: '<path d="M3 7l4.5 4L12 4l4.5 7L21 7l-2 12H5L3 7z"/>',
    turbo: '<path d="M13 2L4 14h6l-1 8 9-12h-6l1-8z"/>',
    partner: '<path d="M12 2a10 10 0 100 20 10 10 0 000-20zm-1.5 14.5L6 12l1.6-1.6 2.9 2.9 5.9-5.9L18 9l-7.5 7.5z"/>',
    bits: '<path d="M12 2l9 8-9 12L3 10l9-8z"/>',
    supporter: '<path d="M12 21s-8-5.2-8-11a4.5 4.5 0 018-2.8A4.5 4.5 0 0120 10c0 5.8-8 11-8 11z"/>',
    staff: '<path d="M12 2l2 3 3.5-.5.5 3.5 3 2-3 2-.5 3.5-3.5-.5-2 3-2-3-3.5.5-.5-3.5-3-2 3-2 .5-3.5L10 5l2-3z"/>',
    other: '<circle cx="12" cy="12" r="8"/>'
  };
  var BADGES = {
    broadcaster: ['Broadcaster', 'HOST', '#e91916'], staff: ['Staff', 'STAFF', '#6b6b7a'], moderator: ['Moderator', 'MOD', '#00ad03'], vip: ['VIP', 'VIP', '#e005b9'],
    founder: ['Founder', 'FOUNDER', '#f08a00'], subscriber: ['Subscriber', 'SUB', '#8f4dff'], premium: ['Prime', 'PRIME', '#00a5ff'], partner: ['Verified', 'VERIFIED', '#9146ff'],
    turbo: ['Turbo', 'TURBO', '#6441a5'], bits: ['Bits', 'BITS', '#19b6c9'], supporter: ['Supporter', 'FAN', '#e0a800'], other: ['Badge', 'BADGE', '#777']
  };
  var BORDER = ['broadcaster', 'staff', 'moderator', 'vip', 'founder', 'subscriber', 'supporter', 'premium', 'partner', 'turbo', 'bits', 'other'];
  var ROLE_COL = { broadcaster: '#ff4d4d', moderator: '#3ddc5a', vip: '#ff4fd8', subscriber: '#b389ff', none: '#cfd3dc' };
  var PLAT = { twitch: ['TW', '#9146ff'], youtube: ['YT', '#e00000'], rumble: ['RB', '#4a8f12'], kick: ['KK', '#2bb90f'] };

  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }

  function badgeEl(b) {
    var d = BADGES[b.type] || BADGES.other, style = CFG.bstyle, e;
    if (style === 'pic' && b.url) {
      e = el('img', 'b b-pic'); e.alt = d[0]; e.title = d[0]; e.referrerPolicy = 'no-referrer'; e.src = b.url;
      e.onerror = function () { var r = drawnBadge(b.type, 'icon'); if (e.parentNode) e.replaceWith(r); };
      return e;
    }
    return drawnBadge(b.type, style === 'pic' ? 'icon' : style);
  }
  function drawnBadge(type, style) {
    var d = BADGES[type] || BADGES.other, e = el('i', 'b b-' + style); e.title = d[0]; e.style.setProperty('--bc', d[2]);
    if (style === 'icon') e.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true">' + (SVG[type] || SVG.other) + '</svg>';
    else if (style === 'text') e.textContent = d[1];
    else if (style === 'letter') e.textContent = d[1][0];
    return e;
  }
  function rolesOf(badges) {
    var t = badges.map(function (b) { return b.type; });
    var r = { broadcaster: t.indexOf('broadcaster') !== -1, moderator: t.indexOf('moderator') !== -1, vip: t.indexOf('vip') !== -1, subscriber: t.indexOf('subscriber') !== -1 || t.indexOf('founder') !== -1 };
    r.top = r.broadcaster ? 'broadcaster' : r.moderator ? 'moderator' : r.vip ? 'vip' : r.subscriber ? 'subscriber' : 'none';
    return r;
  }

  /* ------------------------------------------------------------------ helpers */
  var PALETTE = ['#ff6b6b', '#ffa94d', '#ffd43b', '#69db7c', '#38d9a9', '#4dabf7', '#9775fa', '#f783ac', '#e599f7', '#74c0fc'];
  function hash(s) { var h = 0; for (var i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0; return Math.abs(h); }
  function readable(c) {
    var m = /^#?([0-9a-f]{6})$/i.exec(c || ''); if (!m) return c;
    var v = [0, 2, 4].map(function (i) { return parseInt(m[1].substr(i, 2), 16); });
    var lum = (0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]) / 255, mix = Math.min(0.8, Math.max(0, (0.42 - lum) * 1.9));
    if (!mix) return '#' + m[1];
    return 'rgb(' + v.map(function (x) { return Math.round(x * (1 - mix) + 255 * mix); }).join(',') + ')';
  }
  function fmtTime(ts) {
    if (CFG.ts === 'rel') {
      var d = (Date.now() - ts) / 1000;
      return d < 5 ? 'now' : d < 60 ? Math.floor(d) + 's' : d < 3600 ? Math.floor(d / 60) + 'm' : Math.floor(d / 3600) + 'h';
    }
    var t = new Date(ts), h = t.getHours(), mi = String(t.getMinutes()).padStart(2, '0'), sec = CFG.ts === 'clocksec' ? ':' + String(t.getSeconds()).padStart(2, '0') : '';
    if (CFG.tsFmt === '12') { var ap = h >= 12 ? 'PM' : 'AM'; h = h % 12 || 12; return h + ':' + mi + sec + ' ' + ap; }
    return String(h).padStart(2, '0') + ':' + mi + sec;
  }
  setInterval(function () { if (CFG && CFG.ts === 'rel') document.querySelectorAll('.e-time[data-t]').forEach(function (e) { e.textContent = fmtTime(+e.dataset.t); }); }, 5000);

  /* ------------------------------------------------------------------ build one message */
  function avatarEl(m, nc, cls) {
    var a = el('span', 'avatar' + (cls ? ' ' + cls : ''));
    function fallback() {
      a.textContent = ''; if (CFG.avMissing === 'hide') { a.style.display = 'none'; return; }
      if (CFG.avMissing === 'blank') { a.style.background = 'transparent'; a.style.border = '0'; return; }
      a.textContent = Array.from(m.user)[0] ? Array.from(m.user)[0].toUpperCase() : '?';
    }
    if (m.avatar) { var im = el('img'); im.alt = ''; im.referrerPolicy = 'no-referrer'; im.src = m.avatar; im.onerror = function () { im.remove(); fallback(); }; a.appendChild(im); }
    else fallback();
    return a;
  }
  function build(m) {
    var badges = (m.badges || []).map(function (b) { return typeof b === 'string' ? { type: b, url: '' } : b; });
    var roles = rolesOf(badges);
    var msg = el('div', 'msg r-' + (roles.top === 'moderator' ? 'mod' : roles.top === 'subscriber' ? 'sub' : roles.top));
    if (m.action) msg.classList.add('action');
    if (m.hl) msg.classList.add('hl');
    var don = m.don && CFG.donOn ? m.don : null, tier = don ? V.tierOf(CFG, don) : null;
    if (don) { msg.classList.add('don', 'g-' + tier.glow);
      var rgb = [1, 3, 5].map(function (i) { return parseInt(tier.color.slice(i, i + 2), 16); });
      msg.style.setProperty('--dbg', 'rgba(' + rgb.join(',') + ',' + tier.alpha / 100 + ')');
      // the glow is the same colour, brighter
      msg.style.setProperty('--dg', 'rgb(' + rgb.map(function (v) { return Math.round(v + (255 - v) * 0.35); }).join(',') + ')'); }
    msg.dataset.mid = m.id || ''; msg.dataset.uid = m.user;
    msg.style.setProperty('--rot', (Math.random() * 6 - 3).toFixed(1) + 'deg');
    msg.style.setProperty('--h', [52, 330, 200, 100, 28][Math.floor(Math.random() * 5)]);
    var nc = m.color || PALETTE[hash(m.user) % PALETTE.length];
    if (CFG.nameColor === 'role') nc = ROLE_COL[roles.top]; else if (CFG.nameColor === 'fixed') nc = CFG.nameFixed; else if (CFG.fixContrast) nc = readable(nc);
    msg.style.setProperty('--nc', nc);
    var pl = PLAT[m.platform]; if (pl) msg.style.setProperty('--pc', pl[1]);

    // pictures from the chat page: the badges as the platform shows them, in their order; drawn badges: one per kind, most important first
    var shown = (CFG.bstyle === 'pic' ? badges : BORDER.map(function (t) { return badges.filter(function (b) { return b.type === t; })[0]; }).filter(Boolean))
      .filter(function (b) { return !CFG._bshow.length || CFG._bshow.indexOf(b.type) !== -1; }).slice(0, CFG.bmax);
    var typing = CFG.animIn === 'type', linkOk = V.linksAllowed(CFG, m);

    function make(name) {
      if (name === 'avatar') return avatarEl(m, nc, '');
      if (name === 'amount') return don ? el('span', 'e-amount don-amt', V.donTitle(don, m.platform, CFG.donType)) : null;
      if (name === 'badges') { if (!shown.length) return null; var w = el('span', 'e-badges'); shown.forEach(function (b) { w.appendChild(badgeEl(b)); }); return w; }
      if (name === 'name') return el('span', 'e-name', m.user);
      if (name === 'time') { var t = el('span', 'e-time', fmtTime(m.ts)); t.dataset.t = m.ts; return t; }
      if (name === 'platform') return pl ? el('span', 'e-platform', pl[0]) : null;
      var tx = el('span', 'e-text');
      m.parts.forEach(function (p) {
        if (p.t === 't') {
          var words = linkOk ? p.v : V.hideLinks(p.v);
          if (typing) Array.from(words).forEach(function (c) { tx.appendChild(el('span', 'ch', c)); });
          else tx.appendChild(document.createTextNode(words));
        } else {
          var im = el('img', 'emote'); im.alt = p.a; im.referrerPolicy = 'no-referrer'; im.src = p.u;
          im.onerror = function () { im.replaceWith(document.createTextNode(p.a)); };
          tx.appendChild(im);
        }
      });
      return tx;
    }
    function placed(e, name) { e.classList.add('v-' + CFG['v_' + name]); return e; }
    var bodyEl = el('div', 'body');
    ROWS.forEach(function (r) {
      var ln = el('div', 'ln');
      function fill(into, els) {
        els.forEach(function (name, i) {
          var e = make(name); if (!e) return;
          placed(e, name);
          into.appendChild(e);
          if (name === 'name' && els[i + 1] === 'text' && CFG.sep) e.appendChild(el('span', 'sep', CFG.sep));
        });
      }
      if (r.auto) fill(ln, V.rowItems(r));
      else {
        var parts = V.SECTIONS.map(function (k) { var sc = el('div', 'sc sc-' + k); fill(sc, r[k]); return sc; });
        var l = parts[0].childNodes.length, c = parts[1].childNodes.length, rt = parts[2].childNodes.length;
        // a center next to something else needs all three columns, so that it sits in the true middle
        var three = c && (l || rt);
        ln.classList.add('sec'); if (three) ln.classList.add('three');
        parts.forEach(function (sc) { if (three || sc.childNodes.length) ln.appendChild(sc); });
      }
      if (ln.childNodes.length) bodyEl.appendChild(ln);
    });
    // a donation always says who it is from, also in layouts that show no name
    var amount = don && bodyEl.querySelector('.e-amount');
    if (amount && !bodyEl.querySelector('.e-name')) amount.parentNode.insertBefore(placed(el('span', 'e-name', m.user), 'name'), amount);
    if (CFG.av === 'left' || CFG.av === 'right') {
      msg.classList.add('sidebyside'); if (CFG.av === 'right') msg.classList.add('avright');
      msg.appendChild(placed(avatarEl(m, nc, ''), 'avatar')); msg.appendChild(bodyEl);
    } else {
      msg.appendChild(bodyEl);
    }
    return msg;
  }
  function typeReveal(msg) {
    var toks = msg.querySelectorAll('.ch,.emote'); if (!toks.length) return;
    toks.forEach(function (t) { t.style.visibility = 'hidden'; });
    var step = Math.max(12, Math.min(55, 1100 / toks.length));
    toks.forEach(function (t, i) { setTimeout(function () { t.style.visibility = 'visible'; }, 120 + i * step); });
  }

  /* ------------------------------------------------------------------ filters */
  function pass(m) {
    var plain = m.parts.map(function (p) { return p.t === 't' ? p.v : p.a; }).join(''), low = plain.toLowerCase();
    if (CFG.hideCmd && !m.don && plain.trim().charAt(0) === '!') return false;
    if (CFG._ignore.indexOf(m.user.toLowerCase()) !== -1) return false;
    if (CFG._block.some(function (w) { return low.indexOf(w) !== -1; })) return false;
    if (CFG._plat.length && CFG._plat.indexOf(m.platform) === -1) return false;
    if (CFG._only.length && !m.don) {
      var r = rolesOf((m.badges || []).map(function (b) { return typeof b === 'string' ? { type: b } : b; }));
      if (!CFG._only.some(function (k) { return k === 'mod' ? r.moderator : k === 'sub' ? r.subscriber : r[k]; })) return false;
    }
    if (CFG._hl.some(function (w) { return low.indexOf(w) !== -1; })) m.hl = true;
    return true;
  }

  /* ------------------------------------------------------------------ list-style engines (list, spotlight, grid, stack) */
  function liveEls() { return [].filter.call(box.children, function (e) { return !e._dead; }); }
  function newestFirst() { var l = liveEls(); return CFG.flow === 'down' ? l : l.reverse(); }
  function reindex() { newestFirst().forEach(function (e, i) { e.style.setProperty('--age', i); e.classList.toggle('newest', i === 0); }); }
  var FLIPPED = ['list', 'spotlight', 'grid'];
  function flipped(fn) {
    if (!CFG.flip || FLIPPED.indexOf(CFG.layout) === -1) return fn();
    var first = new Map([].map.call(box.children, function (e) { return [e, e.getBoundingClientRect()]; }));
    fn();
    [].forEach.call(box.children, function (e) {
      var a = first.get(e); if (!a || e._dead) return;
      var b = e.getBoundingClientRect(), dx = a.left - b.left, dy = a.top - b.top;
      if (dx || dy) e.animate([{ transform: 'translate(' + dx + 'px,' + dy + 'px)' }, { transform: 'none' }], { duration: CFG.moveMs, easing: 'cubic-bezier(.2,.8,.2,1)' });
    });
  }
  function kill(e, fast) {
    if (e._dead) return; e._dead = true; clearTimeout(e._t);
    var anim = fast ? 'fade' : CFG.animOut, ms = fast ? 250 : (anim === 'none' ? 0 : CFG.outMs);
    e.className = e.className.replace(/\bin-\S+/g, '') + ' leaving';
    if (ms) { e.style.setProperty('--outms', ms + 'ms'); e.classList.add('out-' + anim); }
    var done = function () { flipped(function () { e.remove(); }); reindex(); };
    if (ms) setTimeout(done, ms + 30); else done();
  }
  function filling() { return !!CFG && CFG.runOff && (CFG.layout === 'list' || CFG.layout === 'spotlight'); }
  // Too full: hold on to the newest end and cut the rest at the edge (never under the pinned donations). Measured again
  // whenever the list changes its height, also while removed messages are still fading out.
  function cut() {
    var over = filling() ? Math.ceil(box.offsetHeight - (stage.clientHeight - 2 * CFG.margin - pinSpace())) : 0;
    box.style.clipPath = over > 0 ? 'inset(' + (body.classList.contains('fu') ? over + 'px -100px -100px -100px' : '-100px -100px ' + over + 'px -100px') + ')' : '';
  }
  if (window.ResizeObserver) new ResizeObserver(function () { requestAnimationFrame(function () { if (CFG) { cut(); joinPins(); } }); }).observe(box);
  function trim() {
    var L = newestFirst();
    var run = filling();
    // filling the box: the number of messages is only limited when "Most messages on screen" says so
    var most = run && !(CFG.maxMsgs > 0) ? 60 : MAXN;
    while (L.length > most) kill(L.pop());
    if (CFG.layout === 'list' || CFG.layout === 'spotlight') {
      var H = stage.clientHeight - 2 * CFG.margin - pinSpace(), used = 0;
      L.forEach(function (e) { used += e.offsetHeight + CFG.gap; }); used -= CFG.gap;
      // whole messages only: the oldest leaves as soon as it does not fit. Filling: it stays until none of it could be seen,
      // also without the pinned donations, so the room is filled again the moment a pin goes.
      while (L.length > 1 && (run ? used - L[L.length - 1].offsetHeight - CFG.gap >= H + pinSpace() : used > H)) { var o = L.pop(); used -= o.offsetHeight + CFG.gap; kill(o, true); }
    }
    cut();
  }
  var listEngine = {
    add: function (e) {
      flipped(function () { if (CFG.flow === 'down') box.prepend(e); else box.append(e); });
      if (CFG.animIn !== 'none') e.classList.add('in-' + CFG.animIn);
      reindex(); trim();
      if (CFG.life > 0) e._t = setTimeout(function () { kill(e); }, CFG.life * 1000);
    },
    remove: function (f) { [].filter.call(box.children, f).forEach(function (e) { kill(e); }); }
  };

  /* ------------------------------------------------------------------ rain */
  var rainEngine = {
    add: function (e) {
      e.classList.add('abs'); box.appendChild(e);
      var W = box.clientWidth, H = box.clientHeight, w = e.offsetWidth, h = e.offsetHeight, now = Date.now();
      while (recentX.length && now - recentX[0].t > CFG.fall * 450) recentX.shift();
      var best = 0, bestD = -1;
      for (var i = 0; i < 24; i++) {
        var x = Math.random() * Math.max(1, W - w), d = recentX.reduce(function (m, r) { return Math.min(m, Math.abs(r.x - x)); }, 1e9);
        if (d > bestD) { bestD = d; best = x; }
      }
      recentX.push({ x: best, t: now }); e.style.left = best + 'px';
      var down = CFG.flow === 'down', y0 = down ? -h : H, y1 = down ? H : -h;
      var a = e.animate([{ transform: 'translateY(' + y0 + 'px) rotate(' + (Math.random() * 6 - 3).toFixed(1) + 'deg)', opacity: 0 }, { opacity: 1, offset: 0.07 }, { opacity: 1, offset: 0.88 }, { transform: 'translateY(' + y1 + 'px)', opacity: 0 }], { duration: CFG.fall * 1000, easing: 'linear' });
      a.onfinish = function () { e.remove(); };
      var L = [].slice.call(box.children); while (L.length > MAXN) L.shift().remove();
    },
    remove: function (f) { [].filter.call(box.children, f).forEach(function (e) { e.remove(); }); }
  };

  /* ------------------------------------------------------------------ danmaku and ticker */
  var laneEngine = {
    add: function (e) {
      e.classList.add('abs', 'nw'); e.style.visibility = 'hidden'; box.appendChild(e);
      pending.push(e); while (pending.length > 40) pending.shift().remove(); this.pump();
    },
    pump: function () {
      var W = box.clientWidth, H = box.clientHeight, ticker = CFG.layout === 'ticker', now = Date.now();
      var laneH = CFG.fs * 1.9 * (CFG.av === 'off' ? 1 : Math.max(1, CFG.avSize / (CFG.fs * 1.9))), n = ticker ? 1 : Math.max(1, Math.floor(H / laneH));
      pending.slice().forEach(function (e) {
        var w = e.offsetWidth, free = [];
        for (var i = 0; i < n; i++) if ((lanes[i] || 0) <= now) free.push(i);
        if (!free.length) return;
        var lane = ticker ? 0 : free[Math.floor(Math.random() * free.length)];
        pending.splice(pending.indexOf(e), 1);
        var y = ticker ? (CFG.tickerPos === 'top' ? 0 : H - laneH + CFG.margin) : lane * laneH;
        e.style.top = y + 'px'; e.style.visibility = '';
        if (ticker) { e.style.height = laneH + 'px'; e.style.display = 'flex'; e.style.alignItems = 'center'; }
        lanes[lane] = now + (w + CFG.fs * (ticker ? 3 : 1.2)) / CFG.speed * 1000;
        var a = e.animate([{ transform: 'translateX(' + W + 'px)' }, { transform: 'translateX(' + (-w) + 'px)' }], { duration: (W + w) / CFG.speed * 1000, easing: 'linear' });
        a.onfinish = function () { e.remove(); };
      });
    },
    remove: function (f) { [].filter.call(box.children, f).forEach(function (e) { e.remove(); }); }
  };
  setInterval(function () { if (CFG && (CFG.layout === 'danmaku' || CFG.layout === 'ticker')) laneEngine.pump(); }, 150);

  /* ------------------------------------------------------------------ bubbles */
  var bubbleEngine = {
    add: function (e) {
      e.classList.add('abs'); box.appendChild(e);
      var W = box.clientWidth, H = box.clientHeight, w = e.offsetWidth, h = e.offsetHeight;
      var others = [].filter.call(box.children, function (o) { return o !== e && o._r; }), best = null, bestO = 1e12;
      for (var i = 0; i < 14; i++) {
        var r = { x: Math.random() * Math.max(1, W - w), y: Math.random() * Math.max(1, H - h - 70) + 40, w: w, h: h };
        var ov = others.reduce(function (s, o) { var q = o._r, dx = Math.min(r.x + r.w, q.x + q.w) - Math.max(r.x, q.x), dy = Math.min(r.y + r.h, q.y + q.h) - Math.max(r.y, q.y); return s + (dx > 0 && dy > 0 ? dx * dy : 0); }, 0);
        if (ov < bestO) { bestO = ov; best = r; if (!ov) break; }
      }
      e._r = best; e.style.left = best.x + 'px'; e.style.top = best.y + 'px';
      var up = CFG.flow === 'down' ? 1 : -1, dur = (CFG.life > 0 ? CFG.life : 8) * 1000;
      var a = e.animate([{ opacity: 0, transform: 'translateY(' + (-up * 20) + 'px) scale(.55)' }, { opacity: 1, transform: 'none', offset: 0.1 }, { opacity: 1, offset: 0.82 }, { opacity: 0, transform: 'translateY(' + (up * 70) + 'px) scale(1.04)' }], { duration: dur, easing: 'ease-out' });
      a.onfinish = function () { e.remove(); };
      var L = [].slice.call(box.children); while (L.length > MAXN) L.shift().remove();
    },
    remove: function (f) { [].filter.call(box.children, f).forEach(function (e) { e.remove(); }); }
  };
  var ENGINES = { list: listEngine, spotlight: listEngine, grid: listEngine, stack: listEngine, rain: rainEngine, danmaku: laneEngine, ticker: laneEngine, bubbles: bubbleEngine };

  /* ------------------------------------------------------------------ configure (also called again when the settings page sends a new style) */
  // Own page size: the chat is laid out on a page of cw x ch pixels and scaled so that its width fills the browser source.
  function fitPage() {
    if (!CFG) return;
    var s = stage.style;
    if (!(CFG.cw > 0)) { s.width = s.height = s.transform = s.transformOrigin = ''; s.right = s.bottom = ''; return; }
    var k = (window.innerWidth || CFG.cw) / CFG.cw;
    s.right = s.bottom = 'auto'; s.left = '0'; s.top = '0'; s.width = CFG.cw + 'px';
    s.height = (CFG.ch > 0 ? CFG.ch : Math.round((window.innerHeight || CFG.ch) / k)) + 'px';
    s.transformOrigin = '0 0'; s.transform = 'scale(' + k + ')';
  }
  window.addEventListener('resize', function () { fitPage(); if (CFG) makeRoom(); });
  var loadedFont = '';
  function configure(style) {
    CFG = Object.assign({}, V.sanitizeStyle(style));
    CFG._ignore = list(CFG.ignore); CFG._block = list(CFG.block); CFG._only = list(CFG.only); CFG._plat = list(CFG.plat); CFG._hl = list(CFG.hl); CFG._bshow = list(CFG.bshow);
    ROWS = V.parseRows(CFG.rows);
    ENGINE = ENGINES[CFG.layout] || listEngine;
    MAXN = CFG.maxMsgs > 0 ? CFG.maxMsgs : AUTO_MAX[CFG.layout] || 8;
    box.textContent = ''; box.style.clipPath = ''; lanes = []; pending = []; recentX = [];
    body.className = ''; body.removeAttribute('style');
    pins.textContent = ''; pins.className = CFG.donPos === 'bottom' ? 'bottom' : '';
    var css = document.getElementById('partcss'); if (!css) { css = document.createElement('style'); css.id = 'partcss'; document.head.appendChild(css); }
    css.textContent = V.partCss(CFG);
    body.classList.add('t-' + CFG.theme, 'layout-' + CFG.layout, 'al-' + CFG.align, 'av-' + CFG.avShape, CFG.mdir === 'side' ? 'mside' : 'mstack');
    if (CFG.flow === 'up') body.classList.add('fu');
    if (CFG.fill) body.classList.add('fill');
    if (CFG.nameColor !== 'auto') body.classList.add('nc-user');
    if (CFG.caps) setv('--ncase', 'uppercase');
    setv('--fs', CFG.fs + 'px'); setv('--gap', CFG.gap + 'px'); setv('--margin', CFG.margin + 'px'); setv('--anim', CFG.animMs + 'ms');
    setv('--bs', CFG.bsize); setv('--emote', CFG.emote); setv('--cols', CFG.cols); setv('--lgap', CFG.lgap + 'px');
    setv('--avs', CFG.avSize + 'px'); setv('--avb', CFG.avBorder + 'px');
    if (CFG.avLine) setv('--avl', CFG.avLine);
    if (!CFG.sep) body.classList.add('nosep');
    setv('--jc', { left: 'flex-start', center: 'center', right: 'flex-end' }[CFG.align] || 'flex-start');
    if (CFG.agefade) setv('--agefade', CFG.agefade);
    if (CFG.width) setv('--w', /^\d+(\.\d+)?$/.test(CFG.width) ? CFG.width + 'px' : CFG.width);
    if (CFG.radius >= 0) setv('--radius', CFG.radius + 'px');
    if (CFG.fg) setv('--fg', CFG.fg);
    if (CFG.accent) setv('--accent', CFG.accent);
    if (CFG.bg) setv('--bg', hexRgba(CFG.bg, CFG.bga));
    if (CFG.font) setv('--font', CFG.font);
    if (CFG.gfont) {
      if (loadedFont !== CFG.gfont) {
        var l = document.createElement('link'); l.rel = 'stylesheet';
        l.href = 'https://fonts.googleapis.com/css2?family=' + encodeURIComponent(CFG.gfont).replace(/%20/g, '+') + '&display=swap'; document.head.appendChild(l); loadedFont = CFG.gfont;
      }
      setv('--font', "'" + CFG.gfont.replace(/['"\\]/g, '') + "',sans-serif");
    }
    fitPage();
    bar.style.top = bar.style.bottom = ''; bar.style[CFG.tickerPos === 'top' ? 'top' : 'bottom'] = '0';
  }

  /* ------------------------------------------------------------------ public API */
  function addChat(raw) {
    if (!CFG) return;
    var m = Object.assign({ user: 'someone', ts: Date.now(), badges: [], platform: '' }, raw || {});
    m.user = String(m.user).slice(0, 60);
    if (!m.parts) m.parts = [{ t: 't', v: String(m.text == null ? '' : m.text).slice(0, 500) }];
    if ((!m.parts.length && !m.don) || !pass(m)) return;
    if (!m._demo) { beep(); if (m.don) donationSound(); }
    remember(m);
    var e = build(m), tier = m.don && CFG.donOn ? V.tierOf(CFG, m.don) : null;
    if (tier && tier.stay > 0) pin(e, tier.stay); else ENGINE.add(e);
    if (CFG.animIn === 'type') typeReveal(e);
  }
  /* ------------------------------------------------------------------ pinned donations */
  var pins = el('div'); pins.id = 'pins'; stage.appendChild(pins);
  // The chat makes room for the pinned donations, so they never cover a message.
  function pinSpace() { return pins.offsetHeight ? pins.offsetHeight + (CFG ? CFG.gap : 0) : 0; }
  // Pinned donations may take at most this share of the height. Short ones stay whole, long ones are cut to the same height.
  var PIN_SHARE = 0.5;
  function fitPins() {
    var L = [].slice.call(pins.children);
    L.forEach(function (e) { e.style.maxHeight = ''; e.classList.remove('cut'); });
    if (!L.length || !CFG) return;
    var room = (stage.clientHeight - 2 * CFG.margin) * PIN_SHARE - CFG.gap * (L.length - 1);
    var h = L.map(function (e) { return e.offsetHeight; }).sort(function (a, b) { return a - b; });
    for (var i = 0; i < h.length; i++) {
      var cap = Math.floor(room / (h.length - i));
      if (h[i] > cap) { L.forEach(function (e) { if (e.offsetHeight > cap) { e.style.maxHeight = cap + 'px'; e.classList.add('cut'); } }); return; }
      room -= h[i];
    }
  }
  // The pins sit against the visible chat, so no empty room opens between them. Never past the edge of the source,
  // however much of the list is cut off beyond it.
  function joinPins() {
    pins.style.top = pins.style.bottom = '';
    if (ENGINE !== listEngine || !pins.offsetHeight) return;
    var g = box.offsetHeight ? CFG.gap : 0, h = pins.offsetHeight;
    pins.style.top = (pins.className === 'bottom' ? Math.min(stage.clientHeight - CFG.margin - h, box.offsetTop + box.offsetHeight + g) : Math.max(CFG.margin, box.offsetTop - h - g)) + 'px';
    pins.style.bottom = 'auto';
  }
  function makeRoom() {
    fitPins();
    stage.style.paddingTop = stage.style.paddingBottom = '';
    var h = pinSpace();
    if (h) stage.style[pins.className === 'bottom' ? 'paddingBottom' : 'paddingTop'] = 'calc(var(--margin) + ' + h + 'px)';
    if (ENGINE === listEngine) trim();
    joinPins();
  }
  if (window.ResizeObserver) new ResizeObserver(function () { requestAnimationFrame(makeRoom); }).observe(pins);
  // seconds 0: until it is unpinned by hand. When a pin ends, the message joins the chat.
  function pin(e, seconds) {
    if (CFG.animIn !== 'none') e.classList.add('in-' + CFG.animIn);
    pins.prepend(e);
    // too many at once: the oldest pin ends early
    [].filter.call(pins.children, function (x) { return !x._ending; }).slice(CFG.donMax).forEach(unpin);
    if (seconds > 0) e._t = setTimeout(function () { unpin(e); }, seconds * 1000);
  }
  function fadePin(e, then) {
    clearTimeout(e._t); e._ending = true;
    e.classList.add('leaving', 'out-fade'); e.style.setProperty('--outms', '400ms');
    setTimeout(then, 430);
  }
  function unpin(e) {
    if (e.parentNode !== pins || e._ending) return;
    fadePin(e, function () {
      if (e.parentNode !== pins) return; // the look was changed meanwhile
      e.remove();
      if (e._gone) return;
      e.className = e.className.replace(/\b(in-\S+|out-\S+|leaving)/g, ''); e.style.removeProperty('--outms'); e._ending = false;
      ENGINE.add(e);
    });
  }
  // a pinned line that was deleted: it does not go to the chat
  function dropPin(e) { e._gone = true; if (!e._ending) fadePin(e, function () { e.remove(); }); }

  // the last lines, so that one can be pinned from the control page also after it has left the screen
  var recent = [];
  function remember(m) { if (m.id) { recent.push(m); if (recent.length > 200) recent.shift(); } }
  function pinLine(id) {
    var m = recent.filter(function (x) { return x.id === id; })[0];
    if (!m || !CFG) return;
    var same = function (e) { return !!e.dataset && e.dataset.mid === id; };
    if ([].some.call(pins.children, function (e) { return same(e) && !e._ending; })) return;
    [].filter.call(pins.children, same).forEach(function (e) { e._gone = true; e.remove(); });
    if (ENGINE) ENGINE.remove(same);
    pending = pending.filter(function (e) { return !same(e); });
    pin(build(m), 0);
  }
  function unpinLine(id) { [].filter.call(pins.children, function (e) { return e.dataset.mid === id; }).forEach(unpin); }
  // Lines a moderator removed (or all of them) leave the chat, pinned ones too.
  function removeLines(ids) {
    var gone = function (e) { return !ids || (!!e.dataset && ids.indexOf(e.dataset.mid) !== -1); };
    recent = ids ? recent.filter(function (m) { return ids.indexOf(m.id) === -1; }) : [];
    [].filter.call(pins.children, gone).forEach(dropPin);
    if (ENGINE) ENGINE.remove(gone);
    pending = pending.filter(function (e) { return !gone(e); });
  }
  /* ------------------------------------------------------------------ sound (only for lines that passed the filters) */
  var actx = null, sndBuf = null, sndFor = '', lastBeep = 0;
  // A normal browser tab keeps sound locked until the page was clicked once (OBS does not). So the sound system is made at
  // the start and unlocked by the first click or key press; until then a beep is skipped (it would only play late).
  function ctx() {
    if (!actx) { var A = window.AudioContext || window.webkitAudioContext; if (!A) return null; try { actx = new A(); } catch (e) { return null; } }
    if (actx.state === 'suspended' && actx.resume) { var p = actx.resume(); if (p && p.catch) p.catch(function () {}); }
    return actx;
  }
  ['pointerdown', 'keydown', 'touchstart'].forEach(function (n) { window.addEventListener(n, function () { ctx(); }, { passive: true }); });
  ctx();
  function loadCustom(c) {
    if (CFG.sndData === sndFor) return;
    sndFor = CFG.sndData; sndBuf = null;
    if (!sndFor) return;
    try {
      var bin = atob(sndFor.split(',')[1]), u = new Uint8Array(bin.length);
      for (var i = 0; i < bin.length; i++) u[i] = bin.charCodeAt(i);
      var want = sndFor, p = c.decodeAudioData(u.buffer, function (b) { if (want === sndFor) sndBuf = b; }, function () {});
      if (p && p.catch) p.catch(function () {});
    } catch (e) { /* a broken sound stays silent */ }
  }
  // quiet=1: the chat inside the global overlay makes no sound, so viewers never hear the beeps.
  var QUIET = Q.has('quiet');
  function beep(force) {
    if (!CFG || CFG.snd === 'off' || QUIET) return;
    var now = Date.now(); if (now - lastBeep < 150) return; lastBeep = now;
    var c = ctx(); if (!c) return;
    if (c.state !== 'running') { status('Sound is locked by this browser: click the page once. (OBS does not need this.)'); return; }
    var vol = Math.max(0, Math.min(100, +CFG.sndVol)) / 100 * (CFG.sndLoud ? 2 : 1), t = c.currentTime + 0.01;
    var g = c.createGain(); g.connect(c.destination);
    if (CFG.snd === 'custom') {
      loadCustom(c); if (!sndBuf) return;
      var s = c.createBufferSource(); s.buffer = sndBuf; g.gain.value = vol; s.connect(g); s.start(t); return;
    }
    // soft: one gentle sine; beep: a clearer two-note blip. Peak 0.3 at 100 %, so "twice as loud" stays clean.
    var notes = CFG.snd === 'soft' ? [[660, 0, 0.16, 'sine']] : [[880, 0, 0.09, 'triangle'], [1175, 0.1, 0.09, 'triangle']];
    notes.forEach(function (n) {
      var o = c.createOscillator(), e = c.createGain(); o.type = n[3]; o.frequency.value = n[0];
      e.gain.setValueAtTime(0.0001, t + n[1]);
      e.gain.exponentialRampToValueAtTime(0.3 * vol + 0.0001, t + n[1] + 0.012);
      e.gain.exponentialRampToValueAtTime(0.0001, t + n[1] + n[2]);
      o.connect(e); e.connect(g); o.start(t + n[1]); o.stop(t + n[1] + n[2] + 0.02);
    });
  }
  var donBuf = null, donFor = '';
  function donationSound() {
    if (!CFG || CFG.donSnd === 'off' || QUIET) return;
    var c = ctx(); if (!c || c.state !== 'running') return;
    var vol = Math.max(0, Math.min(100, +CFG.donVol)) / 100, t = c.currentTime + 0.25, g = c.createGain(); g.connect(c.destination);
    if (CFG.donSnd === 'custom') {
      var play = function () { var s = c.createBufferSource(); s.buffer = donBuf; g.gain.value = vol; s.connect(g); s.start(); };
      if (donFor === CFG.donSndData) { if (donBuf) play(); return; }
      donFor = CFG.donSndData; donBuf = null; if (!donFor) return;
      var bin = atob(donFor.split(',')[1]), u = new Uint8Array(bin.length);
      for (var i = 0; i < bin.length; i++) u[i] = bin.charCodeAt(i);
      var p = c.decodeAudioData(u.buffer, function (b) { donBuf = b; play(); }, function () {});
      if (p && p.catch) p.catch(function () {});
      return;
    }
    var notes = CFG.donSnd === 'chime' ? [[784, 0, 0.25], [1047, 0.18, 0.4]] : [[523, 0, 0.14], [659, 0.14, 0.14], [784, 0.28, 0.14], [1047, 0.42, 0.45]];
    notes.forEach(function (n) {
      var o = c.createOscillator(), e = c.createGain(); o.type = 'triangle'; o.frequency.value = n[0];
      e.gain.setValueAtTime(0.0001, t + n[1]);
      e.gain.exponentialRampToValueAtTime(0.3 * vol + 0.0001, t + n[1] + 0.02);
      e.gain.exponentialRampToValueAtTime(0.0001, t + n[1] + n[2]);
      o.connect(e); e.connect(g); o.start(t + n[1]); o.stop(t + n[1] + n[2] + 0.02);
    });
  }
  function clearAll() { removeLines(null); pending = []; }
  window.ChatFX = { add: addChat, clear: clearAll, configure: configure };

  window.addEventListener('message', function (e) {
    var d = e.data; if (!d || typeof d !== 'object') return;
    if (d.type === 'style') { configure(d.s); }
    else if (d.type === 'chat') addChat(d.msg);
    else if (d.type === 'clear') clearAll();
    else if (d.type === 'sound') { lastBeep = 0; beep(); }
    else if (d.type === 'donsound') donationSound();
    else if (d.type === 'delete') removeLines(d.ids);
    else if (d.type === 'pin') pinLine(d.id);
    else if (d.type === 'unpin') unpinLine(d.id);
  });

  /* ------------------------------------------------------------------ relay stream */
  function status(t) { if (Q.has('debug')) { dbg.hidden = false; dbg.textContent = t; } }
  function connect(relay, id) {
    var es = new EventSource(relay + '/events?id=' + encodeURIComponent(id));
    es.onopen = function () { status('Connected to the relay. Waiting for chat.'); };
    // chat lines come as the event "chat" (the speech page never sees them); the look arrives as "chatstyle"
    es.addEventListener('chat', function (ev) {
      var data; try { data = JSON.parse(ev.data); } catch (e) { return; }
      var line = V.unpackLine(data); if (!line) return;
      if (line.ctl === 'clear') return clearAll();
      if (line.ctl === 'delete') return removeLines(line.ids);
      if (line.ctl === 'pin') return pinLine(line.id);
      if (line.ctl === 'unpin') return unpinLine(line.id);
      status('Chat line from ' + line.user); addChat(line);
    });
    es.addEventListener('chatstyle', function (ev) {
      try { var j = JSON.parse(ev.data); if (j && j.style && !Q.has('c')) configure(j.style); } catch (e) { /* not a style */ }
    });
    es.onerror = function () { status('Relay not reachable, trying again...'); if (es.readyState === 2) setTimeout(function () { connect(relay, id); }, 3000); };
  }

  /* ------------------------------------------------------------------ demo */
  function demoAvatar(name, color) {
    var c = color || '#8a8fff', ch = Array.from(name)[0].toUpperCase();
    var svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="' + c + '"/><stop offset="1" stop-color="#222244"/></linearGradient></defs><rect width="64" height="64" fill="url(#g)"/><text x="32" y="44" font-size="34" text-anchor="middle" fill="#fff" font-family="Arial" font-weight="700">' + ch + '</text></svg>';
    return 'data:image/svg+xml;utf8,' + encodeURIComponent(svg);
  }
  var demoCount = 0;
  var demoMax = parseInt(Q.get('max'), 10) || 190;
  function demoMsg() {
    var m = V.randomLine();
    m.parts = V.cutParts(m.parts, demoMax);
    return Object.assign(m, { _demo: true, id: 'demo' + (++demoCount), avatar: demoAvatar(m.user, m.color), ts: Date.now(), action: !m.don && Math.random() < 0.06 });
  }
  var demoTimer = 0;
  function startDemo(rate) {
    clearTimeout(demoTimer);
    var tick = function () { addChat(demoMsg()); demoTimer = setTimeout(tick, rate * (0.5 + Math.random())); };
    for (var i = 0; i < 3; i++) setTimeout(function () { addChat(demoMsg()); }, 150 + i * 350);
    demoTimer = setTimeout(tick, 1400);
  }
  window.addEventListener('message', function (e) { var d = e.data; if (d && d.type === 'demo') { if (d.max) demoMax = d.max; if (d.on) startDemo(d.rate || 1600); else clearTimeout(demoTimer); } });

  /* ------------------------------------------------------------------ start */
  configure(Q.has('c') ? V.decodeStyle(Q.get('c')) : V.defaults());
  // Served by the relay (OBS): the relay is where the page came from. The look is asked from the relay (set in the
  // extension), unless the address carries its own (c=).
  var relay = (Q.get('relay') || (/^https?:$/.test(location.protocol) ? location.origin : '')).replace(/\/+$/, ''), id = Q.get('id') || '';
  if (relay && id && !Q.has('c') && !Q.has('demo') && window.fetch) {
    fetch(relay + '/chat/style?id=' + encodeURIComponent(id), { cache: 'no-store' }).then(function (r) { return r.json(); })
      .then(function (j) { if (j && j.style) configure(j.style); }, function () { /* keep the defaults */ });
  }
  if (Q.has('demo') || (!id && !relay && window.parent === window)) startDemo(parseFloat(Q.get('rate')) || 1600);
  if (relay && id && !Q.has('demo')) connect(relay, id);
  else if (!Q.has('demo') && !relay) status('No relay address in the URL.');
})();
