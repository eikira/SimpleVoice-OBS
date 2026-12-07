/* SimpleVoice control panel: the media manager page. */
(function () {
  'use strict';
  var SV = window.SV, $ = SV.$, el = SV.el;
  var lib = { files: [], folder: '', total: 0 };
  var pend = {};   // id -> view from the relay + what the user has chosen
  var filter = {}, typeFilter = {}, sortBy = 'date', sortDir = -1;
  var TYPES = [['video', 'Video'], ['audio', 'Audio'], ['picture', 'Pictures']];
  // the three groups of the quick filter and the sort by type; an animated picture is a picture
  function group(f) { return f.kind === 'video' ? 'video' : f.kind === 'audio' ? 'audio' : f.kind === 'image' || f.kind === 'anim' ? 'picture' : 'other'; }
  var GROUP_ORDER = { video: 0, audio: 1, picture: 2, other: 3 };
  var timer = null;

  function infoText(i) {
    if (!i) return '';
    var p = [];
    if (i.w) p.push(i.w + 'x' + i.h);
    if (i.vcodec) p.push(i.vcodec + (i.fps ? ' ' + Math.round(i.fps * 10) / 10 + ' fps' : ''));
    if (i.hasAudio) p.push(i.acodec + (i.channels ? ' ' + i.channels + ' ch' : '') + (i.rate ? ' ' + Math.round(i.rate / 100) / 10 + ' kHz' : ''));
    if (i.duration) p.push(i.duration.toFixed(1) + ' s');
    return p.join(', ');
  }

  // ---- upload ----
  var upQueue = [], upBusy = false;
  function note(t, bad) { var n = $('mm-note'); n.textContent = t || ''; n.className = 'small' + (bad ? ' warn' : ''); }
  function addFiles(list) {
    for (var i = 0; i < list.length; i++) upQueue.push(list[i]);
    pump();
  }
  function pump() {
    if (upBusy) return;
    var f = upQueue.shift();
    if (!f) { note(''); return; }
    upBusy = true;
    note('Checking ' + f.name + (upQueue.length ? ' (' + upQueue.length + ' more waiting)' : '') + '...');
    SV.post('/api/media/upload?name=' + encodeURIComponent(f.name), null, f).then(function (r) {
      upBusy = false;
      if (r.ok && r.j.file) { pend[r.j.file.id] = fresh(r.j.file); drawPending(); }
      else note(f.name + ': ' + (r.j.error || 'It did not work.'), true);
      pump();
    });
  }
  function fresh(v) {
    var base = v.name.replace(/\.[^.]*$/, '');
    return { v: v, base: base, crop: !!(v.plan && v.plan.crop), plats: [], over: false, problem: '' };
  }

  // ---- the check step ----
  function drawPending() {
    var box = $('mm-pending'), ids = Object.keys(pend);
    box.textContent = '';
    $('mm-pendwrap').hidden = ids.length === 0;
    var have = {};
    lib.files.forEach(function (f) { have[f.name.toLowerCase()] = true; });
    ids.forEach(function (id) {
      var p = pend[id], v = p.v, plan = v.plan || {}, c = el('div', 'card');
      var top = el('div', 'row');
      top.append(el('b', 'grow', v.orig), el('span', 'small', SV.size(v.size)));
      var no = el('button', null, 'Remove');
      no.onclick = function () { SV.post('/api/media/discard', { id: id }); delete pend[id]; drawPending(); };
      top.append(no);
      c.append(top);
      c.append(el('div', 'small', 'Found: ' + infoText(v.info)));
      var what = el('div', 'small');
      if (plan.mode === 'keep') what.textContent = 'This file already fits the rules and is stored as it is.';
      else what.textContent = 'It will be changed: ' + (plan.reasons || []).join('; ') + '.';
      c.append(what);
      if (plan.canCrop) {
        var l = el('label', 'row'), cb = el('input');
        cb.type = 'checkbox'; cb.checked = p.crop;
        cb.onchange = function () {
          p.crop = cb.checked;
          SV.post('/api/media/replan', { id: id, crop: p.crop }).then(function (r) {
            if (r.ok) { var keep = p; p.v = r.j.file; p.base = r.j.file.name.replace(/\.[^.]*$/, ''); pend[id] = keep; }
            drawPending();
          });
        };
        l.append(cb, el('span', null, 'Make it smaller and crop to 16:9 (the picture is taller than 16:9 and larger than 1920x1080)'));
        c.append(l);
      }
      var nm = el('div', 'row'), inp = el('input', 'grow');
      inp.value = p.base; inp.maxLength = 80;
      inp.oninput = function () { p.base = inp.value; ex(); };
      nm.append(el('b', null, 'Stored as'), inp, el('span', 'small', plan.outExt || ''));
      c.append(nm);
      var exl = el('label', 'row'), ecb = el('input');
      ecb.type = 'checkbox'; ecb.checked = p.over;
      ecb.onchange = function () { p.over = ecb.checked; };
      exl.append(ecb, el('span', 'warn', 'A file with this name already exists. Tick to replace it.'));
      function ex() { exl.hidden = !have[(p.base + (plan.outExt || '')).toLowerCase()]; }
      ex();
      c.append(exl);
      var pl = el('div', 'row');
      pl.append(el('span', 'small', 'Used on (only a label to find it again):'));
      SV.platforms.forEach(function (q) {
        var l2 = el('label'), c2 = el('input');
        c2.type = 'checkbox'; c2.checked = p.plats.indexOf(q) >= 0;
        c2.onchange = function () { p.plats = SV.platforms.filter(function (x) { return x === q ? c2.checked : p.plats.indexOf(x) >= 0; }); };
        l2.append(c2, document.createTextNode(' ' + SV.names[q] + '  '));
        pl.append(l2);
      });
      c.append(pl);
      if (p.problem) c.append(el('div', 'small warn', p.problem));
      box.append(c);
    });
  }
  function confirmAll() {
    var items = Object.keys(pend).map(function (id) {
      var p = pend[id];
      return { id: id, name: p.base + (p.v.plan.outExt || ''), crop: p.crop, overwrite: p.over, platforms: p.plats };
    });
    if (!items.length) return;
    $('mm-confirm').disabled = true;
    SV.post('/api/media/confirm', { items: items }).then(function (r) {
      $('mm-confirm').disabled = false;
      var probs = r.j.problems || {};
      (r.j.queued || []).forEach(function (id) { delete pend[id]; });
      Object.keys(probs).forEach(function (id) {
        if (pend[id]) pend[id].problem = probs[id] === 'exists' ? 'A file with this name exists. Tick "replace" or choose another name.' : probs[id];
      });
      drawPending(); jobs();
    });
  }

  // ---- conversions ----
  // Finished notices go away by themselves (done and cancelled after about 6 seconds, with a short fade), each has an X,
  // and "Clear all" removes every finished one. A failed one stays until it is closed: it says what went wrong.
  var lastActive = false, doneSince = {}, clearing = {};
  var FADE_AFTER = 5000, CLEAR_AFTER = 6000;
  function clearJob(id) {
    if (clearing[id]) return;
    clearing[id] = true;
    SV.post('/api/media/jobs/clear', { id: id || '' }).then(function () { clearing[id] = false; delete doneSince[id]; jobs(); });
  }
  function jobs() {
    SV.get('/api/media/jobs').then(function (r) {
      var list = r.j.jobs || [];
      var box = $('mm-jobs'), active = false, finished = 0, waitingToFade = false, now = Date.now();
      if (SV.busy(box)) { clearTimeout(timer); timer = setTimeout(jobs, 1500); return; }
      box.textContent = '';
      $('mm-jobwrap').hidden = list.length === 0;
      list.slice(-12).forEach(function (j) {
        var over = j.state === 'done' || j.state === 'failed' || j.state === 'cancelled';
        var c = el('div', 'card inner'), row = el('div', 'row');
        row.append(el('b', 'grow', j.name));
        var st = { queued: 'Waiting', running: 'Converting ' + Math.round((j.progress || 0) * 100) + '%', done: 'Done', failed: 'Failed', cancelled: 'Cancelled' }[j.state] || j.state;
        row.append(el('span', 'small' + (j.state === 'failed' ? ' warn' : ''), st));
        if (j.state === 'queued' || j.state === 'running') {
          active = true;
          var cb = el('button', null, 'Cancel');
          cb.onclick = function () { SV.post('/api/media/cancel', { id: j.id }).then(jobs); };
          row.append(cb);
        }
        if (over) {
          finished++;
          var x = el('button', 'x', '×');
          x.title = 'Close'; x.setAttribute('aria-label', 'Close this notice');
          x.onclick = function () { clearJob(j.id); };
          row.append(x);
          if (j.state !== 'failed') {
            if (!doneSince[j.id]) doneSince[j.id] = now;
            var age = now - doneSince[j.id];
            if (age >= CLEAR_AFTER) clearJob(j.id);
            else { waitingToFade = true; if (age >= FADE_AFTER) c.classList.add('fading'); }
          }
        }
        c.append(row);
        if (j.state === 'running' || j.state === 'queued') {
          var bar = el('div', 'bar'), fill = el('div', 'fill');
          fill.style.width = Math.round((j.state === 'running' ? j.progress || 0 : 0) * 100) + '%';
          bar.append(fill); c.append(bar);
        }
        if (j.error) c.append(el('div', 'small warn', j.error));
        box.append(c);
      });
      $('mm-jobclear').hidden = finished === 0;
      if (lastActive && !active) loadLib();
      lastActive = active;
      clearTimeout(timer);
      if (active) timer = setTimeout(jobs, 800);
      else if (waitingToFade) timer = setTimeout(jobs, 1000);
      else if (SV.current() === 'media') timer = setTimeout(jobs, 4000);
    });
  }

  // ---- the library ----
  function loadLib() {
    SV.get('/api/media/list').then(function (r) {
      if (!r.ok) return;
      lib = { files: r.j.files || [], folder: r.j.folder || '', total: r.j.total || 0 };
      $('mm-folder').textContent = lib.folder;
      drawLib(); drawPending();
    });
  }
  function two(n) { return n < 10 ? '0' + n : '' + n; }
  function clock(s) { s = Math.max(0, Math.floor(s || 0)); return Math.floor(s / 60) + ':' + two(s % 60); }
  var playing = null; // only one file plays at a time

  // A small player: picture, play/pause, stop, progress bar, volume. A double click on the picture goes full screen,
  // another double click or ESC comes back. Pictures have no controls; they are only shown (large).
  function player(f, url) {
    var box = el('div', 'mplayer'), stage = el('div', 'mstage'), g = group(f), m = null;
    if (g === 'picture') {
      var im = el('img'); im.src = url; im.loading = 'lazy'; im.alt = f.name;
      stage.append(im);
      if (f.alpha) stage.classList.add('alpha');
    } else if (g === 'video' || g === 'audio') {
      m = el(g === 'video' ? 'video' : 'audio');
      m.src = url; m.preload = 'metadata'; m.volume = 0.8; m.playsInline = true;
      if (g === 'video') stage.append(m); else { stage.classList.add('snd'); stage.append(el('span', null, '♪'), m); }
    } else { stage.classList.add('snd'); stage.append(el('span', null, '?')); }
    box.append(stage);
    var fs = function () {
      if (document.fullscreenElement === box) document.exitFullscreen();
      else if (g !== 'audio' && g !== 'other' && box.requestFullscreen) box.requestFullscreen().catch(function () {});
    };
    var tap = null;
    stage.ondblclick = function () { clearTimeout(tap); fs(); };
    if (!m) return box;
    var ctl = el('div', 'mstack'), pp = el('button', 'pbtn', '▶'), stop = el('button', 'pbtn', '■');
    pp.title = 'Play / pause'; stop.title = 'Stop';
    var bar = el('input'), tm = el('span', 'small mtime', '0:00 / 0:00'), vol = el('input');
    bar.type = 'range'; bar.min = 0; bar.max = 1000; bar.value = 0; bar.title = 'Position';
    vol.type = 'range'; vol.min = 0; vol.max = 100; vol.value = 80; vol.title = 'Volume';
    var seeking = false;
    function show() { tm.textContent = clock(m.currentTime) + ' / ' + clock(m.duration); if (!seeking && m.duration) bar.value = Math.round(m.currentTime / m.duration * 1000); }
    function toggle() { if (m.paused) m.play().catch(function () {}); else m.pause(); }
    pp.onclick = toggle;
    if (g === 'video') stage.onclick = function () { clearTimeout(tap); tap = setTimeout(toggle, 250); };
    stop.onclick = function () { m.pause(); m.currentTime = 0; show(); };
    bar.oninput = function () { seeking = true; if (m.duration) m.currentTime = bar.value / 1000 * m.duration; show(); };
    bar.onchange = function () { seeking = false; };
    vol.oninput = function () { m.volume = vol.value / 100; };
    m.onplay = function () { if (playing && playing !== m) playing.pause(); playing = m; pp.textContent = '❚❚'; };
    m.onpause = function () { pp.textContent = '▶'; };
    m.onended = function () { pp.textContent = '▶'; m.currentTime = 0; show(); };
    m.ontimeupdate = show; m.ondurationchange = show;
    m.onloadedmetadata = function () { show(); if (g === 'video' && m.currentTime === 0) m.currentTime = 0.05; }; // shows the first picture instead of black
    var r1 = el('div', 'mctl'), r2 = el('div', 'mctl');
    r1.append(pp, stop, bar, tm);
    r2.append(el('span', 'small', 'Volume'), vol);
    ctl.append(r1, r2);
    box.append(ctl);
    return box;
  }

  function when(sec) { var d = new Date(sec * 1000); return d.toLocaleDateString() + ' ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); }
  function details(f) {
    var rows = [];
    function add(k, v) { if (v !== '' && v != null) rows.push([k, v]); }
    add('Type', { video: 'Video', audio: 'Sound', image: 'Picture', anim: 'Animated picture' }[f.kind] || f.kind);
    add('Size', SV.size(f.size));
    if (f.w) add('Picture size', f.w + ' x ' + f.h + (f.w * 9 === f.h * 16 ? ' (16:9)' : ''));
    if (f.fps && (f.kind === 'video' || f.kind === 'anim')) add('Frame rate', Math.round(f.fps * 100) / 100 + ' fps');
    if (f.dur) add('Length', clock(f.dur) + ' (' + f.dur.toFixed(1) + ' s)');
    if (f.vcodec) add('Video', f.vcodec.toUpperCase());
    if (f.acodec) add(f.kind === 'audio' ? 'Sound' : 'Sound track', f.acodec.toUpperCase() + (f.channels ? ', ' + (f.channels === 1 ? 'mono' : f.channels === 2 ? 'stereo' : f.channels + ' channels') : '') + (f.rate ? ', ' + Math.round(f.rate / 100) / 10 + ' kHz' : ''));
    if (f.bitrate) add('Bit rate', f.bitrate >= 1000 ? Math.round(f.bitrate / 100) / 10 + ' Mbit/s' : f.bitrate + ' kbit/s');
    if (f.alpha) add('Transparency', 'yes');
    add('Changed', when(f.mod));
    var dl = el('dl', 'mdl');
    rows.forEach(function (r) { dl.append(el('dt', null, r[0]), el('dd', null, r[1])); });
    var u = f.usedBy || [];
    dl.append(el('dt', null, 'Used by'), el('dd', null, u.length ? u.join(', ') : 'no alert style'));
    return dl;
  }

  function drawLib() {
    var box = $('mm-lib'), want = SV.platforms.filter(function (p) { return filter[p]; });
    var types = TYPES.filter(function (x) { return typeFilter[x[0]]; }).map(function (x) { return x[0]; });
    var rows = lib.files.filter(function (f) {
      return (!want.length || want.some(function (p) { return (f.platforms || []).indexOf(p) >= 0; })) && (!types.length || types.indexOf(group(f)) >= 0);
    });
    rows.sort(function (a, b) {
      var x, y, n = a.name.toLowerCase() < b.name.toLowerCase() ? -1 : a.name.toLowerCase() > b.name.toLowerCase() ? 1 : 0;
      if (sortBy === 'name') return n * sortDir;
      if (sortBy === 'type') { x = GROUP_ORDER[group(a)]; y = GROUP_ORDER[group(b)]; if (x === y) return n; return (x - y) * sortDir; }
      if (sortBy === 'size') { x = a.size; y = b.size; } else { x = a.mod; y = b.mod; }
      return (x < y ? -1 : x > y ? 1 : 0) * sortDir;
    });
    if (playing) { playing.pause(); playing = null; }
    box.textContent = '';
    var shown = want.length || types.length;
    $('mm-total').textContent = lib.files.length + ' file' + (lib.files.length === 1 ? '' : 's') + ', ' + SV.size(lib.total) + (shown ? ' (showing ' + rows.length + ')' : '');
    if (!rows.length) { box.append(el('div', 'small', lib.files.length ? 'No file matches this filter.' : 'The media manager is empty. Upload files above.')); return; }
    rows.forEach(function (f) {
      var c = el('div', 'mcard'), url = '/api/media/file?name=' + encodeURIComponent(f.name);
      var info = el('div', 'minfo');
      info.append(el('b', 'mname', f.name), details(f));
      var pl = el('div', 'row');
      pl.append(el('span', 'small', 'Used on:'));
      SV.platforms.forEach(function (q) {
        var l = el('label', 'small'), cb = el('input');
        cb.type = 'checkbox'; cb.checked = (f.platforms || []).indexOf(q) >= 0;
        cb.onchange = function () {
          var next = SV.platforms.filter(function (x) { return x === q ? cb.checked : (f.platforms || []).indexOf(x) >= 0; });
          f.platforms = next;
          SV.post('/api/media/tags', { name: f.name, platforms: next });
        };
        l.append(cb, document.createTextNode(' ' + SV.names[q] + '  '));
        pl.append(l);
      });
      info.append(pl);
      var ren = el('button', null, 'Rename');
      ren.onclick = function () { renameFile(f.name); };
      var del = el('button', 'danger', 'Delete');
      del.onclick = function () { removeFile(f.name, false); };
      info.append(ren, document.createTextNode(' '), del);
      c.append(player(f, url), info);
      box.append(c);
    });
  }
  // The ending (.webm, .m4a ...) stays; alert styles that use the file follow the new name.
  function renameFile(name) {
    var dot = name.lastIndexOf('.'), ext = dot > 0 ? name.slice(dot) : '';
    var want = prompt('New name for "' + name + '" (the ending ' + ext + ' stays):', dot > 0 ? name.slice(0, dot) : name);
    if (want === null || !want.trim()) return;
    SV.post('/api/media/rename', { name: name, newName: want.trim() }).then(function (r) {
      if (!r.ok) alert(r.j.error || 'It did not work.');
      loadLib();
    });
  }
  function removeFile(name, force) {
    if (!force && !confirm('Delete "' + name + '" from the media manager?')) return;
    SV.post('/api/media/delete', { name: name, force: force }).then(function (r) {
      if (r.status === 409 && r.j.error === 'used') {
        if (confirm('"' + name + '" is used by these alert styles:\n\n' + (r.j.usedBy || []).join('\n') + '\n\nDelete it anyway? Those styles will show no picture or sound.')) removeFile(name, true);
        return;
      }
      if (!r.ok) alert(r.j.error || 'It did not work.');
      loadLib();
    });
  }

  // ---- the folder ----
  function folderDialog() {
    $('mm-folderform').hidden = false;
    $('mm-newfolder').value = lib.folder;
    $('mm-newfolder').focus();
  }
  function applyFolder() {
    var path = $('mm-newfolder').value.trim();
    if (!path) return;
    var move = document.querySelector('input[name=mm-move]:checked').value === 'move';
    $('mm-folderbtn').disabled = true;
    SV.post('/api/media/folder', { path: path, move: move }).then(function (r) {
      $('mm-folderbtn').disabled = false;
      if (!r.ok) { $('mm-foldermsg').textContent = r.j.error || 'It did not work.'; $('mm-foldermsg').className = 'small warn'; return; }
      $('mm-folderform').hidden = true; $('mm-foldermsg').textContent = '';
      loadLib();
    });
  }

  document.addEventListener('DOMContentLoaded', function () {
    var drop = $('mm-drop'), pick = $('mm-file');
    $('mm-pick').onclick = function () { pick.click(); };
    pick.onchange = function () { addFiles(pick.files); pick.value = ''; };
    ['dragenter', 'dragover'].forEach(function (n) { drop.addEventListener(n, function (e) { e.preventDefault(); drop.classList.add('over'); }); });
    ['dragleave', 'drop'].forEach(function (n) { drop.addEventListener(n, function (e) { e.preventDefault(); drop.classList.remove('over'); }); });
    drop.addEventListener('drop', function (e) { if (e.dataTransfer && e.dataTransfer.files.length) addFiles(e.dataTransfer.files); });
    $('mm-confirm').onclick = confirmAll;
    $('mm-open').onclick = function () { SV.post('/api/media/open'); };
    $('mm-change').onclick = folderDialog;
    $('mm-folderbtn').onclick = applyFolder;
    $('mm-foldercancel').onclick = function () { $('mm-folderform').hidden = true; };
    var fb = $('mm-filter');
    SV.platforms.forEach(function (p) {
      var l = el('label', 'small'), cb = el('input');
      cb.type = 'checkbox'; cb.onchange = function () { filter[p] = cb.checked; drawLib(); };
      l.append(cb, document.createTextNode(' ' + SV.names[p] + '  '));
      fb.append(l);
    });
    var tb = $('mm-types');
    TYPES.forEach(function (x) {
      var l = el('label', 'small'), cb = el('input');
      cb.type = 'checkbox'; cb.onchange = function () { typeFilter[x[0]] = cb.checked; drawLib(); };
      l.append(cb, document.createTextNode(' ' + x[1] + '  '));
      tb.append(l);
    });
    $('mm-jobclear').onclick = function () { clearJob(''); };
    $('mm-sort').onchange = function () { sortBy = $('mm-sort').value; drawLib(); };
    $('mm-dir').onclick = function () { sortDir = -sortDir; $('mm-dir').textContent = sortDir < 0 ? 'Descending' : 'Ascending'; drawLib(); };
    SV.get('/api/media/pending').then(function (r) {
      (r.j.files || []).forEach(function (v) { pend[v.id] = fresh(v); });
      drawPending();
    });
  });
  SV.hooks.media = function () { loadLib(); jobs(); };
  SV.media = { reload: loadLib, files: function () { return lib.files; }, addFiles: addFiles };
})();
