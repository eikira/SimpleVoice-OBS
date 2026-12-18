/*
 * Credits roll page. Shown by the relay at /credits/credits.html?id=<credits id> (OBS), or inside the settings page
 * as the preview (?preview=1), which sends it { type: 'credits', style, people } and { type: 'roll' }.
 * Every name is put on the page with textContent, never as HTML.
 */
(function () {
  'use strict';
  var V = window.VSChat;
  var Q = new URLSearchParams(location.search), id = Q.get('id') || '', preview = Q.has('preview');
  var roll = document.getElementById('roll'), back = document.getElementById('back');
  var style = V.sanitizeCredits({}), people = [], anim = null, hold = null, run = 0, testing = false;

  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function rgba(hex, a) { var n = parseInt(hex.slice(1), 16); return 'rgba(' + (n >> 16) + ',' + ((n >> 8) & 255) + ',' + (n & 255) + ',' + a + ')'; }

  function build() {
    var s = style, k = window.innerHeight / 1080;
    back.style.background = rgba(s.bg, s.bgOpacity / 100);
    roll.textContent = '';
    roll.style.color = s.color;
    roll.style.textAlign = s.align;
    roll.style.fontFamily = s.font ? '"' + s.font + '", system-ui, sans-serif' : 'system-ui, sans-serif';
    roll.style.fontSize = s.size * k + 'px';
    roll.style.textShadow = s.outline ? V.outline(s.outline * k, '#000000') : 'none';
    function fontOf(e, name) { if (name) e.style.fontFamily = '"' + name + '", system-ui, sans-serif'; }
    function head(tag, text) {
      var h = el(tag, '', text), title = tag === 'h1';
      h.style.color = title ? s.titleColor : s.headColor; h.style.fontSize = s.headSize * (title ? 1.3 : 1) * k + 'px';
      fontOf(h, title ? s.titleFont : s.headFont);
      return h;
    }
    if (s.title) roll.appendChild(head('h1', s.title));
    var groups = V.creditGroups(s, testing ? V.CREDITS_DEMO : people);
    groups.forEach(function (g) {
      roll.appendChild(head('h2', g.head));
      var box = el('div', 'names');
      box.style.gridTemplateColumns = 'repeat(' + (g.key === 'chat' ? s.columns : 1) + ', minmax(0, 1fr))';
      g.list.forEach(function (p) {
        var n = el('div', 'name', p.name);
        fontOf(n, s.nameFont);
        if (p.note) { var a = el('span', 'amount', p.note); fontOf(a, s.amountFont); n.appendChild(a); }
        box.appendChild(n);
      });
      roll.appendChild(box);
    });
    if (s.closing) { var c = el('div', 'closing', s.closing); c.style.color = s.closingColor; c.style.fontSize = s.headSize * k + 'px'; fontOf(c, s.closingFont); roll.appendChild(c); }
    if (!groups.length && preview) roll.appendChild(el('div', '', 'Nobody is on the list yet.'));
  }

  // From below the picture upwards, several times over. In the last round the closing line stops in the middle and
  // everything else rolls on until it is off the picture.
  // With a total time the speed is worked out so that all rounds together take exactly that long.
  function start() {
    stop();
    build();
    var h = window.innerHeight, height = roll.offsetHeight, c = roll.querySelector('.closing');
    var last = c ? c.offsetTop + c.offsetHeight / 2 - h / 2 : height;
    var loops = style.loops, seconds = V.timeSeconds(style.time);
    var speed = seconds ? loops * (h + height) / seconds : Math.max(10, style.speed * h / 1080);
    var mine = ++run, n = 0;
    (function round() {
      if (mine !== run) return;
      n++;
      if (c) c.style.visibility = 'visible';
      if (anim) anim.cancel();
      var timing = { duration: (h + height) / speed * 1000, easing: 'linear', fill: 'forwards' };
      anim = roll.animate([{ transform: 'translateY(' + h + 'px)' }, { transform: 'translateY(' + -height + 'px)' }], timing);
      // the closing line moves against the roll from the moment it reaches the middle, so it stands still there
      if (c && n >= loops) {
        hold = c.animate([{ transform: 'translateY(0)', offset: 0 }, { transform: 'translateY(0)', offset: Math.min(1, (h + last) / (h + height)) },
          { transform: 'translateY(' + Math.max(0, height - last) + 'px)', offset: 1 }], timing);
      }
      // earlier rounds scroll away without the closing line
      if (c && n < loops) c.style.visibility = 'hidden';
      if (n < loops) anim.onfinish = round;
    })();
  }
  function stop() { run++; if (anim) { anim.onfinish = null; anim.cancel(); anim = null; } if (hold) { hold.cancel(); hold = null; } roll.style.transform = ''; }
  function idle() { stop(); testing = false; roll.textContent = ''; back.style.background = 'transparent'; }

  function load() {
    return fetch('/credits/data?id=' + encodeURIComponent(id), { cache: 'no-store' }).then(function (r) { return r.json(); }).then(function (j) {
      if (!j || !j.ok) return;
      style = V.sanitizeCredits(j.style);
      people = j.people || [];
    }, function () { /* keep what is there */ });
  }
  function again() { load().then(start); }

  if (preview) {
    window.addEventListener('message', function (e) {
      var d = e.data; if (!d || typeof d !== 'object') return;
      if (d.type === 'credits') { style = V.sanitizeCredits(d.style); people = d.people || []; start(); }
      else if (d.type === 'roll') start();
      else if (d.type === 'stop') idle();
    });
  } else if (id) {
    again();
    // OBS tells the page when its source goes live on screen: the roll starts from the top with the newest names
    window.addEventListener('obsSourceActiveChanged', function (e) { testing = false; if (e.detail && e.detail.active) again(); else stop(); });
    SVLink.open('', id, {
      credits: function (text) {
        var d = {}; try { d = JSON.parse(text); } catch (e) { /* reload */ }
        if (d.do === 'stoptest') { if (testing) idle(); return; }
        testing = d.do === 'test';
        again();
      }
    });
  }
})();
