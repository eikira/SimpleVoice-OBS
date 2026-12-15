'use strict';
// Starts a copy of the compiled SimpleVoice OBS relay in its own temporary folder (so its settings and pairing secret never
// land in the source folder; the secret is in the config folder, which is set to the temporary one) and reads the pairing secret it made there.
const fs = require('fs');
const TMP_DIRS = []; // every temporary folder this file makes; removed when the test process ends
process.on('exit', () => { for (const d of TMP_DIRS) { try { fs.rmSync(d, { recursive: true, force: true }); } catch (e) { /* a temp folder; the OS cleans it later */ } } });
const os = require('os');
const path = require('path');
const http = require('http');
const net = require('net');
const { spawn } = require('child_process');
const BIN = process.env.RELAY_BIN || path.join(__dirname, '..', process.platform === 'win32' ? 'relay-test.exe' : 'relay-test');
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
// the version the relay was built with, read from its source (so a version change never breaks a test)
const VERSION = (/const version = "([^"]+)"/.exec(fs.readFileSync(path.join(__dirname, '..', 'main.go'), 'utf8')) || [])[1];

// a port that is free right now (asking the system, so two test files running at the same time cannot pick the same one)
function freePort() {
  return new Promise((resolve, reject) => {
    const s = net.createServer(); s.once('error', reject);
    s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}

// a call that gets no answer fails after a time limit instead of letting a test wait for ever
function ping(base) {
  return new Promise((resolve, reject) => {
    const req = http.get(base + '/info', (res) => { res.resume(); resolve(); });
    req.on('error', reject);
    req.setTimeout(2000, () => req.destroy(new Error('no answer')));
  });
}

async function startRelay(extraEnv, extraArgs) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'relay-'));
  TMP_DIRS.push(dir);
  const bin = path.join(dir, process.platform === 'win32' ? 'relay.exe' : 'relay');
  fs.copyFileSync(BIN, bin);
  fs.chmodSync(bin, 0o755);
  const port = await freePort();
  const env = Object.assign({}, process.env, { RELAY_UPDATE_URL: 'http://127.0.0.1:9/none', XDG_CONFIG_HOME: dir, HOME: dir, USERPROFILE: dir, APPDATA: dir, LOCALAPPDATA: dir }, extraEnv || {});
  const proc = spawn(bin, ['--port', String(port)].concat(extraArgs || []), { stdio: 'ignore', env });
  const base = 'http://127.0.0.1:' + port;
  for (let i = 0; i < 50; i++) { try { await ping(base); break; } catch (e) { await wait(100); } if (i === 49) throw new Error('relay did not start'); }
  // the relay keeps its data in the config folder of the platform: dir/SimpleVoiceOBS (Linux, Windows) or dir/Library/Application Support/SimpleVoiceOBS (macOS)
  const secretFile = [path.join(dir, 'SimpleVoiceOBS'), path.join(dir, 'Library', 'Application Support', 'SimpleVoiceOBS')].map((d) => path.join(d, 'pairing-secret.txt')).find((p) => fs.existsSync(p));
  if (!secretFile) throw new Error('the relay made no pairing secret');
  const secret = fs.readFileSync(secretFile, 'utf8').trim();
  return { proc, base, port, dir, bin, env, secret, stop: () => { proc.kill(); setTimeout(() => { try { fs.rmSync(dir, { recursive: true, force: true }); } catch (e) { /* a temp folder; the OS cleans it later */ } }, 500).unref(); } };
}

function request(base, method, p, body, headers) {
  return new Promise((resolve, reject) => {
    const data = body === undefined ? null : (typeof body === 'string' ? body : JSON.stringify(body));
    const h = Object.assign({}, data ? { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(data) } : {}, headers || {});
    const req = http.request(base + p, { method, headers: h }, (res) => {
      let d = ''; res.on('data', (c) => (d += c));
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, body: d, json: (() => { try { return JSON.parse(d); } catch (e) { return null; } })() }));
    });
    req.on('error', reject); req.setTimeout(15000, () => req.destroy(new Error('no answer within 15 s')));
    if (data !== null) req.write(data); req.end();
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

module.exports = { startRelay, request, listen, wait, BIN, VERSION };
