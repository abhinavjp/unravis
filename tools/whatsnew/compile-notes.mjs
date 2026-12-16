// Writes the What's new entry of a version into web/public/releases/notes.json from the fragments in docs/whatsnew/fragments.
//
//   node tools/whatsnew/compile-notes.mjs --version 0.1.0-rc.64 [--date 2026-11-27] [--since-tag v0.1.0-rc.63] [--consume] [--no-check-files] [--dry-run]
//
// - The pictures named by the fragments must already exist (capture.mjs takes them first); --no-check-files skips that check.
// - --since-tag adds the commit subjects since that tag (plain words, no merges, no CI-only lines) to the full change list.
// - --consume deletes the fragments that were used, so the next release starts clean (git history keeps them).
// - A version that already has an entry (prepared, not released yet, more notes arrived) is MERGED, not replaced: its earlier highlights
//   and change lines stay, the new ones are added after them, the earlier headline and date stay. Run again with no new fragments: nothing changes.
// Exit 0 ok, 1 a fragment or the result is wrong, 2 cannot run.

import { existsSync, readFileSync, writeFileSync, unlinkSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { mentions, parseBacklog } from '../completeness/lib/backlog.mjs';
import { buildEntry, loadFragments, mergeNotes, plainSubjects, problemsInEntry } from './lib.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '..', '..');

function parse(argv) {
  const o = { version: '', date: '', sinceTag: '', consume: false, checkFiles: true, dry: false, repo, fragments: '', notes: '' };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const val = () => { if (i + 1 >= argv.length) throw new Error(a + ' needs a value.'); return argv[++i]; };
    if (a === '--version') o.version = val().replace(/^v/i, '');
    else if (a === '--date') o.date = val();
    else if (a === '--since-tag') o.sinceTag = val();
    else if (a === '--consume') o.consume = true;
    else if (a === '--no-check-files') o.checkFiles = false;
    else if (a === '--dry-run') o.dry = true;
    else if (a === '--repo') o.repo = resolve(val());
    else if (a === '--fragments') o.fragments = resolve(val());
    else if (a === '--notes') o.notes = resolve(val());
    else throw new Error('Unknown option ' + a + '.');
  }
  if (!o.version) throw new Error('--version is required, for example --version 0.1.0-rc.64.');
  if (!o.date) o.date = new Date().toISOString().slice(0, 10);
  o.fragments ||= join(o.repo, 'docs', 'whatsnew', 'fragments');
  o.notes ||= join(o.repo, 'web', 'public', 'releases', 'notes.json');
  return o;
}

function gitSubjects(repoDir, tag) {
  const r = spawnSync('git', ['-C', repoDir, 'log', tag + '..HEAD', '--no-merges', '--reverse', '--pretty=format:%s'], { windowsHide: true, encoding: 'utf8' });
  if (r.status !== 0) throw new Error('git log ' + tag + '..HEAD failed: ' + (r.stderr || '').trim());
  return plainSubjects(r.stdout.split(/\r?\n/));
}

// Ids a change line must not name: backlog items that are not ticked, or are backend only. The release completeness gate refuses notes
// that announce what nobody can reach (rc.94). Lines naming one are left out of the change list, and listed in the run's output.
export function unfinishedIds(repoDir) {
  const file = join(repoDir, 'docs', 'BACKLOG.md');
  if (!existsSync(file)) return [];
  const items = parseBacklog(readFileSync(file, 'utf8'));
  const done = new Set(items.filter((i) => i.ticked && !i.backend).map((i) => i.id));
  return [...new Set(items.map((i) => i.id).filter((id) => !done.has(id)))];
}

export function screenIdsOf(repoDir) {
  const file = join(repoDir, 'tools', 'screens', 'screens.json');
  if (!existsSync(file)) return null;
  return new Set(JSON.parse(readFileSync(file, 'utf8')).screens.map((s) => s.id));
}

export function compile(o) {
  const fragments = loadFragments(o.fragments, screenIdsOf(o.repo));
  const existing = existsSync(o.notes) ? JSON.parse(readFileSync(o.notes, 'utf8').replace(/^﻿/, '')) : null;
  const matchesVersion = (r) => String(r.version).replace(/^v/i, '') === o.version;
  const prepared = existing?.releases?.find(matchesVersion);
  function check(entry) {
    const problems = problemsInEntry(entry, (p) => !o.checkFiles || existsSync(join(o.repo, 'web', 'public', p)));
    if (problems.length) throw new Error('The notes for ' + o.version + ' in ' + o.notes + ' are not right:\n  ' + problems.join('\n  '));
  }
  if (!fragments.length && prepared) {
    check(prepared);
    return { changed: false, message: 'Version ' + o.version + ' already has its notes and there are no fragments: nothing to do.' };
  }
  const all = o.sinceTag ? gitSubjects(o.repo, o.sinceTag) : [];
  const unfinished = unfinishedIds(o.repo);
  const subjects = all.filter((line) => !unfinished.some((id) => mentions(line, id)));
  const left = all.filter((line) => !subjects.includes(line));
  const leftOut = left.length ? ' Left out ' + left.length + ' change line(s) that name unfinished backlog items:\n  ' + left.join('\n  ') : '';
  const entry = buildEntry({ version: o.version, date: o.date, fragments, subjects });
  const merged = mergeNotes(existing, entry);
  const now = merged.releases.find(matchesVersion);
  check(now);
  const text = JSON.stringify(merged, null, 2) + '\n';
  if (prepared && JSON.stringify(existing) === JSON.stringify(merged)) {
    if (!o.dry && o.consume) for (const f of fragments) unlinkSync(join(o.fragments, f.file));
    return { changed: false, message: 'Version ' + o.version + ' already has all of these notes: nothing to add.' };
  }
  if (!o.dry) {
    writeFileSync(o.notes, text);
    if (o.consume) for (const f of fragments) unlinkSync(join(o.fragments, f.file));
  }
  return { changed: true, entry, fragments: fragments.length, message: (o.dry ? 'Would write' : 'Wrote') + ' notes for ' + o.version + (prepared ? ' (merged into its earlier entry)' : '') + ': ' + now.highlights.length + ' highlight(s), ' + now.highlights.filter((h) => h.image).length + ' with a picture, ' + now.changes.length + ' change line(s).' + leftOut };
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const result = compile(parse(process.argv.slice(2)));
    console.log(result.message);
  } catch (e) {
    console.error(e.message);
    process.exit(/^(--|Unknown|The What|The notes)/.test(e.message) ? 1 : 2);
  }
}
