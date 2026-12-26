/* SimpleVoice control panel: one page per platform. Header, then the tabs Connection and Alerts. */
(function () {
  'use strict';
  var SV = window.SV, $ = SV.$, el = SV.el;
  var data = null, plat = null, timer = null;
  var ui = {};   // platform -> { pick, editing }

  var subtitle = 'One style per event type, separate from the other platforms.';
  var help = {
    rumble: {
      intro: 'Connecting the Rumble Live Stream API is highly recommended for better functionality: follows, subscriptions and rants become alerts, and the relay can tell the extension who is a subscriber when the chat badges do not show it.',
      steps: 'On Rumble, open your account and find the Live Stream API page. Copy the whole address shown there (it contains your key) and paste it here. The key is kept only by this relay, in a file only you can read. It is never given to the extension or OBS.'
    },
    twitch: {
      intro: 'Twitch needs a free application of your own. It uses a one-time code that you type on Twitch, so no password is entered here.',
      steps: 'Go to dev.twitch.tv/console, register an application (Client Type: Public), and paste its Client ID. Subscriptions and bits need an Affiliate or Partner account.'
    },
    youtube: {
      intro: 'YouTube needs a free login key of your own from Google Cloud (about 10 minutes, once). Super Chats, new members and gifted memberships become alerts while a live broadcast runs.',
      // one entry per step; a part {a, t} is a link
      steps: [
        ['Open ', { a: 'https://console.cloud.google.com', t: 'console.cloud.google.com' }, ' and sign in with the Google account that owns your YouTube channel. (Google shows its pages in your account\'s language.)'],
        ['Top bar: the project list, then New project. Name it SimpleVoice, Create, and keep it selected.'],
        ['Menu \u2630, APIs & Services, Library: search "YouTube Data API v3" and click Enable. (This lets your project read your channel.)'],
        ['Menu \u2630, APIs & Services, OAuth consent screen (also called Google Auth Platform), Get started: app name SimpleVoice, your email, Audience External, your email again, tick the agreement, Create.'],
        ['Left: Audience, Test users, Add users: your own Google address, Save.'],
        ['Left: Clients, Create client. Application type: TVs and Limited Input devices. Create, then copy the Client ID and the Client secret (Google may show the secret only now).'],
        ['Paste both below. Your code appears at once; open ', { a: 'https://www.google.com/device', t: 'google.com/device' }, ', pick your stream channel, type the code. "Google hasn\'t verified this app" is normal (the app is yours): Continue, then Allow.'],
        ['So Google does not log you out after 7 days: Audience, Publish app, Confirm.']
      ],
      after: 'The relay asks YouTube only every 10 seconds or more, because YouTube limits how much you may ask per day.'
    },
    kick: {
      intro: 'Kick is the least tested part. Kick sends events to a web address, so this relay must be reachable from the internet (for example through a tunnel), and that address must be entered in your Kick app.',
      steps: 'Create an app on Kick\'s developer page, paste its Client ID and secret, set its redirect address to the one shown below, then use "Allow access". Webhook address for Kick: your public address + /kick/webhook. This has not been tried with a real Kick account.'
    }
  };
  var ruleText = {
    follow: 'Every new follower', sub: 'Every new subscription', gift: 'Gifted subscriptions', tip: 'Every tip or paid message', raid: 'Every raid',
    milestone: 'Every member milestone', sticker: 'Every Super Sticker'
  };
  // where a platform calls it something else (YouTube: members are paid, subscribers are free)
  var ruleTextOf = {
    youtube: { follow: 'Every new subscriber (only public subscriptions, checked once a minute)', sub: 'Every new member', gift: 'Gifted memberships', tip: 'Every Super Chat' }
  };

  function rule(p, kind, s) {
    var base = (ruleTextOf[p] && ruleTextOf[p][kind]) || ruleText[kind] || 'Every event';
    if (!SV.amountLabel[kind] || (!s.min && !s.max)) return base;
    return SV.amountLabel[kind] + ': ' + (s.max ? s.min + ' to ' + s.max : s.min + ' or more');
  }

  function toggle(label, on, change) {
    var l = el('label', 'switch'), i = el('input'), t = el('span', 'track'), x = el('span', null, label + ': ' + (on ? 'On' : 'Off'));
    i.type = 'checkbox'; i.checked = on;
    i.onchange = function () { x.textContent = label + ': ' + (i.checked ? 'On' : 'Off'); change(i.checked); };
    l.append(i, t, x);
    return l;
  }

  function flash(btn, text) {
    var was = btn.dataset.was || btn.textContent;
    btn.dataset.was = was; btn.textContent = text;
    setTimeout(function () { btn.textContent = was; delete btn.dataset.was; }, 2000);
  }
  function sent(r) { return r.ok ? (r.j.listeners ? 'Sent' : 'OBS not open') : (r.j.error || 'Failed'); }

  // ---- the page frame, built once per platform ----
  function build(p) {
    var page = $('page-' + p), u = ui[p] = { editing: false };
    page.textContent = '';
    var list = el('div', 'view'); u.list = list;
    var head = el('div', 'head'), tt = el('div');
    tt.append(el('h1', null, SV.names[p]), el('p', null, subtitle));
    head.append(tt);

    // "New event style" belongs to the Alerts tab only: it is the first thing in that tab
    var add = el('button', 'main', 'New event style');
    add.onclick = function () { u.chooser.hidden = !u.chooser.hidden; };
    var tools = el('div', 'row'); tools.append(el('span', 'grow small', 'A style says how one alert looks. Pick the alert, then design it.'), add);
    var ch = el('div', 'card'); ch.hidden = true; u.chooser = ch;
    var sel = el('select', 'grow'); sel.id = 'pf-kind-' + p; u.kind = sel;
    var go = el('button', 'main', 'Create'), no = el('button', null, 'Cancel');
    no.onclick = function () { ch.hidden = true; };
    go.onclick = function () { ch.hidden = true; SV.alerts.open(p, null, sel.value); };
    var r = el('div', 'row'); r.append(el('b', null, 'Which alert is the style for?'), sel, go, no);
    ch.append(r);

    var bar = el('div', 'tabs'); bar.setAttribute('role', 'tablist');
    [['connection', 'Connection'], ['alerts', 'Alerts']].forEach(function (t) { var b = el('button', null, t[1]); b.setAttribute('data-tab', t[0]); bar.append(b); });
    var pc = el('div', 'pane view'); pc.setAttribute('data-pane', 'connection'); u.connection = pc;
    var pa = el('div', 'pane view'); pa.setAttribute('data-pane', 'alerts'); u.alerts = pa;
    var events = el('div', 'card'), obs = el('div', 'card'); u.events = events; u.obs = obs;
    pa.append(tools, ch, events, obs);
    list.append(head, bar, pc, pa);
    u.pick = SV.tabs(bar);
    u.pick('connection'); // a platform page always opens on its first tab

    var edit = el('div', 'view'); edit.hidden = true; u.edit = edit;
    page.append(list, edit);
  }

  // ---- Alerts tab ----
  function styles(p) { return (data.styles || []).filter(function (s) { return s.platform === p; }); }

  function save(s, patch) {
    return SV.post('/api/alerts/style', Object.assign({}, s, patch)).then(function (x) {
      if (!x.ok) alert(x.j.error || 'It did not work.');
      return load();
    });
  }

  function drawEvents(p) {
    var u = ui[p], box = u.events, locked = data.locked ? data.locked[p] !== false : true;
    box.textContent = '';
    var hd = el('div', 'cardhead'); hd.append(el('h2', null, 'Events'));
    hd.append(toggle('Alerts from ' + SV.names[p] + ' in OBS', !locked, function (on) {
      var s = SV.apiStates[p];
      if (on && !(s && s.state === 'ok') && !confirm('The ' + SV.names[p] + ' connection is not set up yet, so no alerts will come in. Switch them on anyway?')) { drawEvents(p); return; }
      SV.post('/api/alerts/lock', { platform: p, locked: !on }).then(load);
    }));
    box.append(hd);
    if (locked) box.append(el('div', 'small', 'While this is off nothing from ' + SV.names[p] + ' is shown in OBS. Your styles stay as they are.'));
    var kinds = data.kinds[p] || [], mine = styles(p);
    u.kind.textContent = '';
    kinds.forEach(function (k) { var o = el('option', null, k.label); o.value = k.id; u.kind.append(o); });
    kinds.forEach(function (k) {
      var of = mine.filter(function (s) { return s.event === k.id; });
      if (!of.length) {
        var r = el('div', 'erow'), ev = el('div', 'ev');
        ev.append(el('b', null, k.label), el('span', null, rule(p, k.id, {})));
        r.append(ev, el('div', 'st none', 'No style yet. Nothing is shown for this event.'));
        var ad = el('button', null, 'Add style'); ad.onclick = function () { SV.alerts.open(p, null, k.id); };
        var bt = el('div', 'btns'); bt.append(ad); r.append(el('div', 'sw'), bt);
        box.append(r);
        return;
      }
      of.forEach(function (s) {
        var r = el('div', 'erow'), ev = el('div', 'ev');
        ev.append(el('b', null, k.label), el('span', null, rule(p, k.id, s)));
        var st = el('div', 'st'); st.append(document.createTextNode('Style: '), el('strong', null, s.name || 'Style'));
        var sw = el('div', 'sw'); sw.append(toggle('Alert', s.enabled, function (on) { save(s, { enabled: on }); }));
        var rz = toggle('Randomizer', s.random, function (on) { save(s, { random: on }); });
        rz.title = 'Of the styles in the randomizer that fit an event (and its amount), one is picked by chance';
        sw.append(rz);
        var bt = el('div', 'btns');
        var rn = el('button', null, 'Rename');
        rn.onclick = function () { var n = prompt('New name for this style:', s.name || ''); if (n !== null && n.trim() && n.trim() !== s.name) save(s, { name: n.trim() }); };
        var ed = el('button', null, 'Edit style'); ed.onclick = function () { SV.alerts.open(p, s, k.id); };
        var ts = el('button', null, 'Test'); ts.title = 'Show it in OBS now';
        ts.onclick = function () { SV.post('/api/alerts/test', { id: s.id }).then(function (x) { flash(ts, sent(x)); }); };
        var dl = el('button', 'danger', 'Delete');
        dl.onclick = function () {
          if (!confirm('Delete the style "' + (s.name || 'Style') + '"?\n\nThis cannot be undone. Your media files stay.')) return;
          SV.post('/api/alerts/style/delete', { id: s.id }).then(function (x) {
            if (!x.ok) alert(x.j.error || 'It did not work.');
            return load();
          });
        };
        bt.append(rn, ed, ts, dl);
        r.append(ev, st, sw, bt);
        box.append(r);
      });
    });
  }

  function urlLine(box, label, e, which, p) {
    var l = el('div', 'urlline');
    l.append(el('b', null, label), el('code', null, e.url));
    var cp = el('button', null, 'Copy address'); cp.onclick = function () { SV.copy(e.url, cp); };
    var nw = el('button', null, 'New ID');
    nw.onclick = function () {
      if (!confirm('Make a new ID for the ' + (which === 'global' ? 'global' : SV.names[p]) + ' address?\n\nThe old address stops working. You must paste the new address into the OBS browser source again.')) return;
      SV.post('/api/alerts/newid', { which: which }).then(load);
    };
    l.append(cp, nw);
    box.append(l);
  }

  function drawObs(p) {
    var box = ui[p].obs, e = data.urls.platforms[p], g = data.urls.global;
    box.textContent = '';
    box.append(el('h2', null, 'OBS page'));
    urlLine(box, SV.names[p], e, p, p);
    urlLine(box, 'Global', g, 'global', p);
    box.append(el('div', 'small', 'The ' + SV.names[p] + ' address shows only ' + SV.names[p] + ' alerts. The global address is the speech page and shows the alerts of every platform in one source. Add one of them to OBS as a Browser source, 1920 x 1080. The page is read-only: it can only show alerts. Open now: ' + e.connected + ' on this platform, ' + g.connected + ' on global.'));
  }

  // ---- Connection tab ----
  function drawConnection(p, pf) {
    var box = ui[p].connection;
    box.textContent = '';
    var s = (pf.state && pf.state[p]) || { state: 'none' }, on = pf.connected[p], login = pf.logins && pf.logins[p];
    var c = el('div', 'card');
    c.append(el('h2', null, 'Connection'));
    var line = el('div', 'row'), chip = el('span', 'status'), dot = el('span', 'dot');
    dot.className = 'dot ' + (s.state === 'ok' ? 'ok' : s.state === 'connecting' ? 'wait' : s.state === 'error' ? 'bad' : '');
    chip.append(dot, document.createTextNode(
      s.state === 'ok' ? 'Connected' + (s.account ? ' as ' + s.account : '') + '.' + (s.detail ? ' ' + s.detail : '') :
      s.state === 'error' ? 'Problem: ' + (s.detail || 'unknown') :
      s.state === 'connecting' ? 'Waiting for you to allow access.' : 'Not connected.'));
    line.append(chip);
    if (on) {
      var off = el('button', null, 'Disconnect');
      off.onclick = function () {
        if (!confirm('Disconnect ' + SV.names[p] + '? The saved login is removed from this relay.')) return;
        SV.post('/api/platform/disconnect', { platform: p }).then(function () { load(); SV.marks(); });
      };
      line.append(off);
    }
    c.append(line);
    if (!on) {
      c.append(el('div', 'plain', help[p].intro));
      var d = el('details', 'info'); d.append(el('summary', null, 'How to get it'));
      var l = el('div', 'lines');
      if (Array.isArray(help[p].steps)) {
        var ol = el('ol', 'steps');
        help[p].steps.forEach(function (step) {
          var li = el('li');
          step.forEach(function (part) {
            if (typeof part === 'string') { li.append(document.createTextNode(part)); return; }
            var a = el('a', null, part.t); a.href = part.a; a.target = '_blank'; a.rel = 'noopener'; li.append(a);
          });
          ol.append(li);
        });
        l.append(ol);
        if (help[p].after) l.append(el('div', null, help[p].after));
      } else l.append(el('div', null, help[p].steps));
      d.append(l); c.append(d);
      var inputs = {}, msg = el('div', 'small');
      var field = function (key, label, pw) {
        var f = el('label', 'f'), i = el('input');
        i.autocomplete = 'off'; i.spellcheck = false;
        if (pw) i.type = 'password';
        if (key === 'ClientID' && pf.clients && pf.clients[p]) i.value = pf.clients[p];
        inputs[key] = i; f.append(document.createTextNode(label), i); return f;
      };
      if (p === 'rumble') c.append(field('Key', 'Live Stream API address or key', true));
      else {
        c.append(field('ClientID', 'Client ID'));
        if (p !== 'twitch') c.append(field('Secret', 'Client secret', true));
      }
      var go = el('button', 'main', p === 'rumble' ? 'Connect' : p === 'kick' ? 'Allow access' : 'Start login');
      go.onclick = function () {
        msg.className = 'small'; msg.textContent = 'Working...'; go.disabled = true;
        var body = { platform: p, key: (inputs.Key || {}).value, clientId: (inputs.ClientID || {}).value, secret: (inputs.Secret || {}).value };
        body.Key = body.key; body.ClientID = body.clientId; body.Secret = body.secret;
        SV.post('/api/platform/connect', body).then(function (r) {
          go.disabled = false;
          if (!r.ok) { msg.className = 'small warn'; msg.textContent = r.j.error || 'It did not work.'; return; }
          msg.textContent = '';
          if (inputs.Key) inputs.Key.value = '';
          if (r.j.open) { window.open(r.j.open, '_blank', 'noopener'); msg.textContent = 'Kick\'s page was opened. Allow access there, then come back.'; }
          // the code at once: the timer\'s redraw waits while a field has the cursor or "How to get it" is open
          if (r.j.code) {
            var old = c.querySelector('.codebox'); if (old) old.remove();
            var cb = codeBox(r.j.code, r.j.url); c.append(cb);
            if (document.activeElement) document.activeElement.blur();
            cb.scrollIntoView({ block: 'center', behavior: 'smooth' });
          }
          load(); SV.marks();
        });
      };
      var row = el('div', 'row'); row.append(go, msg); c.append(row);
      if (p === 'youtube') {
        // the login starts by itself as soon as a Client ID and a secret that can be right are in both fields
        var started = '', wait = null;
        var auto = function () {
          var id = inputs.ClientID.value.trim(), sec = inputs.Secret.value.trim();
          if (!/^[A-Za-z0-9._-]{20,120}$/.test(id) || !/\.apps\.googleusercontent\.com$/.test(id) || !/^[A-Za-z0-9._-]{10,120}$/.test(sec)) return;
          if (go.disabled || started === id + '|' + sec) return;
          started = id + '|' + sec; go.click();
        };
        [inputs.ClientID, inputs.Secret].forEach(function (i) { i.addEventListener('input', function () { clearTimeout(wait); wait = setTimeout(auto, 400); }); });
        row.append(el('span', 'small', 'Starts by itself once both are pasted.'));
      }
      if (p === 'kick') c.append(el('div', 'small', 'Redirect address for your Kick app: ' + location.origin + '/kick/callback'));
    }
    if (login) c.append(codeBox(login.code, login.url));
    box.append(c);
  }

  // The one-time code of a device login (YouTube, Twitch), big, with the page to type it on and what comes next.
  function codeBox(code, url) {
    var lb = el('div', 'card inner codebox');
    lb.append(el('div', 'small', 'Your code'), el('div', 'code', code));
    var a = el('a', 'golink', 'Open ' + String(url || '').replace(/^https?:\/\/(www\.)?/, ''));
    a.href = url; a.target = '_blank'; a.rel = 'noopener';
    lb.append(a, el('div', 'small', 'Sign in there, pick your stream channel, type the code, then Continue and Allow. This page turns green by itself.'));
    return lb;
  }

  // ---- the editor takes the place of the list; closing it brings the list back without a reload ----
  SV.platformEditor = function (p, on) {
    var u = ui[p];
    u.editing = on;
    u.list.hidden = on; u.edit.hidden = !on;
    if (!on) { u.edit.textContent = ''; load(); }
    window.scrollTo(0, 0);
  };
  SV.platformHost = function (p) { return ui[p] && ui[p].edit; };

  function load() {
    if (!plat) return Promise.resolve();
    var p = plat;
    return Promise.all([SV.get('/api/alerts'), SV.get('/api/platform')]).then(function (rs) {
      if (!rs[0].ok || !rs[1].ok || plat !== p) return;
      data = rs[0].j; SV.apiStates = data.api || {};
      var pf = rs[1].j;
      if (!ui[p]) {
        build(p);
      }
      if (ui[p].editing) return;
      // a refresh by the timer leaves a box alone while text in it is selected, an info arrow is open or a field has the cursor
      // ... but a change of the connection itself (code, waiting, connected, problem) is always drawn, keeping the
      // "How to get it" box open if it was
      var sig = JSON.stringify([pf.state && pf.state[p], pf.connected[p], pf.logins && pf.logins[p]]);
      if (!SV.busy(ui[p].connection) || sig !== ui[p].sig) {
        var guideOpen = !!ui[p].connection.querySelector('details.info[open]');
        drawConnection(p, pf);
        ui[p].sig = sig;
        var g = ui[p].connection.querySelector('details.info');
        if (guideOpen && g) g.open = true;
      }
      if (!SV.busy(ui[p].events)) drawEvents(p);
      if (!SV.busy(ui[p].obs)) drawObs(p);
    });
  }
  SV.platformData = function () { return data; };

  SV.platforms.forEach(function (p) {
    SV.hooks[p] = function () {
      plat = p;
      if (ui[p] && !ui[p].editing) { ui[p].pick('connection'); ui[p].chooser.hidden = true; } // choosing a platform in the menu starts on its first tab
      load(); clearInterval(timer); timer = setInterval(function () { if (SV.current() === p) load(); else clearInterval(timer); }, 4000); };
  });
})();
