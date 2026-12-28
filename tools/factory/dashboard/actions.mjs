// Factory page actions (BL-1235, increment 1: Home Stretch lifecycle). Each action re-reads the real state before it acts, so a
// repeated or late click does nothing when there is nothing to do. Duplicate safety at two levels:
//   single-flight: a click while the same action runs in this process joins that run (same answer, nothing started twice);
//   a lock file (O_EXCL) in <factoryDir>/actions/<id>.lock: another dashboard process gets "busy"; a lock whose pid is dead or that
//   is older than 2 minutes is taken over.
// Every request is written to <factoryDir>/actions/audit.jsonl (time, action, key, outcome, detail). Consequential actions need
// `confirm: true` from the request (the page asks the person first). Nothing here runs AI or touches a release.
import { spawn as nodeSpawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { LAUNCH_PORT, anyFreePort, hsPaths, hsState, ms, portFree, samePath, sessionLink, tail } from './homestretch.mjs';

const LOCK_STALE_MS = 2 * 60_000;
export const ACTIONS = {
  'homestretch.open': { consent: false },
  'homestretch.start': { consent: true },
  'homestretch.recover': { consent: true },
  'homestretch.diagnose': { consent: false },
};

export function createActions(ctx, {
  spawn = nodeSpawn, sleep = (n) => new Promise((r) => setTimeout(r, n)), kill = (pid) => process.kill(pid),
  isFree = portFree, freePort = anyFreePort, readyWaitMs = 20_000, pollMs = 1000, pid = process.pid,
} = {}) {
  const dir = path.join(ctx.factoryDir, 'actions');
  const flights = new Map();
  const audit = (row) => { try { fs.mkdirSync(dir, { recursive: true }); fs.appendFileSync(path.join(dir, 'audit.jsonl'), JSON.stringify({ at: new Date(ctx.now()).toISOString(), pid, ...row }) + '\n'); } catch { /* audit dir unwritable: the answer says so below */ } };

  function takeLock(id) {
    fs.mkdirSync(dir, { recursive: true });
    const file = path.join(dir, `${id}.lock`);
    for (let attempt = 0; attempt < 2; attempt += 1) {
      try { const fd = fs.openSync(file, 'wx'); fs.writeSync(fd, JSON.stringify({ pid, at: ctx.now() })); fs.closeSync(fd); return () => { try { fs.unlinkSync(file); } catch { /* gone */ } }; }
      catch (error) {
        if (error.code !== 'EEXIST') throw error;
        let held = null; try { held = JSON.parse(fs.readFileSync(file, 'utf8')); } catch { /* half written: treat as stale below */ }
        const alive = held && Number.isSafeInteger(held.pid) && ctx.pidAlive(held.pid);
        if (held && alive && ctx.now() - held.at < LOCK_STALE_MS) return null;
        try { fs.unlinkSync(file); } catch { /* raced: retry */ }
      }
    }
    return null;
  }

  const state = () => hsState(ctx);
  async function waitReady(label) {
    const until = ctx.now() + readyWaitMs;
    let s = await state();
    while (!s.ready && ctx.now() < until) { await sleep(pollMs); s = await state(); }
    return s.ready ? { outcome: 'ready', detail: `${label}: verified ready, ${s.why}`, state: s }
      : { outcome: 'failed', detail: `${label}, but it is not ready after ${Math.round(readyWaitMs / 1000)} s: ${s.why}${tail(hsPaths(ctx.hsDir).err, 2).length ? `; hs.err.log: ${tail(hsPaths(ctx.hsDir).err, 2).join(' | ')}` : ''}`, state: s };
  }
  async function start() {
    const p = hsPaths(ctx.hsDir);
    // The launcher's port when it can be bound. On this PC 50882 lies in a Windows excluded port range (netsh ... excludedportrange,
    // 50824-50923 on 20 Dec), which is why the app was found on random ports: then a free loopback port is picked. A second copy is
    // prevented by the state check before this (no copy runs) and the action lock, not by the port.
    let port = LAUNCH_PORT; let portNote = '';
    if (!(await isFree(LAUNCH_PORT))) {
      port = await freePort();
      if (!port) return { outcome: 'failed', detail: `port ${LAUNCH_PORT} cannot be bound and no free loopback port was found; nothing started` };
      portNote = ` (port ${LAUNCH_PORT} cannot be bound here, it may be in a Windows excluded port range)`;
    }
    let out; let err;
    try { out = fs.openSync(p.log, 'w'); err = fs.openSync(p.err, 'w'); } catch (e) { return { outcome: 'failed', detail: `cannot write the launcher logs in ${p.dir} (${e.code ?? 'error'})` }; }
    try {
      const child = spawn(p.exe, ['-port', String(port), '-print-link'], { cwd: p.dir, detached: true, windowsHide: true, stdio: ['ignore', out, err] });
      await new Promise((resolve, reject) => { child.once?.('error', reject); child.once?.('spawn', resolve); if (!child.once) resolve(); });
      child.unref?.();
    } catch (e) { return { outcome: 'failed', detail: `homestretch.exe did not start: ${e.code ?? e.message}` }; }
    finally { fs.closeSync(out); fs.closeSync(err); }
    return waitReady(`started ${p.exe} -port ${port} -print-link${portNote}`);
  }

  const handlers = {
    async 'homestretch.diagnose'() {
      const s = await state(); const p = hsPaths(ctx.hsDir);
      return { outcome: 'done', detail: `${s.state}: ${s.why}`, state: s, diagnose: { launcher: fs.existsSync(p.launcher) ? p.launcher : null, outLog: tail(p.log, 3).map((l) => l.replace(/\?t=\S+/u, '?t=[hidden]')), errLog: tail(p.err, 6) } };
    },
    async 'homestretch.start'() {
      const s = await state();
      if (s.state === 'ready') return { outcome: 'noop', detail: `already running: ${s.why}`, state: s };
      if (s.state !== 'stopped') return { outcome: 'refused', detail: `not stopped (${s.state}: ${s.why}); use Recover`, state: s };
      return start();
    },
    async 'homestretch.recover'() {
      const s = await state();
      const keep = s.copies.find((c) => c.installed === true && c.serving && c.port === LAUNCH_PORT) ?? (s.copies.filter((c) => c.installed === true && c.serving).sort((a, b) => (b.started ?? 0) - (a.started ?? 0))[0]) ?? null;
      const stop = s.copies.filter((c) => c !== keep && c.installed === true);
      const foreign = s.copies.filter((c) => c !== keep && c.installed !== true);
      if (s.state === 'stopped' || s.state === 'not-installed') return { outcome: 'refused', detail: `nothing runs to recover (${s.state}); use Start`, state: s };
      if (!stop.length && s.ready) return { outcome: 'noop', detail: `nothing to recover: ${s.why}`, state: s };
      const stopped = []; const skipped = [];
      for (const c of stop) {
        // The state was read seconds ago (HTTP probes run in between): a pid that exited may now belong to another process. Re-read
        // the process list just before the kill and stop only the same process: same pid, the installed exe, the same start time.
        // A copy whose start time is unknown cannot be proven to be the same one, so it is left running.
        const now = (await ctx.listProcesses()).find((x) => x.pid === c.pid);
        if (!now) continue;   // already gone
        if (c.started == null || ms(now.started) !== c.started || !samePath(now.path, s.install.exe)) { skipped.push(c.pid); continue; }
        try { kill(c.pid); stopped.push(c.pid); } catch (e) { if (e.code !== 'ESRCH') return { outcome: 'failed', detail: `could not stop pid ${c.pid} (${e.code ?? e.message})`, state: s }; }
      }
      const note = `${stopped.length ? `stopped pid ${stopped.join(', ')}` : 'stopped nothing'}${skipped.length ? `; left pid ${skipped.join(', ')}: not provably the copy that was read (identity changed or start time unknown)` : ''}${foreign.length ? `; left ${foreign.length} copy(ies) not started from ${s.install.exe}` : ''}`;
      if (keep) return { ...(await waitReady(`${note}; kept pid ${keep.pid} on port ${keep.port}`)) };
      if (skipped.length) return { outcome: 'failed', detail: `${note}; nothing started, so no second copy runs beside it: run Diagnose`, state: s };
      await sleep(pollMs);
      const r = await start();
      return { ...r, detail: `${note}; ${r.detail}` };
    },
    async 'homestretch.open'() {
      const s = await state();
      if (!s.ready) return { outcome: 'refused', detail: `not ready (${s.state}: ${s.why})`, state: s };
      const copy = s.copies.find((c) => c.installed === true && c.port === s.port);
      const { link, why } = sessionLink(ctx.hsDir, copy);
      return { outcome: 'done', detail: link ? `open signed in on port ${s.port}` : `open port ${s.port}; no sign-in link: ${why}`, state: s, open: link ?? s.url };
    },
  };

  return async function act(id, { confirm = false, key = null, origin = null } = {}) {
    const spec = ACTIONS[id];
    if (!spec) return { status: 404, body: { outcome: 'refused', detail: 'unknown action' } };
    if (spec.consent && confirm !== true) { audit({ action: id, key, outcome: 'needs-consent' }); return { status: 409, body: { outcome: 'needs-consent', detail: 'this action needs your confirmation' } }; }
    const group = id.split('.')[0];   // start, recover and open share one key: they cannot run at the same time
    if (flights.has(group) && flights.get(group).id !== id) { audit({ action: id, key, origin, outcome: 'busy', detail: `${flights.get(group).id} is running` }); return { status: 409, body: { outcome: 'busy', detail: `${flights.get(group).id} is running now; try again when it ends` } }; }
    if (flights.has(group)) { const body = await flights.get(group).run; audit({ action: id, key, origin, outcome: 'joined', detail: `joined the run in progress: ${body.outcome}` }); return { status: body.outcome === 'busy' ? 409 : 200, body: { ...body, joined: true } }; }
    const run = (async () => {
      const release = takeLock(group);
      if (!release) return { outcome: 'busy', detail: 'another Factory page process is running this action now' };
      try { return await handlers[id](); }
      catch (e) { return { outcome: 'failed', detail: `error: ${String(e?.message ?? e).slice(0, 160)}` }; }
      finally { release(); }
    })();
    flights.set(group, { id, run });
    let body;
    try { body = await run; } finally { flights.delete(group); }
    audit({ action: id, key, origin, outcome: body.outcome, detail: body.detail });
    return { status: body.outcome === 'busy' ? 409 : 200, body };
  };
}
