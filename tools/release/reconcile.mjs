// Release reconciliation (BL-1213): what is really in the next release, read from GitHub, whoever or whatever did the work. No AI.
// Read only toward GitHub (GET and list calls; "run download" reads evidence files). Fails closed: a call that cannot be read,
// or a truncated list, exits 2 and writes nothing.
//
//   node tools/release/reconcile.mjs [--from <tag>] [--head <sha|branch>] [--release-head <sha>] [--out <dir>] [--refreeze] [--repo owner/name]
//
// --from     previous release tag (default: highest vX.Y.Z[-rc.N] tag on GitHub)
// --head     commit to freeze (default: tip of develop). Ignored while <out>/snapshot.json already froze a commit for --from:
//            later merges are then listed as carried to the next RC. --refreeze drops that freeze.
// --release-head  the promotion (or master) commit that will be tagged: its tree is judged too.
// --out      output folder for snapshot.json and report.md (default %LOCALAPPDATA%\Unravis\factory\release-reconcile)
// Evidence is judged by git tree hash only, never by commit message, branch name or run title.
import { execFile } from 'node:child_process';
import { mkdtemp, readFile, rm, mkdir, writeFile, rename } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { check as checkReliability, createGithubApi, ARTIFACT_NAME, EXPECTATIONS_PATH, DEFAULT_REPO } from './check-blackbox-reliability.mjs';

const exec = promisify(execFile);
const WEEK_MS = 7 * 24 * 60 * 60 * 1000;
const RUN_PAGES = 3;
const PROOF_LIMIT = 40;
const BL = /\bBL-?(?:[A-Z]+-)?\d+[a-z]?\b/gi;
const PR_FIELDS = 'number,title,isDraft,labels,mergeable,mergeStateStatus,reviewDecision,statusCheckRollup,author,headRefName,headRefOid,baseRefName';
const PR_LIMIT = 200;

/** The GitHub client: only reads. */
export function createClient(repo) {
  const gh = async (args) => {
    try {
      return (await exec('gh', args, { windowsHide: true, encoding: 'utf8', timeout: 120_000, maxBuffer: 64 << 20 })).stdout;
    } catch (error) {
      throw new Error(`gh ${args.slice(0, 2).join(' ')} failed: ${String(error.stderr || error.message).trim().split('\n')[0]}`);
    }
  };
  return {
    api: async (route) => JSON.parse(await gh(['api', `repos/${repo}/${route}`])),
    openPrs: async () => JSON.parse(await gh(['pr', 'list', '--repo', repo, '--state', 'open', '--limit', String(PR_LIMIT), '--json', PR_FIELDS])),
    runFile: async (runId, artifact, file) => {
      const dir = await mkdtemp(path.join(os.tmpdir(), 'reconcile-'));
      try {
        await gh(['run', 'download', String(runId), '--repo', repo, '--name', artifact, '--dir', dir]);
        return await readFile(path.join(dir, file), 'utf8');
      } finally {
        await rm(dir, { recursive: true, force: true });
      }
    },
  };
}

const short = (sha) => String(sha).slice(0, 9);
const firstLine = (text) => String(text ?? '').split('\n')[0];
const blIds = (...texts) => [...new Set(texts.flatMap((t) => String(t ?? '').match(BL) ?? [])
  .map((id) => id.toUpperCase().replace(/^BL(?=\d)/, 'BL-')))].sort();

/** Release tags, oldest first: vX.Y.Z-rc.N sorts before vX.Y.Z. */
export function sortTags(names) {
  const key = (n) => {
    const m = /^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/.exec(n);
    return m ? [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? Infinity : Number(m[4])] : null;
  };
  return names.filter(key).sort((a, b) => {
    const x = key(a); const y = key(b);
    for (let i = 0; i < 4; i++) if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1;
    return 0;
  });
}

