'use strict';
// Chat lines over real HTTP (protocol 6): a signed chatline reaches the rooms as the event "chat", a signed style call
// (as the extension sends it, with a browser-extension Origin) is kept and pushed as "chatstyle", the chat page is served.
const test = require('node:test');
const assert = require('node:assert');
const crypto = require('crypto');
const http = require('http');
const { startRelay, request } = require('./harness');

let R;
test.before(async () => { R = await startRelay(); });
test.after(() => R && R.stop());

function sign(secret, method, uri, body) {
  const t = Date.now(), n = crypto.randomBytes(16).toString('hex');
  const text = ['SV4', method, uri, String(t), n, crypto.createHash('sha256').update(body || '').digest('hex')].join('\n');
  return 'SV4 t=' + t + ' n=' + n + ' s=' + crypto.createHmac('sha256', secret).update(text).digest('hex');
}
const signed = (p, obj, origin) => {
  const body = JSON.stringify(obj);
  return request(R.base, 'POST', p, body, Object.assign({ Authorization: sign(R.secret, 'POST', p, body) }, origin ? { Origin: origin } : {}));
};
function listen(id) { // collects the events of one room
  const got = [];
  const req = http.get(R.base + '/events?id=' + id, (res) => {
    let buf = '';
    res.on('data', (c) => { buf += c; let i; while ((i = buf.indexOf('\n\n')) >= 0) { const blk = buf.slice(0, i); buf = buf.slice(i + 2); const ev = /^event: (.*)$/m.exec(blk), dt = /^data: (.*)$/m.exec(blk); if (dt) got.push({ event: ev ? ev[1] : 'message', data: dt[1] }); } });
  });
  req.on('error', () => {});
  return { got, close: () => req.destroy() };
}
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const ALL = 'chatroomabcdefgh12', TW = ALL + '-twitch', G = 'globalroom12345678';

test('/info says protocol 6 and the chat pages are served', async () => {
  assert.strictEqual((await request(R.base, 'GET', '/info')).json.protocol, 6);
  for (const p of ['/chat/chat.html', '/chat/chat.js', '/chat/chat.css', '/lib/chatmaker.js']) assert.strictEqual((await request(R.base, 'GET', p)).status, 200, p);
  assert.strictEqual((await request(R.base, 'GET', '/chat/style?id=' + ALL)).json.style, null);
});

test('a style call from the extension is kept, pushed live and served; a chat line reaches its rooms as a chat event, never as a message', async () => {
  const a = listen(ALL), tw = listen(TW), g = listen(G);
  await wait(300);
  const ORIGIN = 'chrome-extension://abcdefghijklmnopabcdefghijklmnop';
  const st = await signed('/v1/chat/style', { ids: [ALL, TW, G], style: { theme: 'neon' } }, ORIGIN);
  assert.strictEqual(st.status, 200, st.body);
  assert.strictEqual((await request(R.base, 'GET', '/chat/style?id=' + G)).json.style.theme, 'neon');
  const line = await signed('/send?id=' + ALL, { kind: 'chatline', text: '{"v":1,"p":["hi"]}', user: 'Anna', platform: 'twitch', to: [TW, G] }, ORIGIN);
  assert.strictEqual(line.status, 200, line.body);
  assert.strictEqual(line.json.listeners, 3);
  await wait(300);
  for (const r of [a, tw, g]) {
    assert.ok(r.got.some((e) => e.event === 'chatstyle'), 'style event');
    assert.ok(r.got.some((e) => e.event === 'chat' && JSON.parse(e.data).user === 'Anna'), 'chat event');
    assert.ok(!r.got.some((e) => e.event === 'message'), 'never a speech message');
  }
  [a, tw, g].forEach((r) => r.close());
  const bad = await request(R.base, 'POST', '/send?id=' + ALL, '{"kind":"chatline","text":"x"}', {});
  assert.strictEqual(bad.status, 401, 'unsigned is refused');
});
