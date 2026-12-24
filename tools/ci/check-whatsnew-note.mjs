// A pull request that changes what the app does must bring a What's new note, or say why nobody can see the change.
// Why (24 Dec 2026): PR 1404 added new recordings and brought no note. It merged green, and the next release refused two hours later because
// there were no notes: a stop that only a person or an AI could clear. The same gap is now found before the merge, by whoever knows the change.
//   node tools/ci/check-whatsnew-note.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]
// Exit 0 fine, 1 no note and no reason, 2 could not run.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { isProductFile } from './check-pr-backlog-id.mjs';

/** The CI runner lives in this repository but is not part of the app people install. */
const OWN_TOOLS = /^(?:internal\/localci|cmd\/(?:homestretch|unravis-ci)[^/]*)\//;
/** A note file, or the compiled notes themselves (a correction to a release that is already prepared). */
const NOTE = /^(?:docs\/whatsnew\/fragments\/.+\.json|web\/public\/releases\/notes\.json)$/;
const MIN_REASON = 12;

export const isAppFile = (file) => isProductFile(file) && !OWN_TOOLS.test(file);

/** The reason after "no visible change", or null when nobody says it. The template's own words and unticked boxes are not an answer. */
export function noVisibleReason(body) {
  const text = String(body).replace(/<!--[\s\S]*?-->/g, '').replace(/Otherwise: "no visible change"(?:, with the reason: `No visible change: <reason>`)?/gi, '').replace(/No visible change: <reason>/gi, '');
  let best = null;
  for (const line of text.split('\n')) {
    if (/^\s*[-*]\s*\[ \]/.test(line)) continue;
    const m = /no visible change\b(.*)$/i.exec(line);
    if (!m) continue;
    const reason = m[1].replace(/^[\s"'`*_.:;,()-]+|[\s"'`*_.:;,()-]+$/g, '');
    if (best === null || reason.length > best.length) best = reason;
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

function changesOf(base, head) {
  const r = spawnSync('git', ['diff', '--name-status', '--no-renames', '-z', `${base}...${head}`], { encoding: 'utf8', windowsHide: true, maxBuffer: 64 * 1024 * 1024 });
  if (r.status !== 0) throw new Error(`git diff failed: ${r.stderr}`);
  const parts = r.stdout.split('\0').filter(Boolean);
  return Array.from({ length: parts.length / 2 }, (_, i) => ({ status: parts[2 * i], file: parts[2 * i + 1] }));
}

function main(argv) {
  const opt = (n) => { const i = argv.indexOf(n); return i < 0 ? '' : argv[i + 1]; };
  const base = opt('--base');
  if (!base) { console.error('usage: check-whatsnew-note.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]'); return 2; }
  let changes;
  try { changes = changesOf(base, opt('--head') || 'HEAD'); } catch (e) { console.error(e.message); return 2; }
  const file = opt('--pr-body-file');
  const problems = noteProblems({ changes, body: file && existsSync(file) ? readFileSync(file, 'utf8') : '' });
  for (const p of problems) console.error(`ERROR: ${p}`);
  if (!problems.length) console.log("What's new note: ok");
  return problems.length ? 1 : 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exit(main(process.argv.slice(2)));
