/*
 * Emoji overlay page. Shown by the relay at /emoji/emoji.html?id=<emoji id> (OBS), or inside the settings page as
 * the preview (?preview=1), which sends it { type: 'style', style }, { type: 'chat', msg } and { type: 'clear' }.
 * A message is { user, roles, kind, amount, emotes:[{c}|{u,n}], cmd }. Names are never put on the page.
 */
(function () {
  'use strict';
  var E = window.VSEmoji;
  var Q = new URLSearchParams(location.search), id = Q.get('id') || '', preview = Q.has('preview'), maskName = Q.get('mask') || '';
  var stage = document.getElementById('stage');
  var style = E.sanitizeStyle({}), parts = [], frame = 0, last = 0;
  var viewers = {}, ranted = {}, recent = [];
  var G = 1400; // gravity, pixels per second squared, at 1080p

  function W() { return window.innerWidth; }
  function H() { return window.innerHeight; }
  function K() { return H() / 1080; }
  function rnd(a, b) { return a + Math.random() * (b - a); }

  function shapes(look) { return E.shapesOf(style, look.mask !== undefined && look.mask !== style.mask ? look.mask : maskName || style.mask); }
  function ok(p, x, y) { return E.allowedAt(style.region, p.shapes, x / W() * 100, y / H() * 100); }
  // a free place for things that appear somewhere
  function freeSpot(p) {
    for (var i = 0; i < 40; i++) {
      var x = rnd(p.size, Math.max(p.size, W() - p.size)), y = rnd(p.size, Math.max(p.size, H() - p.size));
      if (ok(p, x, y)) return { x: x, y: y };
    }
    return { x: W() / 2, y: H() / 2 };
  }
  function pointOf(name) {
    var w = W(), h = H();
    return { bottom: { x: w / 2, y: h * 0.92 }, top: { x: w / 2, y: h * 0.08 }, left: { x: w * 0.06, y: h / 2 }, right: { x: w * 0.94, y: h / 2 }, bl: { x: w * 0.08, y: h * 0.9 }, br: { x: w * 0.92, y: h * 0.9 }, center: { x: w / 2, y: h / 2 } }[name];
  }

  function element(emote, size, look) {
    var el = document.createElement('div');
    el.className = 'e';
    var own = !emote.c && style.own.filter(function (o) { return o.name === emote.n; })[0];
    var src = own ? own.data : emote.u;
    if (src && (own || /^https:\/\//i.test(src))) {
      var img = document.createElement('img');
      img.referrerPolicy = 'no-referrer'; img.alt = ''; img.src = src; img.style.height = size + 'px';
      img.onerror = function () { el.textContent = ''; };
      el.appendChild(img);
    } else if (emote.c) {
      el.textContent = emote.c;
      el.style.fontSize = size + 'px';
    } else return null;
    var f = [];
    if (look.outline) { var o = look.outline * K(), c = style.outlineColor; [[o, 0], [-o, 0], [0, o], [0, -o]].forEach(function (d) { f.push('drop-shadow(' + d[0] + 'px ' + d[1] + 'px 0 ' + c + ')'); }); }
    if (look.glow) f.push('drop-shadow(0 0 ' + look.glow * K() + 'px ' + style.glowColor + ')', 'drop-shadow(0 0 ' + look.glow * K() * 0.6 + 'px ' + style.glowColor + ')');
    if (look.shadow) f.push('drop-shadow(0 ' + 4 * K() + 'px ' + 6 * K() + 'px rgba(0,0,0,.5))');
    if (f.length) el.style.filter = f.join(' ');
    return el;
  }

  // one emoji, or a few of one kind, set in motion. from: where a burst starts
  function spawn(emote, look, big, from) {
    var k = K(), size = rnd(Math.min(look.sizeMin, look.sizeMax), Math.max(look.sizeMin, look.sizeMax)) * k * (big || 1);
    var el = element(emote, size, look);
    if (!el) return;
    while (parts.length >= style.maxScreen) kill(parts.shift());
    var w = W(), h = H(), v = 220 * k * look.speed / 100, m = look.move;
    var p = { el: el, size: size, look: look, move: m, age: 0, life: look.life, rot: 0, vr: look.spin ? rnd(-160, 160) : 0, phase: rnd(0, 6.28), x: w / 2, y: h / 2, vx: 0, vy: 0, shapes: null };
    p.shapes = shapes(look);
    if (m === 'float' || m === 'up') { p.x = rnd(size, w - size); p.y = h + size / 2; p.vy = -v * rnd(0.8, 1.2); }
    else if (m === 'rain' || m === 'down') { p.x = rnd(size, w - size); p.y = -size / 2; p.vy = v * rnd(0.8, 1.2); }
    else if (m === 'right' || m === 'zigzag') { p.x = -size / 2; p.y = rnd(size, h - size); p.vx = v * rnd(0.8, 1.2); }
    else if (m === 'left') { p.x = w + size / 2; p.y = rnd(size, h - size); p.vx = -v * rnd(0.8, 1.2); }
    else if (m === 'bounce' || m === 'drift') { var a = rnd(0, 6.28), s = freeSpot(p), sp = m === 'drift' ? v * 0.35 : v; p.x = s.x; p.y = s.y; p.vx = Math.cos(a) * sp; p.vy = Math.sin(a) * sp; }
    else if (m === 'gravity') { p.x = rnd(size, w - size); p.y = -size / 2; p.vx = rnd(-60, 60) * k; }
    else if (m === 'burst' || m === 'fountain') {
      var o = from || pointOf(m === 'fountain' ? 'bottom' : style.point), ang = m === 'fountain' ? rnd(-2.1, -1.04) : rnd(0, 6.28), pw = v * (m === 'fountain' ? rnd(3.2, 4.4) : rnd(1.2, 3));
      p.x = o.x; p.y = o.y; p.vx = Math.cos(ang) * pw; p.vy = Math.sin(ang) * pw;
    } else if (m === 'swirl' || m === 'orbit') { var c = pointOf('center'); p.cx = c.x; p.cy = c.y; p.r = m === 'orbit' ? rnd(h * 0.2, h * 0.45) : size / 2; p.x = c.x; p.y = c.y; }
    else if (m === 'gather') { var spot = gatherSpot(p); p.tx = spot.x; p.ty = spot.y; var st = freeSpot(p); p.x = st.x; p.y = st.y; }
    else { var q = freeSpot(p); p.x = q.x; p.y = q.y; } // pop
    stage.appendChild(el);
    p.w = el.offsetWidth || size; p.h = el.offsetHeight || size;
    parts.push(p);
    draw(p);
    run();
  }

  // gathered emojis stack up row by row from the chosen side or corner
  var gathered = 0;
  function gatherSpot(p) {
    var s = p.size * 0.85, w = W(), h = H(), side = style.side, i = gathered++;
    if (!parts.some(function (x) { return x.move === 'gather'; })) { gathered = 1; i = 0; }
    if (side === 'left' || side === 'right') {
      var rows = Math.max(1, Math.floor(h / s)), col = Math.floor(i / rows), row = i % rows;
      return { x: side === 'left' ? s / 2 + col * s : w - s / 2 - col * s, y: h - s / 2 - row * s };
    }
    var perRow = Math.max(1, Math.floor((side === 'bl' || side === 'br' ? w * 0.3 : w) / s)), r = Math.floor(i / perRow), c = i % perRow;
    return { x: side === 'br' ? w - s / 2 - c * s : s / 2 + c * s, y: side === 'top' ? s / 2 + r * s : h - s / 2 - r * s };
  }

  // the height under an emoji that drops: the floor, or the ones already lying there
  function floorUnder(p) {
    var floor = H() - p.h / 2;
    parts.forEach(function (o) {
      if (o !== p && o.move === 'gravity' && o.rest && Math.abs(o.x - p.x) < (o.w + p.w) * 0.36) floor = Math.min(floor, o.y - (o.h + p.h) * 0.4);
    });
    return Math.max(p.h / 2, floor);
  }

  function step(p, dt) {
    p.age += dt;
    var k = K(), w = W(), h = H(), look = p.look, m = p.move, ox = p.x, oy = p.y;
    if (m === 'float' || m === 'rain' || m === 'up' || m === 'down') { p.x += p.vx * dt + (look.wobble ? Math.sin(p.age * 2 + p.phase) * 30 * k * dt : 0); p.y += p.vy * dt; }
    else if (m === 'right' || m === 'left') { p.x += p.vx * dt; p.y += look.wobble ? Math.sin(p.age * 3 + p.phase) * 40 * k * dt : 0; }
    else if (m === 'zigzag') { p.x += p.vx * dt; p.y += (Math.floor((p.age + p.phase) * 1.6) % 2 ? 1 : -1) * Math.abs(p.vx) * 0.8 * dt; }
    else if (m === 'bounce') { p.x += p.vx * dt; p.y += p.vy * dt; if (p.x < p.w / 2 || p.x > w - p.w / 2) { p.vx = -p.vx; p.x = Math.max(p.w / 2, Math.min(w - p.w / 2, p.x)); } if (p.y < p.h / 2 || p.y > h - p.h / 2) { p.vy = -p.vy; p.y = Math.max(p.h / 2, Math.min(h - p.h / 2, p.y)); } }
    else if (m === 'drift') { p.vx += rnd(-80, 80) * k * dt; p.vy += rnd(-80, 80) * k * dt; p.x += p.vx * dt; p.y += p.vy * dt; if (p.x < 0 || p.x > w) p.vx = -p.vx; if (p.y < 0 || p.y > h) p.vy = -p.vy; }
    else if (m === 'gravity') {
      if (!p.rest) {
        p.vy += G * k * look.speed / 100 * dt; p.x += p.vx * dt; p.y += p.vy * dt;
        p.x = Math.max(p.w / 2, Math.min(w - p.w / 2, p.x));
        var f = floorUnder(p);
        if (p.y >= f) { p.y = f; if (p.vy > 220 * k) { p.vy = -p.vy * 0.3; p.vx *= 0.6; } else { p.vy = 0; p.vx = 0; p.vr = 0; p.rest = true; } }
      }
    }
    else if (m === 'burst' || m === 'fountain') { p.vy += G * k * 0.6 * dt; p.x += p.vx * dt; p.y += p.vy * dt; }
    else if (m === 'swirl') { p.r += 90 * k * dt * look.speed / 100; var a = p.phase + p.age * 2.4 * look.speed / 100; p.x = p.cx + Math.cos(a) * p.r; p.y = p.cy + Math.sin(a) * p.r; }
    else if (m === 'orbit') { var b = p.phase + p.age * look.speed / 100; p.x = p.cx + Math.cos(b) * p.r * 1.6; p.y = p.cy + Math.sin(b) * p.r; }
    else if (m === 'gather') { var t = Math.min(1, dt * 2.5 * look.speed / 100); p.x += (p.tx - p.x) * t; p.y += (p.ty - p.y) * t; }
    p.rot += p.vr * dt;

    // drawn areas: what happens when an emoji reaches the edge of where it may be
    p.hidden = false;
    var into = p.x > 0 && p.x < w && p.y > 0 && p.y < h && !ok(p, p.x, p.y);
    if (into && m !== 'gather') {
      if (style.edge === 'hide') p.hidden = true;
      else if (style.edge === 'fade') { if (!p.dying) p.dying = p.age; }
      else if (ox > 0 && ox < w && oy > 0 && oy < h && ok(p, ox, oy)) {
        var free = ok(p, p.x, oy) ? 'y' : ok(p, ox, p.y) ? 'x' : 'xy';
        if (free.indexOf('x') !== -1) p.vx = -p.vx;
        if (free.indexOf('y') !== -1) p.vy = -p.vy;
        p.x = ox; p.y = oy;
      } else p.hidden = true; // it came from outside the area: it shows once it is inside
    }
  }

  function draw(p) {
    var look = p.look, a = look.opacity / 100, s = 1;
    if (look.fade) { var left = p.life - p.age; if (left < 1) a *= Math.max(0, left); if (p.age < 0.25) a *= p.age * 4; }
    if (p.dying) a *= Math.max(0, 1 - (p.age - p.dying) * 2.5);
    if (p.move === 'pop') { s = p.age < 0.3 ? p.age / 0.3 * 1.2 : p.age < 0.45 ? 1.2 - (p.age - 0.3) / 0.15 * 0.2 : p.life - p.age < 0.25 ? 1 + (0.25 - (p.life - p.age)) * 2 : 1; }
    if (look.pulse) s *= 1 + Math.sin(p.age * 6 + p.phase) * 0.12;
    p.el.style.opacity = p.hidden ? 0 : a;
    p.el.style.transform = 'translate(' + (p.x - p.w / 2) + 'px,' + (p.y - p.h / 2) + 'px) rotate(' + (p.rot + (look.wobble && !look.spin ? Math.sin(p.age * 3 + p.phase) * 8 : 0)) + 'deg) scale(' + s + ')';
    if (look.trail && !p.rest && !p.hidden && p.age - (p.lastTrail || 0) > 0.09) {
      p.lastTrail = p.age;
      var g = p.el.cloneNode(true);
      g.style.filter = 'none';
      stage.insertBefore(g, stage.firstChild);
      if (g.animate) g.animate([{ opacity: a * 0.4 }, { opacity: 0 }], { duration: 500 }).onfinish = function () { g.remove(); };
      else g.remove();
    }
  }

  function kill(p) { if (p && p.el.parentNode) p.el.remove(); }
  function gone(p) {
    if (p.age >= p.life || p.dying && p.age - p.dying > 0.4) return true;
    var w = W(), h = H(), pad = p.size * 2;
    if (p.move === 'burst' || p.move === 'fountain') return p.y > h + pad && p.vy > 0;
    if (p.move === 'swirl') return p.r > Math.max(w, h);
    return p.move !== 'gravity' && p.move !== 'gather' && p.move !== 'pop' && p.age > 0.5 && (p.x < -pad || p.x > w + pad || p.y < -pad || p.y > h + pad);
  }
  function loop(now) {
    frame = 0;
    var dt = Math.min(0.05, (now - last) / 1000 || 0.016);
    last = now;
    parts = parts.filter(function (p) { step(p, dt); if (gone(p)) { kill(p); return false; } draw(p); return true; });
    if (parts.length) run();
  }
  function run() { if (!frame) { last = performance.now(); frame = requestAnimationFrame(loop); } }
  function clear() { parts.forEach(kill); parts = []; stage.textContent = ''; recent = []; }

  function burst(set, look, count) {
    var list = E.emojisIn(set);
    style.own.forEach(function (o) { if (E.listed(set, { n: o.name })) list.push({ n: o.name }); });
    if (!list.length) return;
    var from = pointOf(style.point);
    for (var i = 0; i < count; i++) {
      var x = list[Math.floor(Math.random() * list.length)];
      (function (emote, n) { setTimeout(function () { spawn(emote, Object.assign({}, look, { move: 'burst', life: Math.min(look.life, 6) }), 1, from); }, n * 12); })(typeof x === 'string' ? { c: x } : x, i);
    }
  }

  function chat(msg) {
    if (!msg || typeof msg !== 'object') return;
    var who = String(msg.platform || '') + '|' + String(msg.user || '').toLowerCase(), now = Date.now() / 1000;
    if (msg.kind === 'tip') ranted[who] = true;
    var sender = { roles: Array.isArray(msg.roles) ? msg.roles : [], ranted: !!ranted[who] };
    // events: a follow, subscription, rant or gift sets off a burst
    var event = { follow: 'onFollow', sub: 'onSub', tip: 'onRant', gift: 'onGift' }[msg.kind];
    if (event && style[event]) burst(style.eventSet, style, style.eventCount);
    var emotes = (Array.isArray(msg.emotes) ? msg.emotes : []).slice(0, 40);
    // own pictures, written by name as :name:
    (Array.isArray(msg.words) ? msg.words : []).forEach(function (w) { var o = style.own.filter(function (x) { return x.name.toLowerCase() === String(w).toLowerCase(); })[0]; if (o) emotes.push({ n: o.name }); });
    if (msg.cmd && style.commandOn && style.command && String(msg.cmd).toLowerCase() === style.command.toLowerCase() && E.whoMay(style.who, sender)) {
      var own = emotes.filter(function (e) { return e.c; }).map(function (e) { return e.c; }).join('');
      burst(own || style.commandSet, style, style.eventCount);
      return;
    }
    var picked = E.pickEmotes(style, sender, emotes);
    if (!picked.length) return;
    var v = viewers[who] || (viewers[who] = { last: 0, times: [] });
    if (style.cooldown && now - v.last < style.cooldown) return;
    v.times = v.times.filter(function (t) { return now - t < 10; });
    picked.forEach(function (x, i) {
      if (style.perViewer && v.times.length >= style.perViewer) return;
      v.times.push(now); v.last = now;
      var key = x.emote.c || x.emote.n;
      var same = recent.filter(function (r) { return r.key === key && now - r.t < style.comboSeconds; }).length + 1;
      recent.push({ key: key, t: now });
      var big = style.grow ? Math.min(2.5, 1 + (same - 1) * 0.15) : 1;
      setTimeout(function () { spawn(x.emote, x.look, big); }, i * 90);
      if (style.combo && same === style.comboCount) {
        recent = recent.filter(function (r) { return r.key !== key; });
        for (var n = 0; n < 12; n++) setTimeout(function () { spawn(x.emote, Object.assign({}, x.look, { move: 'burst' }), 1.6); }, 200 + n * 30);
      }
    });
    if (recent.length > 300) recent = recent.slice(-200);
  }

  function configure(s) {
    var before = JSON.stringify([style.move, style.masks, style.sizeMin, style.sizeMax]);
    style = E.sanitizeStyle(s);
    if (preview && before !== JSON.stringify([style.move, style.masks, style.sizeMin, style.sizeMax])) clear();
  }

  function load() {
    return fetch('/emoji/look?id=' + encodeURIComponent(id), { cache: 'no-store' }).then(function (r) { return r.json(); })
      .then(function (j) { if (j && j.ok) configure(j.style); }, function () { /* keep what is there */ });
  }

  window.EmojiFX = { chat: chat, configure: configure, clear: clear, count: function () { return parts.length; } };
  if (preview) {
    window.addEventListener('message', function (e) {
      var d = e.data; if (!d || typeof d !== 'object') return;
      if (d.type === 'style') configure(d.style);
      else if (d.type === 'chat') chat(d.msg);
      else if (d.type === 'clear') clear();
    });
  } else if (id) {
    load();
    SVLink.open('', id, {
      emoji: function (text) {
        var d; try { d = JSON.parse(text); } catch (e) { return; }
        if (d.do === 'reload') load();
        else if (d.do === 'clear') clear();
        else if (Array.isArray(d.items)) d.items.forEach(chat);
      }
    });
  }
})();
