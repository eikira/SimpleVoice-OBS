/*
 * SimpleVoice OBS alert renderer. The same code draws the alert in the OBS browser source and in the style
 * editor's preview, so what you design is what OBS shows.
 *
 * The page only DRAWS what the relay sends: a finished instruction with the media file name, the filled text
 * and the look. It decides nothing and sends nothing. Everything that came from a viewer is put on the page
 * with textContent (never as HTML), and every number is clamped again here.
 *
 *   var a = SVAlert.create(containerElement, { mediaUrl: function (name) { return url; } });
 *   a.enqueue(instruction);      // plays one after the other
 *   a.show(instruction); // a still picture for the editor: nothing plays or moves
 *   a.clear();
 */
(function (root) {
  'use strict';

  var STAGE_W = 1920, STAGE_H = 1080, MAX_QUEUE = 25, GAP_MS = 400;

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

  var styleEl = null;
  function ensureStyle() {
    if (styleEl) return;
    styleEl = document.createElement('style');
    styleEl.textContent =
      '@keyframes svborder { from { background-position: 0% 50%; } to { background-position: 300% 50%; } }' +
      '.sv-stage { position: absolute; left: 0; top: 0; width: ' + STAGE_W + 'px; height: ' + STAGE_H + 'px; transform-origin: 0 0; overflow: hidden; pointer-events: none; }' +
      '.sv-item { position: absolute; left: 0; top: 0; width: 100%; height: 100%; }' +
      '.sv-media { position: absolute; display: block; }' +
      '.sv-text { position: absolute; display: flex; align-items: center; overflow: hidden; }' +
      '.sv-wrap { max-width: 100%; box-sizing: border-box; }' +
      '.sv-box { box-sizing: border-box; max-width: 100%; }' +
      '.sv-line { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; paint-order: stroke fill; }';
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

  // Limits in % of the stage, the same as sanitizeStyle in alerts.go and the editor:
  // a text box x/y -50..150, w/h 1..200; a media box x/y -600..600, w/h 1..600
  // (a tall picture made as wide as the stage is more than 300 % high).
  var TEXT_LIMITS = { pos: 50, posMax: 150, sizeMax: 200 };
  var MEDIA_LIMITS = { pos: 600, posMax: 600, sizeMax: 600 };

  function rect(el, o, dx, dy, dw, dh, lim) {
    el.style.left = num(o.x, -lim.pos, lim.posMax, dx) / 100 * STAGE_W + 'px';
    el.style.top = num(o.y, -lim.pos, lim.posMax, dy) / 100 * STAGE_H + 'px';
    el.style.width = num(o.w, 1, lim.sizeMax, dw) / 100 * STAGE_W + 'px';
    el.style.height = num(o.h, 1, lim.sizeMax, dh) / 100 * STAGE_H + 'px';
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
    if (typeof ResizeObserver === 'function') new ResizeObserver(fit).observe(container);
    else window.addEventListener('resize', fit);

    var queue = [], busy = false, current = null, dead = false;

    // still = the editor's picture: nothing plays, nothing moves, nothing makes a sound
    function build(ins, still) {
      var item = box(stage, 'sv-item');
      var cleanup = [];
      var endPromise = null; // resolves when the media says it is over
      var m = ins.media, t = ins.text;

      if (m && typeof m.name === 'string' && m.name) {
        var type = pick(m.type, ['video', 'image', 'audio'], 'image');
        var vol = num(ins.volume, 0, 100, 80) / 100;
        if (type === 'image' || type === 'video') {
          var el = document.createElement(type === 'video' ? 'video' : 'img');
          el.className = 'sv-media';
          rect(el, m, 0, 0, 100, 100, MEDIA_LIMITS);
          el.style.objectFit = pick(m.fit, ['contain', 'cover', 'fill'], 'contain');
          if (type === 'video') {
            el.playsInline = true;
            el.preload = still ? 'metadata' : 'auto';
            el.volume = vol;
            if (still) {
              el.muted = true;
              el.addEventListener('loadedmetadata', function () { try { el.currentTime = Math.min(0.1, el.duration || 0); } catch (e) { /* the first frame is enough */ } });
            }
            endPromise = new Promise(function (res) {
              el.addEventListener('ended', res);
              el.addEventListener('error', res);
            });
          }
          el.src = mediaUrl(m.name);
          item.appendChild(el);
          if (type === 'video' && !still) {
            var p = el.play();
            if (p && p.catch) p.catch(function () { el.muted = true; el.play().catch(function () {}); });
          }
          cleanup.push(function () { try { if (type === 'video') el.pause(); el.removeAttribute('src'); if (type === 'video') el.load(); } catch (e) { /* ignore */ } });
        } else if (!still) {
          var au = new Audio(mediaUrl(m.name));
          au.volume = vol;
          endPromise = new Promise(function (res) { au.addEventListener('ended', res); au.addEventListener('error', res); });
          au.play().catch(function () {});
          cleanup.push(function () { au.pause(); });
        }
      }
      if (!still && ins.sound && typeof ins.sound.name === 'string' && ins.sound.name) {
        var s = new Audio(mediaUrl(ins.sound.name));
        s.volume = num(ins.volume, 0, 100, 80) / 100;
        s.play().catch(function () {});
        cleanup.push(function () { s.pause(); });
      }

      if (t && Array.isArray(t.parts) && t.parts.length) {
        var tb = box(item, 'sv-text');
        rect(tb, t, 10, 70, 80, 20, TEXT_LIMITS);
        var al = pick(t.align, ['left', 'center', 'right'], 'center');
        tb.style.justifyContent = al === 'left' ? 'flex-start' : al === 'right' ? 'flex-end' : 'center';
        var bd = ins.border || {}, bx = ins.box || {};
        var bw = num(bd.w, 0, 40, 0), radius = num(bx.radius, 0, 200, 0);
        var wrap = box(tb, 'sv-wrap');
        var bstyle = pick(bd.style, ['none', 'solid', 'multi', 'animated'], 'none');
        var cols = (Array.isArray(bd.colors) ? bd.colors : []).slice(0, 4).map(function (c) { return color(c, '#ffffff'); });
        if (!cols.length) cols = ['#ffffff'];
        if (bstyle !== 'none' && bw > 0) {
          wrap.style.padding = bw + 'px';
          wrap.style.borderRadius = radius + bw + 'px';
          if (bstyle === 'solid') wrap.style.background = cols[0];
          else {
            var list = cols.length > 1 ? cols : [cols[0], cols[0]];
            var g = list.concat([list[0]]).join(',');
            wrap.style.background = 'linear-gradient(90deg,' + g + ')';
            if (bstyle === 'animated' && !still) {
              wrap.style.backgroundSize = '300% 100%';
              wrap.style.animation = 'svborder ' + num(bd.speed, 0.5, 30, 4) + 's linear infinite';
            }
          }
        }
        var inner = box(wrap, 'sv-box');
        inner.style.borderRadius = radius + 'px';
        inner.style.padding = num(bx.pad, 0, 200, 0) + 'px';
        var bc = color(bx.color, '#000000');
        var op = num(bx.opacity, 0, 100, 0) / 100;
        if (op > 0) {
          var r = parseInt(bc.slice(1, 3), 16), gr = parseInt(bc.slice(3, 5), 16), b = parseInt(bc.slice(5, 7), 16);
          inner.style.background = 'rgba(' + r + ',' + gr + ',' + b + ',' + op + ')';
        }
        var line = box(inner, 'sv-line');
        line.style.fontFamily = font(t.font);
        line.style.fontSize = num(t.size, 8, 400, 64) + 'px';
        line.style.fontWeight = pick(String(t.weight), ['400', '500', '600', '700', '800', '900'], '700');
        line.style.fontStyle = t.italic ? 'italic' : 'normal';
        line.style.lineHeight = '1.2';
        line.style.color = color(t.color, '#ffffff');
        line.style.textAlign = al;
        var ow = num(t.outline, 0, 30, 0);
        if (ow > 0) {
          line.style.webkitTextStroke = ow * 2 + 'px ' + color(t.outlineColor, '#000000');
        }
        if (t.shadow) line.style.textShadow = '0 4px 12px rgba(0,0,0,.65)';
        var hl = color(t.hl, '');
        t.parts.slice(0, 40).forEach(function (p) {
          if (!p || typeof p.t !== 'string') return;
          var sp = document.createElement('span');
          sp.textContent = p.t; // viewer text: never HTML
          if (p.h && hl) sp.style.color = hl;
          line.appendChild(sp);
        });
      }
      return { el: item, cleanup: cleanup, ended: endPromise };
    }

    function play(ins) {
      return new Promise(function (resolve) {
        if (dead) return resolve();
        var it = build(ins);
        current = it;
        var a = ins.anim || {};
        var ms = num(a.ms, 0, 3000, 500);
        var dur = num(ins.dur, 1000, 120000, 6000);
        var done = false;
        function finish() {
          if (done) return;
          done = true;
          var ko = frames(pick(a.out, ['none', 'fade', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom'], 'fade'), true);
          var go = function () {
            it.cleanup.forEach(function (f) { f(); });
            if (it.el.parentNode) it.el.parentNode.removeChild(it.el);
            if (current === it) current = null;
            resolve();
          };
          if (ko && ms > 0 && it.el.animate) {
            var an = it.el.animate(ko, { duration: ms, easing: 'ease-in', fill: 'forwards' });
            an.onfinish = go;
            an.oncancel = go;
          } else go();
        }
        it.finish = finish;
        var ki = frames(pick(a.in, ['none', 'fade', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom', 'bounce'], 'fade'), false);
        if (ki && ms > 0 && it.el.animate) it.el.animate(ki, { duration: ms, easing: 'ease-out', fill: 'backwards' });
        if (ins.endWithMedia && it.ended) {
          it.ended.then(function () { setTimeout(finish, 300); });
          setTimeout(finish, 180000); // never stuck
        } else {
          setTimeout(finish, dur);
        }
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
      // the editor's still picture of one alert; it stays until the next show() or clear()
      show: function (ins) {
        queue = [];
        if (current) { current.cleanup.forEach(function (f) { f(); }); if (current.el.parentNode) current.el.parentNode.removeChild(current.el); }
        current = ins && typeof ins === 'object' ? build(ins, true) : null;
      },
      clear: function () {
        queue = [];
        if (current && current.finish) current.finish();
      },
      destroy: function () {
        dead = true;
        queue = [];
        if (current) { current.cleanup.forEach(function (f) { f(); }); }
        if (stage.parentNode) stage.parentNode.removeChild(stage);
      },
      busy: function () { return busy; }
    };
  }

  root.SVAlert = { create: create, STAGE_W: STAGE_W, STAGE_H: STAGE_H };
})(window);
