/*
 * SimpleVoice OBS alert renderer. The same code draws the alert in the OBS browser source and in the style
 * editor's preview, so what you design is what OBS shows.
 *
 * The page only DRAWS what the relay sends: a finished instruction with the items (pictures, videos, texts with
 * the words filled in, sounds) from back to front. It decides nothing and sends nothing. Everything that came
 * from a viewer is put on the page with textContent (never as HTML), and every number is clamped again here.
 *
 * An alert starts only when all its files are ready to play, then everything starts together.
 *
 *   var a = SVAlert.create(containerElement, { mediaUrl: function (name) { return url; } });
 *   a.enqueue(instruction);      // plays one after the other
 *   a.show(instruction); // a still picture for the editor: nothing plays or moves
 *   a.clear();
 */
(function (root) {
  'use strict';

  var STAGE_W = 1920, STAGE_H = 1080, MAX_QUEUE = 25, GAP_MS = 400, LEAD_MS = 100, READY_MAX_MS = 5000;

  function num(v, min, max, def) {
    v = parseFloat(v);
    if (!isFinite(v)) return def;
    return Math.min(max, Math.max(min, v));
  }
  function color(v, def) {
    return (typeof v === 'string' && /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/.test(v)) ? v : def;
  }
  function pick(v, list, def) { return list.indexOf(v) >= 0 ? v : def; }
  function font(v) {
    return (typeof v === 'string' && /^[A-Za-z0-9 _-]{1,60}$/.test(v)) ? '"' + v + '", system-ui, sans-serif' : 'system-ui, sans-serif';
  }
  function colors(list, def) {
    var out = (Array.isArray(list) ? list : []).slice(0, 4).map(function (c) { return color(c, def); });
    return out.length ? out : [def];
  }
  var DIRS = ['lr', 'rl', 'tb', 'bt', 'cw', 'ccw'];

  /* ------------------------------------------------------------------ shapes, as path data */
  function r1(v) { return Math.round(v * 10) / 10; }
  // commands written for a 100 x 100 box, stretched to w x h
  function scaled(d, w, h) {
    return d.replace(/(-?\d+(?:\.\d+)?) (-?\d+(?:\.\d+)?)/g, function (all, x, y) { return r1(x * w / 100) + ' ' + r1(y * h / 100); });
  }
  function poly(points, w, h) {
    return 'M' + points.map(function (p) { return r1(p[0] * w / 100) + ' ' + r1(p[1] * h / 100); }).join(' L') + ' Z';
  }
  function roundRect(w, h, r) {
    r = Math.max(0, Math.min(r, w / 2, h / 2));
    if (!r) return 'M0 0 L' + r1(w) + ' 0 L' + r1(w) + ' ' + r1(h) + ' L0 ' + r1(h) + ' Z';
    var a = 'A' + r1(r) + ' ' + r1(r) + ' 0 0 1 ';
    return 'M' + r1(r) + ' 0 L' + r1(w - r) + ' 0 ' + a + r1(w) + ' ' + r1(r) + ' L' + r1(w) + ' ' + r1(h - r) + ' ' + a + r1(w - r) + ' ' + r1(h) +
      ' L' + r1(r) + ' ' + r1(h) + ' ' + a + '0 ' + r1(h - r) + ' L0 ' + r1(r) + ' ' + a + r1(r) + ' 0 Z';
  }
  function ellipse(cx, cy, rx, ry) {
    var a = 'A' + r1(rx) + ' ' + r1(ry) + ' 0 1 1 ';
    return 'M' + r1(cx - rx) + ' ' + r1(cy) + ' ' + a + r1(cx + rx) + ' ' + r1(cy) + ' ' + a + r1(cx - rx) + ' ' + r1(cy) + ' Z';
  }
  function star(n, inner) {
    var pts = [];
    for (var i = 0; i < n * 2; i++) {
      var a = -Math.PI / 2 + i * Math.PI / n, r = i % 2 ? inner : 50;
      pts.push([50 + Math.cos(a) * r, 50 + Math.sin(a) * r]);
    }
    return pts;
  }
  var SHAPES = ['rect', 'circle', 'oval', 'squircle', 'capsule', 'triangle', 'diamond', 'pentagon', 'hexagon', 'octagon',
    'parallelogram', 'cut', 'star', 'burst', 'heart', 'shield', 'bubble', 'cloud', 'blob', 'ticket'];
  var POINTS = {
    triangle: [[50, 0], [100, 100], [0, 100]],
    diamond: [[50, 0], [100, 50], [50, 100], [0, 50]],
    pentagon: [[50, 0], [100, 38], [81, 100], [19, 100], [0, 38]],
    hexagon: [[25, 0], [75, 0], [100, 50], [75, 100], [25, 100], [0, 50]],
    octagon: [[29, 0], [71, 0], [100, 29], [100, 71], [71, 100], [29, 100], [0, 71], [0, 29]],
    parallelogram: [[18, 0], [100, 0], [82, 100], [0, 100]],
    cut: [[10, 0], [90, 0], [100, 15], [100, 85], [90, 100], [10, 100], [0, 85], [0, 15]]
  };
  var CURVES = {
    squircle: 'M50 0 C90 0 100 10 100 50 C100 90 90 100 50 100 C10 100 0 90 0 50 C0 10 10 0 50 0 Z',
    heart: 'M50 100 C20 76 0 56 0 31 C0 13 12 0 28 0 C38 0 46 6 50 15 C54 6 62 0 72 0 C88 0 100 13 100 31 C100 56 80 76 50 100 Z',
    shield: 'M50 0 C68 9 84 12 100 12 C100 58 83 86 50 100 C17 86 0 58 0 12 C16 12 32 9 50 0 Z',
    bubble: 'M14 0 L86 0 C94 0 100 6 100 14 L100 66 C100 74 94 80 86 80 L42 80 L18 100 L22 80 L14 80 C6 80 0 74 0 66 L0 14 C0 6 6 0 14 0 Z',
    cloud: 'M22 92 C8 92 0 82 0 70 C0 60 7 52 16 50 C12 32 25 20 40 24 C45 8 56 0 68 3 C80 6 86 16 86 30 C95 32 100 42 100 54 C100 62 96 68 90 70 C94 82 84 92 72 90 C66 98 52 100 46 92 C40 98 28 98 22 92 Z',
    blob: 'M55 2 C74 4 96 14 98 36 C100 54 90 62 92 76 C94 92 76 100 58 97 C42 94 30 100 16 90 C2 80 6 66 3 50 C0 34 6 16 24 9 C34 5 43 1 55 2 Z',
    ticket: 'M0 0 L100 0 L100 34 C91 34 88 42 88 50 C88 58 91 66 100 66 L100 100 L0 100 L0 66 C9 66 12 58 12 50 C12 42 9 34 0 34 Z'
  };
  function shapePath(name, w, h, round) {
    if (POINTS[name]) return poly(POINTS[name], w, h);
    if (CURVES[name]) return scaled(CURVES[name], w, h);
    if (name === 'star') return poly(star(5, 22), w, h);
    if (name === 'burst') return poly(star(16, 39), w, h);
    if (name === 'circle') { var r = Math.min(w, h) / 2; return ellipse(w / 2, h / 2, r, r); }
    if (name === 'oval') return ellipse(w / 2, h / 2, w / 2, h / 2);
    if (name === 'capsule') return roundRect(w, h, Math.min(w, h) / 2);
    return roundRect(w, h, round);
  }

  /* ------------------------------------------------------------------ box fill, border and glow, on canvases */
  var CURVE = {
    linear: function (t) { return 1 - t; },
    easein: function (t) { return 1 - t * t; },
    easeout: function (t) { return (1 - t) * (1 - t); },
    smooth: function (t) { return 1 - t * t * (3 - 2 * t); },
    none: function () { return 0.5; }
  };
  function canvas(w, h) {
    var c = document.createElement('canvas');
    c.width = Math.max(1, Math.ceil(w)); c.height = Math.max(1, Math.ceil(h));
    return c;
  }
  // the shape grown outwards by d pixels, in white
  function grown(g, path, d) {
    g.fillStyle = g.strokeStyle = '#fff';
    g.fill(path);
    if (d > 0) { g.lineWidth = d * 2; g.lineJoin = 'round'; g.stroke(path); }
  }
  // Fills a whole canvas with the colors of an effect. area: the shape's box on that canvas. phase: 0..1.
  function paintColors(g, cw, ch, area, cols, moving, dir, phase) {
    var fill = cols[0], i, n = cols.length;
    if (n > 1) {
      var vertical = dir === 'tb' || dir === 'bt';
      if (!moving) {
        fill = g.createLinearGradient(area.x, 0, area.x + area.w, 0);
        for (i = 0; i < n; i++) fill.addColorStop(i / (n - 1), cols[i]);
      } else if ((dir === 'cw' || dir === 'ccw') && g.createConicGradient) {
        fill = g.createConicGradient((dir === 'cw' ? phase : -phase) * Math.PI * 2, area.x + area.w / 2, area.y + area.h / 2);
        for (i = 0; i <= n; i++) fill.addColorStop(i / n, cols[i % n]);
      } else {
        var period = Math.max(40, vertical ? area.h : area.w), length = vertical ? ch : cw;
        var shift = (dir === 'rl' || dir === 'bt' ? 1 - phase : phase) * period;
        var start = shift - period, reps = Math.min(40, Math.ceil(length / period) + 2);
        fill = vertical ? g.createLinearGradient(0, start, 0, start + reps * period) : g.createLinearGradient(start, 0, start + reps * period, 0);
        for (i = 0; i <= reps * n; i++) fill.addColorStop(i / (reps * n), cols[i % n]);
      }
    }
    g.globalCompositeOperation = 'source-over';
    g.fillStyle = fill;
    g.fillRect(0, 0, cw, ch);
  }

  /*
   * rect: the shape's box inside parent (px). d: its path data for that box size. spec: { fill, border, glow,
   * glowFirst, into, fade }. origin: where the parent sits on the stage (to keep canvases no larger than needed).
   * Returns { tick(seconds), moves } or null when there is nothing to draw.
   */
  function effects(parent, rect, d, spec, origin, before) {
    var bo = spec.border || {}, gl = spec.glow || {}, fi = spec.fill || {};
    var bw = bo.style && bo.style !== 'none' ? num(bo.w, 0, 80, 0) : 0;
    var gw = gl.on ? num(gl.w, 0, 150, 0) : 0;
    var into = num(spec.into, 0, 20, 0);
    var hasFill = fi.style && fi.style !== 'none' && num(fi.opacity, 0, 100, 0) > 0;
    if (!bw && !gw && !hasFill) return null;
    var ext = Math.ceil(Math.max(bw, gw * 1.8)) + 4; // both start at the edge and overlap
    // the canvas: the shape and its surroundings, but never far outside the stage
    var x0 = Math.max(rect.x - ext, -origin.x - ext), y0 = Math.max(rect.y - ext, -origin.y - ext);
    var x1 = Math.min(rect.x + rect.w + ext, STAGE_W - origin.x + ext), y1 = Math.min(rect.y + rect.h + ext, STAGE_H - origin.y + ext);
    if (x1 <= x0 || y1 <= y0) return null;
    var cw = Math.ceil(x1 - x0), ch = Math.ceil(y1 - y0);
    var area = { x: rect.x - x0, y: rect.y - y0, w: rect.w, h: rect.h };
    var path = new Path2D();
    path.addPath(new Path2D(d), new DOMMatrix([1, 0, 0, 1, area.x, area.y]));
    var under = [], over = [];

    function layer(list, mask, o, alpha, moving, pulse) {
      list.push({ mask: mask, cols: o.colors, moving: moving && o.colors.length > 1, dir: pick(o.dir, DIRS, 'lr'),
        speed: num(o.speed, 0.5, 30, 4), alpha: alpha, pulse: pulse });
    }
    // the ring inside the picture: along the edge it is solid, at the last pixel (into) it is gone
    function inward() {
      var m = canvas(cw, ch), g = m.getContext('2d'), curve = CURVE[spec.fade] || CURVE.smooth;
      g.save();
      g.clip(path);
      g.lineJoin = 'round';
      for (var k = into; k >= 1; k--) {
        g.lineWidth = k * 2;
        g.globalCompositeOperation = 'destination-out'; g.globalAlpha = 1; g.strokeStyle = '#000'; g.stroke(path);
        g.globalCompositeOperation = 'source-over'; g.globalAlpha = curve(into > 1 ? (k - 1) / (into - 1) : 0); g.strokeStyle = '#fff'; g.stroke(path);
      }
      g.restore();
      return m;
    }
    if (hasFill) {
      var fm = canvas(cw, ch); grown(fm.getContext('2d'), path, 0);
      layer(under, fm, { colors: fi.style === 'one' ? [color(colors(fi.colors, '#000000')[0], '#000000')] : colors(fi.colors, '#000000'), dir: fi.dir, speed: fi.speed },
        num(fi.opacity, 0, 100, 0) / 100, fi.style === 'moving', false);
    }
    function addGlow() {
      if (!gw) return;
      var o = { colors: colors(gl.colors, '#ffffff'), dir: gl.dir, speed: gl.speed }, alpha = num(gl.strength, 0, 100, 60) / 100;
      var m = canvas(cw, ch), g = m.getContext('2d');
      g.filter = 'blur(' + r1(Math.max(1, gw * 0.35)) + 'px)';
      var soft = canvas(cw, ch); grown(soft.getContext('2d'), path, gw * 0.45);
      g.drawImage(soft, 0, 0); g.drawImage(soft, 0, 0);
      g.filter = 'none';
      g.globalCompositeOperation = 'destination-out';
      grown(g, path, 0);
      layer(under, m, o, alpha, !!gl.move, !!gl.pulse);
      if (into) layer(over, inward(), o, alpha, !!gl.move, !!gl.pulse);
    }
    function addBorder() {
      if (!bw) return;
      var cols = colors(bo.colors, '#ffffff');
      if (bo.style === 'one') cols = [cols[0]];
      var o = { colors: cols, dir: bo.dir, speed: bo.speed };
      var m = canvas(cw, ch), g = m.getContext('2d');
      grown(g, path, bw);
      g.globalCompositeOperation = 'destination-out';
      grown(g, path, 0);
      layer(under, m, o, 1, bo.style === 'animated', false);
      if (into) layer(over, inward(), o, 1, bo.style === 'animated', false);
    }
    // what is added last lies on top
    if (spec.glowFirst) { addBorder(); addGlow(); } else { addGlow(); addBorder(); }

    var temp = canvas(cw, ch), tg = temp.getContext('2d');
    function make(list, onTop) {
      if (!list.length) return null;
      var c = canvas(cw, ch);
      c.className = 'sv-fx';
      c.style.left = x0 + 'px'; c.style.top = y0 + 'px';
      if (onTop) parent.appendChild(c); else parent.insertBefore(c, before || parent.firstChild);
      return { el: c, list: list };
    }
    var sheets = [make(under, false), make(over, true)].filter(Boolean);
    function tick(t) {
      sheets.forEach(function (s) {
        var g = s.el.getContext('2d');
        g.clearRect(0, 0, cw, ch);
        s.list.forEach(function (l) {
          tg.globalCompositeOperation = 'source-over';
          tg.clearRect(0, 0, cw, ch);
          paintColors(tg, cw, ch, area, l.cols, l.moving, l.dir, (t / l.speed) % 1);
          tg.globalCompositeOperation = 'destination-in';
          tg.drawImage(l.mask, 0, 0);
          g.globalAlpha = l.alpha * (l.pulse ? 0.6 + 0.4 * Math.sin(t / l.speed * Math.PI * 4) : 1);
          g.drawImage(temp, 0, 0);
          g.globalAlpha = 1;
        });
      });
    }
    tick(0);
    return { tick: tick, moves: under.concat(over).some(function (l) { return l.moving || l.pulse; }) };
  }

  var styleEl = null;
  function ensureStyle() {
    if (styleEl) return;
    styleEl = document.createElement('style');
    styleEl.textContent =
      '.sv-stage { position: absolute; left: 0; top: 0; width: ' + STAGE_W + 'px; height: ' + STAGE_H + 'px; transform-origin: 0 0; overflow: hidden; pointer-events: none; }' +
      '.sv-item { position: absolute; left: 0; top: 0; width: 100%; height: 100%; }' +
      '.sv-part { position: absolute; }' +
      '.sv-clip { position: absolute; overflow: hidden; }' +
      '.sv-media { display: block; width: 100%; height: 100%; }' +
      '.sv-fx { position: absolute; pointer-events: none; }' +
      '.sv-text { display: flex; align-items: center; }' +
      '.sv-wrap { position: relative; max-width: 100%; box-sizing: border-box; }' +
      '.sv-line { position: relative; margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; paint-order: stroke fill; }';
    document.head.appendChild(styleEl);
  }

  // in and out movements: [from, to] as Web Animations keyframes
  function frames(name, out) {
    var d = 140, k;
    switch (name) {
      case 'fade': k = [{ opacity: 0 }, { opacity: 1 }]; break;
      case 'slideup': k = [{ opacity: 0, transform: 'translateY(' + d + 'px)' }, { opacity: 1, transform: 'none' }]; break;
      case 'slidedown': k = [{ opacity: 0, transform: 'translateY(-' + d + 'px)' }, { opacity: 1, transform: 'none' }]; break;
      case 'slideleft': k = [{ opacity: 0, transform: 'translateX(' + d + 'px)' }, { opacity: 1, transform: 'none' }]; break;
      case 'slideright': k = [{ opacity: 0, transform: 'translateX(-' + d + 'px)' }, { opacity: 1, transform: 'none' }]; break;
      case 'zoom': k = [{ opacity: 0, transform: 'scale(0.6)' }, { opacity: 1, transform: 'none' }]; break;
      case 'bounce': k = [{ opacity: 0, transform: 'translateY(-' + d + 'px)', offset: 0 }, { opacity: 1, transform: 'translateY(0)', offset: 0.55 },
        { transform: 'translateY(-30px)', offset: 0.72 }, { transform: 'translateY(0)', offset: 0.88 }, { transform: 'translateY(-8px)', offset: 0.95 }, { transform: 'none', offset: 1 }]; break;
      default: return null;
    }
    if (out) {
      if (name === 'bounce') k = [{ opacity: 1, transform: 'none' }, { opacity: 0, transform: 'scale(0.6)' }];
      else k = k.slice().reverse();
    }
    return k;
  }

  function box(parent, cls) {
    var e = document.createElement('div');
    if (cls) e.className = cls;
    parent.appendChild(e);
    return e;
  }

  // Limits in % of the stage, the same as sanitizeItem in alerts_items.go and the editor:
  // a text box x/y -50..150, w/h 1..200; a media box x/y -600..600, w/h 1..600
  // (a tall picture made as wide as the stage is more than 300 % high).
  var TEXT_LIMITS = { pos: 50, posMax: 150, sizeMax: 200 };
  var MEDIA_LIMITS = { pos: 600, posMax: 600, sizeMax: 600 };

  function rectOf(o, dx, dy, dw, dh, lim) {
    return {
      x: num(o.x, -lim.pos, lim.posMax, dx) / 100 * STAGE_W, y: num(o.y, -lim.pos, lim.posMax, dy) / 100 * STAGE_H,
      w: num(o.w, 1, lim.sizeMax, dw) / 100 * STAGE_W, h: num(o.h, 1, lim.sizeMax, dh) / 100 * STAGE_H
    };
  }
  function place(el, r) { el.style.left = r.x + 'px'; el.style.top = r.y + 'px'; el.style.width = r.w + 'px'; el.style.height = r.h + 'px'; }

  function once(el, names) {
    return new Promise(function (res) { names.forEach(function (n) { el.addEventListener(n, function () { res(); }); }); });
  }

  /* ------------------------------------------------------------------ the three kinds of item */
  // Each gives back { ready, start, ended, stop }; draw() adds the effects once the sizes are known.
  // resolves when a video or sound has played the asked number of times
  function plays(el, times) {
    return new Promise(function (res) {
      var n = 0;
      el.addEventListener('error', function () { res(); });
      el.addEventListener('ended', function () {
        if (++n >= times) return res();
        try { el.currentTime = 0; } catch (e) { return res(); }
        var p = el.play();
        if (p && p.catch) p.catch(function () { res(); });
      });
    });
  }

  function mediaPart(item, m, still, mediaUrl, fx, times) {
    var video = m.kind === 'video';
    var holder = box(item, 'sv-part'), r = rectOf(m, 0, 0, 100, 100, MEDIA_LIMITS);
    place(holder, r);
    var clip = box(holder, 'sv-clip'), el = document.createElement(video ? 'video' : 'img');
    el.className = 'sv-media';
    var ready, ended = null;
    if (video) {
      el.playsInline = true;
      el.preload = still ? 'metadata' : 'auto';
      el.volume = num(m.volume, 0, 100, 80) / 100;
      if (still) {
        el.muted = true;
        el.addEventListener('loadedmetadata', function () { try { el.currentTime = Math.min(0.1, el.duration || 0); } catch (e) { /* the first frame is enough */ } });
      }
      ready = once(el, still ? ['loadeddata', 'error'] : ['canplaythrough', 'error']);
      ended = plays(el, times);
    } else {
      ready = once(el, ['load', 'error']);
    }
    var shape = pick(m.shape, SHAPES, 'rect'), fit = pick(m.fit, ['contain', 'cover', 'fill'], 'contain');
    // where the picture really shows: that is what the shape, the border and the glow hug
    function arrange() {
      var nw = video ? el.videoWidth : el.naturalWidth, nh = video ? el.videoHeight : el.naturalHeight;
      var v = { x: 0, y: 0, w: r.w, h: r.h };
      if (fit === 'contain' && nw && nh) {
        var k = Math.min(r.w / nw, r.h / nh);
        v = { x: (r.w - nw * k) / 2, y: (r.h - nh * k) / 2, w: nw * k, h: nh * k };
      }
      var square = m.keepShape && shape !== 'rect';
      if (square) {
        var side = Math.min(v.w, v.h);
        v = { x: v.x + (v.w - side) / 2, y: v.y + (v.h - side) / 2, w: side, h: side };
      }
      place(clip, v);
      el.style.objectFit = square ? 'cover' : fit === 'contain' ? 'fill' : fit;
      var d = shapePath(shape, v.w, v.h, num(m.round, 0, 400, 0));
      if (shape !== 'rect' || num(m.round, 0, 400, 0) > 0) clip.style.clipPath = 'path("' + d + '")';
      return { rect: v, d: d };
    }
    el.src = mediaUrl(m.name);
    clip.appendChild(el);
    return {
      ready: ready, ended: ended,
      draw: function () {
        var a = arrange();
        fx(effects(holder, a.rect, a.d, { border: m.border, glow: m.glow, glowFirst: !!m.glowFirst, into: m.into, fade: m.fade }, r, clip));
      },
      start: function () {
        if (!video) return;
        var p = el.play();
        if (p && p.catch) p.catch(function () { el.muted = true; el.play().catch(function () {}); });
      },
      stop: function () { try { if (video) el.pause(); el.removeAttribute('src'); if (video) el.load(); } catch (e) { /* ignore */ } }
    };
  }

  function soundPart(m, mediaUrl, times) {
    var au = new Audio();
    au.preload = 'auto';
    var ready = once(au, ['canplaythrough', 'error']), ended = plays(au, times);
    au.volume = num(m.volume, 0, 100, 80) / 100;
    au.src = mediaUrl(m.name);
    return {
      ready: ready, ended: ended, draw: function () {},
      start: function () { au.play().catch(function () {}); },
      stop: function () { au.pause(); au.removeAttribute('src'); }
    };
  }

  function textPart(item, t, fx) {
    var tb = box(item, 'sv-part sv-text'), r = rectOf(t, 10, 70, 80, 20, TEXT_LIMITS);
    place(tb, r);
    var al = pick(t.align, ['left', 'center', 'right'], 'center');
    tb.style.justifyContent = al === 'left' ? 'flex-start' : al === 'right' ? 'flex-end' : 'center';
    var fill = t.box || {}, wrap = box(tb, 'sv-wrap');
    wrap.style.padding = num(fill.pad, 0, 200, 0) + 'px';
    var line = box(wrap, 'sv-line');
    line.style.fontFamily = font(t.font);
    line.style.fontSize = num(t.size, 8, 400, 64) + 'px';
    line.style.fontWeight = pick(String(t.weight), ['400', '500', '600', '700', '800', '900'], '700');
    line.style.fontStyle = t.italic ? 'italic' : 'normal';
    line.style.lineHeight = '1.2';
    line.style.color = color(t.color, '#ffffff');
    line.style.textAlign = al;
    var ow = num(t.outline, 0, 30, 0);
    if (ow > 0) line.style.webkitTextStroke = ow * 2 + 'px ' + color(t.outlineColor, '#000000');
    if (t.shadow) line.style.textShadow = '0 4px 12px rgba(0,0,0,.65)';
    var hl = color(t.hl, '');
    (Array.isArray(t.parts) ? t.parts : []).slice(0, 80).forEach(function (p) {
      if (!p || typeof p.t !== 'string') return;
      var sp = document.createElement('span');
      sp.textContent = p.t; // viewer text: never HTML
      if (p.h && hl) sp.style.color = hl;
      line.appendChild(sp);
    });
    return {
      ready: Promise.resolve(), ended: null,
      draw: function () {
        var rect = { x: wrap.offsetLeft, y: wrap.offsetTop, w: wrap.offsetWidth, h: wrap.offsetHeight };
        var d = roundRect(rect.w, rect.h, num(fill.radius, 0, 200, 0));
        fx(effects(tb, rect, d, { fill: fill, border: t.border, glow: t.glow, glowFirst: !!t.glowFirst }, r, wrap));
        wrap.style.zIndex = 0;
      },
      start: function () {}, stop: function () {}
    };
  }

  function create(container, opts) {
    ensureStyle();
    opts = opts || {};
    var mediaUrl = opts.mediaUrl || function (n) { return n; };
    var stage = document.createElement('div');
    stage.className = 'sv-stage';
    container.appendChild(stage);

    function fit() {
      var w = container.clientWidth || STAGE_W, h = container.clientHeight || STAGE_H;
      var k = Math.min(w / STAGE_W, h / STAGE_H);
      stage.style.transform = 'scale(' + k + ')';
      stage.style.left = Math.max(0, (w - STAGE_W * k) / 2) + 'px';
      stage.style.top = Math.max(0, (h - STAGE_H * k) / 2) + 'px';
    }
    fit();
    if (typeof ResizeObserver === 'function') new ResizeObserver(function () { requestAnimationFrame(fit); }).observe(container);
    else window.addEventListener('resize', fit);

    var queue = [], busy = false, current = null, dead = false;

    // still = the editor's picture: nothing plays, nothing moves, nothing makes a sound
    function build(ins, still) {
      var item = box(stage, 'sv-item');
      var parts = [], ticking = [], frame = 0, gone = false, times = num(ins.loops, 1, 50, 1);
      function fx(e) { if (e && e.moves) ticking.push(e); }
      (Array.isArray(ins.items) ? ins.items : []).slice(0, 24).forEach(function (m) {
        if (!m) return;
        if (m.type === 'text') parts.push(textPart(item, m, fx));
        else if (typeof m.name !== 'string' || !m.name) return;
        else if (m.type === 'media') parts.push(mediaPart(item, m, still, mediaUrl, fx, times));
        else if (m.type === 'sound' && !still) parts.push(soundPart(m, mediaUrl, times));
      });
      var ready = Promise.race([
        Promise.all(parts.map(function (p) { return p.ready; })),
        new Promise(function (res) { setTimeout(res, READY_MAX_MS); })
      ]).then(function () {
        if (gone) return;
        parts.forEach(function (p) { p.draw(); });
      });
      var ends = parts.map(function (p) { return p.ended; }).filter(Boolean);
      return {
        el: item,
        ready: ready,
        ended: ends.length ? Promise.all(ends) : null,
        start: function () {
          parts.forEach(function (p) { p.start(); });
          if (!ticking.length) return;
          var t0 = performance.now();
          (function step() {
            if (gone) return;
            var t = (performance.now() - t0) / 1000;
            ticking.forEach(function (e) { e.tick(t); });
            frame = requestAnimationFrame(step);
          })();
        },
        stop: function () {
          gone = true;
          cancelAnimationFrame(frame);
          parts.forEach(function (p) { p.stop(); });
          if (item.parentNode) item.parentNode.removeChild(item);
        }
      };
    }

    function play(ins) {
      return new Promise(function (resolve) {
        if (dead) return resolve();
        var it = build(ins);
        it.ins = ins;
        current = it;
        it.el.style.visibility = 'hidden';
        var a = ins.anim || {};
        var ms = num(a.ms, 0, 3000, 500);
        var dur = num(ins.dur, 1000, 120000, 6000);
        var done = false;
        function finish() {
          if (done) return;
          done = true;
          var ko = frames(pick(a.out, ['none', 'fade', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom'], 'fade'), true);
          var go = function () {
            it.stop();
            // the page may want to say something after this alert (the donation voice); the next alert waits for it
            var more = opts.after && it.shown ? opts.after(ins) : null;
            var end = function () { if (current === it) current = null; resolve(); };
            if (more) more.then(end, end); else end();
          };
          if (ko && ms > 0 && it.el.animate && it.el.style.visibility !== 'hidden') {
            var an = it.el.animate(ko, { duration: ms, easing: 'ease-in', fill: 'forwards' });
            an.onfinish = go;
            an.oncancel = go;
          } else go();
        }
        it.finish = finish;
        function show() {
          if (done) return;
          it.shown = true;
          it.el.style.visibility = '';
          var ki = frames(pick(a.in, ['none', 'fade', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom', 'bounce'], 'fade'), false);
          if (ki && ms > 0 && it.el.animate) it.el.animate(ki, { duration: ms, easing: 'ease-out', fill: 'backwards' });
          it.start();
          if (ins.endWithMedia && it.ended) {
            it.ended.then(function () { setTimeout(finish, 300); });
            setTimeout(finish, Math.min(1800000, 180000 * num(ins.loops, 1, 50, 1))); // never stuck
          } else {
            setTimeout(finish, dur);
          }
        }
        it.ready.then(function () { setTimeout(function () {
          if (done) return;
          // ... or before it
          var first = opts.before ? opts.before(ins) : null;
          if (first) first.then(show, show); else show();
        }, LEAD_MS); });
      });
    }

    function pump() {
      if (busy || dead) return;
      var ins = queue.shift();
      if (!ins) return;
      busy = true;
      play(ins).then(function () {
        setTimeout(function () { busy = false; pump(); }, GAP_MS);
      });
    }

    return {
      enqueue: function (ins) {
        if (!ins || typeof ins !== 'object') return;
        if (queue.length >= MAX_QUEUE) queue.shift();
        queue.push(ins);
        pump();
      },
      // the alert on screen now, if it fits
      showing: function (fits) { return current && current.shown && current.ins && fits(current.ins) ? current.ins : null; },
      // is an alert that fits playing or waiting?
      has: function (fits) { return !!(current && current.ins && fits(current.ins)) || queue.some(fits); },
      // the editor's still picture of one alert; it stays until the next show() or clear()
      show: function (ins) {
        queue = [];
        var old = current;
        current = ins && typeof ins === 'object' ? build(ins, true) : null;
        if (!old) return;
        // the old picture stays until the new one is drawn, so the editor does not flicker
        if (current) {
          current.el.style.visibility = 'hidden';
          var next = current;
          next.ready.then(function () { next.el.style.visibility = ''; old.stop(); });
        } else old.stop();
      },
      clear: function () {
        queue = [];
        if (current && current.finish) current.finish();
      },
      destroy: function () {
        dead = true;
        queue = [];
        if (current) current.stop();
        if (stage.parentNode) stage.parentNode.removeChild(stage);
      },
      busy: function () { return busy; }
    };
  }

  root.SVAlert = { create: create, shapePath: shapePath, SHAPES: SHAPES, STAGE_W: STAGE_W, STAGE_H: STAGE_H };
})(window);
