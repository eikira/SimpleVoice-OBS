/*
 * OBS overlay: receives speech commands from the local relay and plays them
 * one at a time. Audio is requested from this relay's own speech engine. This page has only the ID:
 * no secret is needed or sent here.
 *
 * URL parameters:
 *   id        (required) your unique ID from the extension settings
 *   relay     relay base URL (default: the address this page was loaded from)
 *   volume    0 to 1 (default 1)
 *   maxqueue  drop new items when this many are waiting (default 30)
 *             (chat lines have their own limit, set in the extension: the oldest waiting line goes first)
 *   timeout   seconds before a stuck item is skipped (default 60)
 *   debug     show a status/log panel
 */
(function () {
  'use strict';

  var q = new URLSearchParams(location.search);
  var id = q.get('id') || '';
  var relay = (q.get('relay') || location.origin).replace(/\/+$/, '');
  var debug = q.has('debug');
  var volume = num(q.get('volume'), 0, 1, 1);
  var maxQueue = Math.max(1, Math.floor(num(q.get('maxqueue'), 1, 500, 30)));
  var timeoutMs = Math.max(5, num(q.get('timeout'), 5, 600, 60)) * 1000;

  var el = {
    banner: document.getElementById('banner'),
    status: document.getElementById('status'),
    stats: document.getElementById('stats'),
    log: document.getElementById('log')
  };
  if (debug) document.body.classList.add('debug');

  var queue = [];
  var busy = false;
  var blocked = false;
  var played = 0;
  var errors = 0;

  function num(value, min, max, fallback) {
    var n = parseFloat(value);
    if (!isFinite(n)) return fallback;
    return Math.min(max, Math.max(min, n));
  }

  function setStatus(text, bad) {
    el.status.textContent = text;
    el.status.className = bad ? 'bad' : '';
  }

  function updateStats() {
    el.stats.textContent = 'Queued: ' + queue.length + '  Played: ' + played + '  Errors: ' + errors;
  }

  function log(text, bad) {
    if (!debug) return;
    var li = document.createElement('li');
    li.textContent = new Date().toLocaleTimeString() + '  ' + text;
    if (bad) li.className = 'bad';
    el.log.insertBefore(li, el.log.firstChild);
    while (el.log.children.length > 40) el.log.removeChild(el.log.lastChild);
  }

  // "Debug timing": when a message carries "dbg", the page notes the time of each step and
  // posts the record to the relay when the message is done. Messages without "dbg" cost nothing.
  function mark(rec, key) { if (rec && rec.t && rec.t[key] === undefined) rec.t[key] = Date.now(); }
  function postRecord(item) {
    var rec = item && item.dbg;
    if (!rec || !rec.t) return;
    try {
      fetch(relay + '/dbg?id=' + encodeURIComponent(id), {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(rec)
      }).catch(function () { /* the record is only for testing */ });
    } catch (e) { /* ignore */ }
  }

  function play(audio, rec) {
    return new Promise(function (resolve, reject) {
      var timer = null;
      function finish(err) {
        clearTimeout(timer);
        audio.removeEventListener('ended', onEnded);
        audio.removeEventListener('playing', onPlaying);
        audio.removeEventListener('error', onError);
        audio.removeEventListener('loadedmetadata', onMeta);
        if (err) reject(err); else resolve();
      }
      function arm(ms) {
        clearTimeout(timer);
        timer = setTimeout(function () {
          try { audio.pause(); } catch (e) { /* ignore */ }
          finish(new Error('Playback stalled'));
        }, ms);
      }
      function onEnded() { finish(); }
      function onError() { finish(new Error('Audio could not be decoded')); }
      function onMeta() {
        if (isFinite(audio.duration)) arm(audio.duration * 1000 + 15000);
      }
      function onPlaying() { mark(rec, 'os'); }
      audio.addEventListener('playing', onPlaying);
      audio.addEventListener('ended', onEnded);
      audio.addEventListener('error', onError);
      audio.addEventListener('loadedmetadata', onMeta);
      arm(timeoutMs);
      mark(rec, 'op');
      var p = audio.play();
      if (p && p.catch) p.catch(function (e) { finish(e); });
    });
  }

  // Asks the relay's engine for one clip and returns its audio. Rejects with a readable message.
  function fetchClip(text, voice, model, rec) {
    var ctrl = new AbortController();
    var timer = setTimeout(function () { ctrl.abort(); }, timeoutMs);
    var body = { model: model, input: text, voice: voice, response_format: 'wav' };
    mark(rec, 'oa');
    return fetch(relay + '/v1/audio/speech', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal: ctrl.signal
    }).then(function (res) {
      mark(rec, 'oh');
      var rr = parseInt(res.headers.get('X-Relay-Recv'), 10), rd = parseInt(res.headers.get('X-Relay-Done'), 10);
      if (rec && rec.t && rr > 0) rec.t.sr = rr;
      if (rec && rec.t && rd > 0) rec.t.sd = rd;
      var sp = parseInt(res.headers.get('X-Relay-Speech'), 10);
      if (rec && rec.t && sp > 0) rec.t.sp = sp;
      if (!res.ok) {
        return res.text().then(function (t) {
          var msg = t.slice(0, 160);
          var relayError = false;
          try {
            var j = JSON.parse(t);
            if (j && j.ok === false && j.error) { msg = j.error; relayError = true; }
          } catch (e) { /* plain text */ }
          throw new Error(relayError ? msg : 'SimpleVoice HTTP ' + res.status + ' ' + msg);
        });
      }
      return res.blob();
    }).then(function (blob) {
      clearTimeout(timer);
      mark(rec, 'od');
      if (!blob.size) throw new Error('The engine returned empty audio');
      return blob;
    }, function (err) {
      clearTimeout(timer);
      if (err && err.name === 'AbortError') throw new Error('The engine did not answer in time');
      throw err;
    });
  }

  // Plays a list of audio blobs one after the other.
  // Louder than 100 % needs the Web Audio API; up to there the element's own volume is enough.
  var boost = null;
  function setLevel(a, level) {
    a.volume = Math.min(1, level);
    var A = window.AudioContext || window.webkitAudioContext;
    if (level <= 1 || !A) return;
    try {
      if (!boost) boost = new A();
      if (boost.state === 'suspended') boost.resume();
      var g = boost.createGain(); g.gain.value = level; g.connect(boost.destination);
      boost.createMediaElementSource(a).connect(g);
    } catch (e) { /* stays at 100 % */ }
  }

  function playAll(blobs, rec, gain) {
    var urls = [];
    var audios = blobs.map(function (blob) {
      var url = URL.createObjectURL(blob);
      urls.push(url);
      var a = new Audio();
      setLevel(a, volume * (gain || 1));
      a.preload = 'auto';
      a.src = url; // loaded already, so the next clip starts without a gap
      return a;
    });
    function cleanup() { urls.forEach(function (u) { URL.revokeObjectURL(u); }); }
    var chain = Promise.resolve();
    audios.forEach(function (a) {
      chain = chain.then(function () { return play(a, rec).then(function () { a.removeAttribute('src'); }); });
    });
    return chain.then(cleanup, function (err) { cleanup(); throw err; });
  }

  // A message with an intro ("Paul says") needs two clips in two voices. Both are requested at the
  // same time and playing only starts when both have arrived, so there is no pause in the middle.
  // If only the intro fails, the message is still read.
  function prepare(item) {
    var rec = item.dbg || null;
    var msgP = fetchClip(item.text, item.voice, item.model, rec);
    if (!item.intro) return msgP.then(function (blob) { return [blob]; });
    var it = item.intro;
    var introP = fetchClip(it.text, it.voice, it.model || item.model)
      .catch(function (err) {
        log('Intro failed, reading the message only: ' + (err && err.message ? err.message : err), true);
        return null;
      });
    return Promise.all([introP, msgP]).then(function (blobs) {
      return blobs[0] ? [blobs[0], blobs[1]] : [blobs[1]];
    });
  }

  function speak(item) {
    return (item.clips || prepare(item)).then(function (blobs) { if (item.onstart) item.onstart(); return playAll(blobs, item.dbg || null, item.gain); });
  }

  // ---- the donation voice and the alert of the same donation take turns --------------------------
  // The voice line arrives with "turn" (what it is about). It is generated at once but held until the matching alert
  // is there, and then spoken TURN_GAP_MS before or after it, so the two never sound at once. Without an alert
  // within TURN_WAIT_MS it is spoken on its own.
  // A style with "Voice starts with the alert" (voiceWith) starts both together instead.
  var TURN_GAP_MS = 250, TURN_WAIT_MS = 20000, START_WAIT_MS = 15000;
  var held = [];   // voice lines waiting for their alert
  var alone = [];  // alerts that ended without a voice line: { ins, at }

  function pause() { return new Promise(function (res) { setTimeout(res, TURN_GAP_MS); }); }
  function nameKey(s) { return String(s || '').replace(/^@/, '').trim().toLowerCase().slice(0, 40); }
  // the voice names the group of its donation; a YouTube Super Sticker is a tip, a member milestone a subscription
  function group(kind) { return { sticker: 'tip', milestone: 'sub' }[kind] || kind; }
  function sameName(item, ins) { return item.platform === ins.platform && group(item.turn.kind) === group(ins.kind) && nameKey(item.turn.name) === nameKey(ins.who); }
  function sameAmount(item, ins) { return item.platform === ins.platform && group(item.turn.kind) === group(ins.kind) && item.turn.amount > 0 && Math.abs(item.turn.amount - ins.amount) < 0.005; }
  function fits(item, ins) { return sameName(item, ins) || sameAmount(item, ins); }

  // The held line for this alert: the same name first, else the same amount (a site may write the name differently).
  function take(ins, order) {
    var found = -1;
    [sameName, sameAmount].forEach(function (same) {
      for (var i = 0; found < 0 && i < held.length; i++) if (same(held[i], ins) && (!order || held[i].turn.order === order)) found = i;
    });
    return found < 0 ? null : held.splice(found, 1)[0];
  }

  // Speaks a held line now (after the line that is being read), and says when it is done.
  function say(item) {
    return new Promise(function (res) {
      item.done = res;
      queue.unshift(item);
      updateStats();
      pump();
    });
  }

  // Speaks a line together with an alert: `started` resolves when the voice is heard, ins.speaking when it is done.
  function sayWith(item, ins) {
    ins.voiced = true;
    var started = new Promise(function (res) {
      item.onstart = res;
      setTimeout(res, START_WAIT_MS); // the alert never waits for good
    });
    ins.speaking = say(item).then(function () { item.onstart(); });
    return started;
  }

  function hold(item) {
    item.clips = prepare(item);
    item.clips.catch(function () { /* reported when it is its turn */ });
    var on = alertView.showing(function (ins) { return ins.voiceWith && !ins.voiced && fits(item, ins); });
    if (on) { sayWith(item, on); return; } // its alert started already
    var now = Date.now();
    alone = alone.filter(function (a) { return now - a.at < TURN_WAIT_MS; });
    for (var i = 0; i < alone.length; i++) {
      if (fits(item, alone[i].ins)) { alone.splice(i, 1); queue.push(item); updateStats(); pump(); return; } // the alert was first
    }
    held.push(item);
    setTimeout(function giveUp() {
      var at = held.indexOf(item);
      if (at < 0) return;
      // its alert is there but not through yet (others are playing before it): keep waiting
      if (alertView.has(function (ins) { return fits(item, ins); })) { setTimeout(giveUp, 2000); return; }
      held.splice(at, 1);
      queue.push(item);
      updateStats();
      pump();
    }, TURN_WAIT_MS);
  }

  function beforeAlert(ins) {
    if (ins.voiceWith) {
      var line = take(ins);
      return line ? sayWith(line, ins) : null;
    }
    var item = take(ins, 'before');
    if (!item) return null;
    ins.voiced = true;
    return say(item).then(pause);
  }

  function afterAlert(ins) {
    if (ins.speaking) return ins.speaking; // the next alert waits for the voice that started with this one
    var item = take(ins);
    if (item) return pause().then(function () { return say(item); });
    if (!ins.voiced) alone.push({ ins: ins, at: Date.now() });
    return null;
  }

  function pump() {
    if (busy || blocked) return;
    if (!queue.length) { updateStats(); return; }
    busy = true;
    var item = queue.shift();
    mark(item.dbg, 'oq');
    updateStats();
    log((item.kind === 'chat' ? 'Reading chat line' : 'Speaking !' + (item.command || '?')) + ' (' + item.voice + (item.intro ? ' + intro ' + item.intro.voice : '') + ') from ' + (item.user || 'viewer'));
    speak(item).then(function () {
      played++;
      mark(item.dbg, 'oz');
      postRecord(item);
    }, function (err) {
      if (err && err.name === 'NotAllowedError') {
        // Browser blocked autoplay (normal Chrome tab; OBS does not do this).
        queue.unshift(item);
        blocked = true;
        el.banner.style.display = 'flex';
        log('Audio blocked until you click the page', true);
        if (item.done) item.done(); // an alert never waits for a click
        return;
      }
      errors++;
      mark(item.dbg, 'oz');
      if (item.dbg) item.dbg.t.er = 1;
      postRecord(item);
      log('ERROR: ' + (err && err.message ? err.message : err), true);
    }).then(function () {
      busy = false;
      if (item.done && !blocked) item.done();
      updateStats();
      pump();
    });
  }

  el.banner.addEventListener('click', function () {
    el.banner.style.display = 'none';
    blocked = false;
    pump();
  });

  function enqueue(item) {
    if (!item || typeof item.text !== 'string' || typeof item.voice !== 'string') return;
    if (item.kind === 'chat' && item.maxQueue > 0) {
      // Chat lines pile up fast: keep only the newest few waiting. Commands are never dropped this way.
      var waiting = queue.filter(function (x) { return x.kind === 'chat'; }).length;
      while (waiting >= item.maxQueue) {
        for (var i = 0; i < queue.length; i++) {
          if (queue[i].kind === 'chat') { queue.splice(i, 1); break; }
        }
        waiting--;
        log('Too many chat lines waiting, dropped the oldest', true);
      }
    }
    if (queue.length >= maxQueue) {
      log('Queue full, dropped a message', true);
      return;
    }
    mark(item.dbg, 'oe');
    if (item.turn && alertView) { hold(item); return; }
    queue.push(item);
    updateStats();
    pump();
  }

  function connect() {
    if (!id) {
      setStatus('Missing ?id= in the URL. Copy the full URL from the extension settings.', true);
      el.banner.style.display = 'none';
      document.body.classList.add('debug');
      return;
    }
    SVLink.open(relay, id, {
      message: function (data) {
        var item;
        try { item = JSON.parse(data); } catch (err) { return; }
        enqueue(item);
      },
      // alerts (follows, subscriptions, donations ...) arrive finished from the relay and are only drawn here
      alert: function (data) {
        if (!alertView) return;
        try { alertView.enqueue(JSON.parse(data)); } catch (err) { /* not an alert */ }
      },
      // the style of this address changed: show the chat, hide it, or let the frame restyle itself
      chatstyle: function (data) {
        try { chatShow(!!JSON.parse(data).style); } catch (err) { /* not a style */ }
      }
    }, function () {
      setStatus('Connected to relay');
      log('Connected to relay');
    }, function () {
      setStatus('Relay not reachable, retrying...', true);
    });
  }

  var alertView = null;
  if (window.SVAlert && document.getElementById('alertroot')) {
    alertView = SVAlert.create(document.getElementById('alertroot'), {
      mediaUrl: function (n) { return relay + '/alerts/media/' + encodeURIComponent(n) + '?id=' + encodeURIComponent(id); },
      before: beforeAlert,
      after: afterAlert
    });
  }

  // The chat (protocol 6): when this address has a chat style (set in the extension's Chatmaker: "also show the chat
  // on the global address"), the chat page is shown behind the alerts in a frame. The frame asks for its own lines.
  var chatFrame = null;
  function chatShow(on) {
    if (on && !chatFrame) {
      chatFrame = document.createElement('iframe');
      chatFrame.src = relay + '/chat/chat.html?id=' + encodeURIComponent(id) + '&relay=' + encodeURIComponent(relay) + '&quiet=1'; // no beeps here: viewers hear this address
      chatFrame.style.cssText = 'position:fixed;left:0;top:0;width:100%;height:100%;border:0;background:transparent;pointer-events:none';
      chatFrame.setAttribute('tabindex', '-1');
      document.body.insertBefore(chatFrame, document.body.firstChild);
    } else if (!on && chatFrame) {
      chatFrame.remove();
      chatFrame = null;
    }
  }
  function chatCheck() {
    if (!id || !window.fetch) return;
    fetch(relay + '/chat/style?id=' + encodeURIComponent(id), { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (j) { chatShow(!!(j && j.style)); }, function () { /* an older relay page cache: no chat */ });
  }

  // The emoji overlay (protocol 6): shown in a frame when the extension has "also on the global address" on.
  function emojiCheck() {
    if (!id || !window.fetch) return;
    fetch(relay + '/emoji/look?id=' + encodeURIComponent(id), { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (j) {
        if (!j || !j.ok) return;
        var f = document.createElement('iframe');
        f.src = relay + '/emoji/emoji.html?id=' + encodeURIComponent(id);
        f.style.cssText = 'position:fixed;left:0;top:0;width:100%;height:100%;border:0;background:transparent;pointer-events:none';
        f.setAttribute('tabindex', '-1');
        document.body.appendChild(f);
      }, function () { /* a relay without the emoji overlay */ });
  }

  updateStats();
  connect();
  chatCheck();
  emojiCheck();
})();
