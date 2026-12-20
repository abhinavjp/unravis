// Deterministic source readers for the requirements trace. No AI, no network.
import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import { rcOf } from '../../release/backlog-parser.mjs';

export const git = (...a) => execFileSync('git', a, { encoding: 'utf8', maxBuffer: 512 * 1024 * 1024, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });

export function rcTags() {
  return git('tag', '--list', 'v0.1.0-rc.*').split('\n').filter(Boolean)
    .map(t => ({ tag: t, n: Number(t.split('rc.')[1]) })).filter(x => Number.isFinite(x.n)).sort((a, b) => a.n - b.n);
}

// sha -> first rc number whose tag contains the commit (undefined = not in any rc)
export function commitToRc(tags = rcTags()) {
  const map = new Map(); let prev = null;
  for (const { tag, n } of tags) {
    const range = prev ? [`${tag}`, `^${prev}`] : [tag];
    for (const sha of git('rev-list', ...range).split('\n').filter(Boolean)) if (!map.has(sha)) map.set(sha, n);
    prev = tag;
  }
  return map;
}

// BL id -> [{sha, subject, date, rc}] from commit messages on a ref
export function blCommits(ref, rcMap) {
  const out = git('log', ref, '--name-only', '--format=%x01%H%x02%aI%x02%s%x02%b%x03').split('\x01').filter(Boolean);
  const m = new Map();
  for (const rec of out) {
    const [head, filesRaw = ''] = rec.split('\x03'); const [sha, date, subject, body = ''] = head.split('\x02');
    let files = filesRaw.split('\n').map(x => x.trim()).filter(Boolean);
    const idRe = /\bBL-(?:[A-Z]+-)?\d+[a-z]?(?:\.\d+)?\b/g;
    // A pull-request merge commit carries the PR title in its body and no file list: credit the id with what the PR changed (first parent to merge).
    const isPrMerge = /^Merge pull request #\d+/.test(subject) && !files.length && idRe.test(body); idRe.lastIndex = 0;
    if (isPrMerge) { try { files = git('diff', '--name-only', `${sha}^1`, sha).split('\n').map(x => x.trim()).filter(Boolean); } catch { /* keep empty */ } }
    const code = files.filter(f => !/^(docs\/|\.forge\/|\.claude\/|README|CLAUDE\.md|NOTICE|MCP\.md|START-HERE)/.test(f) && !/(^|\/)test[^/]*\.|_test\.go|\.spec\.ts|testdata\//.test(f)).length;
    const tests = files.filter(f => /_test\.go|\.spec\.ts|\.test\.|(^|\/)test-[^/]*\.mjs|testdata\//.test(f)).length;
    const ids = new Set((`${subject}\n${body}`).match(idRe) ?? []);
    for (const id of ids) { if (!m.has(id)) m.set(id, []); m.get(id).push({ sha, subject, date, rc: rcMap.get(sha), code, tests, files: files.length, fileList: files.slice(0, 40), inSubject: subject.includes(id) || isPrMerge }); }
  }
  return m;
}

export function parseBacklog(path = 'docs/BACKLOG.md') {
  return parseBacklogText(readFileSync(path, 'utf8'));
}

// Same parse from text, so a reader of `git show <ref>:docs/BACKLOG.md` (the factory status page) counts items the same way.
export function parseBacklogText(text) {
  const lines = String(text).split(/\r?\n/); let sec = ''; const items = [];
  lines.forEach((l, i) => {
    if (/^#{1,4} /.test(l)) { sec = l.replace(/^#+ /, ''); return; }
    const m = l.match(/^- \[([ xX~])\] \*\*(BL-[\w.-]+)\*\*\s*(.*)$/);
    if (!m) return;
    const body = m[3];
    const tag = body.match(/^\[([^\]]*)\]/)?.[1] ?? '';
    items.push({ id: m[2], line: i + 1, section: sec, ticked: m[1] !== ' ', mark: m[1], tag, text: body,
      ownerAsk: /owner (ask|request|decision|order|rule|wish)|nachi (said|asked)|approved/i.test(body),
      targetRc: rcOf(body),
      priority: tag.match(/Must|Should|Could|Won't/)?.[0] ?? '' });
  });
  return items;
}

export function walk(dir, filter, acc = []) {
  if (!existsSync(dir)) return acc;
  for (const e of readdirSync(dir)) {
    if (e === 'node_modules' || e === '.git' || e === 'dist') continue;
    const p = join(dir, e), s = statSync(p);
    if (s.isDirectory()) walk(p, filter, acc); else if (!filter || filter(p)) acc.push(p);
  }
  return acc;
}

// BL id -> files (relative) that mention it, for a set of roots
export function mentions(roots, exts) {
  const m = new Map();
  for (const r of roots) for (const f of walk(r, p => exts.some(x => p.endsWith(x)))) {
    let t; try { t = readFileSync(f, 'utf8'); } catch { continue; }
    for (const id of new Set(t.match(/\bBL-\d+(?:\.\d+)?\b/g) ?? [])) { if (!m.has(id)) m.set(id, []); m.get(id).push(f.replace(/\\/g, '/')); }
  }
  return m;
}
