// Work packets (BL-1212): hand a work item's remaining steps to the factory so it carries on without an AI session.
//
//   node tools/factory/watchdog/packet.mjs add <packet.json>        register a packet (written once; see lib/packets.mjs for the shape)
//   node tools/factory/watchdog/packet.mjs status [<id>] [--json]   where each packet stands
//   node tools/factory/watchdog/packet.mjs complete <id> <step> --note "<what was done>"   finish a step that waited for AI or the owner
//   node tools/factory/watchdog/packet.mjs retry <id> <step> --note "<why>"               re-arm an escalated or blocked step
//   node tools/factory/watchdog/packet.mjs stop <id> --note "<why>" | resume <id>       the owner's stop: nothing runs until resume
//   node tools/factory/watchdog/packet.mjs advance [--packet <id>] [--json]             one light pass now (what the pulse task runs)
//   node tools/factory/watchdog/packet.mjs pulse [--every 15] [--for-minutes 10] [--until-complete]  a short-lived pass loop
//   node tools/factory/watchdog/packet.mjs workers [--json]                              worker and recovery state (also workers.json)
//
// complete refuses a skipped step, a second completion, a missing --note and --revision <sha> that is not the packet's revision.
// The scheduled watchdog (Unravis-FactoryWatchdog, `watchdog.mjs --act`) advances packets every ten minutes; run it by hand to
// advance now. All commands take --state-dir (default WATCHDOG_STATE_DIR, else %LOCALAPPDATA%\Unravis\factory).
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { stateDir } from './job.mjs';
import { readJson } from './lib/jobs.mjs';
import readline from 'node:readline/promises';
import { addPacket, advanceNow, listPackets, markOwnerStop, resumePacket, settleStep, workerState } from './lib/packets.mjs';
import { quietWatch } from './lib/quiet-watch.mjs';

// The owner's confirmation: the packet id typed on an interactive console. stdin and stdout must be a TTY: a scheduled task, a pipe
// and an AI tool's default shell are not, so they are refused. Residual, plainly: this is a speed bump against unattended and
// accidental approval, not a security boundary. A process that opens a pseudo-console can still answer (the id it asks for is
// printed), a direct library call can pass ownerConfirmed, and the same Windows user can edit or delete the packet files.
export async function ownerConfirms(question, expected, { input = process.stdin, output = process.stdout } = {}) {
  if (!input.isTTY || !output.isTTY) return false;
  const rl = readline.createInterface({ input, output });
  try { return (await rl.question(`${question}\nType ${expected} to confirm: `)).trim() === expected; } finally { rl.close(); }
}

