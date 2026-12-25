// One backlog item traced across the records that exist for it. Every value comes from a named record; a value no record holds says
// "not recorded". Nothing is inferred, and nothing here writes or moves a stage.
import fs from 'node:fs';
import path from 'node:path';
import { parseBacklogText } from '../../requirements/lib/sources.mjs';
import { listItems, readState } from '../lib/state.mjs';
import { isDone, readClosed } from '../lib/derived-done.mjs';
import { laterAnswers, remainingDecisions } from './collect.mjs';

export const NOT_RECORDED = 'not recorded';
export const STAGES = ['discover', 'prototype', 'clarify', 'spec', 'plan', 'implement', 'review', 'merge', 'release', 'verified'];
const TTL = 60_000;

// "BL-12" matches "BL-12", "bl-12-x" and "claude/bl12", never "BL-123" or "BL-12a".
export function mentionsId(text, id) {
  const tail = id.slice(3).replace(/[.]/gu, '\\.');
  return new RegExp(`(?<![A-Za-z0-9])bl-?${tail}(?![A-Za-z0-9]|\\.\\d)`, 'iu').test(String(text ?? ''));
}

const clip = (s, n = 160) => { const t = String(s ?? '').replace(/\s+/gu, ' ').trim(); return t.length > n ? `${t.slice(0, n - 1)}…` : t; };

// Only a dependency the backlog text or a round states in words.
export function statedDependencies(item) {
  const out = [];
  for (const m of item.text.matchAll(/\b(depends on|blocked by|waits on|waiting on|waiting for|requires)\s+\**(BL-[\w.-]*\w)/giu)) out.push({ ref: m[2].toUpperCase().replace(/^BL-/u, 'BL-'), source: `BACKLOG.md says "${clip(m[0], 60)}"` });
  return out;
}