async function pages(client, route, field) {
  const out = [];
  for (let page = 1; page <= 50; page++) {
    const body = await client.api(`${route}${route.includes('?') ? '&' : '?'}per_page=100&page=${page}`);
    const items = field ? body?.[field] : body;
    if (!Array.isArray(items)) throw new Error(`unexpected answer from ${route}`);
    out.push(...items);
    if (items.length < 100) {
      const total = field ? body.total_count ?? body.total_commits : undefined;
      if (total !== undefined && out.length !== total) throw new Error(`truncated list from ${route}: ${out.length} of ${total}`);
      return out;
    }
  }
  throw new Error(`list too long from ${route}`);
}

/** Commits reachable from `to` and not from `from` (the compare API), with their trees and parents. */
async function range(client, from, to) {
  const commits = new Map();
  let total = 0; let mergeBase = null; let status = null;
  for (let page = 1; page <= 30; page++) {
    const body = await client.api(`compare/${from}...${to}?per_page=100&page=${page}`);
    if (!Array.isArray(body?.commits) || !Number.isSafeInteger(body.total_commits)) throw new Error(`unexpected compare answer ${from}...${to}`);
    ({ total_commits: total, status } = body);
    mergeBase = body.merge_base_commit?.sha ?? mergeBase;
    for (const c of body.commits) commits.set(c.sha, c);
    if (body.commits.length < 100) break;
  }
  if (commits.size !== total) throw new Error(`truncated compare ${from}...${to}: ${commits.size} of ${total} commits`);
  return { commits, mergeBase, status };
}

function firstParentWalk(commits, head) {
  const out = [];
  for (let c = commits.get(head); c; c = commits.get(c.parents?.[0]?.sha)) out.push(c);
  return out;
}

/** Commits a merge brought in (its other parents, down to the first-parent line). */
function brought(commits, merge, line) {
  const seen = new Set(); const queue = (merge.parents ?? []).slice(1).map((p) => p.sha);
  while (queue.length) {
    const c = commits.get(queue.pop());
    if (!c || seen.has(c.sha) || line.has(c.sha)) continue;
    seen.add(c.sha);
    queue.push(...(c.parents ?? []).map((p) => p.sha));
  }
  return [...seen].map((sha) => commits.get(sha));
}

/** Merged pull requests and direct commits on a branch's first-parent line. Same test as Promote-Develop.ps1. */
async function changes(client, commits, head, base) {
  const walk = firstParentWalk(commits, head);
  const line = new Set(walk.map((c) => c.sha));
  const prs = []; const direct = [];
  for (const c of walk) {
    const linked = await client.api(`commits/${c.sha}/pulls?per_page=100`);
    const merged = linked.filter((p) => p.merged_at && p.base?.ref === base);
    const pr = merged.find((p) => p.merge_commit_sha === c.sha) ?? merged[0];
    if (!pr) { direct.push({ sha: c.sha, author: c.author?.login ?? c.commit.author?.name ?? 'unknown', subject: firstLine(c.commit.message), backlog: blIds(c.commit.message) }); continue; }
    const inner = brought(commits, c, line);
    const seen = prs.find((p) => p.number === pr.number); // a rebase merge puts several commits of one PR on the line
    const ids = blIds(pr.title, pr.head?.ref, ...inner.map((x) => firstLine(x.commit.message)), firstLine(c.commit.message));
    if (seen) { seen.backlog = [...new Set([...seen.backlog, ...ids])].sort(); continue; }
    prs.push({
      number: pr.number, title: pr.title, author: pr.user?.login ?? 'unknown', headBranch: pr.head?.ref ?? '',
      mergeCommit: c.sha, mergedAt: pr.merged_at, commits: inner.length, backlog: ids,
      mentioned: blIds(pr.body).filter((id) => !ids.includes(id)),
    });
  }
  return { walk, prs: prs.reverse(), direct: direct.reverse() };
}

async function commitChecks(client, sha) {
  const runs = await pages(client, `commits/${sha}/check-runs`, 'check_runs');
  const bad = runs.filter((r) => ['failure', 'timed_out', 'startup_failure', 'action_required'].includes(r.conclusion));
  return {
    sha, total: runs.length,
    success: runs.filter((r) => r.conclusion === 'success').length,
    failing: [...new Set(bad.map((r) => r.name))].sort(),
    cancelled: [...new Set(runs.filter((r) => r.conclusion === 'cancelled').map((r) => r.name))].sort(),
    pending: [...new Set(runs.filter((r) => r.status !== 'completed').map((r) => r.name))].sort(),
  };
}

