#!/usr/bin/env node
// Download the latest successful coverage map (artifact "covmap" of the Instant coverage map workflow) into Instant's state folder.
//   node tools/instant/covmap/fetch.mjs [--repo owner/name]      then:  node tools/instant/covmap/select.mjs --map <printed path>
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { stateDir } from '../lib/index.mjs';

const a = process.argv.slice(2);
const repo = a.includes('--repo') ? a[a.indexOf('--repo') + 1] : 'abhinavjp/unravis';
const gh = (args) => execFileSync('gh', args, { encoding: 'utf8', windowsHide: true });
const runs = JSON.parse(gh(['run', 'list', '--repo', repo, '--workflow', 'instant-covmap.yml', '--status', 'success', '--limit', '10', '--json', 'databaseId,headSha,createdAt,event']))
  .filter((r) => r.event !== 'pull_request'); // a map built from a pull request's code is not the baseline for anyone else
if (!runs.length) { console.error('no successful coverage map run yet'); process.exit(1); }
const out = path.join(stateDir(), 'covmap');
fs.rmSync(out, { recursive: true, force: true });
try { gh(['run', 'download', String(runs[0].databaseId), '--repo', repo, '-n', 'covmap', '-D', out]); } catch { console.error('the newest map has expired or cannot be downloaded: run the workflow again'); process.exit(1); }
console.log(path.join(out, 'covmap.json'));
console.error(`map from ${runs[0].createdAt} (commit ${runs[0].headSha.slice(0, 10)})`);
