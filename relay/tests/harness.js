'use strict';
// Starts a copy of the compiled SimpleVoice OBS relay in its own temporary folder (so its settings and pairing secret never
// land in the source folder; the secret is in the config folder, which is set to the temporary one) and reads the pairing secret it made there.
const fs = require('fs');
const os = require('os');
const path = require('path');
const http = require('http');
const { spawn } = require('child_process');
const BIN = process.env.RELAY_BIN || path.join(__dirname, '..', 'relay-test');
const wait = (ms) => new Promise((r) => setTimeout(r, ms));

function ping(base) {
  return new Promise((resolve, reject) => { http.get(base + '/info', (res) => { res.resume(); resolve(); }).on('error', reject); });
}

async function startRelay(extraEnv, extraArgs) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'relay-'));
  const bin = path.join(dir, process.platform === 'win32' ? 'relay.exe' : 'relay');
  fs.copyFileSync(BIN, bin);
  fs.chmodSync(bin, 0o755);
  const port = 20000 + Math.floor(Math.random() * 20000);
  const env = Object.assign({}, process.env, { RELAY_UPDATE_URL: 'http://127.0.0.1:9/none', XDG_CONFIG_HOME: dir, HOME: dir, APPDATA: dir }, extraEnv || {});
  const proc = spawn(bin, ['--port', String(port)].concat(extraArgs || []), { stdio: 'ignore', env });
  const base = 'http://127.0.0.1:' + port;
  for (let i = 0; i < 50; i++) { try { await ping(base); break; } catch (e) { await wait(100); } if (i === 49) throw new Error('relay did not start'); }
  const secret = fs.readFileSync(path.join(dir, 'SimpleVoiceOBS', 'pairing-secret.txt'), 'utf8').trim();
  return { proc, base, port, dir, bin, env, secret, stop: () => proc.kill() };
}

function request(base, method, p, body, headers) {
  return new Promise((resolve, reject) => {
    const data = body === undefined ? null : (typeof body === 'string' ? body : JSON.stringify(body));
    const h = Object.assign({}, data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {}, headers || {});
    const req = http.request(base + p, { method, headers: h }, (res) => {
      let d = ''; res.on('data', (c) => (d += c));
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, body: d, json: (() => { try { return JSON.parse(d); } catch (e) { return null; } })() }));
    });
    req.on('error', reject); if (data !== null) req.write(data); req.end();
  });
}

function listen(base, p) {
  return new Promise((resolve) => {
    const events = [];
    const req = http.get(base + p, (res) => {
      res.setEncoding('utf8');
      let buf = '';
      res.on('data', (c) => { buf += c; let i; while ((i = buf.indexOf('\n\n')) >= 0) { const block = buf.slice(0, i); buf = buf.slice(i + 2); const m = /^data: (.*)$/m.exec(block); if (m) events.push(JSON.parse(m[1])); } });
      resolve({ req, res, events });
    });
  });
}

module.exports = { startRelay, request, listen, wait, BIN };
