/*
 * Chat controls: lists the chat lines as they arrive (event stream /events?id=<chat id>) and sends
 * pin / unpin / delete orders to POST /chat/control. Everything a viewer wrote is put on the page with textContent.
 */
(function () {
  'use strict';
  var V = window.VSChat, MAX = 100;
  var list = document.getElementById('list'), state = document.getElementById('state');
  var Q = new URLSearchParams(location.search), id = Q.get('id') || '', key = Q.get('k') || '', rows = {};

  function say(text, bad) { state.textContent = text; state.className = bad ? 'bad' : ''; }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }

  function order(act, lid) {
    return fetch('/chat/control', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Relay-Control': '1' }, body: JSON.stringify({ act: act, lid: lid, id: id, k: key }) })
      .then(function (r) {
        if (r.status === 403) throw new Error('refused. Copy the Chat controls address again from the extension (click Save there first), and use an address on the relay\'s own network.');
        if (!r.ok) throw new Error('The relay answered ' + r.status);
        say('Connected. Orders go to every open chat overlay.');
        return true;
      }).catch(function (e) { say('Not sent: ' + e.message, true); return false; });
  }

  function gone(lid) {
    var r = rows[lid];
    if (!r) return;
    r.classList.remove('pinned'); r.classList.add('gone');
    r.querySelectorAll('button').forEach(function (b) { b.disabled = true; });
  }

  function add(line) {
    if (!line.id || rows[line.id]) return;
    var r = el('div', 'row'), head = el('div'), lid = line.id;
    head.appendChild(el('span', 'who', line.user));
    if (line.don) head.appendChild(el('span', 'don', V.donTitle(line.don, line.platform, false)));
    r.appendChild(head);
    r.appendChild(el('div', 'text', line.parts.map(function (p) { return p.t === 't' ? p.v : p.a; }).join('')));
    [['pin', 'Pin'], ['unpin', 'Unpin'], ['delete', 'Delete']].forEach(function (a) {
      var b = el('button', '', a[1]);
      b.type = 'button';
      b.onclick = function () {
        order(a[0], lid).then(function (ok) {
          if (!ok) return;
          if (a[0] === 'delete') gone(lid); else r.classList.toggle('pinned', a[0] === 'pin');
        });
      };
      r.appendChild(b);
    });
    rows[lid] = r;
    list.prepend(r);
    while (list.children.length > MAX) {
      var old = list.lastChild;
      Object.keys(rows).forEach(function (k) { if (rows[k] === old) delete rows[k]; });
      old.remove();
    }
  }

  function connect() {
    var es = new EventSource('/events?id=' + encodeURIComponent(id));
    es.onopen = function () { say('Connected. Waiting for chat: lines from now on are listed here.'); };
    es.addEventListener('chat', function (ev) {
      var line;
      try { line = V.unpackLine(JSON.parse(ev.data)); } catch (e) { return; }
      if (!line) return;
      if (line.ctl === 'clear') return Object.keys(rows).forEach(gone);
      if (line.ctl === 'delete') return line.ids.forEach(gone);
      if (!line.ctl) add(line);
    });
    es.onerror = function () { say('Relay not reachable, trying again...', true); if (es.readyState === 2) setTimeout(connect, 3000); };
  }

  if (!id || !key) say('This address needs the chat ID and the control key. Copy the Chat controls address from the extension settings (OBS addresses).', true);
  else connect();
})();