/** Every state that applies, most blocking first. */
export function openPrState(pr) {
  const states = [];
  const checks = pr.statusCheckRollup ?? [];
  const labels = (pr.labels ?? []).map((l) => l.name);
  if (pr.isDraft) states.push('draft');
  // No label convention exists in the repo: a hold/held/do-not-merge label, or "held", "[hold]" or "do not merge" in the title.
  if (labels.some((l) => /^(hold|held|do[- ]not[- ]merge|blocked)$/i.test(l)) || /\bheld\b|\[hold\]|\bdo[- ]not[- ]merge\b/i.test(pr.title)) states.push('held');
  if (pr.mergeable === 'CONFLICTING') states.push('conflicting');
  if (checks.some((c) => /^(FAILURE|TIMED_OUT|STARTUP_FAILURE|ACTION_REQUIRED|CANCELLED|ERROR)$/.test(c.conclusion || c.state || ''))) states.push('failing');
  if (checks.some((c) => (c.status && c.status !== 'COMPLETED') || c.state === 'PENDING' || c.state === 'EXPECTED')) states.push('checks running');
  if (pr.reviewDecision === 'REVIEW_REQUIRED' || pr.reviewDecision === 'CHANGES_REQUESTED' || pr.mergeStateStatus === 'BLOCKED') states.push('waiting review');
  if (!states.length) states.push(pr.mergeable === 'MERGEABLE' ? 'ready' : 'unknown');
  return states;
}

