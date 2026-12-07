'use strict';
// Protocol 4 over real HTTP: calls signed with the pairing secret, a replay, a wrong clock, a changed body.
// The signing here is written again from the rules (not taken from the program), so both sides are checked.
const test = require('node:test');
const assert = require('node:assert');
const crypto = require('crypto');
const { startRelay, request } = require('./harness');

let R;
test.before(async () => { R = await startRelay(); });
test.after(() => R && R.stop());

function sign(secret, method, uri, body, t, n) {
  t = t === undefined ? Date.now() : t;
  n = n || crypto.randomBytes(16).toString('hex');
  const text = ['SV4', method, uri, String(t), n, crypto.createHash('sha256').update(body || '').digest('hex')].join('\n');
  return 'SV4 t=' + t + ' n=' + n + ' s=' + crypto.createHmac('sha256', secret).update(text).digest('hex');
}
const ID = 'signedtest12345678';
const send = (auth, body) => request(R.base, 'POST', '/send?id=' + ID, body, { Authorization: auth });

test('a signed call is accepted and the secret is not needed on the wire', async () => {
  const body = JSON.stringify({ model: 'tts-1-hd', voice: 'v', text: 'hi', user: 'u', command: 'c' });
  const r = await send(sign(R.secret, 'POST', '/send?id=' + ID, body), body);
  assert.strictEqual(r.status, 200);
  assert.strictEqual(r.json.ok, true);
});

test('the same signed call twice: the second is a replay and is refused', async () => {
  const body = '{"model":"tts-1-hd","voice":"v","text":"hi","user":"u","command":"c"}';
  const auth = sign(R.secret, 'POST', '/send?id=' + ID, body);
  assert.strictEqual((await send(auth, body)).status, 200);
  assert.strictEqual((await send(auth, body)).status, 401);
});

test('a changed body or address or a wrong secret is refused', async () => {
  const body = '{"model":"tts-1-hd","voice":"v","text":"hi","user":"u","command":"c"}';
  const auth = sign(R.secret, 'POST', '/send?id=' + ID, body);
  assert.strictEqual((await send(auth, body.replace('hi', 'ho'))).status, 401);
  assert.strictEqual((await request(R.base, 'POST', '/send?id=otherid1234567890', body, { Authorization: sign(R.secret, 'POST', '/send?id=' + ID, body) })).status, 401);
  assert.strictEqual((await send(sign('x'.repeat(24), 'POST', '/send?id=' + ID, body), body)).status, 401);
});

test('a wrong clock is refused with the relay time, so the extension can correct itself', async () => {
  const r = await request(R.base, 'GET', '/status?id=' + ID, undefined, { Authorization: sign(R.secret, 'GET', '/status?id=' + ID, '', Date.now() - 5 * 60 * 1000) });
  assert.strictEqual(r.status, 401);
  assert.strictEqual(r.json.clock, true);
  assert.ok(Math.abs(r.json.time - Date.now()) < 5000);
});

test('/info stays open and names protocol 5', async () => {
  const r = await request(R.base, 'GET', '/info');
  assert.strictEqual(r.json.protocol, 5);
});