export function buildTrace(id, r) {
  const item = r.items.find((i) => i.id.toLowerCase() === id.toLowerCase());
  if (!item) return null;
  const forge = r.forge.filter((s) => (s.links?.backlog ?? []).includes(item.id) || mentionsId(s.item, item.id));
  const linkedPrs = new Set(forge.map((s) => s.links?.pr).filter(Boolean));
  const prs = r.prs.filter((p) => linkedPrs.has(p.number) || mentionsId(p.headRefName, item.id) || mentionsId(p.title, item.id));
  const commits = r.commits.filter((c) => mentionsId(c.subject, item.id));
  const rounds = r.rounds.filter((o) => o.blocks.some((b) => mentionsId(b.ref, item.id)));
  const prNumbers = new Set(prs.map((p) => p.number));
  const shas = new Set(prs.flatMap((p) => [p.headRefOid, p.mergeCommit?.oid]).filter(Boolean));
  const runs = r.runs.filter((x) => prNumbers.has(x.pr) || shas.has(x.head_sha) || shas.has(x.commit_sha)).slice(-12).reverse();
  const merged = prs.filter((p) => p.state === 'MERGED').sort((a, b) => Date.parse(b.mergedAt) - Date.parse(a.mergedAt));
  const open = prs.filter((p) => p.state === 'OPEN');
  // The first release tag that holds every merged commit recorded for the item.
  const releases = merged.map((p) => r.releaseOf[p.mergeCommit?.oid]).filter(Boolean);
  const release = merged.length && releases.length === merged.length ? releases.sort((a, b) => Date.parse(a.at) - Date.parse(b.at)).at(-1) : null;
  const ticked = item.mark === 'x' || item.mark === 'X';
  const main = [...forge].sort((a, b) => (b.links?.backlog?.includes(item.id) ? 1 : 0) - (a.links?.backlog?.includes(item.id) ? 1 : 0))[0] ?? null;

  const ladder = STAGES.map((name) => {
    if (name === 'release') return { name, status: release ? 'passed' : NOT_RECORDED, evidence: release ? [`in ${release.tag}`] : [] };
    if (name === 'verified') return { name, status: ticked ? 'passed' : NOT_RECORDED, evidence: ticked ? ['ticked in BACKLOG.md (ticked only after it works on real data)'] : [] };
    const entry = main?.stages?.[name];
    if (!entry) return { name, status: NOT_RECORDED, evidence: name === 'merge' ? merged.map((p) => `PR #${p.number} merged`) : [] };
    const out = { name, status: entry.status, evidence: (entry.gates ?? []).map((g) => clip(`${g.name} ${g.result}: ${g.evidence}${g.rev ? ` @ ${String(g.rev).slice(0, 9)}` : ''}`)) };
    if (entry.status === 'skipped' || entry.status === 'not-needed') {
      const why = (main.history ?? []).filter((h) => h.stage === name && h.detail).map((h) => clip(h.detail)).at(-1) ?? (entry.gates ?? []).map((g) => g.note).filter(Boolean).at(-1);
      out.justification = why ? clip(why) : NOT_RECORDED;
    }
    return out;
  });

  const blockers = [];
  for (const s of forge) for (const b of s.blockers ?? []) if (b.resolvedAt === null) blockers.push({ text: clip(b.text), since: Date.parse(b.since), source: `work item ${s.item}` });
  const unanswered = rounds.filter((o) => !o.answered);
  for (const o of unanswered) blockers.push({ text: `Needs you: ${o.title}`, since: o.createdAt, source: `round ${o.round}` });

  const reservation = r.reservations.find((x) => (x.items ?? []).includes(item.id));
  const branch = r.branches.find((b) => mentionsId(b, item.id));
  const owner = reservation ? `${reservation.executor}, package ${reservation.package} (reservations.json)` : main?.links?.thread ? `thread ${main.links.thread} (work item ${main.item})` : branch ? `worktree on ${branch}` : NOT_RECORDED;

  const execution = ticked ? 'done' : blockers.length ? 'blocked' : open.length ? `pull request open (#${open.map((p) => p.number).join(', #')})`
    : reservation ? 'reserved' : branch ? 'claimed by a branch' : NOT_RECORDED;
  const forgeStage = main ? (isDone(main, r.closed) ? 'done' : main.stage) : null;
  const stage = ticked && release ? 'verified release' : release ? `released in ${release.tag}, not verified` : forgeStage && forgeStage !== 'done' ? forgeStage
    : ticked ? 'verified, release not recorded' : merged.length ? 'merged' : forgeStage === 'done' ? 'work item closed, not verified' : NOT_RECORDED;
  const waits = [...blockers.map((b) => b.since), ...open.map((p) => Date.parse(p.createdAt))].filter(Number.isFinite);
  const next = ticked ? 'none' : unanswered.length ? `answer round ${unanswered[0].round} (Needs you)` : main?.handoff?.next ? clip(main.handoff.next) : NOT_RECORDED;

  return {
    id: item.id, priority: item.priority || NOT_RECORDED, section: clip(item.section, 60), text: clip(item.text, 300), line: item.line,
    stage, execution, owner, next,
    needsYou: unanswered.map((o) => o.round),
    dependencies: statedDependencies(item).concat(rounds.flatMap((o) => (o.answered ? [] : [{ ref: o.round, source: 'open decision round' }]))),
    blockers, waitingSince: ticked || !waits.length ? null : Math.min(...waits),
    pipelineVersion: main ? `forge state schema ${main.schema} (${main.item})` : NOT_RECORDED,
    ladder,
    workItems: forge.map((s) => s.item),
    decisions: rounds.map((o) => ({ round: o.round, title: o.title, answered: o.answered, reason: o.blocks.filter((b) => mentionsId(b.ref, item.id)).map((b) => b.reason).join('; ') }))
      .concat(forge.flatMap((s) => (s.decisions ?? []).map((d) => ({ round: s.item, title: clip(d.question ?? d.title ?? d.text ?? d.id), answered: null, reason: '' })))),
    prototypes: r.prototypes.filter((p) => p.id === item.id).map((p) => p.file),
    prs: prs.map((p) => ({ number: p.number, title: clip(p.title, 100), state: p.state, url: p.url })),
    commits: commits.slice(0, 8).map((c) => ({ sha: c.sha, subject: clip(c.subject, 100) })),
    runs: runs.map((x) => ({ id: x.run_id, workflow: x.workflow, conclusion: x.conclusion, pr: x.pr ?? null, sha: String(x.head_sha ?? '').slice(0, 9) })),
    jobs: r.jobs.filter((j) => mentionsId(j.id, item.id)).map((j) => j.id),
    unreadable: r.unreadable,
  };
}