/** Evidence for exactly this tree. Anything recorded for another tree is refused. */
async function evidence(client, repo, sha, tree, now) {
  const items = []; const refused = [];
  const since = (t) => now - Date.parse(t) <= WEEK_MS;

  const runs = [];
  for (let page = 1; page <= RUN_PAGES; page++) {
    const body = await client.api(`actions/runs?per_page=100&page=${page}`);
    if (!Array.isArray(body?.workflow_runs)) throw new Error('unexpected workflow run list');
    runs.push(...body.workflow_runs);
    if (body.workflow_runs.length < 100) break;
  }
  const sameTree = runs.filter((r) => r.head_commit?.tree_id === tree).sort((a, b) => a.id - b.id);
  const workflows = sameTree.map((r) => ({
    runId: r.id, workflow: r.name, event: r.event, headSha: r.head_sha, status: r.status, conclusion: r.conclusion, url: r.html_url,
  }));

  // Full CI: only a tree-proof that tree-green.mjs wrote (an impact-selected develop run writes none).
  const list = await client.api('actions/artifacts?name=tree-proof&per_page=100');
  if (!Array.isArray(list?.artifacts)) throw new Error('unexpected tree-proof list');
  const proofs = list.artifacts.filter((a) => !a.expired && since(a.created_at) && a.workflow_run?.id).slice(0, PROOF_LIMIT);
  let otherTrees = 0;
  for (const a of proofs) {
    let proof;
    try { proof = JSON.parse(await client.runFile(a.workflow_run.id, 'tree-proof', 'tree-proof.json')); } catch (e) { throw new Error(`could not read tree-proof of run ${a.workflow_run.id}: ${e.message}`); }
    if (proof.tree !== tree) { otherTrees++; continue; }
    const run = await client.api(`actions/runs/${a.workflow_run.id}`);
    if (run.conclusion !== 'success' || !(proof.full === true || proof.reused_from)) { refused.push(`tree-proof of run ${a.workflow_run.id}: run is not a successful full proof`); continue; }
    items.push({ gate: 'full-ci', runId: a.workflow_run.id, url: run.html_url, note: proof.full ? 'full run' : `reuses run ${proof.reused_from}` });
  }
  if (otherTrees) refused.push(`${otherTrees} tree-proof artifact(s) are for other trees`);

  const gh = createGithubApi(repo);
  const reliabilityApi = {
    ...gh, repo,
    treeOf: async (s) => (await client.api(`git/commits/${s}`)).tree.sha,
    expectations: async (s) => Buffer.from((await client.api(`contents/${EXPECTATIONS_PATH}?ref=${s}`)).content, 'base64').toString('utf8'),
    runs: async ({ status, event }) => client.api(`actions/workflows/blackbox-reliability.yml/runs?per_page=30&status=${status}&event=${event}`),
    artifacts: async (id) => client.api(`actions/runs/${id}/artifacts?name=${ARTIFACT_NAME}&per_page=100`),
    downloadResults: async (id) => client.runFile(id, ARTIFACT_NAME, 'results.json'),
    dispatch: async () => { throw new Error('reconcile never dispatches'); },
    now: () => now,
  };
  const reliability = await checkReliability(reliabilityApi, { repo, sha, ref: 'develop', noDispatch: true });
  if (reliability.exitCode === 2) throw new Error(`blackbox reliability could not be read: ${reliability.output.reason}`);
  if (reliability.output.verified) items.push({ gate: 'blackbox-reliability', runId: Number(reliability.output.runId), url: reliability.output.runUrl, note: reliability.output.reason });

  const artifacts = [];
  for (const r of sameTree) {
    for (const a of await pages(client, `actions/runs/${r.id}/artifacts`, 'artifacts')) {
      if (/^(release-assets|screenshot-baselines)$/.test(a.name)) artifacts.push({ runId: r.id, name: a.name, expired: a.expired, digest: a.digest ?? null });
    }
  }
  const attestations = [];
  for (const release of await client.api('releases?per_page=5')) {
    if ((await client.api(`commits/${release.tag_name}`)).commit.tree.sha !== tree) continue;
    for (const asset of release.assets ?? []) {
      if (!asset.digest || !/\.(zip|exe)$|update-manifest\.json$/.test(asset.name)) continue;
      // A read that fails here fails the run too; GitHub answers 200 with an empty list when there is no attestation.
      const found = await client.api(`attestations/${asset.digest}`);
      attestations.push({ tag: release.tag_name, asset: asset.name, digest: asset.digest, attested: (found.attestations ?? []).length > 0 });
    }
  }

  const has = (gate) => items.some((i) => i.gate === gate);
  const mustRun = [];
  if (!has('full-ci')) mustRun.push('full CI for this tree (no matching tree-proof)');
  if (!has('blackbox-reliability')) mustRun.push('blackbox-reliability for this tree');
  if (!artifacts.some((a) => a.name === 'release-assets' && !a.expired)) mustRun.push('release build and attestation (release.yml, on the tag)');
  return { valid: items, refused, workflows, artifacts, attestations, mustRun };
}

