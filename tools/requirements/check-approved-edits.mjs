#!/usr/bin/env node
// An approved contract or prototype is the owner's word. It may change only with the owner's message id next to the change:
// a "cmsg_..." in the added lines, or a line "Owner-Cite: cmsg_..." in the PR body. Editing the contract to match the build is the failure this stops.
//   node tools/requirements/check-approved-edits.mjs --base <ref> --head <ref> [--pr-body-file f] [--repo owner/name]
// A release range has many PRs and no one body: with --repo, EVERY first-parent commit that changed an approved file must pass this same rule
// on its own, with the body of the PR into develop that the commit merged. A commit no develop PR claims as its merge commit, or a failed lookup, stays a failure.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { git } from './lib/sources.mjs';
const APPROVED = [/^docs\/prototypes\/contracts\/(?!README).*\.md$/, /^web\/prototype\/.*PROTOTYPE\.html$/, /^web\/prototype\/(recorder-connect|scheduled-cadence|blackbox-check)\.html$/, /^docs\/prototypes\/blackbox-doctor-journey\/index\.html$/];
export function check({ base, head, body = '', diff }) {
  const cite = /\bcmsg_[A-Za-z0-9]{10,}/;
  const bodyCite = /^Owner-Cite:\s*cmsg_[A-Za-z0-9]{10,}/m.test(body);
  const files = (diff ?? git('-c', 'core.quotePath=false', 'diff', '--name-only', '--no-renames', `${base}...${head}`)).split('\n').filter(f => APPROVED.some(r => r.test(f)));
  const problems = [];
  for (const f of files) {
    if (bodyCite) continue;
    const added = diff ? '' : git('diff', '-U0', '--no-renames', `${base}...${head}`, '--', f).split('\n').filter(l => l.startsWith('+') && !l.startsWith('+++')).join('\n');
    if (!cite.test(added)) problems.push(`${f}: approved contract/prototype changed without the owner's message id (add "Owner-Cite: cmsg_..." to the PR body or cite it in the changed text)`);
  }
  return problems;
}
const problemFor = f => `${f}: approved contract/prototype changed without the owner's message id (add "Owner-Cite: cmsg_..." to the PR body or cite it in the changed text)`;
const approvedIn = (run, base, head) => run('-c', 'core.quotePath=false', 'diff', '--name-only', '--no-renames', `${base}...${head}`).split('\n').filter(f => APPROVED.some(r => r.test(f)));
function mergedBody(repo, sha) {
  return commitPulls(repo, sha).find(p => p.merged_at && p.merge_commit_sha === sha && p.base?.ref === 'develop')?.body ?? '';
}
// The release runs on the promotion's merge commit on master. Its first-parent history holds only promotions, whose PR bodies
// carry no citations, so read the develop commit it promoted (same tree) instead: that is where each change and its PR live.
function commitPulls(repo, sha) {
  for (let attempt = 1; ; attempt++) {
    try { return JSON.parse(execFileSync('gh', ['api', `repos/${repo}/commits/${sha}/pulls`], { encoding: 'utf8', windowsHide: true, timeout: 30000 })); }
    catch (e) { if (attempt === 3) throw e; Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 2000 * attempt); }
  }
}
// GitHub may link a merge commit to its pull request a little after the merge, and the release asks right after it: no claim is asked again.
export function promotedSource(repo, head, run = git, pullsOf = commitPulls, waits = [5000, 10000, 20000]) {
  const sha = run('rev-parse', head).trim();
  const ask = () => pullsOf(repo, sha).filter(p => p.merged_at && p.merge_commit_sha === sha).map(p => p.base?.ref);
  let into = ask();
  for (const ms of waits) {
    if (into.length) break;
    Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
    into = ask();
  }
  if (!into.includes('master')) {
    if (into.includes('develop')) return head;
    throw new Error('no merged pull request into master or develop claims this commit');
  }
  const [, , second] = run('rev-list', '--parents', '-n', '1', sha).trim().split(' ');
  if (!second || run('rev-parse', `${second}^{tree}`).trim() !== run('rev-parse', `${sha}^{tree}`).trim()) throw new Error('promotion merge does not match the commit it promoted');
  return second;
}
export function checkRelease({ base, head: releaseHead, repo, run = git, bodyOf = sha => mergedBody(repo, sha), sourceOf = h => promotedSource(repo, h, run) }) {
  let head = releaseHead, unknown = '';
  try { head = sourceOf(releaseHead); } catch (e) { unknown = String(e.message).split('\n')[0]; }
  // Unknown lineage: the squashed promotion diff could let one citation cover every edit, so nothing approved passes.
  if (unknown) return approvedIn(run, base, head).map(f => `${f}: could not tell what this release promotes (${unknown}); run the check again`);
  return approvedIn(run, base, head).filter(f => {
    try {
      // Not `git log ... -- f`: git drops a first-parent merge whose first parent is outside the range (the first merge after a release)
      // when its branch side did not change the file again, so a cited edit read as "no commit found" (rc.123, 31 Dec 2026).
      const commits = run('log', '--first-parent', '--format=%H', `${base}..${head}`).split('\n').filter(Boolean)
        .filter(c => run('diff', '--name-only', '--no-renames', `${c}^1`, c, '--', f).trim());
      return !commits.length || !commits.every(c => {
        const added = run('diff', '-U0', '--no-renames', `${c}^1`, c, '--', f).split('\n').some(l => l.startsWith('+') && !l.startsWith('+++') && /\bcmsg_[A-Za-z0-9]{10,}/.test(l));
        return added || /^Owner-Cite:\s*cmsg_[A-Za-z0-9]{10,}/m.test(bodyOf(c) ?? '');
      });
    } catch (e) { console.error(`${f}: could not read the merged PR that changed it (${String(e.message).split('\n')[0]})`); return true; }
  }).map(problemFor);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2); const g = k => (a.includes(k) ? a[a.indexOf(k) + 1] : undefined);
  const p = g('--repo') ? checkRelease({ base: g('--base'), head: g('--head'), repo: g('--repo') })
    : check({ base: g('--base'), head: g('--head'), body: g('--pr-body-file') ? readFileSync(g('--pr-body-file'), 'utf8') : '' });
  for (const x of p) console.error(x); process.exit(p.length ? 1 : 0);
}
