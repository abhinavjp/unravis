#!/usr/bin/env node
// An approved contract or prototype is the owner's word. It may change only with the owner's message id next to the change:
// a "cmsg_..." in the added lines, or a line "Owner-Cite: cmsg_..." in the PR body. Editing the contract to match the build is the failure this stops.
//   node tools/requirements/check-approved-edits.mjs --base <ref> --head <ref> [--pr-body-file f] [--repo owner/name]
// A release range has many PRs and no one body: with --repo, a file that fails over the range passes only when EVERY first-parent commit that
// changed it passes this same rule on its own, with the body of the PR that commit merged. A direct push or a failed lookup stays a failure.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { git } from './lib/sources.mjs';
const APPROVED = [/^docs\/prototypes\/contracts\/(?!README).*\.md$/, /^web\/prototype\/.*PROTOTYPE\.html$/, /^web\/prototype\/(recorder-connect|scheduled-cadence|blackbox-check)\.html$/, /^docs\/prototypes\/blackbox-doctor-journey\/index\.html$/];
export function check({ base, head, body = '', diff }) {
  const cite = /\bcmsg_[A-Za-z0-9]{10,}/;
  const bodyCite = /^Owner-Cite:\s*cmsg_[A-Za-z0-9]{10,}/m.test(body);
  const files = (diff ?? git('diff', '--name-only', '--no-renames', `${base}...${head}`)).split('\n').filter(f => APPROVED.some(r => r.test(f)));
  const problems = [];
  for (const f of files) {
    if (bodyCite) continue;
    const added = diff ? '' : git('diff', '-U0', '--no-renames', `${base}...${head}`, '--', f).split('\n').filter(l => l.startsWith('+') && !l.startsWith('+++')).join('\n');
    if (!cite.test(added)) problems.push(`${f}: approved contract/prototype changed without the owner's message id (add "Owner-Cite: cmsg_..." to the PR body or cite it in the changed text)`);
  }
  return problems;
}
const fileOf = p => p.slice(0, p.indexOf(': '));
function mergedBody(repo, sha) {
  const pulls = JSON.parse(execFileSync('gh', ['api', `repos/${repo}/commits/${sha}/pulls`], { encoding: 'utf8', windowsHide: true, timeout: 30000 }));
  return pulls.find(p => p.merged_at && p.merge_commit_sha === sha)?.body ?? '';
}
export function checkRelease({ base, head, repo, run = git, bodyOf = sha => mergedBody(repo, sha), problems }) {
  return problems.filter(problem => {
    const f = fileOf(problem);
    try {
      const commits = run('log', '--first-parent', '--format=%H', `${base}..${head}`, '--', f).split('\n').filter(Boolean);
      return !commits.length || !commits.every(c => {
        const added = run('diff', '-U0', '--no-renames', `${c}^1`, c, '--', f).split('\n').some(l => l.startsWith('+') && !l.startsWith('+++') && /\bcmsg_[A-Za-z0-9]{10,}/.test(l));
        return added || /^Owner-Cite:\s*cmsg_[A-Za-z0-9]{10,}/m.test(bodyOf(c) ?? '');
      });
    } catch (e) { console.error(`${f}: could not read the merged PR that changed it (${String(e.message).split('\n')[0]})`); return true; }
  });
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2); const g = k => (a.includes(k) ? a[a.indexOf(k) + 1] : undefined);
  let p = check({ base: g('--base'), head: g('--head'), body: g('--pr-body-file') ? readFileSync(g('--pr-body-file'), 'utf8') : '' });
  if (p.length && g('--repo')) p = checkRelease({ base: g('--base'), head: g('--head'), repo: g('--repo'), problems: p });
  for (const x of p) console.error(x); process.exit(p.length ? 1 : 0);
}
