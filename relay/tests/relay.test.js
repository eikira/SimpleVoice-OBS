'use strict';
const test = require('node:test');
const assert = require('node:assert');
const http = require('http');
const { startRelay, request, listen, wait, VERSION } = require('./harness');

const ID = 'testid1234567890';
const good = { model: 'tts-1-hd', voice: 'hazed', text: 'hello', user: 'Jess', command: 'hazed' };
let R, auth;
const call = (method, p, body, h) => request(R.base, method, p, body, Object.assign({ Authorization: 'Bearer ' + R.secret }, h || {}));
const open = (method, p, body, h) => request(R.base, method, p, body, h);

test.before(async () => { R = await startRelay(); });
test.after(() => R && R.stop());

test('delivers a posted command to a connected listener', async () => {
  const l = await listen(R.base, '/events?id=' + ID);
  await wait(50);
  assert.deepStrictEqual((await call('GET', '/status?id=' + ID)).json, { ok: true, listeners: 1 });
  const r = await call('POST', '/send?id=' + ID, good);
  assert.strictEqual(r.status, 200);
  assert.deepStrictEqual(r.json, { ok: true, listeners: 1 });
  await wait(100);
  assert.strictEqual(l.events.length, 1);
  assert.strictEqual(l.events[0].text, 'hello');
  assert.strictEqual(l.events[0].voice, 'hazed');
  assert.strictEqual(l.events[0].v, 3);
  l.req.destroy();
});

test('/info is open, names the program and the protocol', async () => {
  const r = await open('GET', '/info');
  assert.strictEqual(r.status, 200);
  assert.strictEqual(r.json.kind, 'simplevoice');
  assert.strictEqual(r.json.protocol, 5);
  assert.strictEqual(r.json.version, VERSION);
});

test('no secret, a wrong secret or a bare secret: /send and /status are refused and nothing is delivered', async () => {
  const l = await listen(R.base, '/events?id=' + ID);
  await wait(50);
  for (const h of [undefined, { Authorization: 'Bearer wrong' }, { Authorization: R.secret }]) {
    assert.strictEqual((await open('POST', '/send?id=' + ID, good, h)).status, 401);
    assert.strictEqual((await open('GET', '/status?id=' + ID, undefined, h)).status, 401);
  }
  await wait(100);
  assert.strictEqual(l.events.length, 0);
  l.req.destroy();
});

test('the OBS page needs no secret: events and overlay stay open', async () => {
  const l = await listen(R.base, '/events?id=' + ID);
  assert.strictEqual(l.res.statusCode, 200);
  l.req.destroy();
  assert.strictEqual((await open('GET', '/overlay.html')).status, 200);
});

test('does not leak to listeners with a different id', async () => {
  const other = await listen(R.base, '/events?id=otherid1234567890');
  await wait(50);
  const r = await call('POST', '/send?id=' + ID, good);
  assert.strictEqual(r.json.listeners, 0);
  await wait(100);
  assert.strictEqual(other.events.length, 0);
  other.req.destroy();
});

test('listener count drops when OBS disconnects', async () => {
  const l = await listen(R.base, '/events?id=' + ID);
  await wait(50);
  l.req.destroy();
  await wait(150);
  assert.strictEqual((await call('GET', '/status?id=' + ID)).json.listeners, 0);
});

test('rejects bad ids and bad payloads', async () => {
  assert.strictEqual((await call('POST', '/send?id=x', good)).status, 400);
  assert.strictEqual((await open('GET', '/events')).status, 400);
  assert.strictEqual((await call('POST', '/send?id=' + ID, '{not json')).status, 400);
  assert.strictEqual((await call('POST', '/send?id=' + ID, Object.assign({}, good, { text: '' }))).status, 400);
  assert.strictEqual((await call('POST', '/send?id=' + ID, Object.assign({}, good, { voice: 'x'.repeat(300) }))).status, 400);
  assert.strictEqual((await call('POST', '/send?id=' + ID, 'x'.repeat(20000))).status, 413);
});

test('speed, format and endpoint of an older extension are not forwarded', async () => {
  const l = await listen(R.base, '/events?id=' + ID);
  await wait(50);
  await call('POST', '/send?id=' + ID, Object.assign({}, good, { speed: 1.5, format: 'mp3', endpoint: 'http://evil.example/' }));
  await wait(100);
  assert.strictEqual(l.events[0].speed, undefined);
  assert.strictEqual(l.events[0].format, undefined);
  assert.strictEqual(l.events[0].endpoint, undefined);
  l.req.destroy();
});

test('the old speech proxy /tts is gone', async () => {
  assert.strictEqual((await call('POST', '/tts?id=' + ID, { endpoint: 'http://127.0.0.1:3900/v1/audio/speech', body: { input: 'x' } })).status, 404);
});

test('serves the overlay and allows CORS including the Authorization header', async () => {
  assert.match((await open('GET', '/overlay.html')).body, /overlay\.js/);
  assert.strictEqual((await open('GET', '/overlay.js')).status, 200);
  assert.strictEqual((await open('GET', '/server.js')).status, 404); // source is not served
  const pre = await open('OPTIONS', '/send?id=' + ID);
  assert.strictEqual(pre.status, 204);
  assert.strictEqual(pre.headers['access-control-allow-origin'], '*');
  assert.match(pre.headers['access-control-allow-headers'], /Authorization/);
});

test('the panel shows the secret on this computer only, with its header; a reset replaces it', async () => {
  const H = { 'X-Relay-Panel': '1' };
  assert.strictEqual((await open('GET', '/api/pair')).status, 403);
  const p = await open('GET', '/api/pair', undefined, H);
  assert.strictEqual(p.status, 200);
  assert.strictEqual(p.json.secret, R.secret);
  assert.match(p.json.code, /^SVOBS1-[A-Za-z0-9_-]+-[A-Z2-9]{4}$/);
  const n = await open('POST', '/api/pair/new', undefined, H);
  assert.strictEqual(n.status, 200);
  assert.notStrictEqual(n.json.secret, R.secret);
  assert.strictEqual((await call('GET', '/status?id=' + ID)).status, 401); // the old secret no longer works
  R.secret = n.json.secret;
  assert.strictEqual((await call('GET', '/status?id=' + ID)).status, 200);
});

test('voices, models and the soundbite list need the secret; no program but SimpleVoice is served (no /vs)', async () => {
  for (const p of ['/v1/models', '/v1/audio/voices', '/v1/soundbites']) {
    assert.strictEqual((await open('GET', p)).status, 401, p);
    assert.strictEqual((await call('GET', p)).status, 200, p);
  }
  assert.strictEqual((await call('GET', '/vs/health')).status, 404);
});

test('shutdown: refused without the stop header, closes the program with it', async () => {
  assert.strictEqual((await open('POST', '/shutdown')).status, 403);
  const stopped = new Promise((r) => R.proc.on('exit', r));
  assert.strictEqual((await open('POST', '/shutdown', undefined, { 'X-Relay-Stop': '1' })).status, 200);
  await stopped;
});
