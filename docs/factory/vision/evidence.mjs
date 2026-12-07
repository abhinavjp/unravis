// Evidence counts for the factory vision (2026-12-07). Read-only, re-runnable from the repo root:
//   node docs/factory/vision/evidence.mjs > docs/factory/vision/evidence.json
// Reads: .forge/*/state.json AS ON origin/develop (git show), merged PRs since PR_SINCE with files (gh, bounded, throws if the
// window is truncated), git log, and the local ledger-auto.jsonl. Nothing is estimated; a value that cannot be read is null.
import { readFileSync, existsSync } from 'node:fs';
import { execSync } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { isProductFile } from '../../../tools/factory/check-routing.mjs';

const sh = (c) => execSync(c, { encoding: 'utf8', maxBuffer: 128 * 1024 * 1024 });
const REF = 'origin/develop';
const PR_SINCE = '2026-12-06';
const LOG_SINCE = '2026-11-20';

const stateFiles = sh(`git ls-tree -r --name-only ${REF} .forge`).split('\n').filter((f) => /^\.forge\/[^/]+\/state\.json$/.test(f));
const items = stateFiles.map((f) => JSON.parse(sh(`git show ${REF}:${f}`)));

const prs = JSON.parse(sh(`gh pr list --repo abhinavjp/unravis --state merged --limit 300 --search "merged:>=${PR_SINCE}" --json number,headRefName,mergedAt,title,files`));
if (prs.length >= 300) throw new Error('merged PR window truncated: raise --limit');

const source = (g) => {
  const n = g.note ?? '';
  if (/recorded by tools\/ci\/prepush\.sh/.test(n)) return 'tool:prepush';
  if (/recorded by tools\/factory\/sync\.mjs/.test(n)) return 'tool:sync';
  if (/backfill/i.test(n)) return 'backfill';
  return 'hand';
};
const labelRef = /^(prepush|completeness|fidelity|ci):[0-9a-f]{7,}/;
const bySource = {};
let gateTotal = 0;
const fails = { total: 0, onlyLabelEvidence: 0 };
const refs = { all: 0, labelOnly: 0 };
for (const it of items) {
  for (const st of Object.values(it.stages ?? {})) {
    for (const g of st.gates ?? []) {
      gateTotal++;
      bySource[source(g)] = (bySource[source(g)] ?? 0) + 1;
      for (const e of g.evidence ?? []) { refs.all++; if (labelRef.test(e)) refs.labelOnly++; }
      if (g.result === 'fail') {
        fails.total++;
        if ((g.evidence ?? []).every((e) => labelRef.test(e))) fails.onlyLabelEvidence++;
      }
    }
  }
}

// An item is "stuck" when it sits at implement, has no open blocker, and the latest record of each required gate is a pass.
const REQUIRED = ['packets-verified', 'prepush'];
const latest = (it, name) => {
  const all = Object.values(it.stages ?? {}).flatMap((s) => s.gates ?? []).filter((g) => g.name === name).sort((a, b) => String(a.at).localeCompare(String(b.at)));
  return all.at(-1)?.result ?? null;
};
const stageCount = {};
const stuckGatesMet = [];
const emptyLinks = [];
for (const it of items) {
  stageCount[it.stage] = (stageCount[it.stage] ?? 0) + 1;
  const l = it.links ?? {};
  if (!(l.pr || l.branch || l.thread)) emptyLinks.push(it.item);
  if (it.stage === 'implement' && !(it.blockers ?? []).some((b) => !b.resolvedAt) && REQUIRED.every((n) => latest(it, n) === 'pass')) stuckGatesMet.push(it.item);
}

const itemFor = (p) => items.find((it) => String(it.links?.pr) === String(p.number) || (it.links?.branch && it.links.branch === p.headRefName));
const createdAt = (it) => (it.history ?? []).map((h) => h.at).filter(Boolean).sort()[0] ?? null;
const dependabot = prs.filter((p) => /^dependabot\//.test(p.headRefName));
const productPrs = prs.filter((p) => !dependabot.includes(p) && (p.files ?? []).some((f) => isProductFile(f.path)));
const productWithItem = productPrs.filter((p) => itemFor(p));
const itemBeforeMerge = productWithItem.filter((p) => { const c = createdAt(itemFor(p)); return c && c < p.mergedAt; });
const mergedItems = items.filter((it) => prs.some((p) => itemFor(p) === it)).map((it) => ({ item: it.item, stage: it.stage, latestPrepush: latest(it, 'prepush'), latestPackets: latest(it, 'packets-verified') }));

// Hub jobs: can an unreviewed job be tied to a develop commit by the job id in the commit text?
const log = sh(`git log ${REF} --since=${LOG_SINCE} --format=%H%x1f%s%x1f%b%x1e`).split('\x1e').map((r) => r.trim()).filter(Boolean);
const jobIds = new Set();
for (const r of log) for (const m of r.matchAll(/hub[ -]?job[s]?\s*#?(\d{4,7})/gi)) jobIds.add(m[1]);
const autoFile = path.join(process.env.LOCALAPPDATA ?? os.homedir(), 'Unravis', 'factory', 'ledger-auto.jsonl');
const auto = existsSync(autoFile) ? readFileSync(autoFile, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : [];
const unreviewed = auto.filter((e) => e.outcome === 'unreviewed');
const jobId = (e) => (/hub:(?:remote|local):(\d+)/.exec(e.notes ?? '') ?? [])[1];
const ledgerRows = readFileSync('docs/factory/ledger.jsonl', 'utf8').split('\n').filter(Boolean).length;

const count = (cmd) => Number(sh(cmd).trim());
console.log(JSON.stringify({
  generatedAt: new Date().toISOString(), ref: REF, prSince: PR_SINCE, logSince: LOG_SINCE,
  items: { total: items.length, byStage: stageCount, atImplementWithAllGatesMetAndNoBlocker: stuckGatesMet, emptyLinks, merged: mergedItems },
  gates: { total: gateTotal, bySource, failed: fails, evidenceRefs: refs },
  mergedPrs: { total: prs.length, dependabot: dependabot.length, withWorkItem: prs.filter((p) => itemFor(p)).length, product: productPrs.length, productWithItem: productWithItem.length, productItemCreatedBeforeMerge: itemBeforeMerge.length },
  hub: { autoRows: auto.length, unreviewed: unreviewed.length, jobIdsNamedInDevelopCommits: jobIds.size, unreviewedMappableByCommitText: unreviewed.filter((e) => jobIds.has(jobId(e))).length, repoLedgerRows: ledgerRows, note: 'item field is null by construction in jobToEntry, so "linked" cannot be counted' },
  commits: { developSince: count(`git log ${REF} --since=${LOG_SINCE} --oneline | wc -l`), factoryBookkeeping: count(`git log ${REF} --since=${LOG_SINCE} --oneline --grep="^factory:" | wc -l`) },
}, null, 2));
