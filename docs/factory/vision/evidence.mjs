// One-off evidence counts for the factory vision gap analysis (2026-12-07). Read-only.
// Run from the repo root: node docs/factory/vision/evidence.mjs > docs/factory/vision/evidence.json
// Sources: .forge/*/state.json (origin/develop checkout), gh pr list (merged), git log, local ledger-auto.jsonl.
// Every number below is computed from those files; nothing is estimated.
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { execSync } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';

const sh = (c) => execSync(c, { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
const SINCE = '2026-11-20';
const items = readdirSync('.forge', { withFileTypes: true })
  .filter((d) => d.isDirectory() && existsSync(`.forge/${d.name}/state.json`))
  .map((d) => JSON.parse(readFileSync(`.forge/${d.name}/state.json`, 'utf8')));

const prs = JSON.parse(sh(`gh pr list --repo abhinavjp/unravis --state merged --limit 500 --search "merged:>=${SINCE}" --json number,headRefName,mergedAt,title`));
const prByBranch = new Map(prs.map((p) => [p.headRefName, p]));
const prByNum = new Map(prs.map((p) => [String(p.number), p]));

const source = (g) => {
  const n = g.note ?? '';
  if (/recorded by tools\/ci\/prepush\.sh/.test(n)) return 'tool:prepush';
  if (/recorded by tools\/factory\/sync\.mjs/.test(n)) return 'tool:sync';
  if (/backfill/i.test(n)) return 'backfill';
  return 'hand';
};
const bySource = {};
const failNoReason = { fail: 0, failWithOnlyShaRef: 0 };
let gateTotal = 0;
const unresolvableEvidence = { refs: 0, shaOnlyRefs: 0 };
for (const it of items) {
  for (const st of Object.values(it.stages ?? {})) {
    for (const g of st.gates ?? []) {
      gateTotal++;
      const s = source(g);
      bySource[s] = (bySource[s] ?? 0) + 1;
      for (const e of g.evidence ?? []) {
        unresolvableEvidence.refs++;
        if (/^(prepush|completeness|fidelity):[0-9a-f]{7,}$/.test(e)) unresolvableEvidence.shaOnlyRefs++;
      }
      if (g.result === 'fail') {
        failNoReason.fail++;
        if ((g.evidence ?? []).every((e) => /^(prepush|completeness):[0-9a-f]{7,}$/.test(e))) failNoReason.failWithOnlyShaRef++;
      }
    }
  }
}

const unmet = (it) => {
  const req = { implement: ['packets-verified', 'prepush'] }[it.stage] ?? [];
  const have = new Set();
  for (const g of it.stages?.[it.stage]?.gates ?? []) if (g.result === 'pass') have.add(g.name); else have.delete(g.name);
  return req.filter((n) => !have.has(n));
};
const stageCount = {};
const stuckGatesMet = [];
const emptyLinks = [];
const linkedMerged = [];
let linkedNotMerged = 0;
for (const it of items) {
  stageCount[it.stage] = (stageCount[it.stage] ?? 0) + 1;
  const l = it.links ?? {};
  const hasLink = l.pr || l.branch || l.thread;
  if (!hasLink) emptyLinks.push(it.item);
  const pr = (l.pr && prByNum.get(String(l.pr))) || (l.branch && prByBranch.get(l.branch));
  if (pr) linkedMerged.push({ item: it.item, stage: it.stage, pr: pr.number });
  else if (hasLink) linkedNotMerged++;
  if (it.stage === 'implement' && unmet(it).length === 0 && !(it.blockers ?? []).some((b) => !b.resolvedAt)) stuckGatesMet.push(it.item);
}

// Merged PRs that a work item knows about (by pr number or branch).
const knownPr = new Set();
for (const it of items) {
  const l = it.links ?? {};
  if (l.pr) knownPr.add(String(l.pr));
  if (l.branch && prByBranch.has(l.branch)) knownPr.add(String(prByBranch.get(l.branch).number));
}
const dependabot = prs.filter((p) => /^dependabot\//.test(p.headRefName)).length;

// Hub jobs: can an unreviewed job be tied to a merged commit by the job id written in a commit message?
const log = sh(`git log origin/develop --since=${SINCE} --format=%H%x1f%s%x1f%b%x1e`).split('\x1e').map((r) => r.trim()).filter(Boolean);
const jobIdsInCommits = new Set();
for (const r of log) for (const m of r.matchAll(/hub[ -]?job[s]?\s*#?(\d{4,7})/gi)) jobIdsInCommits.add(m[1]);
const autoFile = path.join(process.env.LOCALAPPDATA ?? os.homedir(), 'Unravis', 'factory', 'ledger-auto.jsonl');
const auto = existsSync(autoFile) ? readFileSync(autoFile, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : [];
const repoLedger = readFileSync('docs/factory/ledger.jsonl', 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));
const unreviewed = auto.filter((e) => e.outcome === 'unreviewed');
const jobId = (e) => (/hub:(?:remote|local):(\d+)/.exec(e.notes ?? '') ?? [])[1];
const mappable = unreviewed.filter((e) => jobIdsInCommits.has(jobId(e)));

const total = Number(sh(`git log origin/develop --since=${SINCE} --oneline | wc -l`).trim());
const factoryCommits = Number(sh(`git log origin/develop --since=${SINCE} --oneline --grep="^factory:" | wc -l`).trim());

console.log(JSON.stringify({
  generatedAt: new Date().toISOString(), since: SINCE, source: 'origin/develop checkout + gh + local ledger-auto',
  items: { total: items.length, byStage: stageCount, atImplementWithAllGatesMetAndNoBlocker: stuckGatesMet, emptyLinks, linkedAndPrMerged: linkedMerged, linkedNotMergedOrUnknown: linkedNotMerged },
  gates: { total: gateTotal, bySource: bySource, failRecords: failNoReason, evidenceRefs: unresolvableEvidence },
  mergedPrs: { total: prs.length, dependabot, withWorkItem: prs.filter((p) => knownPr.has(String(p.number))).length },
  hub: { autoRows: auto.length, unreviewed: unreviewed.length, unreviewedWithItem: unreviewed.filter((e) => e.item).length, jobIdsNamedInDevelopCommits: jobIdsInCommits.size, unreviewedMappableByCommitText: mappable.length, repoLedgerRows: repoLedger.length },
  commits: { developSince: total, factoryBookkeeping: factoryCommits },
}, null, 2));
