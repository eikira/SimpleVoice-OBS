'use strict';
// Relay protocol 2: intro clip, chat lines, /info. Starts the compiled program like the other tests.
const test = require('node:test');
const assert = require('node:assert');
const http = require('http');
const path = require('path');
const { spawn } = require('child_process');
const { startRelay, request, listen: listenTo, wait, VERSION } = require('./harness');
const ID = 'protocol2test1234';

let R;
const call = (method, p, body) => request(R.base, method, p, body, { Authorization: 'Bearer ' + R.secret });
function listen() {
  const l = { got: [] };
  listenTo(R.base, '/events?id=' + ID).then((x) => { l.req = x.req; l.got = x.events; });
  l.close = () => l.req && l.req.destroy();
  return l;
}
const base0 = { voice: 'v1', text: 'hello there', model: 'm' };

test.before(async () => { R = await startRelay(); });
test.after(() => R && R.stop());

test('/info tells the protocol version (the extension needs 4 or more)', async () => {
  const r = await request(R.base, 'GET', '/info');
  assert.strictEqual(r.json.protocol, 5);
  assert.strictEqual(r.json.version, VERSION);
});

test('intro, kind and maxQueue are passed on; the model of the intro is kept; its speed is not', async () => {
  const l = listen(); await wait(300);
  const r = await call('POST', '/send?id=' + ID, Object.assign({}, base0, { kind: 'chat', maxQueue: 4, intro: { text: 'Paul says', voice: 'announcer', speed: 1.1, model: 'm2' } }));
  assert.strictEqual(r.status, 200);
  await wait(300); l.close();
  assert.strictEqual(l.got.length, 1);
  assert.deepStrictEqual(l.got[0].intro, { text: 'Paul says', voice: 'announcer', model: 'm2' });
  assert.strictEqual(l.got[0].kind, 'chat');
  assert.strictEqual(l.got[0].maxQueue, 4);
});

test('a plain command message looks exactly like before (no intro, no kind)', async () => {
  const l = listen(); await wait(300);
  await call('POST', '/send?id=' + ID, Object.assign({}, base0, { command: 'voice' }));
  await wait(300); l.close();
  assert.strictEqual(l.got[0].intro, undefined);
  assert.strictEqual(l.got[0].kind, undefined);
  assert.strictEqual(l.got[0].maxQueue, undefined);
  assert.strictEqual(l.got[0].command, 'voice');
});

test('a broken intro makes the whole message invalid (never half-spoken)', async () => {
  for (const bad of [{ text: '', voice: 'a' }, { text: 'x', voice: '' }, { text: 'x'.repeat(301), voice: 'a' }, 'text', 5, [], { voice: 'a' }]) {
    const r = await call('POST', '/send?id=' + ID, Object.assign({}, base0, { intro: bad }));
    assert.strictEqual(r.status, 400, JSON.stringify(bad));
  }
});

test('kind other than chat is ignored; maxQueue only counts for chat lines and within 1-100', async () => {
  const l = listen(); await wait(300);
  await call('POST', '/send?id=' + ID, Object.assign({}, base0, { kind: 'evil', maxQueue: 5 }));
  await call('POST', '/send?id=' + ID, Object.assign({}, base0, { kind: 'chat', maxQueue: 5000 }));
  await call('POST', '/send?id=' + ID, Object.assign({}, base0, { kind: 'chat', maxQueue: 0 }));
  await wait(400); l.close();
  assert.strictEqual(l.got[0].kind, undefined); assert.strictEqual(l.got[0].maxQueue, undefined);
  assert.strictEqual(l.got[1].kind, 'chat'); assert.strictEqual(l.got[1].maxQueue, undefined);
  assert.strictEqual(l.got[2].maxQueue, undefined);
});