// Reads every source once; a source that cannot be read is named in `unreadable`, so "not recorded" is never mistaken for "none".
export async function readRecords(ctx) {
  const unreadable = [];
  const attempt = async (name, fn, empty) => { try { return await fn(); } catch { unreadable.push(name); return empty; } };
  const json = (file) => JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, ''));
  const text = await ctx.git(['show', 'origin/develop:docs/BACKLOG.md']);
  const items = parseBacklogText(text);
  const commits = await attempt('git log', async () => (await ctx.git(['log', 'origin/develop', '-i', '-E', '--grep=BL-?[0-9]', '--format=%h%x09%s'])).split('\n').filter(Boolean).map((l) => { const [sha, ...s] = l.split('\t'); return { sha, subject: s.join('\t') }; }), []);
  const prs = await attempt('pull requests (gh)', async () => JSON.parse(await ctx.gh(['pr', 'list', '--repo', ctx.repo, '--state', 'all', '--limit', '400', '--json', 'number,title,headRefName,headRefOid,state,createdAt,mergedAt,mergeCommit,url'])), []);
  const later = await attempt('decision answers', () => laterAnswers(ctx.roundsDir), []);
  const rounds = await attempt('decision rounds', () => fs.readdirSync(ctx.roundsDir).filter((n) => n.endsWith('.json') && !n.endsWith('.answers.json')).flatMap((n) => {
    let v; try { v = json(path.join(ctx.roundsDir, n)); } catch { unreadable.push(`round ${n}`); return []; }
    if (v.status === 'withdrawn' || v.status === 'superseded') return [];
    const round = n.slice(0, -5);
    return [{ round, title: clip(v.title ?? round, 100), createdAt: Date.parse(v.createdAt), answered: fs.existsSync(path.join(ctx.roundsDir, `${round}.answers.json`)) || (v.decisions?.length > 0 && remainingDecisions(v, path.join(ctx.roundsDir, n), later)?.length === 0),
      blocks: (Array.isArray(v.blocks) ? v.blocks : []).filter((b) => b && ['unravis', 'factory', 'home-stretch'].includes(b.project)).map((b) => ({ ref: String(b.ref ?? ''), reason: clip(b.reason) })) }];
  }), []);
  const forge = await attempt('work items (.forge)', () => listItems(ctx.runtimeDir).flatMap((n) => { try { return [readState(ctx.runtimeDir, n)]; } catch { unreadable.push(`work item ${n}`); return []; } }), []);
  const closed = await attempt('closed.json', () => readClosed(ctx.closedFile), { schema: 1, items: {} });
  const reservations = await attempt('reservations', async () => JSON.parse(await ctx.git(['show', 'origin/develop:docs/factory/reservations.json'])).reservations ?? [], []);
  const branches = await attempt('worktrees', async () => [...(await ctx.git(['worktree', 'list', '--porcelain'])).matchAll(/^branch refs\/heads\/(.+)$/gmu)].map((m) => m[1].trim()), []);
  const prototypes = await attempt('prototypes', async () => {
    let out = '';
    try { out = await ctx.git(['grep', '-o', '-E', 'BL-[0-9]+[a-z]?', 'origin/develop', '--', 'docs/prototypes']); } catch (e) { if (e.code !== 1) throw e; }
    return [...new Set(out.split('\n').filter(Boolean))].map((l) => { const parts = l.split(':'); return { file: parts[1], id: parts.at(-1).trim() }; });
  }, []);
  const runs = await attempt('Home Stretch runs', () => fs.readFileSync(path.join(ctx.ciStore, 'runs', 'index.jsonl'), 'utf8').split('\n').flatMap((l) => { try { return l.trim() ? [JSON.parse(l)] : []; } catch { return []; } }), []);
  const jobs = await attempt('factory jobs', () => fs.readdirSync(path.join(ctx.factoryDir, 'jobs')).map((id) => ({ id })), []);
  return { items, commits, prs, rounds, forge, closed, reservations, branches, prototypes, runs, jobs, releaseOf: {}, unreadable };
}

export function createTracer(ctx) {
  let memo = null;
  const releaseMemo = new Map();   // merge sha -> first release tag; only found ones are kept
  const records = () => {
    if (!memo || Date.now() - memo.at > TTL) {
      const promise = readRecords(ctx);
      memo = { at: Date.now(), promise };
      promise.catch(() => { memo = null; });
    }
    return memo.promise;
  };
  const releaseOf = async (sha) => {
    if (releaseMemo.has(sha)) return releaseMemo.get(sha);
    const line = (await ctx.git(['tag', '--list', 'v*', '--contains', sha, '--sort=creatordate', '--format=%(refname:short)|%(creatordate:iso-strict)'])).split('\n')[0].trim();
    if (!line) return null;
    const [tag, at] = line.split('|');
    releaseMemo.set(sha, { tag, at });
    return { tag, at };
  };
  return {
    async list() {
      const r = await records();
      return r.items.map((i) => ({ id: i.id, mark: i.mark, priority: i.priority, text: clip(i.text, 90) }));
    },
    async item(id) {
      const r = await records();
      const first = buildTrace(id, r);
      if (!first) return null;
      const found = {}; const unreadable = [...r.unreadable];
      for (const p of first.prs.filter((x) => x.state === 'MERGED')) {
        const sha = r.prs.find((x) => x.number === p.number)?.mergeCommit?.oid;
        if (!sha) continue;
        try { found[sha] = await releaseOf(sha); } catch { unreadable.push(`release tag of PR #${p.number}`); }
      }
      return buildTrace(id, { ...r, releaseOf: found, unreadable });
    },
  };
}
