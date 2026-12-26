// Home Stretch app lifecycle for the Factory page (BL-1235): discover what is installed and what really serves, and the actions that
// fit that state. Nothing here runs the installed binary to ask it anything: an old build treats any argument (even "version") as
// "start a server". The installed build is read from the Go build info in the binary's bytes.
//
// State (hsState) is derived only from: the process list (pid, exe path, start time), the loopback ports those pids listen on, an
// HTTP answer from that port, the binary's build info and the launcher's log time. Ready = exactly one copy serves, and its port
// answers HTTP 200 or 401 "Open the link printed" (Home Stretch asks for its session link; that is a live server).
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';

export const LAUNCH_PORT = 50882;   // open-homestretch.ps1's fixed port; start uses the launcher's own command line
const safe = (text, max = 160) => String(text ?? '').replace(/[^\p{L}\p{N} ._:@/+\-,()#=;'%*\\]/gu, '?').replace(/[A-Za-z0-9_\-]{24,}/g, '[hidden]').slice(0, max);
export const ms = (v) => { const t = typeof v === 'number' ? v : Date.parse(v); return Number.isFinite(t) ? t : null; };
export const samePath = (a, b) => !!a && !!b && path.resolve(String(a)).toLowerCase() === path.resolve(String(b)).toLowerCase();

// The Go build info (path, vcs.revision, vcs.time, vcs.modified) from the binary's bytes, cached by size and mtime.
const buildCache = new Map();
export function readBuildInfo(file, { fsx = fs } = {}) {
  let st;
  try { st = fsx.statSync(file); } catch { return null; }
  const key = `${file}|${st.size}|${st.mtimeMs}`;
  if (buildCache.has(key)) return buildCache.get(key);
  let text;
  try { text = fsx.readFileSync(file).toString('latin1'); } catch { return null; }
  const pick = (re) => re.exec(text)?.[1] ?? null;
  const info = {
    module: pick(/(?<![A-Za-z0-9])path\t([A-Za-z0-9._\/-]{1,120})\n/u), revision: pick(/\nbuild\tvcs\.revision=([0-9a-f]{40})\n/u),
    time: pick(/\nbuild\tvcs\.time=([0-9TZ:.+-]{10,40})\n/u), modified: pick(/\nbuild\tvcs\.modified=(true|false)\n/u),
    go: pick(/(go1\.\d+(?:\.\d+)?)/u), fileTime: st.mtimeMs, size: st.size,
  };
  buildCache.clear(); buildCache.set(key, info);
  return info;
}

// One HTTP GET to the app's root. Answers { status, auth } or { error }.
export function probeHttp(port, timeoutMs = 2500) {
  return new Promise((resolve) => {
    const req = http.get({ host: '127.0.0.1', port, path: '/', timeout: timeoutMs, headers: { Host: `127.0.0.1:${port}` } }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (d) => { if (body.length < 400) body += d; });
      res.on('end', () => resolve({ status: res.statusCode, auth: res.statusCode === 401 && /Open the link printed/u.test(body) }));
    });
    req.on('timeout', () => { req.destroy(); resolve({ error: `no answer in ${timeoutMs} ms` }); });
    req.on('error', (e) => resolve({ error: e.code === 'ECONNREFUSED' ? 'connection refused' : safe(e.code ?? e.message, 40) }));
  });
}

// Is a loopback port free to bind (so a start cannot collide with another program, or start a second copy on it)?
export function portFree(port) {
  return new Promise((resolve) => {
    const s = net.createServer();
    s.once('error', () => resolve(false));
    s.listen(port, '127.0.0.1', () => s.close(() => resolve(true)));
  });
}

// A loopback port the OS reports free (bind to 0, read it, close). Null when none can be bound.
export function anyFreePort() {
  return new Promise((resolve) => {
    const s = net.createServer();
    s.once('error', () => resolve(null));
    s.listen(0, '127.0.0.1', () => { const { port } = s.address(); s.close(() => resolve(port)); });
  });
}

export function hsPaths(dir) {
  return { dir, exe: path.join(dir, 'homestretch.exe'), log: path.join(dir, 'hs.log'), err: path.join(dir, 'hs.err.log'), launcher: path.join(dir, 'open-homestretch.ps1') };
}