export async function main(args, { print = console.log, env = process.env, quiet = quietWatch } = {}) {
  const values = {};
  const positional = [];
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--json') values.json = true;
    else if (args[i] === '--until-complete') values['until-complete'] = true;
    else if (args[i].startsWith('--')) values[args[i].slice(2)] = args[++i];
    else positional.push(args[i]);
  }
  const packetsDir = path.join(stateDir(values, env), 'packets');
  const [verb, a, b] = positional;
  if (verb === 'add' && a) {
    const dir = addPacket(packetsDir, JSON.parse(fs.readFileSync(a, 'utf8')));
    print(`added ${path.basename(dir)}: ${dir}`);
    return 0;
  }
  if (verb === 'status') {
    const out = [];
    for (const id of a ? [a] : listPackets(packetsDir)) {
      const packet = readJson(path.join(packetsDir, id, 'packet.json'));
      const progress = readJson(path.join(packetsDir, id, 'progress.json'));
      out.push({ id, title: packet?.title ?? null, completedAt: progress?.supersededAt ? null : progress?.completedAt ?? null, supersededAt: progress?.supersededAt ?? null, superseded: progress?.superseded ?? null,
        steps: (packet?.steps ?? []).map((step) => ({ name: step.name, needs: step.needs, ...(progress?.steps?.[step.name] ?? { status: 'pending' }) })) });
    }
    // The installed slot script is a copy: one that does not know supersededAt cannot be trusted with a superseded packet (rollout: Invoke-RcSlot.ps1 -Install).
    let slotNote = null;
    if (out.some((p) => p.supersededAt)) {
      try { if (!fs.readFileSync(path.join(process.env.LOCALAPPDATA ?? '', 'Unravis', 'rcslot', 'Invoke-RcSlot.ps1'), 'utf8').includes('supersededAt')) slotNote = 'REINSTALL NEEDED: the installed rc slot script does not know superseded packets; run: pwsh tools/release/Invoke-RcSlot.ps1 -Install (normal terminal)'; } catch { /* not installed here */ }
    }
    if (slotNote) for (const p of out) p.reinstallNeeded = slotNote;
    if (slotNote && !values.json) print(slotNote);
    if (values.json) print(JSON.stringify(out));
    else for (const p of out) print(`${p.id}${p.completedAt && !p.supersededAt ? ` (complete ${p.completedAt})` : ''}${p.supersededAt ? ` (SUPERSEDED ${p.supersededAt} by ${p.superseded?.by ?? '?'}: ${p.superseded?.exitCode === undefined && p.superseded?.reason ? p.superseded.reason : `${p.superseded?.step ?? 'step'} refused with exit ${p.superseded?.exitCode ?? '?'}, old sha ${String(p.superseded?.sha ?? '?').slice(0, 7)}`}; nothing was changed in the repository)` : ''}\n${p.steps.map((s) => `  ${s.name} [${s.needs}] ${s.status}${s.jobId ? ` ${s.jobId}` : ''}${s.reason ? ` - ${s.reason}` : ''}`).join('\n')}`);
    return 0;
  }
  if ((verb === 'complete' || verb === 'retry') && a && b) {
    const packet = readJson(path.join(packetsDir, a, 'packet.json'));
    const target = packet?.steps?.find((entry) => entry.name === b);
    const needsOwner = (verb === 'complete' && target?.needs === 'owner') || (verb === 'retry' && target?.mutates === true);
    const ownerConfirmed = needsOwner && await ownerConfirms(`${verb} ${a} ${b}: ${values.note ?? ''}`, a);
    if (needsOwner && !ownerConfirmed) { print(`refused: ${verb} of ${a} ${b} needs the owner's confirmation on an interactive console`); return 1; }
    const step = await settleStep(packetsDir, a, b, verb, values.note ?? '', Date.now(), values.revision ?? null, { ownerConfirmed });
    print(`${a} ${b}: ${step.status}`);
    return 0;
  }
  if (verb === 'stop' && a) {
    if (!listPackets(packetsDir).includes(a)) throw new Error(`no packet ${a}`);
    fs.writeFileSync(path.join(packetsDir, a, 'stop'), `${new Date().toISOString()} ${values.note ?? 'stopped by the owner'}\n`);
    // The running step is marked at once: a worker killed right after this is never resumed by itself, even if the stop is lifted
    // before the next pass.
    await markOwnerStop(packetsDir, a);
    print(`${a}: stopped; a running step finishes, nothing new starts`);
    return 0;
  }
  if (verb === 'resume' && a) {
    if (!await ownerConfirms(`resume packet ${a} (the owner stopped it)`, a)) { print(`refused: resuming ${a} needs the owner's confirmation on an interactive console`); return 1; }
    resumePacket(packetsDir, a, { ownerConfirmed: true });
    print(`${a}: resumed`);
    return 0;
  }
  if (verb === 'workers') {
    let ai = null;
    try { ai = JSON.parse(fs.readFileSync(path.join(stateDir(values, env), 'continuity.json'), 'utf8')).ai ?? null; } catch { /* off */ }
    const state = workerState(stateDir(values, env), Date.now(), ai);
    if (values.json) print(JSON.stringify(state));
    else for (const w of state.workers) print(`${w.packet} [${w.lane}] ${w.step ?? '-'} ${w.actor ?? ''} ${w.status}${w.jobId ? ` ${w.jobId}` : ''}${w.resumes ? ` resumed ${w.resumes}x` : ''}`);
    return 0;
  }
  // A short-lived runner loop (for a proof, or while the scheduled pulse task is not installed): one pass every --every seconds for
  // --for-minutes, then exit. Run it as a durable job (job.mjs run) so it does not depend on the shell that started it.
  if (verb === 'pulse') {
    const every = Math.max(1, Number(values.every ?? 15)) * 1000;
    const until = Date.now() + Math.min(120, Math.max(1, Number(values['for-minutes'] ?? 10))) * 60_000;
    for (;;) {
      const result = await advanceNow({ stateDir: stateDir(values, env), only: values.packet ?? null, env });
      for (const action of result.actions) print(`${new Date().toISOString()} ${action.packet}${action.step ? ' ' + action.step : ''}: ${action.result}`);
      const ids = listPackets(packetsDir).filter((id) => !values.packet || id === values.packet);
      if (values['until-complete'] !== undefined && ids.length && ids.every((id) => readJson(path.join(packetsDir, id, 'progress.json'))?.completedAt)) { print('all packets complete'); return 0; }
      if (Date.now() + every > until) return 0;
      await new Promise((resolve) => setTimeout(resolve, every));
    }
  }
  if (verb === 'advance') {
    const started = performance.now();
    // The scheduled pulse also looks whether the ten-minute watchdog still runs (BL-1342). First, because a pass over packets can take minutes.
    let watch = null;
    if (!values.packet) {
      try { watch = await quiet(stateDir(values, env)); } catch (error) { watch = `failed (${error.message})`; }
      if (!values.json && !['ok', 'grace', 'off'].includes(watch)) print(`quiet watch: ${watch}`);
    }
    const result = await advanceNow({ stateDir: stateDir(values, env), only: values.packet ?? null, env });
    const usage = process.resourceUsage();
    const summary = { ...result, ...(watch ? { quietWatch: watch } : {}), elapsedMs: Math.round(performance.now() - started), cpuMs: Math.round((usage.userCPUTime + usage.systemCPUTime) / 1000), peakRssBytes: usage.maxRSS * 1024 };
    if (values.json) print(JSON.stringify(summary));
    else {
      for (const action of result.actions) print(`${action.packet}${action.step ? ' ' + action.step : ''}: ${action.result}`);
      for (const row of result.rows) print(`${row.class} | ${row.reason}`);
      print(`pass ${summary.elapsedMs} ms, cpu ${summary.cpuMs} ms, peak ${Math.round(summary.peakRssBytes / 1048576)} MiB`);
    }
    return 0;
  }
  print('usage: packet.mjs add <file> | status [<id>] | complete|retry <id> <step> --note "..." | stop|resume <id> | advance [--packet <id>]');
  return 2;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => { console.error(error.message); process.exitCode = 1; });
}
