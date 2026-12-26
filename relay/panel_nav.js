/* SimpleVoice control panel: menu, pages and small helpers shared by the page scripts. */
(function () {
  'use strict';
  var SV = window.SV = {};
  var H = { 'X-Relay-Panel': '1' };
  // Background refreshes must never disturb what the person is doing: selected text (to copy it), an opened info
  // arrow or a typing cursor. SV.busy(box) says "leave this box alone for now"; the next refresh draws it.
  SV.busy = function (box) {
    if (!box) return false;
    var s = window.getSelection();
    if (s && !s.isCollapsed && (box.contains(s.anchorNode) || box.contains(s.focusNode))) return true;
    if (box.querySelector('details[open]')) return true;
    var a = document.activeElement;
    return !!(a && box.contains(a) && /^(INPUT|TEXTAREA|SELECT)$/.test(a.tagName));
  };
  // Writing the same text again would still replace the text node and drop a selection in it, so equal writes are skipped.
  (function () {
    var d = Object.getOwnPropertyDescriptor(Node.prototype, 'textContent');
    if (!d || !d.set) return;
    Object.defineProperty(Node.prototype, 'textContent', { configurable: true, enumerable: d.enumerable, get: d.get, set: function (v) {
      if (this.nodeType === 1 && v != null && this.childNodes.length <= 1 && (!this.firstChild || this.firstChild.nodeType === 3) && d.get.call(this) === String(v)) return;
      d.set.call(this, v);
    } });
  })();
  SV.$ = function (id) { return document.getElementById(id); };
  SV.el = function (t, c, x) { var e = document.createElement(t); if (c) e.className = c; if (x != null) e.textContent = x; return e; };
  SV.get = function (path) {
    return fetch(path, { cache: 'no-store' }).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, status: r.status, j: j }; }, function () { return { ok: r.ok, status: r.status, j: {} }; }); })
      .catch(function () { return { ok: false, status: 0, j: { error: 'No connection to the relay.' } }; });
  };
  SV.post = function (path, body, raw) {
    var opt = { method: 'POST', headers: Object.assign({}, H) };
    if (raw !== undefined) { opt.body = raw; } else { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body || {}); }
    return fetch(path, opt).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, status: r.status, j: j }; }, function () { return { ok: r.ok, status: r.status, j: {} }; }); })
      .catch(function () { return { ok: false, status: 0, j: { error: 'No connection to the relay.' } }; });
  };
  SV.size = function (n) {
    if (n >= 1 << 30) return (n / (1 << 30)).toFixed(2) + ' GB';
    if (n >= 1 << 20) return (n / (1 << 20)).toFixed(1) + ' MB';
    if (n >= 1 << 10) return Math.round(n / 1024) + ' KB';
    return n + ' B';
  };
  SV.copy = function (text, btn) {
    var done = function () { if (!btn) return; var t = btn.textContent; btn.textContent = 'Copied'; setTimeout(function () { btn.textContent = t; }, 1500); };
    if (navigator.clipboard && navigator.clipboard.writeText) { navigator.clipboard.writeText(text).then(done, function () { window.prompt('Copy this:', text); }); }
    else { window.prompt('Copy this:', text); }
  };
  SV.names = { rumble: 'Rumble', youtube: 'YouTube', twitch: 'Twitch', kick: 'Kick' };
  SV.platforms = ['rumble', 'youtube', 'twitch', 'kick'];
  // what the number of an event counts (the From / Up to range of a style)
  SV.amountLabel = { tip: 'Amount', sticker: 'Amount', gift: 'Gifted subs', raid: 'Viewers', sub: 'Months', milestone: 'Months' };
  SV.hooks = {};

  // ---- tabs: a row of buttons (data-tab) switches the panes (data-pane) that follow it ----
  SV.tabs = function (bar, onpick) {
    var host = bar.parentNode;
    function pick(name) {
      bar.querySelectorAll('button').forEach(function (b) { b.classList.toggle('on', b.getAttribute('data-tab') === name); });
      host.querySelectorAll(':scope > [data-pane]').forEach(function (p) { p.hidden = p.getAttribute('data-pane') !== name; });
      if (onpick) onpick(name);
    }
    bar.addEventListener('click', function (e) { var b = e.target.closest('button[data-tab]'); if (b) pick(b.getAttribute('data-tab')); });
    var first = bar.querySelector('button.on[data-tab]') || bar.querySelector('button[data-tab]');
    if (first) pick(first.getAttribute('data-tab')); // a tab row always starts with one tab showing, the others hidden
    return pick;
  };

  // ---- dark by default, light on request ----
  function themeButton() {
    var b = SV.$('theme'), root = document.documentElement;
    function label() { b.textContent = root.dataset.theme === 'light' ? 'Switch to dark' : 'Switch to light'; }
    b.onclick = function () {
      root.dataset.theme = root.dataset.theme === 'light' ? 'dark' : 'light';
      try { localStorage.setItem('sv-theme', root.dataset.theme); } catch (e) { /* the choice is kept for this visit only */ }
      label();
    };
    label();
  }

  // ---- pages ----
  var current = '';
  function show(page) {
    var pages = document.querySelectorAll('section.page');
    var found = false;
    pages.forEach(function (p) { if (p.id === 'page-' + page) found = true; });
    if (!found) page = 'settings';
    pages.forEach(function (p) { p.hidden = p.id !== 'page-' + page; });
    document.querySelectorAll('#menu a.nav').forEach(function (a) { a.classList.toggle('on', a.getAttribute('data-page') === page); });
    var changed = page !== current;
    current = page;
    if (changed && SV.hooks[page]) SV.hooks[page]();
    window.scrollTo(0, 0);
  }
  window.addEventListener('hashchange', function () { show(location.hash.replace(/^#/, '')); });
  document.addEventListener('DOMContentLoaded', function () {
    themeButton();
    document.querySelectorAll('section.page > .tabs').forEach(function (bar) { SV.tabs(bar); });
    show(location.hash.replace(/^#/, '') || 'settings');
  });
  SV.current = function () { return current; };

  // ---- the small status marks next to each platform ----
  SV.apiStates = {};
  function marks() {
    SV.get('/api/alerts').then(function (r) {
      if (!r.ok) return;
      SV.apiStates = r.j.api || {};
      SV.platforms.forEach(function (p) {
        var sub = document.querySelector('#menu .sub[data-p="' + p + '"]');
        if (!sub) return;
        var s = SV.apiStates[p] || { state: 'none' }, dot = sub.closest('a').querySelector('.dot');
        dot.className = 'dot ' + (s.state === 'ok' ? 'ok' : s.state === 'connecting' ? 'wait' : s.state === 'error' ? 'bad' : '');
        sub.textContent = s.state === 'ok' ? (s.account ? 'Connected as ' + s.account : 'Connected') : s.state === 'connecting' ? 'Waiting for you' : s.state === 'error' ? 'Problem' : 'Not connected';
        sub.title = s.state === 'ok' ? 'The API is connected' : s.detail || 'The API is not connected. Alerts need it.';
      });
    });
  }
  setInterval(marks, 4000);
  document.addEventListener('DOMContentLoaded', marks);
  SV.marks = marks;
})();
