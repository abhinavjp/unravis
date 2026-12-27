#!/usr/bin/env node
// Starts the demo build with the prototype's clock (25 Dec 2026 15:00 UTC, the prototype's last reading) and prints the URL for
// `fidelity-gate.mjs --gate blackbox-investigate --built <url>`. It runs until it is stopped (Ctrl+C or kill); its data folder is removed then.
//   node tools/prototypes/gates/blackbox-investigate/start-demo.mjs <path to the demo exe>
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { DEMO_NOW } from './built-fixtures.mjs';

const exe = process.argv[2];
if (!exe) { console.error('Usage: start-demo.mjs <demo exe>'); process.exit(2); }
const dataDir = mkdtempSync(path.join(tmpdir(), 'unravis-gate-investigate-'));
const child = spawn(path.resolve(exe), ['--demo', '--no-browser', '--port', '0'], {
  windowsHide: true,
  env: { ...process.env, AUDIT_CONFIG_DIR: dataDir, UNRAVIS_DEMO_NOW: DEMO_NOW, UNRAVIS_DEMO_MCP: '1' }, stdio: ['ignore', 'pipe', 'pipe']
});
const end = () => { child.kill(); try { rmSync(dataDir, { recursive: true, force: true, maxRetries: 10 }); } catch { /* still held: the temp cleaner takes it */ } };
process.on('SIGINT', () => { end(); process.exit(0); });
process.on('SIGTERM', () => { end(); process.exit(0); });
child.on('exit', (code) => { console.error('The demo ended (exit ' + code + ')'); end(); process.exit(1); });

let log = '', done = false;
const read = async (chunk) => {
  log += chunk.toString('utf8');
  const link = /(http:\/\/127\.0\.0\.1:\d+\/launch\?c=[A-Za-z0-9_-]+)/.exec(log)?.[1];
  if (!link || done) return;
  done = true;
  // The link works once: it is used here and the session token is kept in the URL the gate opens.
  const response = await fetch(link, { redirect: 'manual' });
  const token = /[#&]t=([^&]+)/.exec(response.headers.get('location') ?? '')?.[1];
  if (!token) { console.error('The launch link did not hand over a session (status ' + response.status + ')'); end(); process.exit(1); }
  console.log(new URL(link).origin + '/#t=' + token);
};
child.stdout.on('data', read);
child.stderr.on('data', read);
