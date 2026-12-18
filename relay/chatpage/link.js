/*
 * How the OBS pages hear from the relay: they ask ten times a second (GET /poll?id=ID&k=KEY) and hang up.
 * A browser, also the one in OBS, opens only six connections to one address for all Browser Sources together. A
 * page that stays connected takes one of them; with six such pages no video or sound loads any more.
 * The timer runs in a worker, because a browser slows down the timers of a page that is not shown.
 *
 *   SVLink.open(relayBase, id, { message: fn(data), alert: fn(data), ... }, up, down)
 *
 * data is the text the relay sent. up() is called when the relay answers (again), down() when it stops answering.
 */
(function () {
  'use strict';
  var EVERY = 100, AFTER_ERROR = 2000, TIMEOUT = 10000;

  function timer(fire) {
    try {
      var url = URL.createObjectURL(new Blob(['onmessage=function(e){setTimeout(function(){postMessage(0)},e.data)}'], { type: 'text/javascript' }));
      var w = new Worker(url);
      w.onmessage = fire;
      return function (ms) { w.postMessage(ms); };
    } catch (e) {
      return function (ms) { setTimeout(fire, ms); };
    }
  }

  function open(base, id, on, up, down) {
    var key = '', linked = false, wait = timer(step);
    function step() {
      var stop = typeof AbortController === 'function' ? new AbortController() : null;
      var guard = setTimeout(function () { if (stop) stop.abort(); }, TIMEOUT);
      fetch(base + '/poll?id=' + encodeURIComponent(id) + '&k=' + key, { cache: 'no-store', signal: stop ? stop.signal : undefined })
        .then(function (r) { if (!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
        .then(function (j) {
          clearTimeout(guard);
          key = j.k;
          if (!linked) { linked = true; if (up) up(); }
          j.ev.forEach(function (e) {
            // one broken event must not stop the checking
            try { if (Object.prototype.hasOwnProperty.call(on, e[0])) on[e[0]](e[1]); } catch (x) { console.error(x); }
          });
          wait(EVERY);
        }).catch(function () {
          clearTimeout(guard);
          linked = false;
          if (down) down();
          wait(AFTER_ERROR);
        });
    }
    step();
  }

  window.SVLink = { open: open };
})();
