// Work packets (BL-1212): hand a work item's remaining steps to the factory so it carries on without an AI session.
//
//   node tools/factory/watchdog/packet.mjs add <packet.json>        register a packet (written once; see lib/packets.mjs for the shape)
//   node tools/factory/watchdog/packet.mjs status [<id>] [--json]   where each packet stands
//   node tools/factory/watchdog/packet.mjs complete <id> <step> --note "<what was done>"   finish a step that waited for AI or the owner
//   node tools/factory/watchdog/packet.mjs retry <id> <step> --note "<why>"               re-arm an escalated or blocked step
//   node tools/factory/watchdog/packet.mjs stop <id> --note "<why>" | resume <id>       the owner's stop: nothing runs until resume
//   node tools/factory/watchdog/packet.mjs advance [--packet <id>] [--json]             one light pass now (what the pulse task runs)
//
// complete refuses a skipped step, a second completion, a missing --note and --revision <sha> that is not the packet's revision.
// The scheduled watchdog (Unravis-FactoryWatchdog, `watchdog.mjs --act`) advances packets every ten minutes; run it by hand to
// advance now. All commands take --state-dir (default WATCHDOG_STATE_DIR, else %LOCALAPPDATA%\Unravis\factory).
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { stateDir } from './job.mjs';
import { readJson } from './lib/jobs.mjs';
import { addPacket, advanceNow, listPackets, settleStep } from './lib/packets.mjs';

export async function main(args, { print = console.log, env = process.env } = {}) {
  const values = {};
  const positional = [];
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--json') values.json = true;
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
      out.push({ id, title: packet?.title ?? null, completedAt: progress?.completedAt ?? null,
        steps: (packet?.steps ?? []).map((step) => ({ name: step.name, needs: step.needs, ...(progress?.steps?.[step.name] ?? { status: 'pending' }) })) });
    }
    if (values.json) print(JSON.stringify(out));
    else for (const p of out) print(`${p.id}${p.completedAt ? ` (complete ${p.completedAt})` : ''}\n${p.steps.map((s) => `  ${s.name} [${s.needs}] ${s.status}${s.jobId ? ` ${s.jobId}` : ''}${s.reason ? ` - ${s.reason}` : ''}`).join('\n')}`);
    return 0;
  }
  if ((verb === 'complete' || verb === 'retry') && a && b) {
    const step = await settleStep(packetsDir, a, b, verb, values.note ?? '', Date.now(), values.revision ?? null);
    print(`${a} ${b}: ${step.status}`);
    return 0;
  }
  if (verb === 'stop' && a) {
    if (!listPackets(packetsDir).includes(a)) throw new Error(`no packet ${a}`);
    fs.writeFileSync(path.join(packetsDir, a, 'stop'), `${new Date().toISOString()} ${values.note ?? 'stopped by the owner'}\n`);
    print(`${a}: stopped; a running step finishes, nothing new starts`);
    return 0;
  }
  if (verb === 'resume' && a) {
    fs.rmSync(path.join(packetsDir, a, 'stop'), { force: true });
    print(`${a}: resumed`);
    return 0;
  }
  if (verb === 'advance') {
    const started = performance.now();
    const result = await advanceNow({ stateDir: stateDir(values, env), only: values.packet ?? null, env });
    const usage = process.resourceUsage();
    const summary = { ...result, elapsedMs: Math.round(performance.now() - started), cpuMs: Math.round((usage.userCPUTime + usage.systemCPUTime) / 1000), peakRssBytes: usage.maxRSS * 1024 };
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
