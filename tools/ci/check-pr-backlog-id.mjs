// A pull request that changes product code must name the backlog item it delivers (BL-123, BL-AUD-009, BL-CF-02) in its title or body, or say
// "BL-none: <reason>". Why (audit 2026-12-13): 57 owner asks were built but no commit named their id, so "was it built?" could not be answered by a script.
// The requirements check (tools/requirements/check.mjs, S2) reads the id from the commit subject or from the merge commit's pull request title.
//   node tools/ci/check-pr-backlog-id.mjs --base <ref> [--head <ref>] [--title <text>] [--pr-body-file <file>]
// Exit 0 fine or no product code, 1 the id is missing (warns only until WARN_UNTIL), 2 could not run.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

export const WARN_UNTIL = '2026-12-17'; // after the usage reset; from this date a missing id fails the pull request
const ID = /\bBL-(?:[A-Z]+-)?\d+[a-z]?\b/;

/** Product code: Go (not tests) under internal/ and cmd/, and web/src svelte/ts (not tests or types). */
export const isProductFile = (file) =>
  (/^(internal|cmd)\/.+\.go$/.test(file) && !/_test\.go$/.test(file) && !/\/testdata\//.test(file))
  || (/^web\/src\/.+\.(svelte|ts)$/.test(file) && !/\.(test|spec)\.ts$/.test(file) && !/\.d\.ts$/.test(file) && !/\/(__tests__|testdata|fixtures)\//.test(file));

/** Problems for a change: files = changed paths, text = title + body. */
export function backlogIdProblems({ files, title = '', body = '' }) {
  const product = files.filter(isProductFile);
  if (!product.length) return [];
  const text = `${title}\n${String(body).replace(/<!--[\s\S]*?-->/g, '')}`;
  if (ID.test(text)) return [];
  const none = /^\s*BL-none\s*:\s*(.+)$/im.exec(text);
  if (none) return none[1].trim().length >= 12 ? [] : ['"BL-none:" needs a reason of 12+ characters (why no backlog item covers this change).'];
  const shown = `${product.slice(0, 3).join(', ')}${product.length > 3 ? `, and ${product.length - 3} more` : ''}`;
  return [`This change touches product code (${shown}) but the pull request title and body name no backlog item. Put the id (for example BL-1089) in the title, or add a line "BL-none: <reason>".`];
}

function git(args) {
  const r = spawnSync('git', args, { encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) throw new Error(`git ${args.join(' ')} failed: ${r.stderr}`);
  return r.stdout;
}

function main(argv) {
  const opt = (n) => { const i = argv.indexOf(n); return i < 0 ? '' : argv[i + 1]; };
  const base = opt('--base'); if (!base) { console.error('usage: check-pr-backlog-id.mjs --base <ref> [--head <ref>] [--title <text>] [--pr-body-file <file>]'); return 2; }
  let files;
  try { files = git(['diff', '--name-only', `${base}...${opt('--head') || 'HEAD'}`]).split('\n').filter(Boolean); } catch (e) { console.error(String(e.message)); return 2; }
  const bodyFile = opt('--pr-body-file');
  const problems = backlogIdProblems({ files, title: opt('--title'), body: bodyFile && existsSync(bodyFile) ? readFileSync(bodyFile, 'utf8') : '' });
  if (!problems.length) { console.log('backlog id: ok'); return 0; }
  const enforced = new Date().toISOString().slice(0, 10) >= WARN_UNTIL;
  for (const p of problems) console.error(`${enforced ? 'ERROR' : 'WARNING (fails from ' + WARN_UNTIL + ')'}: ${p}`);
  return enforced ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exit(main(process.argv.slice(2)));
