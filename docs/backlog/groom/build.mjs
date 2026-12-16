// Joins docs/BACKLOG.md with repository evidence into docs/backlog/groom/groomed.json. Read-only; never edits the backlog.
// Usage (repo root): node docs/backlog/groom/build.mjs --open open-prs.json [--closed closed.json]
// open-prs.json: gh pr list --state open --limit 100 --json number,title,body,headRefName,isDraft,updatedAt
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { parseBacklog } from '../../../tools/completeness/lib/backlog.mjs';

const arg = (name) => { const i = process.argv.indexOf(name); return i > 0 ? process.argv[i + 1] : ''; };
const json = (file, fallback) => (file && existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : fallback);
const git = (...args) => execFileSync('git', args, { encoding: 'utf8', maxBuffer: 256 * 1024 * 1024 });
const DIR = 'docs/backlog/groom/';
// Wide on purpose: matches are only ever looked up against ids that exist in the backlog.
const ID = /\b[A-Z]{1,8}(?:-[A-Z]{1,6})?-\d+[a-z]?\b/g;
const idsIn = (text) => new Set(String(text ?? '').match(ID) ?? []);

const backlog = readFileSync('docs/BACKLOG.md', 'utf8');
const items = parseBacklog(backlog);
const head = git('rev-parse', 'HEAD').trim();

// Commits on develop that name an id AND change something outside docs, .forge and the backlog.
const codeCommits = new Map();
for (const block of git('log', '--no-merges', '--name-only', '--format=%x01%h%x02%s %b%x02', 'HEAD').split('\x01').slice(1)) {
  const [hash, message, files = ''] = block.split('\x02');
  const product = files.split('\n').some((f) => f.trim() && !/^(docs|\.forge)\/|\.md$/.test(f.trim()));
  if (!product) continue;
  for (const id of idsIn(message)) codeCommits.set(id, [...(codeCommits.get(id) ?? []), hash]);
}

