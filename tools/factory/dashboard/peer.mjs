// Which Windows account opened a loopback connection. 127.0.0.1 is shared by every account on this PC, so without this the unattended
// worker's own account could read the page's data and token and press its buttons as the owner.
// netstat gives the process at the other end, tasklist says whether that process runs as this same account, and netstat again proves the
// connection still belongs to that process. Anything unknown, slow or unreadable is refused. Windows only: elsewhere it always refuses.
import { execFile } from 'node:child_process';
import path from 'node:path';

const LIMIT_MS = 15_000;
const MAX_RUNNING = 4;
const MAX_WAITING = 32;

const system32 = (name) => path.win32.join(process.env.SystemRoot ?? 'C:\\Windows', 'System32', name);
const runSystem = (name, args) => new Promise((resolve, reject) => {
  execFile(system32(name), args, { windowsHide: true, timeout: LIMIT_MS, maxBuffer: 1 << 24, encoding: 'utf8' }, (error, stdout) => (error ? reject(error) : resolve(stdout)));
});

/** Pure: the process id that holds the client end (clientPort -> serverPort) in `netstat -ano -p TCP`, or null. State names are localised, so they are not read. */
export function clientPid(text, clientPort, serverPort) {
  const pids = new Set();
  for (const line of String(text).split(/\r?\n/u)) {
    const cells = line.trim().split(/\s+/u);
    if (cells[0] !== 'TCP' || cells[1] !== `127.0.0.1:${clientPort}` || cells[2] !== `127.0.0.1:${serverPort}`) continue;
    pids.add(cells.at(-1));
  }
  const [pid] = pids;
  return pids.size === 1 && /^[1-9]\d*$/u.test(pid) ? pid : null;
}

/** Pure: true only when tasklist's CSV answer (already filtered by process id and account) names exactly that process. */
export function taskIsListed(text, pid) {
  const rows = String(text).split(/\r?\n/u).filter((line) => line.startsWith('"'));
  return rows.length === 1 && new RegExp(`^"[^"]*","${pid}",`, 'u').test(rows[0]);
}

export function createPeerCheck({ run = runSystem, platform = process.platform, account = process.env.USERDOMAIN && process.env.USERNAME ? `${process.env.USERDOMAIN}\\${process.env.USERNAME}` : null } = {}) {
  let running = 0; const waiting = [];
  const slot = () => {
    if (running < MAX_RUNNING) { running++; return Promise.resolve(true); }
    return waiting.length >= MAX_WAITING ? Promise.resolve(false) : new Promise((resolve) => waiting.push(resolve));
  };
  const free = () => { const next = waiting.shift(); if (next) next(true); else running--; };
  return async function sameAccount({ remoteAddress, remotePort, localPort }) {
    if (platform !== 'win32' || !account || remoteAddress !== '127.0.0.1' || !remotePort || !localPort) return false;
    if (!await slot()) return false;
    try {
      const holder = async () => clientPid(await run('netstat.exe', ['-ano', '-p', 'TCP']), remotePort, localPort);
      const pid = await holder();
      if (!pid) return false;
      const listed = await run('tasklist.exe', ['/fi', `PID eq ${pid}`, '/fi', `USERNAME eq ${account}`, '/fo', 'csv', '/nh']);
      return taskIsListed(listed, pid) && await holder() === pid;
    } catch { return false; } finally { free(); }
  };
}
