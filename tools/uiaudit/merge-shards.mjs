// Puts the reports of the shards of one UI audit run (one operating system) together into one REPORT.md and one verdict.
//   node merge-shards.mjs --out <folder> --expect <number of shards> <shard report folder> [<shard report folder> ...]
// A shard report folder is the `report` folder of one shard (data/, shots/, shard-status.json). The screens come back from the data files and
// every screen the shards did not report is "not reached" (run-audit.mjs --report-only fills the gaps), so a shard that did not run fails the run
// on its own, and the problems listed by lib/shard.mjs fail it too. Exit 0 = PASS, 1 = FAIL, 2 = could not run.
import { spawnSync } from 'node:child_process';
import { rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { mergeShardDirs } from './lib/shard.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const value = (n) => { const i = args.indexOf(n); return i >= 0 ? args[i + 1] : undefined; };
const flagValues = new Set(['--out', '--expect']);
const dirs = args.filter((a, i) => !a.startsWith('--') && !flagValues.has(args[i - 1])).map((d) => resolve(d));
const out = value('--out') && resolve(value('--out'));
const expect = Number(value('--expect'));
if (!out || !Number.isInteger(expect) || expect < 1 || !dirs.length) {
  console.error('usage: node merge-shards.mjs --out <folder> --expect <shards> <shard report folder> [...]');
  process.exit(2);
}
rmSync(out, { recursive: true, force: true });
const problems = mergeShardDirs(dirs, out, expect);
for (const p of problems) console.log('SHARD PROBLEM ' + p);
const r = spawnSync(process.execPath, [join(here, 'run-audit.mjs'), '--report-only', '--report-dir', out], { windowsHide: true, stdio: 'inherit' });
if (r.status === 2 || r.status === null) process.exit(2);
if (problems.length) {
  console.error(`${problems.length} shard problem(s): the merged run FAILS even if the screens that did arrive are clean.`);
  process.exit(1);
}
process.exit(r.status);
