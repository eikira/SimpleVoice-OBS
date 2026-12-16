'use strict';
// The "port is busy" message of the SimpleVoice OBS relay: another SimpleVoice relay just shows its panel,
// the standalone VoiceStudio relay (same port) is named, anything else is "another program". The program runs
// from a temporary folder; the other relays are fakes.
const test = require('node:test');
const assert = require('node:assert');
const http = require('http');
const { spawn } = require('child_process');
const { startRelay } = require('./harness');

function fake(handler) {
  return new Promise((resolve) => { const s = http.createServer(handler); s.listen(0, '127.0.0.1', () => resolve({ s, port: s.address().port })); });
}
const json = (o) => (req, res) => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(o)); };

test('port busy: names the VoiceStudio OBS Connector Relay, shows the panel for itself, calls anything else "another program"', { skip: process.platform === 'win32' ? 'Windows shows this in a message box' : false }, async () => {
  const vsRelay = await fake(json({ ok: true, kind: 'voicestudio', protocol: 3 }));
  const other = await fake((req, res) => res.end('hello'));
  const R = await startRelay();
  try {
    const run = (port) => new Promise((resolve) => {
      const p = spawn(R.bin, ['--port', String(port)], { env: R.env });
      let out = ''; p.stdout.on('data', (c) => (out += c)); p.stderr.on('data', (c) => (out += c));
      p.on('close', (status) => resolve({ status, out }));
    });
    const a = await run(vsRelay.port);
    assert.strictEqual(a.status, 1);
    assert.match(a.out, /VoiceStudio OBS Connector Relay is already running and uses port/);
    const b = await run(other.port);
    assert.strictEqual(b.status, 1);
    assert.match(b.out, /already in use by another program/);
    assert.doesNotMatch(b.out, /VoiceStudio/);
    const c = await run(R.port); // itself: exits quietly (it opens the panel in a browser)
    assert.strictEqual(c.status, 0);
    assert.doesNotMatch(c.out, /in use/);
  } finally { R.stop(); vsRelay.s.close(); other.s.close(); }
});
