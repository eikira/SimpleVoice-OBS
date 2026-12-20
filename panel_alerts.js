/* SimpleVoice control panel: the style editor. It opens in place of a platform's alert list.
   Stage with the add buttons and the layers on the left, the settings of the chosen item on the right.
   A style holds any number of pictures or videos, texts and sounds; the "Layers" list is their order (top = in front).
   A style is saved by itself as soon as it has a name. "Discard" goes back to how it was when the editor opened; "Save style" saves and stays; "Back" returns to the alerts. */
(function () {
  'use strict';
  var SV = window.SV, $ = SV.$, el = SV.el;
  var amountLabel = { tip: 'Amount', gift: 'Gifted subs', raid: 'Viewers', sub: 'Months' };
  var fonts = ['system-ui', 'Arial', 'Verdana', 'Trebuchet MS', 'Georgia', 'Times New Roman', 'Courier New', 'Impact', 'Comic Sans MS', 'Segoe UI', 'Helvetica'];
  var animIn = ['fade', 'none', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom', 'bounce'];
  var animOut = ['fade', 'none', 'slideup', 'slidedown', 'slideleft', 'slideright', 'zoom'];
  var mediaKind = { video: 'Video', audio: 'Sound', image: 'Picture', anim: 'Animated picture' };
  var TYPES = { media: 'Media', text: 'Text', sound: 'Sound' };
  var DIRS = [['cw', 'Clockwise'], ['ccw', 'Counterclockwise'], ['lr', 'Left to right'], ['rl', 'Right to left'], ['tb', 'Top to bottom'], ['bt', 'Bottom to top']];
  var FADES = [['smooth', 'Smooth (S-curve)'], ['linear', 'Linear'], ['easein', 'Ease in'], ['easeout', 'Ease out'], ['none', 'None (solid 50 %)']];
  var SHAPE_NAMES = { rect: 'Rectangle', circle: 'Circle', oval: 'Oval', squircle: 'Squircle', capsule: 'Capsule', triangle: 'Triangle', diamond: 'Diamond', pentagon: 'Pentagon',
    hexagon: 'Hexagon', octagon: 'Octagon', parallelogram: 'Parallelogram', cut: 'Cut corners', star: 'Star', burst: 'Burst', heart: 'Heart', shield: 'Shield',
    bubble: 'Speech bubble', cloud: 'Cloud', blob: 'Blob', ticket: 'Ticket' };
  var MAX_ITEMS = 24;

  SV.alerts = { open: open };

  function debounce(f, ms) { var t; return function () { clearTimeout(t); t = setTimeout(f, ms); }; }
  function copy(o) { return JSON.parse(JSON.stringify(o)); }
  function newId() { var a = new Uint8Array(4); crypto.getRandomValues(a); return Array.from(a, function (b) { return (b + 256).toString(16).slice(1); }).join(''); }

  function open(p, style, kind) {
    var data = SV.platformData(), host = SV.platformHost(p);
    var original = style ? copy(style) : null;
    var s = style ? copy(style) : Object.assign(copy(data.defaults[p][kind]), { id: '', name: '', enabled: true });
    s.items = s.items || [];
    var kindLabel = (data.kinds[p].filter(function (k) { return k.id === kind; })[0] || {}).label || '';
    var view = 'style';                 // what the right side shows: 'style' or an item's ID
    var current = {};                   // the chosen item of each type: the buttons under the picture mean these
    var marked = null;                  // the item marked in the Layers list and on the picture
    var listOpen = false, renaming = null, openFolds = {};
    var dirty = false, saving = null, closed = false, gone = false; // gone: deleted or thrown away, never saved again
    var unit = '%';                     // how positions and sizes are shown: % of the picture or pixels of a 1920x1080 picture
    var locks = {};                     // movement locks per item, for this editing session only
    var STAGE_W = 1920, STAGE_H = 1080;
    var MEDIA_MAX = 600, TEXT_MAX = 200; // the largest box in % (the relay keeps the same limits)

    SV.platformEditor(p, true);
    host.textContent = '';

    // ---- header ----
    var crumb = el('div', 'crumb'), home = el('a', null, SV.names[p]), alerts = el('a', null, 'Alerts'), here = el('span');
    home.href = alerts.href = '#' + p;
    home.onclick = alerts.onclick = function (e) { e.preventDefault(); back.onclick(); };
    crumb.append(home, document.createTextNode(' › '), alerts, document.createTextNode(' › '), here);
    var head = el('div', 'head'), title = el('h1'), acts = el('div', 'acts');
    var test = el('button', null, 'Test alert'), delStyle = el('button', 'danger', 'Delete'), discard = el('button', null, 'Discard'), done = el('button', 'main', 'Save style'), back = el('button', null, 'Back');
    acts.append(test, delStyle, discard, done, back);
    head.append(title, acts);
    var msg = el('div', 'small');
    var unsaved = el('div', 'unsaved');
    unsaved.setAttribute('role', 'alert');
    unsaved.append(el('b', null, 'NOT SAVED! Give the style a name.'), el('span', null, 'Without a name nothing of this style is kept. It is saved by itself from then on.'));
    var toName = el('button', null, 'Type the name'); toName.onclick = function () { show('style'); focusName(); };
    unsaved.append(toName);
    var nameInput = null;
    function focusName() { if (nameInput) { nameInput.focus(); nameInput.select(); } }
    function names() {
      var n = s.name.trim() || 'New style'; title.textContent = n; here.textContent = n + ' (' + kindLabel + ')';
      unsaved.hidden = !!s.name.trim();
      if (nameInput) nameInput.classList.toggle('missing', !s.name.trim());
    }

    // ---- left: stage, add buttons, layers ----
    var left = el('div', 'left'), stage = el('div', 'stage');
    var live = el('div'); live.style.cssText = 'position:absolute;inset:0'; stage.append(live);
    var handles = el('div'); handles.style.cssText = 'position:absolute;inset:0'; stage.append(handles);
    var adds = el('div', 'adds');
    var addMedia = el('button', null, 'Add media (video, GIF, WebP, PNG)'), addText = el('button', null, 'Add text'), addSound = el('button', null, 'Add sound');
    var layersButton = el('button', 'layersbtn', 'Layers');
    var addRow = el('div', 'row'); addRow.append(addMedia, addText, addSound);
    adds.append(addRow, layersButton);
    var layerList = el('div', 'layerlist');
    var layersBox = el('div', 'layers');
    left.append(stage, adds, layerList, layersBox);
    var right = el('div', 'right card');
    var ed = el('div', 'ed'); ed.append(left, right);
    host.append(crumb, head, unsaved, msg, ed);

    var player = SVAlert.create(live, { mediaUrl: function (n) { return '/api/media/file?name=' + encodeURIComponent(n); } });

    // ---- the items ----
    function byId(id) { return s.items.filter(function (it) { return it.id === id; })[0] || null; }
    function chosen(type) {
      var it = byId(current[type]);
      if (it && it.type === type) return it;
      it = s.items.filter(function (x) { return x.type === type; })[0] || null;
      current[type] = it ? it.id : null;
      return it;
    }
    function freeName(type) {
      var used = {};
      s.items.forEach(function (it) { used[it.name] = true; });
      for (var n = 1; ; n++) { var name = TYPES[type] + ' ' + ('00' + n).slice(-3); if (!used[name]) return name; }
    }
    // a new item goes on top: in front of everything else
    function add(type) {
      if (s.items.length >= MAX_ITEMS) { msg.className = 'small warn'; msg.textContent = 'A style can have at most ' + MAX_ITEMS + ' items.'; return; }
      var it = copy(data.items[type]);
      it.id = newId(); it.name = freeName(type);
      if (type === 'text') it.text = (data.defaults[p][kind].items[0] || {}).text || '{name}';
      // a second one does not hide exactly behind the first
      var same = s.items.filter(function (x) { return x.type === type; }).length;
      if (type !== 'sound' && same) { it.x += same * 3; it.y += type === 'text' ? -same * 8 : same * 3; }
      s.items.unshift(it);
      current[type] = it.id; marked = it.id;
      changed(); show(it.id);
      if (type !== 'text' && pickers[0]) pickers[0].sl.focus();
    }
    // a copy with all its settings, just in front of the original and a little aside
    function duplicate(it) {
      if (s.items.length >= MAX_ITEMS) return;
      var c = copy(it);
      c.id = newId(); c.name = freeName(it.type);
      if (it.type !== 'sound') { c.x += 3; c.y += 3; }
      s.items.splice(s.items.indexOf(it), 0, c);
      current[c.type] = c.id; marked = c.id;
      changed(); drawLayers(); drawHandles();
    }
    function remove(it) {
      s.items = s.items.filter(function (x) { return x !== it; });
      current[it.type] = null; marked = null;
      changed(); show('style');
    }
    function move(from, to) {
      if (to < 0 || to >= s.items.length || from === to) return;
      s.items.splice(to, 0, s.items.splice(from, 1)[0]);
      changed(); drawLayers(); drawHandles();
    }
    function mark(it) { marked = it.id; current[it.type] = it.id; drawLayers(); drawHandles(); }
    function show(what) {
      view = what;
      var it = byId(what);
      if (it) { current[it.type] = it.id; marked = it.id; }
      drawLayers(); drawProps(); drawHandles();
    }

    // ---- saving ----
    function persist() {
      if (gone || !s.name.trim()) return Promise.resolve(false);
      if (saving) return saving.then(persist);
      saving = SV.post('/api/alerts/style', s).then(function (r) {
        saving = null;
        if (!r.ok) { msg.className = 'small warn'; msg.textContent = r.j.error || 'It did not work.'; return false; }
        s.id = r.j.style.id; msg.className = 'small saved'; msg.textContent = 'Saved';
        return true;
      });
      return saving;
    }
    var autosave = debounce(persist, 700);
    var restage = debounce(stageDraw, 250);
    function changed() {
      dirty = true; names(); autosave(); restage();
      if (!s.name.trim()) { msg.textContent = ''; unsaved.classList.remove('pulse'); void unsaved.offsetWidth; unsaved.classList.add('pulse'); }
    }

    function close() {
      if (closed) return;
      closed = true; clearInterval(poll); drawer(false); player.destroy();
      SV.platformEditor(p, false);
    }
    done.onclick = function () { if (!s.name.trim()) { show('style'); focusName(); return; } persist(); }; // only saves: Back goes to the alerts
    back.onclick = function () {
      if (!s.name.trim()) {
        if (dirty && !confirm('This style has no name, so it is NOT SAVED.\n\nLeave and lose it?')) { show('style'); focusName(); return; }
        close(); return;
      }
      persist().then(function (ok) { if (ok) close(); });
    };
    discard.onclick = function () {
      if (dirty && !confirm('Throw away your changes to this style?')) return;
      gone = true;
      // a save that is under way finishes first, so it cannot bring the changes back
      Promise.resolve(saving).then(function () {
        return !s.id ? null : original ? SV.post('/api/alerts/style', original) : SV.post('/api/alerts/style/delete', { id: s.id });
      }).then(close);
    };
    delStyle.onclick = function () {
      if (!confirm('Delete the style "' + (s.name.trim() || 'New style') + '"?\n\nThis cannot be undone. Your media files stay.')) return;
      gone = true;
      Promise.resolve(saving).then(function () { return s.id ? SV.post('/api/alerts/style/delete', { id: s.id }) : { ok: true }; }).then(function (r) {
        if (!r.ok) { gone = false; msg.className = 'small warn'; msg.textContent = r.j.error || 'It did not work.'; return; }
        close();
      });
    };
    test.onclick = function () {
      SV.post('/api/alerts/test', { style: s }).then(function (r) {
        msg.className = r.ok ? 'small' : 'small warn';
        msg.textContent = r.ok ? (r.j.listeners ? 'Sent to OBS.' : 'OBS has no page open right now.') : (r.j.error || 'It did not work.');
      });
    };

    // ---- field helpers: o is the style, an item, or a part of an item ----
    function field(label, input, wide) { var l = el('label', 'f' + (wide ? ' wide' : '')); l.append(document.createTextNode(label), input); return l; }
    function text(o, key, opt) {
      var i = el('input'); i.type = 'text'; i.value = o[key] == null ? '' : o[key];
      if (opt && opt.max) i.maxLength = opt.max;
      if (opt && opt.list) i.setAttribute('list', opt.list);
      if (opt && opt.ph) i.placeholder = opt.ph;
      i.oninput = function () { o[key] = i.value; changed(); };
      return i;
    }
    function num(o, key, min, max, step) {
      var i = el('input'); i.type = 'number'; i.min = min; i.max = max; i.step = step || 1; i.value = o[key];
      i.oninput = function () { var n = parseFloat(i.value); if (isFinite(n)) { o[key] = n; changed(); } };
      return i;
    }
    function sel(o, key, opts, after) {
      var i = el('select');
      opts.forEach(function (x) { var op = el('option', null, Array.isArray(x) ? x[1] : x); op.value = Array.isArray(x) ? x[0] : x; i.append(op); });
      i.value = String(o[key]);
      i.onchange = function () { o[key] = i.value; changed(); if (after) after(); };
      return i;
    }
    function col(o, key) { var i = el('input'); i.type = 'color'; i.value = (o[key] || '#ffffff').slice(0, 7); i.oninput = function () { o[key] = i.value; changed(); }; return i; }
    function chk(o, key, label, after) {
      var l = el('label', 'f inline wide'), i = el('input'); i.type = 'checkbox'; i.checked = !!o[key];
      i.onchange = function () { o[key] = i.checked; changed(); if (after) after(); };
      l.append(i, document.createTextNode(label)); return l;
    }
    function group(title, parts) {
      var g = el('section', 'pgroup'); g.append(el('h3', null, title));
      var gr = el('div', 'grid2'); parts.forEach(function (x) { gr.append(x); }); g.append(gr); return g;
    }
    // a section that folds open and closed, and stays as it was while you work
    function fold(key, title, state, parts) {
      var d = el('details', 'pgroup fold'), sm = el('summary');
      sm.append(el('h3', null, title), el('span', 'small', state));
      d.open = !!openFolds[key];
      d.ontoggle = function () { openFolds[key] = d.open; };
      var gr = el('div', 'grid2'); parts.forEach(function (x) { gr.append(x); });
      d.append(sm, gr);
      return d;
    }
    // up to four colors
    function colorRow(o, key, max) {
      var w = el('div', 'row wide');
      function draw() {
        w.textContent = '';
        o[key] = (o[key] && o[key].length ? o[key] : ['#ffffff']).slice(0, max);
        o[key].forEach(function (c, i) { var ci = el('input'); ci.type = 'color'; ci.value = c; ci.title = 'Color ' + (i + 1); ci.oninput = function () { o[key][i] = ci.value; changed(); }; w.append(ci); });
        if (o[key].length < max) { var a = el('button', null, '+'); a.title = 'Add a color'; a.onclick = function () { o[key].push('#ffffff'); draw(); changed(); }; w.append(a); }
        if (o[key].length > 1) { var r = el('button', null, '-'); r.title = 'Remove the last color'; r.onclick = function () { o[key].pop(); draw(); changed(); }; w.append(r); }
      }
      draw();
      var box = el('div', 'f wide'); box.append(document.createTextNode('Colors (up to ' + max + ')'), w); return box;
    }
    var fontList = el('datalist'); fontList.id = 'fonts-' + p; fonts.forEach(function (f) { var o = el('option'); o.value = f; fontList.append(o); }); host.append(fontList);

    // ---- the pickers of the media manager (the only place files come from) ----
    var pickers = [];
    function filePicker(it, want, none, label) {
      var sl = el('select'); sl.className = 'grow';
      function fill() {
        var files = SV.media.files().filter(function (f) { return want.indexOf(f.kind) >= 0; });
        sl.textContent = '';
        var o0 = el('option', null, none); o0.value = ''; sl.append(o0);
        files.forEach(function (f) { var o = el('option', null, f.name + ' (' + (mediaKind[f.kind] || f.kind) + ')'); o.value = f.name; sl.append(o); });
        if (it.file && !files.some(function (f) { return f.name === it.file; })) { var m = el('option', null, it.file + ' (missing)'); m.value = it.file; sl.append(m); }
        sl.value = it.file || '';
      }
      sl.onchange = function () { it.file = sl.value; if (it.type === 'media') snapToFile(it); changed(); drawLayers(); drawProps(); drawHandles(); };
      var up = el('button', null, 'Upload new file...'); up.onclick = function () { drawer(true); };
      var row = el('div', 'row wide'); row.append(sl, up);
      var box = el('label', 'f wide'); box.append(document.createTextNode(label), row);
      pickers.push({ fill: fill, sl: sl }); fill();
      return box;
    }
    function removeButton(label, it) {
      var b = el('button', 'danger', label); b.onclick = function () { remove(it); };
      var w = el('div', 'wide'); w.append(b); return w;
    }

    // ---- position and size of a picture or a text ----
    // The values are kept in % of the picture (the OBS page works with those); the switch only changes how they are shown.
    function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)); }
    function r2(v) { return Math.round(v * 100) / 100; }
    function mediaAspect(it) { // width / height of the chosen file, 0 if there is none or it is unknown
      var f = SV.media.files().filter(function (x) { return x.name === it.file; })[0];
      return f && f.w && f.h ? f.w / f.h : 0;
    }
    function keepsRatio(it) { return it.fit === 'contain' || !it.fit; }
    // the box of the media in % of the stage: height from width and the other way round, for a picture of aspect a
    function hFromW(w, a) { return r2(clamp(w * (STAGE_W / STAGE_H) / a, 1, MEDIA_MAX)); }
    function wFromH(h, a) { return r2(clamp(h * a * (STAGE_H / STAGE_W), 1, MEDIA_MAX)); }
    function snapToFile(it) { var a = mediaAspect(it); if (a && keepsRatio(it)) it.h = hFromW(it.w, a); }
    function lockOf(it) { return locks[it.id] || (locks[it.id] = { h: false, v: false }); }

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
    function placement(it) {
      var isMedia = it.type === 'media', lk = lockOf(it), boxes = [];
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
        function show() { i.value = unit === '%' ? String(Math.round(it[key] * 10) / 10) : String(Math.round(it[key] * factor / 100)); i.disabled = !size && (key === 'x' ? lk.h : lk.v); }
        i.oninput = function () {
          var n = parseFloat(i.value); if (!isFinite(n)) return;
          var v = unit === '%' ? n : n * 100 / factor;
          if (size) v = clamp(v, 1, lim.size); else v = clamp(v, -lim.pos, isMedia ? lim.pos : 150);
          it[key] = r2(v);
          var a = isMedia ? mediaAspect(it) : 0;
          if (isMedia && a && keepsRatio(it)) { if (key === 'w') it.h = hFromW(it.w, a); else if (key === 'h') it.w = wFromH(it.h, a); }
          changed(); drawHandles(); boxes.forEach(function (b) { if (b.input !== i) b.refresh(); });
        };
        boxes.push({ input: i, refresh: show }); show();
        return i;
      }
      var grid = el('div', 'grid2');
      grid.append(field('X', nbox('x', STAGE_W, false)), field('Y', nbox('y', STAGE_H, false)), field('Width', nbox('w', STAGE_W, true)), field('Height', nbox('h', STAGE_H, true)));
      g.append(grid);

      function act(name, title, fn) { return ibtn(name, title, function () { fn(); changed(); refreshAll(); drawHandles(); }); }
      var tools = el('div', 'row ibs');
      tools.append(
        act('ch', 'Centre horizontally', function () { if (!lk.h) it.x = r2((100 - it.w) / 2); }),
        act('cv', 'Centre vertically', function () { if (!lk.v) it.y = r2((100 - it.h) / 2); }));
      var a = isMedia ? mediaAspect(it) : 0;
      if (isMedia) {
        var fw = act('fw', 'Fit width: as wide as the screen, the proportions stay (the rest may reach out of the screen)', function () {
          it.w = 100; it.h = hFromW(100, a); if (!lk.h) it.x = 0; if (!lk.v) it.y = r2((100 - it.h) / 2);
        });
        var fh = act('fh', 'Fit height: as tall as the screen, the proportions stay (the rest may reach out of the screen)', function () {
          it.h = 100; it.w = wFromH(100, a); if (!lk.v) it.y = 0; if (!lk.h) it.x = r2((100 - it.w) / 2);
        });
        if (!a) { fw.disabled = fh.disabled = true; fw.title = fh.title = 'Choose a picture or video first'; }
        tools.append(fw, fh);
      }
      g.append(tools);
      var sw = el('div', 'row ibs');
      if (isMedia) {
        sw.append(itoggle(keepsRatio(it), 'kr', 'kro', 'Keep proportions', function (on) { it.fit = on ? 'contain' : 'fill'; snapToFile(it); changed(); drawProps(); }));
      }
      sw.append(itoggle(lk.h, 'lhc', 'lho', 'Lock horizontal movement', function (on) { lk.h = on; refreshAll(); }),
        itoggle(lk.v, 'lvc', 'lvo', 'Lock vertical movement', function (on) { lk.v = on; refreshAll(); }));
      if (!isMedia) { tools.append.apply(tools, [].slice.call(sw.childNodes)); } else { g.append(sw); }
      if (isMedia && !keepsRatio(it)) {
        var fs = sel(it, 'fit', [['fill', 'Stretch to the box'], ['cover', 'Fill the box, cut off the rest'], ['contain', 'Fit inside the box']], function () { snapToFile(it); drawProps(); });
        g.append(field('The picture inside the box', fs));
      }
      return g;
    }

    // ---- box, shape, border, glow ----
    function labelOf(list, v) { return (list.filter(function (x) { return x[0] === v; })[0] || ['', v])[1]; }
    // several or moving colors need two to show anything
    function two(o) { if (o.colors.length < 2 && /several|moving|animated/.test(o.style)) o.colors.push('#5cb3ff'); changed(); drawProps(); }
    function boxSection(it) {
      var b = it.box, styles = [['none', 'None'], ['one', 'One color'], ['several', 'Several colors'], ['moving', 'Moving colors']];
      var parts = [field('Style', sel(b, 'style', styles, function () { two(b); }), true)];
      if (b.style !== 'none') {
        if (b.style === 'one') parts.push(field('Color', (function () { var i = el('input'); i.type = 'color'; i.value = b.colors[0]; i.oninput = function () { b.colors[0] = i.value; changed(); }; return i; })()));
        else parts.push(colorRow(b, 'colors', 4));
        parts.push(field('Opacity (0-100)', num(b, 'opacity', 0, 100)));
        if (b.style === 'moving') parts.push(field('Seconds per round', num(b, 'speed', 0.5, 30, 'any')), field('Direction', sel(b, 'dir', DIRS), true));
      }
      parts.push(field('Rounded corners', num(b, 'radius', 0, 200)), field('Padding', num(b, 'pad', 0, 200)));
      return fold('box', 'Box behind the text', labelOf(styles, b.style), parts);
    }
    function borderSection(it) {
      var b = it.border, styles = [['none', 'None'], ['one', 'One color'], ['several', 'Several colors'], ['animated', 'Animated']];
      var parts = [field('Style', sel(b, 'style', styles, function () { two(b); }), true)];
      if (b.style !== 'none') {
        parts.push(field('Width', num(b, 'w', 0, 80)));
        if (b.style === 'one') parts.push(field('Color', (function () { var i = el('input'); i.type = 'color'; i.value = b.colors[0]; i.oninput = function () { b.colors[0] = i.value; changed(); }; return i; })()));
        else parts.push(colorRow(b, 'colors', 4));
        if (b.style === 'animated') parts.push(field('Seconds per round', num(b, 'speed', 0.5, 30, 'any')), field('Direction', sel(b, 'dir', DIRS), true));
      }
      return fold('border', 'Border', labelOf(styles, b.style), parts);
    }
    function glowSection(it) {
      var g = it.glow;
      var parts = [chk(g, 'on', 'Glow', drawProps)];
      if (g.on) {
        parts.push(field('Width', num(g, 'w', 0, 150)), field('Strength (0-100)', num(g, 'strength', 0, 100)), colorRow(g, 'colors', 4),
          chk(g, 'pulse', 'Pulsating'), chk(g, 'move', 'Moving colors (with more than one color)', drawProps));
        if (g.move || g.pulse) parts.push(field('Seconds per round', num(g, 'speed', 0.5, 30, 'any')));
        if (g.move) parts.push(field('Direction', sel(g, 'dir', DIRS), true));
        if (it.border.style !== 'none') parts.push(field('Which lies on top', (function () {
          var i = el('select');
          [['', 'Border on top'], ['1', 'Glow on top']].forEach(function (x) { var o = el('option', null, x[1]); o.value = x[0]; i.append(o); });
          i.value = it.glowFirst ? '1' : '';
          i.onchange = function () { it.glowFirst = !!i.value; changed(); };
          return i;
        })(), true));
      }
      return fold('glow', 'Glow', g.on ? 'On' : 'Off', parts);
    }
    function intoSection(it) {
      var parts = [field('How far into the picture (0 to 20 pixels)', num(it, 'into', 0, 20), true), field('Fade', sel(it, 'fade', FADES), true),
        el('div', 'small wide', 'The border and the glow reach this far over the picture. With a fade they are solid at the edge and gone at the last pixel.')];
      return fold('into', 'Into the media', it.into ? it.into + ' px' : 'Off', parts);
    }
    function shapeSection(it) {
      var grid = el('div', 'shapes wide');
      SVAlert.SHAPES.forEach(function (name) {
        var b = el('button', it.shape === name ? 'on' : null);
        b.title = SHAPE_NAMES[name]; b.setAttribute('aria-label', SHAPE_NAMES[name]); b.setAttribute('aria-pressed', it.shape === name ? 'true' : 'false');
        b.innerHTML = '<svg viewBox="-2 -2 40 40" aria-hidden="true"><path d="' + SVAlert.shapePath(name, 36, 36, name === 'rect' ? 6 : 0) + '"/></svg>';
        b.onclick = function () { it.shape = name; changed(); drawProps(); };
        grid.append(b);
      });
      var parts = [grid];
      if (it.shape === 'rect') parts.push(field('Rounded corners', num(it, 'round', 0, 400), true));
      else parts.push(chk(it, 'keepShape', 'Keep shape proportions (the picture is cut to fit)'));
      return fold('shape', 'Shape', SHAPE_NAMES[it.shape] || '', parts);
    }

    // ---- how often a gift alert plays, per number of gifts ----
    function giftTable() {
      var w = el('div', 'wide gifts');
      if (!s.giftSteps || !s.giftSteps.length) s.giftSteps = copy(data.defaults[p][kind].giftSteps);
      w.append(el('div', 'small', 'From - to gifts (to 0 = no limit): times it plays (0 = once per gift).'));
      s.giftSteps.forEach(function (st, i) {
        var row = el('div', 'giftrow');
        ['from', 'to', 'plays'].forEach(function (k) { var n = num(st, k, k === 'from' ? 1 : 0, k === 'plays' ? 50 : 1000000); n.title = { from: 'From', to: 'To', plays: 'Times' }[k]; n.setAttribute('aria-label', n.title); row.append(n); });
        var x = el('button', null, '×'); x.title = 'Remove this row'; x.onclick = function () { s.giftSteps.splice(i, 1); changed(); drawProps(); };
        row.append(x);
        w.append(row);
      });
      var add = el('button', null, 'Add row');
      add.disabled = s.giftSteps.length >= 12;
      add.onclick = function () { var last = s.giftSteps[s.giftSteps.length - 1], from = last ? (last.to || last.from) + 1 : 1; s.giftSteps.push({ from: from, to: 0, plays: last && last.plays ? last.plays : 0 }); changed(); drawProps(); };
      w.append(add);
      return w;
    }

    // ---- the settings on the right ----
    function drawProps() {
      var scroll = right.scrollTop;
      right.textContent = '';
      pickers = [];
      var box = el('div', 'props'), it = byId(view);
      nameInput = null;
      if (!it) {
        view = 'style';
        right.append(el('h2', null, 'Style'));
        nameInput = text(s, 'name', { max: 60, ph: 'For example ' + kindLabel });
        box.append(group('General', [field('Name', nameInput, true), chk(s, 'enabled', 'This style is on'), chk(s, 'random', 'In the randomizer')].concat(
          // follows have no voice line, so there is nothing to start together
          kind === 'follow' ? [] : [chk(s, 'voiceWith', 'Voice starts with the alert')])));
        var when = [];
        if (amountLabel[kind] && !(s.platform === 'rumble' && kind === 'raid')) { // Rumble gives no viewer count
          when.push(field('From ' + amountLabel[kind].toLowerCase(), numberOf(s, 'min')));
          when.push(field('Up to (0 = no limit)', numberOf(s, 'max')));
        }
        if (when.length) box.append(group('Plays when (' + kindLabel + ')', when));
        var dur = el('input'); dur.type = 'number'; dur.min = 1; dur.max = 60; dur.value = s.duration / 1000;
        dur.oninput = function () { var n = parseFloat(dur.value); if (isFinite(n)) { s.duration = Math.round(n * 1000); changed(); } };
        var timing = [field('Shown for (seconds)', dur), chk(s, 'endWithMedia', 'End when the videos and sounds end'), chk(s, 'loop', 'Loop the videos and sounds', drawProps)];
        if (s.loop) timing.push(field('Times', num(s, 'loops', 1, 50)), el('div', 'small wide', 'With Loop on, the alert stays until the last round is over.'));
        if (kind === 'gift') { timing.push(chk(s, 'perGift', 'Play as often as the number of gifted subs says', drawProps)); if (s.perGift) timing.push(giftTable()); }
        box.append(group('Timing', timing));
        box.append(group('Movement', [field('Coming in', sel(s, 'animIn', animIn)), field('Going out', sel(s, 'animOut', animOut)), field('In/out speed (ms)', num(s, 'animMs', 0, 3000, 50))]));
      } else if (it.type === 'media') {
        right.append(el('h2', null, it.name));
        box.append(group('File', [filePicker(it, ['image', 'anim', 'video'], 'No picture or video', 'Picture or video file'), field('Volume (0-100)', num(it, 'volume', 0, 100))]));
        box.append(placement(it), shapeSection(it), borderSection(it), glowSection(it), intoSection(it));
        box.append(removeButton('Remove the media', it));
        box.append(el('div', 'small', 'Files come from the media manager only. Drag the blue box on the picture to move it, the corner to resize.'));
      } else if (it.type === 'text') {
        right.append(el('h2', null, it.name));
        var ta = el('textarea'); ta.rows = 3; ta.maxLength = 400; ta.value = it.text || '';
        ta.oninput = function () { it.text = ta.value; changed(); };
        box.append(group('Content', [field('Text  ({name} {amount} {message}). Enter starts a new line.', ta, true), field('Font (on the OBS PC)', text(it, 'font', { list: fontList.id, max: 60 }), true), field('Size', num(it, 'size', 8, 400)),
          field('Weight', numberSel(it, 'weight', [['400', 'Normal'], ['500', 'Medium'], ['600', 'Semi-bold'], ['700', 'Bold'], ['800', 'Extra bold'], ['900', 'Black']])), chk(it, 'italic', 'Italic'), field('Align', sel(it, 'align', ['center', 'left', 'right']))]));
        box.append(group('Colors', [field('Color', col(it, 'color')), field('Color of {name}', col(it, 'hl')), field('Outline width', num(it, 'outline', 0, 30)), field('Outline color', col(it, 'outlineColor')), chk(it, 'shadow', 'Shadow')]));
        box.append(boxSection(it), borderSection(it), glowSection(it), placement(it));
        box.append(removeButton('Remove the text', it));
        box.append(el('div', 'small', 'Drag the orange box on the picture to move the text, the corner to resize.'));
      } else {
        right.append(el('h2', null, it.name));
        box.append(group('File', [filePicker(it, ['audio'], 'No sound', 'Sound file'), field('Volume (0-100)', num(it, 'volume', 0, 100))]));
        box.append(removeButton('Remove the sound', it));
        box.append(el('div', 'small', 'The sound is played once when the alert appears. Nothing plays while you edit: use Test alert.'));
      }
      right.append(box);
      right.scrollTop = scroll;
      names();
    }
    function numberOf(o, key) { return num(o, key, 0, 10000000, 'any'); }
    function numberSel(o, key, opts) {
      var i = el('select');
      opts.forEach(function (x) { var op = el('option', null, x[1]); op.value = x[0]; i.append(op); });
      i.value = String(o[key]);
      i.onchange = function () { o[key] = parseInt(i.value, 10); changed(); };
      return i;
    }

    // ---- the buttons under the picture and the Layers list ----
    function drawLayers() {
      layersBox.textContent = '';
      var mf = SV.media.files();
      function kindOf(n) { var f = mf.filter(function (x) { return x.name === n; })[0]; return f ? mediaKind[f.kind] || f.kind : 'File'; }
      ['style', 'media', 'text', 'sound'].forEach(function (type) {
        var it = type === 'style' ? null : chosen(type);
        var label = type === 'style' ? 'Style' : TYPES[type];
        var sub = type === 'style' ? 'Settings' : !it ? 'Not added' : it.name + (type === 'media' && it.file ? ', ' + kindOf(it.file) : '');
        var b = el('button', 'layer' + ((type === 'style' ? view === 'style' : it && view === it.id) ? ' on' : ''));
        b.append(el('span', null, label), el('span', 'sub', ' (' + sub + ')'));
        b.onclick = function () {
          if (type === 'style') show('style');
          else if (chosen(type)) show(chosen(type).id);
          else add(type);
        };
        layersBox.append(b);
      });
      drawList();
    }
    function drawList() {
      layersButton.classList.toggle('on', listOpen);
      layersButton.setAttribute('aria-expanded', listOpen ? 'true' : 'false');
      layerList.hidden = !listOpen;
      if (!listOpen || renaming) return;
      layerList.textContent = '';
      if (!s.items.length) { layerList.append(el('div', 'small', 'Nothing is added yet.')); return; }
      layerList.append(el('div', 'small', 'The top one is in front. Drag a row or use the arrows. Double-click opens its settings.'));
      s.items.forEach(function (it, n) {
        var row = el('div', 'lrow' + (marked === it.id ? ' on' : '') + (it.hidden ? ' off' : ''));
        row.draggable = true;
        var grip = el('span', 'grip', '☰'), name = el('b', 'lname', it.name), type = el('span', 'small', TYPES[it.type]);
        var rn = el('button', null, 'Rename');
        rn.onclick = function (e) { e.stopPropagation(); rename(it, row, name); };
        var up = el('button', null, '▲'), down = el('button', null, '▼');
        up.title = 'Bring forward'; down.title = 'Send back'; up.disabled = n === 0; down.disabled = n === s.items.length - 1;
        up.setAttribute('aria-label', up.title); down.setAttribute('aria-label', down.title);
        up.onclick = function (e) { e.stopPropagation(); move(n, n - 1); };
        down.onclick = function (e) { e.stopPropagation(); move(n, n + 1); };
        var eye = el('button', 'eye');
        eye.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>' + (it.hidden ? '<path d="M3 3l18 18"/>' : '') + '</svg>';
        eye.title = it.hidden ? 'Switched off: click to show' : 'Shown: click to switch off';
        eye.setAttribute('aria-label', eye.title); eye.setAttribute('aria-pressed', it.hidden ? 'false' : 'true');
        eye.onclick = function (e) { e.stopPropagation(); it.hidden = !it.hidden; changed(); drawLayers(); drawHandles(); };
        var dup = el('button', null, 'Duplicate');
        dup.disabled = s.items.length >= MAX_ITEMS;
        dup.onclick = function (e) { e.stopPropagation(); duplicate(it); };
        row.append(grip, eye, name, rn, dup, type, up, down);
        row.onclick = function () { if (marked !== it.id || current[it.type] !== it.id) mark(it); };
        row.ondblclick = function () { show(it.id); };
        row.ondragstart = function (e) { e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', String(n)); };
        row.ondragover = function (e) { e.preventDefault(); row.classList.add('over'); };
        row.ondragleave = function () { row.classList.remove('over'); };
        row.ondrop = function (e) { e.preventDefault(); var from = parseInt(e.dataTransfer.getData('text/plain'), 10); if (from >= 0) move(from, n); };
        layerList.append(row);
      });
    }
    function rename(it, row, name) {
      renaming = it.id;
      row.draggable = false;
      var i = el('input'); i.type = 'text'; i.maxLength = 40; i.value = it.name; i.className = 'lname';
      var over = false;
      function end(keep) {
        if (over) return;
        over = true; renaming = null;
        var v = i.value.trim();
        if (keep && v && v !== it.name) { it.name = v; changed(); }
        drawLayers(); if (view === it.id) drawProps();
      }
      i.onclick = i.ondblclick = function (e) { e.stopPropagation(); };
      i.onkeydown = function (e) { if (e.key === 'Enter') { e.preventDefault(); end(true); } else if (e.key === 'Escape') end(false); };
      i.onblur = function () { end(true); };
      name.replaceWith(i); i.focus(); i.select();
    }
    layersButton.onclick = function () { listOpen = !listOpen; drawList(); };
    addMedia.onclick = function () { add('media'); };
    addText.onclick = function () { add('text'); };
    addSound.onclick = function () { add('sound'); };

    // ---- the stage: one still picture, nothing plays here ----
    function stageDraw() {
      SV.post('/api/alerts/preview', s).then(function (r) {
        if (closed) return;
        if (!r.ok) { msg.className = 'small warn'; msg.textContent = r.j.error || 'The picture could not be made.'; return; }
        player.show(r.j.instruction);
      });
      drawHandles();
    }
    function hbox(it) {
      var sel = marked === it.id || view === it.id;
      var b = el('div', 'hbox ' + (it.type === 'media' ? 'm' : 't') + (sel ? ' sel' : '')), grip = el('i');
      b.title = it.name;
      b.append(grip); handles.append(b);
      function place() { b.style.left = it.x + '%'; b.style.top = it.y + '%'; b.style.width = it.w + '%'; b.style.height = it.h + '%'; }
      place();
      var lk = lockOf(it);
      function drag(ev, resize) {
        ev.preventDefault(); ev.stopPropagation();
        var r = stage.getBoundingClientRect(), x0 = ev.clientX, y0 = ev.clientY, sx = it.x, sy = it.y, sw = it.w, sh = it.h, moved = false;
        function mv(e) {
          var dx = (e.clientX - x0) / r.width * 100, dy = (e.clientY - y0) / r.height * 100;
          moved = moved || Math.abs(dx) > 0.1 || Math.abs(dy) > 0.1;
          if (resize) {
            var top = it.type === 'media' ? MEDIA_MAX : TEXT_MAX;
            it.w = Math.max(2, Math.min(top, Math.round((sw + dx) * 10) / 10)); it.h = Math.max(2, Math.min(top, Math.round((sh + dy) * 10) / 10));
            var a = it.type === 'media' ? mediaAspect(it) : 0;
            if (a && keepsRatio(it)) it.h = hFromW(it.w, a); // the proportions of the picture stay
          } else {
            if (!lk.h) it.x = Math.round((sx + dx) * 10) / 10;
            if (!lk.v) it.y = Math.round((sy + dy) * 10) / 10;
          }
          place();
        }
        function up() { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); if (moved) changed(); show(it.id); }
        window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up);
      }
      b.addEventListener('pointerdown', function (e) { drag(e, false); });
      grip.addEventListener('pointerdown', function (e) { drag(e, true); });
    }
    function drawHandles() {
      handles.textContent = '';
      // back to front, so the box of the front item is on top
      for (var i = s.items.length - 1; i >= 0; i--) {
        var it = s.items[i];
        if (!it.hidden && (it.type === 'text' && it.text || it.type === 'media' && it.file)) hbox(it);
      }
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
    names(); drawLayers(); drawProps();
    if (!s.name.trim()) setTimeout(focusName, 50);
    setTimeout(function () { pickers.forEach(function (k) { k.fill(); }); drawLayers(); stageDraw(); }, 400);
  }
})();
