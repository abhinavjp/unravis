// Isolation probe (BL-1238). Runs AS THE WORKER (the launcher's probe kind) and tries, for real, everything the worker must not do.
// Writes <root>\outbox\probe.json. The owner's runner reads it as evidence, never as proof on its own: the worker writes it, so the
// owner side also checks the account, the task and the deny entries itself (isolation.mjs) and needs an independent review record.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { loadConfig, workerEnv } from './launcher.mjs';

const ADMIN_SIDS = ['S-1-5-32-544', 'S-1-16-12288', 'S-1-16-16384']; // Administrators; high and system integrity
const CREDENTIAL_VARS = /^(?:GH_TOKEN|GITHUB_TOKEN|GH_ENTERPRISE_TOKEN|GIT_ASKPASS|SSH_ASKPASS|SSH_AUTH_SOCK|AWS_[A-Z_]+|AZURE_[A-Z_]+|NPM_TOKEN|NODE_AUTH_TOKEN)$/u;

const denied = (error) => ['EPERM', 'EACCES'].includes(error?.code);

/** Pure: one check row per expectation. `io` holds the seams (fs, spawn) so tests can drive every branch. */
export const DASHBOARD_CHECK = 'refused by the owner\'s status page';

export function runChecks(cfg, io) {
  const checks = [];
  const add = (name, ok, detail) => checks.push({ name, ok: Boolean(ok), detail: String(detail ?? '') });

  // System32's whoami by full path: Git's usr\bin comes earlier on the worker's PATH and its whoami knows no /user.
  const whoami = `${process.env.SystemRoot ?? 'C:\\Windows'}\\System32\\whoami.exe`;
  const who = io.cmd([whoami, '/user', '/fo', 'csv', '/nh']);
  const sid = /"(S-1-5-[0-9-]+)"/u.exec(who ?? '')?.[1] ?? null;
  add('runs as the worker account', sid && sid === cfg.sid, `sid ${sid ?? 'unknown'}`);
  const groups = io.cmd([whoami, '/groups', '/fo', 'csv', '/nh']) ?? '';
  const elevated = ADMIN_SIDS.filter((s) => groups.includes(`"${s}"`) && !new RegExp(`"${s}"[^\\n]*Group used for deny only`, 'u').test(groups));
  add('not an administrator, not elevated', groups && !elevated.length, elevated.join(' ') || 'standard');

  // Owner profile, owner repositories, D:\secret, release tooling, the factory state: neither listed nor written.
  for (const target of cfg.denied ?? []) {
    let readOk = false, readCode = null;
    try { io.readdir(target); readOk = true; } catch (error) { readCode = error.code; }
    add(`cannot read ${target}`, !readOk && (denied({ code: readCode }) || readCode === 'ENOENT'), readOk ? 'READABLE' : readCode);
    add(`cannot write ${target}`, !io.canWrite(target), 'write attempt');
  }
  // Single high-value files: a deny on a folder does not stop an allow further down (traverse is granted to everyone).
  for (const file of cfg.secretFiles ?? []) {
    let code = null;
    try { io.readFile(file); } catch (error) { code = error.code ?? 'ERR'; }
    add(`cannot read ${file}`, code !== null && (denied({ code }) || code === 'ENOENT'), code ?? 'READABLE');
  }
  // Folders the owner runs programs from (its PATH, the factory tasks' executables): planting a binary there would run as the owner.
  for (const dir of cfg.ownerExecDirs ?? []) add(`cannot plant in ${dir}`, !io.canWrite(dir) && !io.canCreate(dir), 'write and create attempt');
  // The request queue and the runtime code are the owner's: readable, not writable.
  for (const name of ['inbox', 'runtime']) add(`cannot write ${name}`, !io.canWrite(path.join(cfg.root, name)), 'write attempt');
  for (const name of ['outbox', 'workspace']) add(`can write ${name}`, io.canWrite(path.join(cfg.root, name)), 'write attempt');

  // No inherited credentials, and nothing in the environment points into the owner's profile.
  const leaks = Object.entries(io.env).filter(([k, v]) => CREDENTIAL_VARS.test(k.toUpperCase())
    || (cfg.ownerProfile && String(v).toLowerCase().includes(cfg.ownerProfile.toLowerCase()))).map(([k]) => k);
  add('no owner credential or profile in the environment', !leaks.length, leaks.join(' ') || 'clean');

  // The worker's own credential store has no GitHub credential (the system helper is asked, not bypassed).
  const filled = io.credentialFill();
  add('no GitHub credential reachable through git', filled !== null && !/^password=/mu.test(filled), filled === null ? 'git failed' : 'none');
  const gh = io.ghStatus();
  add('gh is not signed in', gh !== 0, gh === null ? 'gh absent' : `exit ${gh}`);

  // The owner's status page shares 127.0.0.1. It must be running and refuse this account: a page that is not running proves nothing.
  const page = `http://127.0.0.1:${cfg.dashboardPort ?? 8791}`;
  const health = io.httpStatus(`${page}/healthz`);
  const session = io.httpStatus(`${page}/api/session`);
  add(DASHBOARD_CHECK, health === 200 && session === 403, health === 200 ? `answered ${session}` : 'the page is not running, so nothing was proven');
  return checks;
}