export async function reconcile(client, { repo = DEFAULT_REPO, from, head, releaseHead, frozen = null, now = Date.now() } = {}) {
  const tag = from ?? sortTags((await pages(client, 'git/matching-refs/tags/v')).map((r) => r.ref.replace('refs/tags/', ''))).at(-1);
  if (!tag) throw new Error('no release tag found; pass --from');
  const tip = (await client.api('git/ref/heads/develop')).object.sha;
  const keep = frozen && frozen.from === tag ? frozen.sha : null;
  const sha = keep ?? (head ? (await client.api(`commits/${head}`)).sha : tip);
  if (keep && head && (await client.api(`commits/${head}`)).sha !== keep) throw new Error(`already frozen at ${short(keep)}; pass --refreeze to freeze ${head}, or --release-head to judge its tree`);
  const tree = (await client.api(`git/commits/${sha}`)).tree.sha;
  if (keep && frozen.tree !== tree) throw new Error(`the frozen commit ${short(sha)} no longer has the frozen tree`);

  const { commits, mergeBase } = await range(client, tag, sha);
  const { walk, prs, direct } = await changes(client, commits, sha, 'develop');

  // Merges after the freeze go to the next RC.
  let carried = { prs: [], direct: [] };
  if (sha !== tip) {
    const after = await range(client, sha, tip);
    if (after.status !== 'ahead') throw new Error(`frozen commit ${short(sha)} is not on develop (compare says ${after.status}); use --refreeze`);
    const later = await changes(client, after.commits, tip, 'develop');
    carried = { prs: later.prs, direct: later.direct };
  }

  // Hotfixes that went into master since the tag and are not in the frozen commit also ship.
  const onMaster = await range(client, tag, 'master');
  const master = [];
  for (const c of firstParentWalk(onMaster.commits, [...onMaster.commits.keys()].at(-1))) {
    if (commits.has(c.sha)) continue;
    const linked = (await client.api(`commits/${c.sha}/pulls?per_page=100`)).find((p) => p.merged_at && p.base?.ref === 'master');
    if (linked && /^(develop$|promote\/)/.test(linked.head?.ref ?? '')) continue;
    master.push({ sha: c.sha, pr: linked?.number ?? null, subject: linked?.title ?? firstLine(c.commit.message) });
  }

  const checks = [];
  for (const c of walk) checks.push(await commitChecks(client, c.sha));

  const listed = await client.openPrs();
  if (!Array.isArray(listed) || listed.length >= PR_LIMIT) throw new Error('open pull request list is truncated or unreadable');
  const open = listed.map((p) => ({
    number: p.number, title: p.title, author: p.author?.login ?? 'unknown', base: p.baseRefName, headBranch: p.headRefName,
    head: p.headRefOid, states: openPrState(p), backlog: blIds(p.title, p.headRefName),
  })).sort((a, b) => a.number - b.number);

  const proof = await evidence(client, repo, sha, tree, now);

  let release = null;
  if (releaseHead) {
    const commitSha = (await client.api(`commits/${releaseHead}`)).sha;
    const releaseTree = (await client.api(`git/commits/${commitSha}`)).tree.sha;
    release = { sha: commitSha, tree: releaseTree, evidence: releaseTree === tree ? proof : await evidence(client, repo, commitSha, releaseTree, now) };
  }

  const traceability = {};
  for (const change of [...prs, ...direct]) {
    for (const id of change.backlog) (traceability[id] ??= []).push(change.number ? `#${change.number}` : short(change.sha));
  }
  return {
    schema: 1, repo, from: tag, mergeBase, frozen: { sha, tree }, developTip: tip,
    counts: { commits: commits.size, mergedPrs: prs.length, directCommits: direct.length, openPrs: open.length, carried: carried.prs.length + carried.direct.length },
    merged: prs, direct, masterOnly: master, carried, open, checks: checks.reverse(), evidence: proof, release,
    traceability: Object.fromEntries(Object.entries(traceability).sort(([a], [b]) => (a < b ? -1 : 1))),
  };
}