// The derived state. ctx: listProcesses, listeningPorts, httpProbe, readBuildInfo, hsDir, now; `procs` may be passed when the
// collector already holds the process list.
export async function hsState(ctx, procs = null) {
  const now = ctx.now();
  const p = hsPaths(ctx.hsDir);
  const list = procs ?? await ctx.listProcesses();
  const installed = fs.existsSync(p.exe) ? (ctx.readBuildInfo ?? readBuildInfo)(p.exe) : null;
  const all = list.filter((x) => /^homestretch(-app)?\.exe$/iu.test(String(x.name ?? '')));
  const ports = all.length ? await ctx.listeningPorts(all.map((x) => x.pid)) : [];
  const copies = [];
  for (const x of all) {
    const own = ports.filter((y) => y.pid === x.pid && /^(127\.0\.0\.1|::1)$/u.test(String(y.address)));
    const port = own.length ? own[0].port : null;
    const answer = port ? await (ctx.httpProbe ?? probeHttp)(port) : null;
    copies.push({ pid: x.pid, name: safe(x.name, 30), started: ms(x.started), installed: x.path ? samePath(x.path, p.exe) : null, port,
      answer: answer ? (answer.error ? `no answer: ${answer.error}` : answer.auth ? '401 asks for its session link' : `HTTP ${answer.status}`) : null,
      serving: !!answer && !answer.error && (answer.status === 200 || answer.auth) });
  }
  // A program can call itself homestretch.exe. Only the installed file is ever called ready, linked or opened; the rest are listed.
  const ours = copies.filter((c) => c.installed === true);
  const serving = ours.filter((c) => c.serving);
  let logTime = null; try { logTime = fs.statSync(p.log).mtimeMs; } catch { /* no log */ }
  const one = serving.length === 1 ? serving[0] : null;
  let state; let why;
  if (!installed) { state = 'not-installed'; why = `no homestretch.exe in ${p.dir}`; }
  else if (!ours.length) { state = 'stopped'; why = copies.length ? `the installed homestretch.exe is not running; ${copies.length} other program(s) use its name (pid ${copies.map((c) => c.pid).join(', ')})` : 'homestretch.exe is not running'; }
  else if (one && copies.length === 1) { state = 'ready'; why = `answers on port ${one.port} (${one.answer})`; }
  else if (serving.length > 1) { state = 'conflict'; why = `${serving.length} copies serve (${serving.map((c) => c.port).join(', ')}): which one is current cannot be told`; }
  else if (one) { state = 'ready'; why = `answers on port ${one.port}; ${copies.length - 1} other copy(ies) do not serve`; }
  else { state = 'unhealthy'; why = copies.map((c) => `pid ${c.pid}: ${c.port ? `port ${c.port} ${c.answer}` : 'listens on no loopback port'}`).join('; '); }
  const extra = copies.filter((c) => c !== one);
  const actions = [
    { id: 'homestretch.open', label: 'Open Home Stretch', consent: false, enabled: state === 'ready', why: state === 'ready' ? 'opens it signed in when its launcher link is current' : 'it is not ready' },
    { id: 'homestretch.start', label: 'Start Home Stretch', consent: true, enabled: state === 'stopped', why: state === 'stopped' ? `starts ${p.exe} -print-link on port ${LAUNCH_PORT} (the launcher's), or a free one when that cannot be bound, and checks it answers` : 'only when no copy runs' },
    { id: 'homestretch.recover', label: 'Recover Home Stretch', consent: true, enabled: state === 'unhealthy' || state === 'conflict' || (state === 'ready' && extra.length > 0), why: `stops ${extra.length || copies.length} copy(ies) of the installed exe that do not serve or duplicate it, then makes sure one answers` },
    { id: 'homestretch.diagnose', label: 'Diagnose', consent: false, enabled: true, why: 'read-only: processes, ports, answers, installed build, logs' },
  ];
  return { asOf: now, state, why, ready: state === 'ready', url: one ? `http://127.0.0.1:${one.port}/` : null, port: one?.port ?? null,
    install: { dir: p.dir, exe: p.exe, build: installed ? { revision: installed.revision ? installed.revision.slice(0, 9) : null, time: installed.time, modified: installed.modified === 'true', module: safe(installed.module, 60) } : null },
    copies, launcherLogAt: logTime, actions };
}

// The launcher's sign-in link, only when hs.log is not older than the serving process and names the serving port. Never stored.
export function sessionLink(dir, copy, { fsx = fs } = {}) {
  const p = hsPaths(dir);
  let text; let at;
  try { at = fsx.statSync(p.log).mtimeMs; text = fsx.readFileSync(p.log, 'utf8'); } catch { return { link: null, why: 'hs.log cannot be read' }; }
  if (copy.started && at + 5000 < copy.started) return { link: null, why: 'hs.log is older than the running copy (another launcher started it)' };
  const m = /http:\/\/127\.0\.0\.1:(\d+)\/\?t=[A-Za-z0-9_-]+(?:#a=[0-9a-f]+)?/u.exec(text);
  if (!m) return { link: null, why: 'hs.log holds no link' };
  if (Number(m[1]) !== copy.port) return { link: null, why: `hs.log names port ${m[1]}, the app serves ${copy.port}` };
  return { link: m[0], why: null };
}

export function tail(file, lines = 6, { fsx = fs } = {}) {
  try { return fsx.readFileSync(file, 'utf8').split(/\r?\n/u).filter(Boolean).slice(-lines).map((l) => safe(l, 200)); } catch { return []; }
}
