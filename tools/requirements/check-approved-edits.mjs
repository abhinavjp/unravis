#!/usr/bin/env node
// An approved contract or prototype is the owner's word. It may change only with the owner's message id next to the change:
// a "cmsg_..." in the added lines, or a line "Owner-Cite: cmsg_..." in the PR body. Editing the contract to match the build is the failure this stops.
//   node tools/requirements/check-approved-edits.mjs --base <ref> --head <ref> [--pr-body-file f]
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
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2); const g = k => (a.includes(k) ? a[a.indexOf(k) + 1] : undefined);
  const p = check({ base: g('--base'), head: g('--head'), body: g('--pr-body-file') ? readFileSync(g('--pr-body-file'), 'utf8') : '' });
  for (const x of p) console.error(x); process.exit(p.length ? 1 : 0);
}
