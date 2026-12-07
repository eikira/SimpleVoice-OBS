/* SimpleVoice control panel: the style editor. It opens in place of a platform's alert list.
   Stage with the layers on the left, the settings of the chosen layer on the right.
   A style is saved by itself as soon as it has a name. "Discard" goes back to how it was when the editor opened; "Save style" saves and stays; "Back" returns to the alerts. */
(function () {
  'use strict';
  var SV = window.SV, $ = SV.$, el = SV.el;
  var amountLabel = { tip: 'Amount', gift: 'Gifted subs', raid: 'Viewers', sub: 'Months' };
  var fonts = ['system-ui', 'Arial', 'Verdana', 'Trebuchet MS', 'Georgia', 'Times New Roman', 'Courier New', 'Impact', 'Comic Sans MS', 'Segoe UI', 'Helvetica'];
  var animIn = ['fade', 'none', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom', 'bounce'];
  var animOut = ['fade', 'none', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom'];
  var mediaKind = { video: 'Video', audio: 'Sound', image: 'Picture', anim: 'Animated picture' };

  SV.alerts = { open: open };

  function debounce(f, ms) { var t; return function () { clearTimeout(t); t = setTimeout(f, ms); }; }

  function open(p, style, kind) {
    var data = SV.platformData(), host = SV.platformHost(p);
    var original = style ? JSON.parse(JSON.stringify(style)) : null;
    var s = style ? JSON.parse(JSON.stringify(style)) : Object.assign({}, data.defaults[p][kind], { id: '', name: '', enabled: true });
    var kindLabel = (data.kinds[p].filter(function (k) { return k.id === kind; })[0] || {}).label || '';
    var layer = 'style', dirty = false, saving = null, closed = false;
    var unit = '%';                                          // how positions and sizes are shown: % of the picture or pixels of a 1920x1080 picture
    var locks = { media: { h: false, v: false }, text: { h: false, v: false } }; // movement locks: for this editing session only
    var STAGE_W = 1920, STAGE_H = 1080;
    var MEDIA_MAX = 600, TEXT_MAX = 200;                     // the largest box in % (the relay keeps the same limits)

    SV.platformEditor(p, true);
    host.textContent = '';

    // ---- header ----
    var crumb = el('div', 'crumb'), home = el('a', null, SV.names[p]), alerts = el('a', null, 'Alerts'), here = el('span');
    home.href = alerts.href = '#' + p;
    home.onclick = alerts.onclick = function (e) { e.preventDefault(); close(); };
    crumb.append(home, document.createTextNode(' › '), alerts, document.createTextNode(' › '), here);
    var head = el('div', 'head'), title = el('h1'), acts = el('div', 'acts');
    var test = el('button', null, 'Test alert'), discard = el('button', null, 'Discard'), done = el('button', 'main', 'Save style'), back = el('button', null, 'Back');
    acts.append(test, discard, done, back);
    head.append(title, acts);
    var msg = el('div', 'small');
    function names() { var n = s.name.trim() || 'New style'; title.textContent = n; here.textContent = n + ' (' + kindLabel + ')'; }
    names();

    // ---- left: stage, add buttons, layers ----
    var left = el('div', 'left'), stage = el('div', 'stage');
    var live = el('div'); live.style.cssText = 'position:absolute;inset:0'; stage.append(live);
    var handles = el('div'); handles.style.cssText = 'position:absolute;inset:0'; stage.append(handles);
    var adds = el('div', 'row');
    var addMedia = el('button', null, 'Add media (video, GIF, WebP, PNG)'), addText = el('button', null, 'Add text'), addSound = el('button', null, 'Add sound');
    adds.append(addMedia, addText, addSound);
    var layersBox = el('div', 'layers');
    left.append(stage, adds, layersBox);
    var right = el('div', 'right card');
    var ed = el('div', 'ed'); ed.append(left, right);
    host.append(crumb, head, msg, ed);

    var player = SVAlert.create(live, { mediaUrl: function (n) { return '/api/media/file?name=' + encodeURIComponent(n); } });

    // ---- saving ----
    function persist() {
      if (!s.name.trim()) { msg.className = 'small'; msg.textContent = 'Give the style a name. It is saved by itself from then on.'; return Promise.resolve(false); }
      if (saving) return saving.then(persist);
      saving = SV.post('/api/alerts/style', s).then(function (r) {
        saving = null;
        if (!r.ok) { msg.className = 'small warn'; msg.textContent = r.j.error || 'It did not work.'; return false; }
        s.id = r.j.style.id; msg.className = 'small'; msg.textContent = 'Saved';
        return true;
      });
      return saving;
    }
    var autosave = debounce(persist, 700);
    var restage = debounce(stageDraw, 250);
    function changed() { dirty = true; names(); autosave(); restage(); }

    function close() {
      if (closed) return;
      closed = true; clearInterval(poll); drawer(false); player.destroy();
      SV.platformEditor(p, false);
    }
    done.onclick = function () { persist(); };   // only saves: Back goes to the alerts
    back.onclick = function () { (s.name.trim() ? persist() : Promise.resolve(true)).then(function (ok) { if (ok) close(); }); };
    discard.onclick = function () {
      if (dirty && !confirm('Throw away your changes to this style?')) return;
      var undo = !s.id ? Promise.resolve() : original ? SV.post('/api/alerts/style', original) : SV.post('/api/alerts/style/delete', { id: s.id });
      undo.then(close);
    };
    test.onclick = function () {
      SV.post('/api/alerts/test', { style: s }).then(function (r) {
        msg.className = r.ok ? 'small' : 'small warn';
        msg.textContent = r.ok ? (r.j.listeners ? 'Sent to OBS.' : 'OBS has no page open right now.') : (r.j.error || 'It did not work.');
      });
    };

    // ---- field helpers ----
    function field(label, input, wide) { var l = el('label', 'f' + (wide ? ' wide' : '')); l.append(document.createTextNode(label), input); return l; }
    function text(key, o) {
      var i = el('input'); i.type = 'text'; i.value = s[key] == null ? '' : s[key];
      if (o && o.max) i.maxLength = o.max;
      if (o && o.list) i.setAttribute('list', o.list);
      if (o && o.ph) i.placeholder = o.ph;
      i.oninput = function () { s[key] = i.value; changed(); };
      return i;
    }
    function num(key, min, max, step) {
      var i = el('input'); i.type = 'number'; i.min = min; i.max = max; i.step = step || 1; i.value = s[key];
      i.oninput = function () { var n = parseFloat(i.value); if (isFinite(n)) { s[key] = n; changed(); } };
      return i;
    }
    function sel(key, opts) {
      var i = el('select');
      opts.forEach(function (o) { var op = el('option', null, Array.isArray(o) ? o[1] : o); op.value = Array.isArray(o) ? o[0] : o; i.append(op); });
      var isNum = typeof s[key] === 'number'; i.value = String(s[key]);
      i.onchange = function () { s[key] = isNum ? parseFloat(i.value) : i.value; changed(); };
      return i;
    }
    function col(key) { var i = el('input'); i.type = 'color'; i.value = (s[key] || '#ffffff').slice(0, 7); i.oninput = function () { s[key] = i.value; changed(); }; return i; }
    function chk(key, label) {
      var l = el('label', 'f inline wide'), i = el('input'); i.type = 'checkbox'; i.checked = !!s[key];
      i.onchange = function () { s[key] = i.checked; changed(); };
      l.append(i, document.createTextNode(label)); return l;
    }
    function group(title, parts) {
      var g = el('section', 'pgroup'); g.append(el('h3', null, title));
      var gr = el('div', 'grid2'); parts.forEach(function (x) { gr.append(x); }); g.append(gr); return g;
    }
    var fontList = el('datalist'); fontList.id = 'fonts-' + p; fonts.forEach(function (f) { var o = el('option'); o.value = f; fontList.append(o); }); host.append(fontList);

    // ---- the pickers of the media manager (the only place files come from) ----
    var pickers = [];
    function filePicker(key, want, none) {
      var sl = el('select'); sl.className = 'grow';
      function fill() {
        var files = SV.media.files().filter(function (f) { return want.indexOf(f.kind) >= 0; });
        sl.textContent = '';
        var o0 = el('option', null, none); o0.value = ''; sl.append(o0);
        files.forEach(function (f) { var o = el('option', null, f.name + ' (' + (mediaKind[f.kind] || f.kind) + ')'); o.value = f.name; sl.append(o); });
        if (s[key] && !files.some(function (f) { return f.name === s[key]; })) { var m = el('option', null, s[key] + ' (missing)'); m.value = s[key]; sl.append(m); }
        sl.value = s[key] || '';
      }
      sl.onchange = function () { s[key] = sl.value; if (key === 'media') snapToFile(); changed(); drawLayers(); drawProps(); };
      var up = el('button', null, 'Upload new file...'); up.onclick = function () { drawer(true); };
      var row = el('div', 'row wide'); row.append(sl, up);
      var box = el('label', 'f wide'); box.append(document.createTextNode(none === 'No sound' ? 'Sound file' : 'Picture or video file'), row);
      pickers.push({ fill: fill, sl: sl }); fill();
      return box;
    }
    function removeButton(label, clear) {
      var b = el('button', 'danger', label); b.onclick = function () { clear(); changed(); drawLayers(); drawProps(); };
      var w = el('div', 'wide'); w.append(b); return w;
    }

    // ---- position and size of the media or the text ----
    // The values are kept in % of the picture (the OBS page works with those); the switch only changes how they are shown.
    function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }
    function r2(v) { return Math.round(v * 100) / 100; }
    function mediaAspect() { // width / height of the chosen file, 0 if there is none or it is unknown
      var f = SV.media.files().filter(function (x) { return x.name === s.media; })[0];
      return f && f.w && f.h ? f.w / f.h : 0;
    }
    function keepsRatio() { return s.fit === 'contain' || !s.fit; }
    // the box of the media in % of the stage: height from width and the other way round, for a picture of aspect a
    function hFromW(w, a) { return r2(clamp(w * (STAGE_W / STAGE_H) / a, 1, MEDIA_MAX)); }
    function wFromH(h, a) { return r2(clamp(h * a * (STAGE_H / STAGE_W), 1, MEDIA_MAX)); }
    function snapToFile() { var a = mediaAspect(); if (a && keepsRatio()) s.mh = hFromW(s.mw, a); }

    // the symbols of the position buttons (24 x 24, drawn as lines like the align and fit buttons of picture programs)
    var ICON = {
      ch: '<path d="M12 2.5v19" stroke-dasharray="2 1.6"/><rect x="5" y="5.5" width="14" height="5" rx="1"/><rect x="8" y="13.5" width="8" height="5" rx="1"/>',
      cv: '<path d="M2.5 12h19" stroke-dasharray="2 1.6"/><rect x="5.5" y="5" width="5" height="14" rx="1"/><rect x="13.5" y="8" width="5" height="8" rx="1"/>',
      fw: '<path d="M3 4v16M21 4v16"/><path d="M6.5 12h11M9 9.5L6.5 12 9 14.5M15 9.5l2.5 2.5-2.5 2.5"/>',
      fh: '<path d="M4 3h16M4 21h16"/><path d="M12 6.5v11M9.5 9L12 6.5 14.5 9M9.5 15l2.5 2.5 2.5-2.5"/>',
      kr: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
      kro: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" opacity=".45"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" opacity=".45"/><path d="M3 3l18 18"/>',
      lhc: '<path d="M3.5 6h17M6.5 3.5L3.5 6l3 2.5M17.5 3.5l3 2.5-3 2.5"/><rect x="8" y="13" width="8" height="7" rx="1.5"/><path d="M9.8 13v-1.8a2.2 2.2 0 0 1 4.4 0V13"/>',
      lho: '<path d="M3.5 6h17M6.5 3.5L3.5 6l3 2.5M17.5 3.5l3 2.5-3 2.5"/><rect x="8" y="13" width="8" height="7" rx="1.5"/><path d="M9.8 13v-1.8a2.2 2.2 0 0 1 4.2-.9"/>',
      lvc: '<path d="M6 3.5v17M3.5 6.5L6 3.5l2.5 3M3.5 17.5l2.5 3 2.5-3"/><rect x="12" y="12" width="8" height="7" rx="1.5"/><path d="M13.8 12v-1.8a2.2 2.2 0 0 1 4.4 0V12"/>',
      lvo: '<path d="M6 3.5v17M3.5 6.5L6 3.5l2.5 3M3.5 17.5l2.5 3 2.5-3"/><rect x="12" y="12" width="8" height="7" rx="1.5"/><path d="M13.8 12v-1.8a2.2 2.2 0 0 1 4.2-.9"/>'
    };
    function icon(n) { return '<svg viewBox="0 0 24 24" aria-hidden="true">' + ICON[n] + '</svg>'; }
    function ibtn(n, title, fn) { var b = el('button', 'ib'); b.innerHTML = icon(n); b.title = title; b.setAttribute('aria-label', title); b.onclick = fn; return b; }
    function itoggle(on, nOn, nOff, title, set) {
      var b = el('button', 'ib' + (on ? ' on' : ''));
      b.title = title; b.setAttribute('aria-label', title); b.setAttribute('aria-pressed', on ? 'true' : 'false'); b.innerHTML = icon(on ? nOn : nOff);
      b.onclick = function () {
        on = !on; b.className = 'ib' + (on ? ' on' : ''); b.setAttribute('aria-pressed', on ? 'true' : 'false'); b.innerHTML = icon(on ? nOn : nOff); set(on);
      };
      return b;
    }
    function placement(which) {
      var K = which === 'media' ? { x: 'mx', y: 'my', w: 'mw', h: 'mh' } : { x: 'tx', y: 'ty', w: 'tw', h: 'th' };
      var isMedia = which === 'media', lk = locks[which], boxes = [];
      var lim = isMedia ? { pos: 600, size: MEDIA_MAX } : { pos: 50, size: TEXT_MAX };
      var g = el('section', 'pgroup'), hd = el('div', 'row');
      var seg = el('div', 'seg');
      ['%', 'px'].forEach(function (u) {
        var b = el('button', unit === u ? 'on' : null, u); b.title = u === '%' ? 'Show in percent of the picture' : 'Show in pixels (1920 x 1080 picture)';
        b.onclick = function () { unit = u; drawProps(); };
        seg.append(b);
      });
      hd.append(el('h3', 'grow', 'Position and size'), seg);
      g.append(hd);

      function refreshAll() { boxes.forEach(function (b) { b.refresh(); }); }
      function nbox(key, factor, size) {
        var i = el('input'); i.type = 'number'; i.step = unit === '%' ? 'any' : 1;
        i.min = size ? (unit === '%' ? 1 : Math.ceil(factor / 100)) : (unit === '%' ? -lim.pos : -Math.round(factor * lim.pos / 100));
        function show() { i.value = unit === '%' ? String(Math.round(s[key] * 10) / 10) : String(Math.round(s[key] * factor / 100)); i.disabled = !size && (key === K.x ? lk.h : lk.v); }
        i.oninput = function () {
          var n = parseFloat(i.value); if (!isFinite(n)) return;
          var v = unit === '%' ? n : n * 100 / factor;
          if (size) v = clamp(v, 1, lim.size); else v = clamp(v, -lim.pos, which === 'media' ? lim.pos : 150);
          s[key] = r2(v);
          var a = isMedia ? mediaAspect() : 0;
          if (isMedia && a && keepsRatio()) { if (key === K.w) s[K.h] = hFromW(s[K.w], a); else if (key === K.h) s[K.w] = wFromH(s[K.h], a); }
          changed(); boxes.forEach(function (b) { if (b.input !== i) b.refresh(); });
        };
        boxes.push({ input: i, refresh: show }); show();
        return i;
      }
      var grid = el('div', 'grid2');
      grid.append(field('X', nbox(K.x, STAGE_W, false)), field('Y', nbox(K.y, STAGE_H, false)), field('Width', nbox(K.w, STAGE_W, true)), field('Height', nbox(K.h, STAGE_H, true)));
      g.append(grid);

      function act(name, title, fn) { return ibtn(name, title, function () { fn(); changed(); refreshAll(); drawHandles(); }); }
      var tools = el('div', 'row ibs');
      tools.append(
        act('ch', 'Centre horizontally', function () { if (!lk.h) s[K.x] = r2((100 - s[K.w]) / 2); }),
        act('cv', 'Centre vertically', function () { if (!lk.v) s[K.y] = r2((100 - s[K.h]) / 2); }));
      var a = isMedia ? mediaAspect() : 0;
      if (isMedia) {
        var fw = act('fw', 'Fit width: as wide as the screen, the proportions stay (the rest may reach out of the screen)', function () {
          s.mw = 100; s.mh = hFromW(100, a); if (!lk.h) s.mx = 0; if (!lk.v) s.my = r2((100 - s.mh) / 2);
        });
        var fh = act('fh', 'Fit height: as tall as the screen, the proportions stay (the rest may reach out of the screen)', function () {
          s.mh = 100; s.mw = wFromH(100, a); if (!lk.v) s.my = 0; if (!lk.h) s.mx = r2((100 - s.mw) / 2);
        });
        if (!a) { fw.disabled = fh.disabled = true; fw.title = fh.title = 'Choose a picture or video first'; }
        tools.append(fw, fh);
      }
      g.append(tools);
      var sw = el('div', 'row ibs');
      if (isMedia) {
        sw.append(itoggle(keepsRatio(), 'kr', 'kro', 'Keep proportions', function (on) { s.fit = on ? 'contain' : 'fill'; snapToFile(); changed(); drawProps(); }));
      }
      sw.append(itoggle(lk.h, 'lhc', 'lho', 'Lock horizontal movement', function (on) { lk.h = on; refreshAll(); }),
        itoggle(lk.v, 'lvc', 'lvo', 'Lock vertical movement', function (on) { lk.v = on; refreshAll(); }));
      if (!isMedia) { tools.append.apply(tools, [].slice.call(sw.childNodes)); } else { g.append(sw); }
      if (isMedia && !keepsRatio()) {
        var fs = sel('fit', [['fill', 'Stretch to the box'], ['cover', 'Fill the box, cut off the rest'], ['contain', 'Fit inside the box']]);
        fs.addEventListener('change', function () { snapToFile(); drawProps(); });
        g.append(field('The picture inside the box', fs));
      }
      return g;
    }

    // ---- the settings of the chosen layer ----
    var bcols = el('div', 'row');
    function drawBorderCols() {
      bcols.textContent = '';
      s.borderColors = (s.borderColors && s.borderColors.length ? s.borderColors : ['#ffffff']).slice(0, 4);
      s.borderColors.forEach(function (c, i) { var ci = el('input'); ci.type = 'color'; ci.value = c; ci.oninput = function () { s.borderColors[i] = ci.value; changed(); }; bcols.append(ci); });
      if (s.borderColors.length < 4) { var a = el('button', null, '+'); a.title = 'Add a color'; a.onclick = function () { s.borderColors.push('#ffffff'); drawBorderCols(); changed(); }; bcols.append(a); }
      if (s.borderColors.length > 1) { var r = el('button', null, '-'); r.title = 'Remove the last color'; r.onclick = function () { s.borderColors.pop(); drawBorderCols(); changed(); }; bcols.append(r); }
    }
    function drawProps() {
      right.textContent = '';
      pickers = [];
      var box = el('div', 'props');
      if (layer === 'style') {
        right.append(el('h2', null, 'Style'));
        var when = [];
        if (amountLabel[kind]) {
          when.push(field('From ' + amountLabel[kind].toLowerCase(), num('min', 0, 10000000, 'any')));
          when.push(field('Up to (0 = no limit)', num('max', 0, 10000000, 'any')));
        }
        var dur = el('input'); dur.type = 'number'; dur.min = 1; dur.max = 60; dur.value = s.duration / 1000;
        dur.oninput = function () { var n = parseFloat(dur.value); if (isFinite(n)) { s.duration = Math.round(n * 1000); changed(); } };
        box.append(group('General', [field('Name', text('name', { max: 60, ph: 'For example ' + kindLabel }), true), chk('enabled', 'This style is on')]));
        if (when.length) box.append(group('Plays when (' + kindLabel + ')', when));
        box.append(group('Timing', [field('Shown for (seconds)', dur), chk('endWithMedia', 'End when the video or sound ends')]));
        box.append(group('Movement', [field('Coming in', sel('animIn', animIn)), field('Going out', sel('animOut', animOut)), field('In/out speed (ms)', num('animMs', 0, 3000, 50))]));
      } else if (layer === 'media') {
        right.append(el('h2', null, 'Media'));
        box.append(group('File', [filePicker('media', ['image', 'anim', 'video'], 'No picture or video'), field('Volume (0-100)', num('volume', 0, 100))]));
        box.append(placement('media'));
        if (s.media) box.append(removeButton('Remove the media', function () { s.media = ''; }));
        box.append(el('div', 'small', 'Files come from the media manager only. Drag the blue box on the picture to move it, the corner to resize.'));
      } else if (layer === 'text') {
        right.append(el('h2', null, 'Text'));
        box.append(group('Content', [field('Text  ({name} {amount} {message})', text('text', { max: 200 }), true), field('Font (on the OBS PC)', text('font', { list: fontList.id, max: 60 }), true), field('Size', num('size', 8, 400)),
          field('Weight', sel('weight', [['400', 'Normal'], ['500', 'Medium'], ['600', 'Semi-bold'], ['700', 'Bold'], ['800', 'Extra bold'], ['900', 'Black']])), chk('italic', 'Italic'), field('Align', sel('align', ['center', 'left', 'right']))]));
        box.append(group('Colors', [field('Color', col('color')), field('Color of {name}', col('hl')), field('Outline width', num('outline', 0, 30)), field('Outline color', col('outlineColor')), chk('shadow', 'Shadow')]));
        box.append(group('Box behind the text', [field('Color', col('boxColor')), field('Opacity (0-100)', num('boxOpacity', 0, 100)), field('Rounded corners', num('boxRadius', 0, 200)), field('Padding', num('boxPad', 0, 200))]));
        drawBorderCols();
        box.append(group('Border', [field('Style', sel('borderStyle', [['none', 'None'], ['solid', 'One color'], ['multi', 'Several colors'], ['animated', 'Moving colors']])), field('Width', num('borderW', 0, 40)), field('Colors (up to 4)', bcols), field('Speed', num('borderSpeed', 0.5, 30, 'any'))]));
        box.append(placement('text'));
        if (s.text) box.append(removeButton('Remove the text', function () { s.text = ''; }));
        box.append(el('div', 'small', 'Drag the orange box on the picture to move the text, the corner to resize.'));
      } else {
        right.append(el('h2', null, 'Sound'));
        box.append(group('File', [filePicker('sound', ['audio'], 'No sound'), field('Volume (0-100)', num('volume', 0, 100))]));
        if (s.sound) box.append(removeButton('Remove the sound', function () { s.sound = ''; }));
        box.append(el('div', 'small', 'The sound is played once when the alert appears. Nothing plays while you edit: use Test alert.'));
      }
      right.append(box);
    }

    // ---- layers ----
    function drawLayers() {
      layersBox.textContent = '';
      var mf = SV.media.files();
      function kindOf(n) { var f = mf.filter(function (x) { return x.name === n; })[0]; return f ? mediaKind[f.kind] || f.kind : 'File'; }
      [['style', 'Style', 'Settings'], ['media', 'Media', s.media ? kindOf(s.media) : 'Not added'], ['text', 'Text', s.text ? 'Text' : 'Not added'], ['sound', 'Sound', s.sound ? 'Sound' : 'Not added']].forEach(function (l) {
        var b = el('button', 'layer' + (layer === l[0] ? ' on' : ''));
        b.append(el('span', null, l[1]), el('span', 'sub', ' (' + l[2] + ')'));
        b.onclick = function () { pick(l[0]); };
        layersBox.append(b);
      });
    }
    function pick(l) { layer = l; drawLayers(); drawProps(); drawHandles(); }
    addMedia.onclick = function () { pick('media'); if (pickers[0]) pickers[0].sl.focus(); };
    addText.onclick = function () { if (!s.text) { s.text = data.defaults[p][kind].text || '{name}'; changed(); } pick('text'); };
    addSound.onclick = function () { pick('sound'); if (pickers[0]) pickers[0].sl.focus(); };

    // ---- the stage: one still picture, nothing plays here ----
    function stageDraw() {
      SV.post('/api/alerts/preview', s).then(function (r) {
        if (closed) return;
        if (!r.ok) { msg.className = 'small warn'; msg.textContent = r.j.error || 'The picture could not be made.'; return; }
        player.show(r.j.instruction);
      });
      drawHandles();
    }
    function hbox(cls, which, kx, ky, kw, kh) {
      var b = el('div', 'hbox ' + cls + (layer === which ? ' sel' : '')), grip = el('i');
      b.append(grip); handles.append(b);
      function place() { b.style.left = s[kx] + '%'; b.style.top = s[ky] + '%'; b.style.width = s[kw] + '%'; b.style.height = s[kh] + '%'; }
      place();
      var lk = locks[which];
      function drag(ev, resize) {
        ev.preventDefault(); ev.stopPropagation();
        var r = stage.getBoundingClientRect(), x0 = ev.clientX, y0 = ev.clientY, sx = s[kx], sy = s[ky], sw = s[kw], sh = s[kh];
        function mv(e) {
          var dx = (e.clientX - x0) / r.width * 100, dy = (e.clientY - y0) / r.height * 100;
          if (resize) {
            var top = which === 'media' ? MEDIA_MAX : TEXT_MAX;
            s[kw] = Math.max(2, Math.min(top, Math.round((sw + dx) * 10) / 10)); s[kh] = Math.max(2, Math.min(top, Math.round((sh + dy) * 10) / 10));
            var a = which === 'media' ? mediaAspect() : 0;
            if (a && keepsRatio()) s[kh] = hFromW(s[kw], a); // the proportions of the picture stay
          } else {
            if (!lk.h) s[kx] = Math.round((sx + dx) * 10) / 10;
            if (!lk.v) s[ky] = Math.round((sy + dy) * 10) / 10;
          }
          place();
        }
        function up() { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); changed(); if (layer !== which) pick(which); else drawProps(); }
        window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up);
      }
      b.addEventListener('pointerdown', function (e) { drag(e, false); });
      grip.addEventListener('pointerdown', function (e) { drag(e, true); });
    }
    function drawHandles() {
      handles.textContent = '';
      if (s.media) hbox('m', 'media', 'mx', 'my', 'mw', 'mh');
      if (s.text) hbox('t', 'text', 'tx', 'ty', 'tw', 'th');
    }

    // ---- the slide-in upload panel: the media manager's upload area moves in here ----
    var dr = null, ph = null;
    function drawer(on) {
      var up = $('mm-upload');
      if (on && !dr) {
        dr = el('div', 'drawer'); var h = el('div', 'row'); h.append(el('h2', 'grow', 'Add to the media manager'));
        var x = el('button', null, 'Close'); x.onclick = function () { drawer(false); }; h.append(x); dr.append(h);
        dr.append(el('div', 'small', 'Choose the files, check them, confirm. When the conversion is done pick the file in the list.'));
        ph = el('div'); up.parentNode.insertBefore(ph, up); dr.append(up); document.body.append(dr);
        SV.media.reload();
      } else if (!on && dr) { ph.replaceWith(up); dr.remove(); dr = null; }
    }
    var seen = -1;
    var poll = setInterval(function () {
      if (!dr) return;
      SV.media.reload();
      var n = SV.media.files().length;
      if (n !== seen) { seen = n; pickers.forEach(function (k) { if (document.activeElement !== k.sl) k.fill(); }); drawLayers(); }
    }, 2000);

    SV.media.reload();
    drawLayers(); drawProps();
    setTimeout(function () { pickers.forEach(function (k) { k.fill(); }); drawLayers(); stageDraw(); }, 400);
  }
})();
