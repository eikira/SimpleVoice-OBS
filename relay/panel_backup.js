/* SimpleVoice control panel: backup and restore. */
(function () {
  'use strict';
  var SV = window.SV, $ = SV.$, el = SV.el;
  var info = [], token = '', timer = null, restore = null;

  function pwOK(p) {
    if ([].concat(Array.from(p)).length < 10) return 'The password needs at least 10 characters.';
    if (!/[A-Z]/.test(p)) return 'The password needs a capital letter.';
    if (!/[0-9]/.test(p)) return 'The password needs a digit.';
    if (!/[^A-Za-z0-9]/.test(p)) return 'The password needs a special character, like ! or #.';
    return '';
  }
  function ticked() { return Array.from(document.querySelectorAll('#bk-sections input[data-s]:checked')).map(function (c) { return c.getAttribute('data-s'); }); }
  function sum() {
    var t = ticked(), bytes = 0, files = 0;
    info.forEach(function (s) { if (t.indexOf(s.id) >= 0) { bytes += s.bytes; files += s.files; } });
    if ($('bk-secrets').checked) info.forEach(function (s) { if (s.id === 'secrets') { bytes += s.bytes; files += s.files; } });
    $('bk-total').textContent = 'About ' + SV.size(bytes) + ' in ' + files + ' file' + (files === 1 ? '' : 's') + ' (the zip is usually a bit smaller; pictures and videos hardly shrink).';
    $('bk-media-warn').hidden = t.indexOf('media') >= 0;
    $('bk-pwbox').hidden = !$('bk-secrets').checked;
  }
  function loadInfo() {
    SV.get('/api/backup/info').then(function (r) {
      info = r.j.sections || [];
      var box = $('bk-sections');
      var keep = {}; Array.from(box.querySelectorAll('input[data-s]')).forEach(function (c) { keep[c.getAttribute('data-s')] = c.checked; });
      box.textContent = '';
      info.filter(function (s) { return s.id !== 'secrets'; }).forEach(function (s) {
        var l = el('label', 'row'), c = el('input');
        c.type = 'checkbox'; c.setAttribute('data-s', s.id); c.checked = keep[s.id] !== undefined ? keep[s.id] : true;
        c.onchange = sum;
        l.append(c, el('b', null, s.label), el('span', 'small', s.files + ' file' + (s.files === 1 ? '' : 's') + ', ' + SV.size(s.bytes)));
        box.append(l);
      });
      box.append(el('div', 'small', 'Alert styles and the OBS addresses are part of Settings.'));
      sum();
    });
  }
  function reset() {
    clearTimeout(timer);
    if (token) SV.post('/api/backup/discard', { token: token });
    token = '';
    $('bk-make').hidden = false; $('bk-run').hidden = true; $('bk-parts').textContent = '';
    ['bk-pw1', 'bk-pw2', 'bk-pw3'].forEach(function (i) { $(i).value = ''; });
    $('bk-msg').textContent = ''; $('bk-cancel').hidden = false; $('bk-new').hidden = true; $('bk-unlock').hidden = true; $('bk-runmsg').textContent = '';
    loadInfo();
  }
  function create() {
    var m = $('bk-msg'), secs = ticked(), sec = $('bk-secrets').checked, pw = $('bk-pw1').value;
    m.className = 'small warn';
    if (!secs.length && !sec) { m.textContent = 'Tick at least one part.'; return; }
    if (sec) {
      var bad = pwOK(pw);
      if (bad) { m.textContent = bad; return; }
      if (pw !== $('bk-pw2').value) { m.textContent = 'The two passwords are not the same.'; return; }
    }
    var mode = document.querySelector('input[name=bk-mode]:checked').value;
    $('bk-create').disabled = true; m.className = 'small'; m.textContent = 'Starting...';
    SV.post('/api/backup/create', { sections: secs, secrets: sec, password: sec ? pw : '', one: mode !== 'each', each: mode !== 'one' }).then(function (r) {
      $('bk-create').disabled = false;
      if (!r.ok) { m.className = 'small warn'; m.textContent = r.j.error || 'It did not work.'; return; }
      $('bk-pw1').value = ''; $('bk-pw2').value = '';
      token = r.j.token; m.textContent = '';
      $('bk-make').hidden = true; $('bk-run').hidden = false; poll();
    });
  }
  function poll() {
    SV.get('/api/backup/status?token=' + encodeURIComponent(token)).then(function (r) {
      if (!r.ok) { $('bk-state').textContent = r.j.error || 'The backup is gone.'; $('bk-new').hidden = false; return; }
      var j = r.j.job;
      $('bk-fill').style.width = Math.round((j.progress || 0) * 100) + '%';
      if (j.state === 'running') { $('bk-state').textContent = 'Making the backup... ' + Math.round((j.progress || 0) * 100) + '%'; timer = setTimeout(poll, 600); return; }
      if (j.state === 'failed' || j.state === 'cancelled') { $('bk-state').textContent = j.state === 'failed' ? 'Failed: ' + (j.error || '') : 'Cancelled'; $('bk-cancel').hidden = true; $('bk-new').hidden = false; return; }
      $('bk-cancel').hidden = true; $('bk-fill').style.width = '100%';
      var locked = j.encrypted && !j.unlocked;
      $('bk-state').textContent = locked ? 'Done. Confirm the password to download.' : 'Done. Download your backup:';
      $('bk-unlock').hidden = !locked;
      var parts = $('bk-parts'); parts.textContent = '';
      if (!locked) (j.parts || []).forEach(function (p) {
        var row = el('div', 'row'), a = el('a', null, p.name);
        a.href = '/api/backup/download?token=' + encodeURIComponent(token) + '&part=' + encodeURIComponent(p.name); a.download = p.name;
        var b = el('button', 'main', 'Download'); b.onclick = function () { a.click(); };
        row.append(b, a, el('span', 'small', SV.size(p.size)));
        parts.append(row);
      });
      $('bk-new').hidden = false;
      if (!locked && j.encrypted) $('bk-runmsg').textContent = 'The zip is encrypted (AES-256). Keep the password: there is no way to open it without it.';
    });
  }
  function unlock() {
    var pw = $('bk-pw3').value;
    SV.post('/api/backup/unlock', { token: token, password: pw }).then(function (r) {
      if (!r.ok) { $('bk-runmsg').className = 'small warn'; $('bk-runmsg').textContent = r.j.error || 'That is not the password.'; return; }
      $('bk-pw3').value = ''; $('bk-runmsg').className = 'small'; $('bk-runmsg').textContent = ''; poll();
    });
  }

  // ---- restore ----
  function loadRestore() {
    var f = $('rs-file').files[0], m = $('rs-msg');
    if (!f) { m.className = 'small warn'; m.textContent = 'Choose a backup file first.'; return; }
    m.className = 'small'; m.textContent = 'Reading...'; $('rs-load').disabled = true;
    SV.post('/api/backup/restore/upload', null, f).then(function (r) {
      $('rs-load').disabled = false;
      if (!r.ok) { m.className = 'small warn'; m.textContent = r.j.error || 'It did not work.'; return; }
      m.textContent = ''; restore = r.j.backup;
      var b = restore;
      $('rs-info').textContent = 'Made by ' + b.app + ' ' + b.version + (b.created ? ' on ' + b.created : '') + (b.encrypted ? '. It is encrypted.' : '.');
      var box = $('rs-sections'); box.textContent = '';
      b.sections.forEach(function (s) {
        var l = el('label', 'row'), c = el('input');
        c.type = 'checkbox'; c.checked = true; c.setAttribute('data-r', s);
        l.append(c, el('b', null, { settings: 'Settings', voices: 'Voices', soundbites: 'Soundbites', media: 'Media manager files', secrets: 'Secrets' }[s] || s), el('span', 'small', (b.files[s] || 0) + ' files, ' + SV.size((b.bytes || {})[s] || 0)));
        box.append(l);
      });
      $('rs-pwbox').hidden = !b.encrypted; $('rs-box').hidden = false; $('rs-result').textContent = ''; $('rs-bar').hidden = true;
      $('rs-go').disabled = false;
    });
  }
  function applyRestore() {
    var secs = Array.from(document.querySelectorAll('#rs-sections input[data-r]:checked')).map(function (c) { return c.getAttribute('data-r'); });
    var res = $('rs-result');
    if (!secs.length) { res.className = 'small warn'; res.textContent = 'Tick at least one part.'; return; }
    if (!confirm('Restore ' + secs.join(', ') + '?\n\nFiles with the same name are replaced. A safety copy of what is replaced is saved first.')) return;
    $('rs-go').disabled = true; res.className = 'small'; res.textContent = 'Starting...';
    SV.post('/api/backup/restore/apply', { id: restore.id, sections: secs, password: $('rs-pw').value }).then(function (r) {
      if (!r.ok) { $('rs-go').disabled = false; res.className = 'small warn'; res.textContent = r.j.error || 'It did not work.'; return; }
      $('rs-pw').value = ''; $('rs-bar').hidden = false; rpoll(restore.id);
    });
  }
  function rpoll(id) {
    SV.get('/api/backup/status?token=' + encodeURIComponent(id)).then(function (r) {
      var res = $('rs-result');
      if (!r.ok) { res.className = 'small warn'; res.textContent = r.j.error || 'The restore is gone.'; return; }
      var j = r.j.job;
      $('rs-fill').style.width = Math.round((j.progress || 0) * 100) + '%';
      if (j.state === 'running' || j.state === 'ready') { res.className = 'small'; res.textContent = 'Restoring... ' + Math.round((j.progress || 0) * 100) + '%'; setTimeout(function () { rpoll(id); }, 600); return; }
      $('rs-go').disabled = false;
      if (j.state === 'failed') { res.className = 'small warn'; res.textContent = 'Nothing was changed: ' + (j.error || 'it failed.'); return; }
      var x = j.result || {}, parts = [];
      Object.keys(x.restored || {}).forEach(function (k) { parts.push(k + ': ' + x.restored[k]); });
      res.className = 'small'; res.textContent = 'Restored (' + parts.join(', ') + '). ' + (x.safetyBackup ? 'Safety copy: ' + x.safetyBackup + '. ' : '') + (x.restartNeeded ? 'Restart SimpleVoice for everything to take effect. ' : '') + (x.pairAgain ? 'The pairing secret changed: pair the extension again. ' : '') + (x.notes || []).join(' ');
      SV.media && SV.media.reload();
    });
  }

  document.addEventListener('DOMContentLoaded', function () {
    $('bk-secrets').onchange = sum;
    $('bk-create').onclick = create;
    $('bk-unlockbtn').onclick = unlock;
    $('bk-new').onclick = reset;
    $('bk-cancel').onclick = function () { SV.post('/api/backup/discard', { token: token }).then(function () { token = ''; reset(); }); };
    $('rs-load').onclick = loadRestore;
    $('rs-go').onclick = applyRestore;
    $('rs-cancel').onclick = function () { if (restore) SV.post('/api/backup/discard', { token: restore.id }); restore = null; $('rs-box').hidden = true; $('rs-file').value = ''; };
  });
  SV.hooks.backup = loadInfo;
})();