export function renderReport(s) {
  const clean = (t) => String(t).replace(/[\r\n|<>]+/g, ' ');
  const ids = (list) => (list.length ? ` [${list.join(', ')}]` : '');
  const pr = (p) => `- #${p.number} ${clean(p.title)} (${p.author}, ${clean(p.headBranch)}, ${short(p.mergeCommit)})${ids(p.backlog)}`;
  const commit = (c) => `- ${short(c.sha)} ${clean(c.subject)} (${c.author})${ids(c.backlog)}`;
  const section = (title, rows, none = 'None.') => [`## ${title}`, '', ...(rows.length ? rows : [none]), ''];
  const byState = {};
  for (const p of s.open) (byState[p.states[0]] ??= []).push(p.number);
  const bad = s.checks.filter((c) => c.failing.length || c.pending.length);
  return [
    `# Release reconciliation since ${s.from}`, '',
    `Frozen: ${s.frozen.sha} (tree ${s.frozen.tree}); develop tip ${short(s.developTip)}.`,
    `${s.counts.commits} commits, ${s.counts.mergedPrs} merged pull requests, ${s.counts.directCommits} direct commits, ${s.counts.openPrs} open pull requests, ${s.counts.carried} carried to the next RC.`, '',
    ...section('Release notes: merged', s.merged.map(pr)),
    ...section('Direct commits (no merged pull request)', s.direct.map(commit)),
    ...section('On master only (hotfixes)', s.masterOnly.map((m) => `- ${short(m.sha)} ${m.pr ? `#${m.pr} ` : ''}${clean(m.subject)}`)),
    ...section('Carried to the next RC (merged after the freeze)', [...s.carried.prs.map(pr), ...s.carried.direct.map(commit)]),
    ...section('Valid evidence for the frozen tree', s.evidence.valid.map((e) => `- ${e.gate}: run ${e.runId} (${clean(e.note)})`)),
    ...section('Must be built or verified', s.evidence.mustRun.map((m) => `- ${m}`), 'Nothing.'),
    ...section('Refused evidence', s.evidence.refused.map((r) => `- ${clean(r)}`)),
    ...(s.release ? section(`Release commit ${short(s.release.sha)} (tree ${short(s.release.tree)})`,
      [...s.release.evidence.valid.map((e) => `- valid: ${e.gate}, run ${e.runId}`), ...s.release.evidence.mustRun.map((m) => `- must run: ${m}`)])
      : ['The promotion commits rebuilt web files, so the released tree can differ from the frozen one: pass --release-head <promotion commit> to judge it.', '']),
    ...section('Commits with failing or running checks', bad.map((c) => `- ${short(c.sha)}: ${[c.failing.length ? `failing ${c.failing.join(', ')}` : '', c.pending.length ? `running ${c.pending.join(', ')}` : ''].filter(Boolean).join('; ')}`)),
    ...section('Open pull requests (reported only)', s.open.map((p) => `- #${p.number} ${p.states.join(', ')}: ${clean(p.title)} (${p.author}, into ${p.base})`)),
    ...section('Backlog traceability', Object.entries(s.traceability).map(([id, refs]) => `- ${id}: ${refs.join(', ')}`)),
  ].join('\n');
}

export async function main(argv, { client, env = process.env, log = console.log, now } = {}) {
  const opts = {};
  for (let i = 0; i < argv.length; i++) {
    const name = argv[i];
    if (name === '--refreeze') opts.refreeze = true;
    else if (['--from', '--head', '--release-head', '--out', '--repo'].includes(name) && argv[i + 1] && !argv[i + 1].startsWith('--')) opts[name.slice(2)] = argv[++i];
    else { log(`reconcile: bad argument ${name}`); return 2; }
  }
  const repo = opts.repo ?? DEFAULT_REPO;
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo) || [opts.from, opts.head, opts['release-head']].some((v) => v && !/^[\w./-]+$/.test(v))) { log('reconcile: invalid --repo, --from or --head'); return 2; }
  const out = path.resolve(opts.out ?? path.join(env.LOCALAPPDATA || os.tmpdir(), 'Unravis', 'factory', 'release-reconcile'));
  const file = path.join(out, 'snapshot.json');
  try {
    let frozen = null;
    if (!opts.refreeze) {
      try {
        const old = JSON.parse(await readFile(file, 'utf8'));
        frozen = { from: old.from, ...old.frozen };
      } catch (error) {
        if (error.code !== 'ENOENT') throw new Error(`cannot read the existing freeze ${file}: ${error.message}`);
      }
    }
    const snapshot = await reconcile(client ?? createClient(repo), { repo, from: opts.from, head: opts.head, releaseHead: opts['release-head'], frozen, now });
    await mkdir(out, { recursive: true });
    for (const [name, text] of [['report.md', `${renderReport(snapshot)}\n`], ['snapshot.json', `${JSON.stringify(snapshot, null, 2)}\n`]]) {
      await writeFile(path.join(out, `${name}.tmp`), text);
      await rename(path.join(out, `${name}.tmp`), path.join(out, name));
    }
    const c = snapshot.counts;
    log(`reconcile: ${snapshot.from}..${short(snapshot.frozen.sha)}: ${c.commits} commits, ${c.mergedPrs} merged PRs, ${c.directCommits} direct, ${c.openPrs} open, ${c.carried} carried; must run ${snapshot.evidence.mustRun.length}. ${out}`);
    return 0;
  } catch (error) {
    log(`reconcile: refused, nothing written: ${error.message}`);
    return 2;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exit(await main(process.argv.slice(2)));