// Pull requests whose merge commit is on develop, to catch lines that cite their own PR instead of a commit naming the id.
const mergedPrs = new Set([...git('log', '--merges', '--format=%s', 'HEAD').matchAll(/Merge pull request #(\d+)/g)].map((m) => m[1]));

const claims = new Map();
const claim = (id, by) => claims.set(id, [...(claims.get(id) ?? []), by]);
const openPrs = json(arg('--open'), []);
for (const pr of openPrs) {
  // Title and branch name what a PR builds; bodies cite many ids in passing.
  for (const id of idsIn(`${pr.title} ${pr.headRefName.toUpperCase()}`)) claim(id, `PR ${pr.number}${pr.isDraft ? ' (draft)' : ''}, last ${pr.updatedAt.slice(0, 10)}`);
}

const closed = json(arg('--closed'), { items: {} }).items;
const workLinks = new Map();
for (const name of existsSync('.forge') ? readdirSync('.forge') : []) {
  const state = json(`.forge/${name}/state.json`, null);
  if (!state) continue;
  const done = state.stage === 'done' || closed[name];
  const blockers = (state.blockers ?? []).filter((b) => !b.resolved).length;
  for (const id of state.links?.backlog ?? []) {
    workLinks.set(id, [...(workLinks.get(id) ?? []), { item: name, done: Boolean(done), stage: state.stage, blockers }]);
  }
}

const groomed87 = new Map((json('docs/releases/rc87-groomed.json', [])).map((r) => [r.id, r]));
const rcScope = new Map();
for (const [rc, entry] of Object.entries(json('docs/requirements/rc-scope.json', {}))) {
  for (const it of entry?.items ?? []) rcScope.set(it.id, { rc, approvedRef: it.approvedRef ?? '', blocker: Boolean(it.blocker) });
}

const owed = idsIn(backlog.split('## Owed live checks')[1]?.split('## Planned now')[0]);

const CATEGORIES = [
  ['Desktop app', /desktop app|tauri/i],
  ['Blackbox recorder and coverage', /blackbox whole|coverage gaps|blackbox expansion|reliability program|setup scripts|what to record|recorder|OPS-R4b/i],
  ['Blackbox screens and wizard', /blackbox|BBFLOW|BBUI|BBSC|open status|check connection|status screen|unravis lite|redis saved/i],
  ['RC Agent and AI access', /rc agent|connect an ai|MCP|wish list/i],
  ['Updates, release and supply chain', /auto-updater|release manager|releases app|supply chain/i],
  ['Security and performance sweeps', /sweep|security|whole-project review|PR #2/i],
  ['CI, factory and Home Stretch', /homestretch|local pipeline|ci reliability|gate|completeness|done means|reachable|fidelity|button|ui audit|ui test|computer flows/i],
  ['Remote servers and Salt', /salt|servers|remote|bulk source/i],
  ['Investigation, sources and import', /slow call|timeline|add files|sources|other owed|stable source/i],
  ['Owner asks (requirements audit)', /requirements audit/i],
];
const BY_TEXT = [
  ['Blackbox recorder and coverage', /recorder|sampler|collector|blackbox service/i],
  ['Blackbox screens and wizard', /blackbox|wizard/i],
  ['Security and performance sweeps', /security|token|footprint/i],
  ['CI, factory and Home Stretch', /\bCI\b|flaky|e2e|gate|factory|homestretch/i],
  ['Remote servers and Salt', /salt|remote server|add-computer/i],
];
const category = (item) => (CATEGORIES.find(([, re]) => re.test(item.section))
  ?? BY_TEXT.find(([, re]) => re.test(item.body))
  ?? ['Investigation, sources and import'])[0];

const workType = (tags, text) => {
  if (/\bsecurity\b|credential|injection|secret/i.test(tags)) return 'Security';
  if (/performance|footprint|hardening/i.test(tags)) return 'Performance and hardening';
  if (/guard|\bci\b|gate|test/i.test(tags)) return 'Test and CI';
  if (/docs?\b/i.test(tags)) return 'Docs';
  if (/prototype/i.test(tags)) return 'Prototype';
  if (/\bfix|bug|logic|needs fix/i.test(tags) || /^\W*\w*\s*(fix|wrong|broken|crash)/i.test(text)) return 'Defect';
  if (/\bparity\b|CLI|MCP/i.test(tags)) return 'Parity';
  if (/\bUI\b/.test(tags)) return 'UI';
  if (/backend/i.test(tags)) return 'Backend';
  return 'Feature';
};

const overrides = json(DIR + 'judgement.json', {});
// Items a reviewer checked against the code: that beats every text heuristic.
const verified = json(DIR + 'verified.json', {});
const rows = items.filter((item) => !item.ticked && !/^\s*[-*] \[~\]/.test(item.line)).map((item) => {
  const body = item.body.replace(/^\*\*\s*/, '');
  const tags = (body.match(/^(?:\*\*)?\s*\[([^\]]*)\]/) ?? [])[1] ?? '';
  const text = body.slice(body.indexOf(']') + 1 && tags ? body.indexOf(']') + 1 : 0).trim();
  const prior = groomed87.get(item.id);
  const scope = rcScope.get(item.id);
  const judged = overrides[item.id] ?? {};

  let moscow = '';
  let basis = '';
  const inline = tags.match(/\b(Must|Should|Could|Won'?t)\b/);
  const full = { M: 'Must', S: 'Should', C: 'Could', W: "Won't" };
  if (scope) [moscow, basis] = [inline?.[1] ?? 'Must', `confirmed: owner-approved scope ${scope.rc}`];
  else if (inline) [moscow, basis] = [inline[1].replace('Wont', "Won't"), 'recorded in backlog'];
  else if (prior?.moscow) [moscow, basis] = [full[prior.moscow] ?? prior.moscow, 'earlier grooming (rc.87 pass, not owner-approved)'];
  const deferred = /\bdeferred\b/i.test(tags) && !/blackbox/i.test(item.section);
  if (moscow === "Won't" && basis.startsWith('earlier') && !deferred) [moscow, basis] = ['Could', 'new recommendation (was "not in rc.87", which is not a horizon decision)'];
  if ((judged.moscow && !basis.startsWith('confirmed') && basis !== 'recorded in backlog') || basis === 'none') {
    if (judged.moscow) [moscow, basis] = [judged.moscow, 'new recommendation'];
  }
  // Owner ruling RC87-DESKTOP-OUT, 9 Dec 2026 (docs/releases/RC87-PLAN.md): not now.
  if (category(item) === 'Desktop app' && !scope) [moscow, basis] = ["Won't", 'confirmed: owner said "not now" (RC87-DESKTOP-OUT, 9 Dec)'];

  const links = workLinks.get(item.id) ?? [];
  const commits = codeCommits.get(item.id) ?? [];
  const claimedBy = [...(claims.get(item.id) ?? []), ...links.filter((l) => !l.done).map((l) => `factory ${l.item} (${l.stage})`)];
  const builtText = /built(?:,| in| on)?[^.;]{0,60}(not (?:yet )?live|awaiting live|not live-verified)|awaiting live check|built, not|\bbuilt (?:in (?:PR|pull)|on branch)|\bdone on branch|status[^:]{0,20}: built/i.test(body);
  const cited = [...body.matchAll(/(?:built|merged|done) (?:in |as )?(?:PR ?|pull request )#(\d+)|Merged: PR #(\d+)/gi)].map((m) => m[1] ?? m[2]).filter((n) => mergedPrs.has(n));
  let status = 'Unclaimed';
  let why = '';
  if (claimedBy.length) [status, why] = ['Claimed', claimedBy.join('; ')];
  else if (deferred) [status, why] = ['Blocked', 'deferred: needs owner go'];
  else if (owed.has(item.id)) [status, why] = ['Blocked', 'owed human live check'];
  else if (builtText) [status, why] = ['Built, unverified', 'line says built, live check owed'];
  else if (cited.length) [status, why] = ['Built, unverified', `line cites merged PR ${cited.join(', ')} (check before trusting)`];
  else if (/\bpartial\b/i.test(tags)) [status, why] = ['Partial', 'tagged partial'];
  else if (commits.length) [status, why] = ['Built, unverified', `a commit on develop names it: ${commits.slice(0, 3).join(' ')} (check before trusting)`];
  else if (links.some((l) => l.done)) [status, why] = ['Partial', `work item ${links.find((l) => l.done).item} closed, line still open`];

  const seen = verified[item.id];
  if (seen && status !== 'Claimed') {
    if (seen.state === 'built') [status, why] = ['Built, unverified', `checked in code: ${seen.evidence}`];
    else if (seen.gate !== 'none') [status, why] = ['Blocked', `${seen.gate}: ${seen.evidence}`];
    else [status, why] = [seen.state === 'partly' ? 'Partial' : 'Unclaimed', `checked in code: ${seen.evidence}`];
  }

  const depends = [...new Set([...idsIn(body.match(/(?:after|needs|depends on|blocked by|with)\s+((?:BL[-\w]*\d+(?:\s*(?:,|and)\s*)?)+)/i)?.[1]), ...idsIn(prior?.depends)])].filter((d) => d !== item.id);
  const acceptance = item.fields.Path
    ? `Reached by ${item.fields.Path}; proven by ${item.fields.Test || 'a test that starts at home'}; works on live data.`
    : /\bUI\b/.test(tags) ? 'Reached by clicks from home; Playwright spec follows that path; works on live data.'
      : /CLI|MCP/.test(tags) ? 'The CLI or MCP call works on real data, with a test that makes that call.'
        : 'The stated behaviour works on the real data path, with an automated test that fails without the change.';
  const title = (judged.title || text || body).replace(/\s*\((?:source|built|done)[^)]*\)?/gi, '').split(/(?<=[.?!])\s/)[0].slice(0, 160);
  return {
    id: item.id, title, outcome: text.slice(0, 420), category: category(item), type: workType(tags, text),
    moscow: moscow || 'Ungroomed', basis: basis || 'none', status, why,
    rc: scope?.rc ?? (tags.match(/rc\.\d+/) ?? [])[0] ?? '', depends, acceptance, section: item.section.slice(0, 90), line: item.number,
    ...(judged.flag ? { flag: judged.flag } : {}),
  };
});

// Ticked lines that do not meet the reachable rule and are not grandfathered.
const baseline = idsIn(existsSync('tools/ci/backlog-reach-baseline.txt') ? readFileSync('tools/ci/backlog-reach-baseline.txt', 'utf8') : '');
const questionable = items.filter((i) => i.ticked && !baseline.has(i.id) && !i.nonShipped && !i.verified)
  .map((i) => ({ id: i.id, why: 'ticked without live-verified or demo-only-verified', line: i.number }));

// Candidate duplicates: title word overlap. A person or reviewer judges each pair; nothing is merged here.
const STOP = new Set('the a an and or of to in on for is it be not no with from that this one when its as at by so are'.split(' '));
const words = rows.map((r) => new Set(r.outcome.toLowerCase().match(/[a-z0-9]{3,}/g)?.filter((w) => !STOP.has(w)) ?? []));
const similar = [];
for (let a = 0; a < rows.length; a += 1) {
  for (let b = a + 1; b < rows.length; b += 1) {
    if (words[a].size < 8 || words[b].size < 8) continue;
    let shared = 0;
    for (const w of words[a]) if (words[b].has(w)) shared += 1;
    const score = shared / (words[a].size + words[b].size - shared);
    if (score >= 0.55 || overrides[`${rows[a].id}+${rows[b].id}`]) similar.push({ a: rows[a].id, b: rows[b].id, score: Number(score.toFixed(2)), verdict: overrides[`${rows[a].id}+${rows[b].id}`]?.verdict ?? 'candidate' });
  }
}

const counts = {};
for (const i of items) counts[i.id] = (counts[i.id] ?? 0) + 1;
const out = {
  head, total: items.length, ticked: items.filter((i) => i.ticked).length, open: rows.length,
  similar, duplicateIds: Object.keys(counts).filter((k) => counts[k] > 1), questionable,
  openPrs: openPrs.map((p) => ({ number: p.number, title: p.title, branch: p.headRefName, draft: p.isDraft, updated: p.updatedAt.slice(0, 10) })),
  items: rows,
};
writeFileSync(DIR + 'groomed.json', JSON.stringify(out, null, 0).replaceAll('},{', '},\n{') + '\n');

const tally = (key) => rows.reduce((acc, r) => ((acc[r[key]] = (acc[r[key]] ?? 0) + 1), acc), {});
console.log({ open: rows.length, moscow: tally('moscow'), status: tally('status'), basis: tally('basis'), category: tally('category'), type: tally('type'), questionable: questionable.length, similar: similar.length, dupIds: out.duplicateIds });
