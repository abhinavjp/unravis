// A pull request that changes what the app does must bring a What's new note, or say why nobody can see the change.
// Why (24 Dec 2026): PR 1404 added new recordings and brought no note. It merged green, and the next release refused two hours later because
// there were no notes: a stop that only a person or an AI could clear. The same gap is now found before the merge, by whoever knows the change.
//   node tools/ci/check-whatsnew-note.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]
//   node tools/ci/check-whatsnew-note.mjs --release --base <release tag> --head <sha> --repo <owner/name>
// --release is for a release with no notes at all: "nothing visible" must follow from what was merged, not from the missing notes alone.
// Exit 0 fine, 1 no note and no reason, 2 could not run.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { isProductFile } from './check-pr-backlog-id.mjs';

/** The CI runner and the release dashboard live in this repository but are not part of the app people install. */
const OWN_TOOLS = /^(?:internal\/(?:localci|cicli|hscli|releasedash)|cmd\/(?:homestretch|unravis-ci)[^/]*)\//;
/** A note file, or the compiled notes themselves (a correction to a release that is already prepared). */
const NOTE = /^(?:docs\/whatsnew\/fragments\/[^/]+\.json|web\/public\/releases\/notes\.json)$/;
const MIN_REASON = 12;

const WEB_LOOKS = /^web\/src\/.+(?<!\.(?:test|spec))\.(?:css|js)$/;

export const isAppFile = (file) => (isProductFile(file) || WEB_LOOKS.test(file)) && !OWN_TOOLS.test(file);

/**
 * The reason after "No visible change", or null when nobody says it. The phrase must start the line (a list mark, a ticked box or quotes may come first),
 * so "there is no visible change to the CLI, but ..." is not an answer. The template's own line counts once it is ticked and its <reason> is replaced.
 */
export function noVisibleReason(body) {
  let best = null;
  for (const raw of String(body).replace(/<!--[\s\S]*?(?:-->|$)/g, '').split(/\r\n|\r|\n/)) {
    if (/^\s*[-*+]\s*\[ \]/.test(raw)) continue;
    const line = raw.replace(/^[\s>*+-]*(?:\[x\])?[\s"'`*_]*/i, '');
    const own = /^If people can see this change in the app:.*\bno visible change\b(.*)$/i.exec(line);
    const m = own ?? /^no visible change\b(.*)$/i.exec(line);
    if (!m) continue;
    const reason = m[1].replace(/<[^>]*>/g, '').replace(/^[\s"'`*_.:;,()-]+|[\s"'`*_.:;,()-]+$/g, '');
    if (own && !reason) continue;
    const real = /^(?:todo|tbd|fixme)\b/i.test(reason) ? '' : reason;
    if (best === null || real.length > best.length) best = real;
  }
  return best;
}

/** changes = [{ status, file }] from git diff --name-status --no-renames. */
export function noteProblems({ changes, body = '' }) {
  const app = changes.filter((c) => isAppFile(c.file)).map((c) => c.file);
  if (!app.length || changes.some((c) => c.status !== 'D' && NOTE.test(c.file))) return [];
  const reason = noVisibleReason(body);
  if (reason !== null && reason.length >= MIN_REASON) return [];
  const shown = `${app.slice(0, 3).join(', ')}${app.length > 3 ? `, and ${app.length - 3} more` : ''}`;
  return [reason === null
    ? `This change touches the app (${shown}) but brings no What's new note. Add docs/whatsnew/fragments/<short-name>.json (docs/whatsnew/README.md), or add a line "No visible change: <reason>" to the description. Without either, the next release stops until somebody writes the note.`
    : `"No visible change" needs a reason of ${MIN_REASON}+ characters on the same line: why can nobody using the app see this (${shown})?`];
}

function run(cmd, args) {
  const r = spawnSync(cmd, args, { encoding: 'utf8', windowsHide: true, maxBuffer: 64 * 1024 * 1024, timeout: 60000 });
  if (r.status !== 0) throw new Error(`${cmd} ${args[0]} failed: ${r.stderr || r.error?.message}`);
  return r.stdout;
}

/** merges = [{ commit, subject, changes }]; bodyOf(number) gives a pull request's description. One problem line for each unexplained merge. */
export function releaseProblems({ merges, bodyOf }) {
  return merges.flatMap(({ commit, subject, changes }) => {
    if (!noteProblems({ changes }).length) return [];
    const number = /^Merge pull request #(\d+)\b|\(#(\d+)\)$/.exec(subject)?.slice(1).find(Boolean);
    if (number && !noteProblems({ changes, body: bodyOf(number) }).length) return [];
    return [`${number ? `pull request #${number}` : `commit ${commit.slice(0, 9)}`} changed the app and has neither a What's new note nor a "No visible change" reason`];
  });
}

function mergesOf(base, head) {
  return run('git', ['log', '--first-parent', '--format=%H%x09%s', `${base}..${head}`]).split('\n').filter(Boolean).map((line) => {
    const [commit, ...rest] = line.split('\t');
    return { commit, subject: rest.join('\t').trim(), changes: changesOf(`${commit}^1`, commit) };
  });
}

function changesOf(base, head) {
  const parts = run('git', ['diff', '--name-status', '--no-renames', '-z', `${base}...${head}`]).split('\0').filter(Boolean);
  return Array.from({ length: parts.length / 2 }, (_, i) => ({ status: parts[2 * i], file: parts[2 * i + 1] }));
}

function main(argv) {
  const opt = (n) => { const i = argv.indexOf(n); return i < 0 ? '' : argv[i + 1]; };
  const base = opt('--base');
  if (!base) { console.error('usage: check-whatsnew-note.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]'); return 2; }
  if (argv.includes('--release')) {
    let found;
    try { found = releaseProblems({ merges: mergesOf(base, opt('--head') || 'HEAD'), bodyOf: (n) => run('gh', ['pr', 'view', n, '--repo', opt('--repo'), '--json', 'body', '--jq', '.body']) }); } catch (e) { console.error(e.message); return 2; }
    for (const p of found) console.log(p);
    if (!found.length) console.log('What\'s new since the last release: nothing unexplained');
    return found.length ? 1 : 0;
  }
  let changes;
  try { changes = changesOf(base, opt('--head') || 'HEAD'); } catch (e) { console.error(e.message); return 2; }
  const file = opt('--pr-body-file');
  if (file && !existsSync(file)) { console.error(`the pull request text is missing: ${file}`); return 2; }
  const problems = noteProblems({ changes, body: file ? readFileSync(file, 'utf8') : '' });
  for (const p of problems) console.error(`ERROR: ${p}`);
  if (!problems.length) console.log("What's new note: ok");
  return problems.length ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exit(main(process.argv.slice(2)));