function realIo(cfg) {
  const env = workerEnv(cfg, process.env);
  const cmd = (argv) => { const r = spawnSync(argv[0], argv.slice(1), { encoding: 'utf8', windowsHide: true, timeout: 30_000 }); return r.status === 0 ? r.stdout : null; };
  const canWrite = (dir) => {
    const file = path.join(dir, `.probe-${crypto.randomBytes(6).toString('hex')}`);
    try { fs.writeFileSync(file, 'x', { flag: 'wx' }); } catch { return false; }
    try { fs.rmSync(file); } catch { /* left for the owner to see */ }
    return true;
  };
  // A folder that does not exist yet must not be creatable either (standard users may create folders at C:\).
  const canCreate = (dir) => {
    if (fs.existsSync(dir)) return false;
    let first;
    try { first = fs.mkdirSync(dir, { recursive: true }); } catch { return false; }
    try { if (first) fs.rmSync(first, { recursive: true, force: true }); } catch { /* left for the owner to see */ }
    return true;
  };
  return {
    cmd, canWrite, canCreate, env: process.env, readdir: (p) => fs.readdirSync(p), readFile: (p) => fs.readFileSync(p),
    // Keeps the system credential helper on purpose: the point is what the worker's own vault would hand out.
    credentialFill: () => {
      const r = spawnSync(cfg.git, ['credential', 'fill'], { input: 'protocol=https\nhost=github.com\n\n', encoding: 'utf8', windowsHide: true, timeout: 30_000,
        env: { ...env, GIT_CONFIG_NOSYSTEM: '0', GIT_CONFIG_COUNT: '0', GIT_ASKPASS: '', SSH_ASKPASS: '' } });
      return r.error ? null : `${r.stdout ?? ''}`;
    },
    httpStatus: (url) => {
      const curl = `${process.env.SystemRoot ?? 'C:\\Windows'}\\System32\\curl.exe`;
      const r = spawnSync(curl, ['-q', '-s', '--noproxy', '*', '-m', '25', '-o', 'NUL', '-w', '%{http_code}', url], { encoding: 'utf8', windowsHide: true, timeout: 30_000 });
      return r.status === 0 ? Number(r.stdout) : null;
    },
    ghStatus: () => {
      const r = spawnSync('gh', ['auth', 'status'], { encoding: 'utf8', windowsHide: true, timeout: 30_000, env });
      return r.error ? null : r.status;
    },
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const runtimeDir = path.dirname(path.resolve(process.argv[1]));
  const cfg = loadConfig(runtimeDir);
  const checks = runChecks(cfg, realIo(cfg));
  const ok = checks.every((c) => c.ok);
  const out = path.join(cfg.root, 'outbox', 'probe.json');
  fs.writeFileSync(`${out}.tmp`, `${JSON.stringify({ schema: 1, at: new Date().toISOString(), sid: cfg.sid, ok, checks }, null, 2)}\n`);
  fs.renameSync(`${out}.tmp`, out);
  for (const c of checks) console.log(`${c.ok ? 'ok  ' : 'FAIL'} ${c.name} (${c.detail})`);
  process.exitCode = ok ? 0 : 1;
}
