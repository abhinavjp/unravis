// The owner's delivery questions for the hourly report and the dashboard (owner order, 23 Dec 2026): the next release, progress by
// priority, Blackbox coverage, and who is not moving. Read-only and without AI. Every part is read on its own; one that cannot be read
// says `unknown` and never hides the others.
import fs from 'node:fs';
import path from 'node:path';
import { parseBacklog } from '../../completeness/lib/backlog.mjs';
import { claimsDir, readClaims } from '../lib/claims.mjs';
import { TIERS, classify, isDeferred } from '../lib/priority.mjs';
import { deferralOf, parseDependencies } from '../queue.mjs';
import { rcPackets, readSlot } from '../watchdog/lib/release-stall.mjs';
import { RC_SLOT_TASK } from '../watchdog/lib/actions.mjs';

const HOUR = 3600000;
const SLOT_FRESH = 4 * HOUR; // a slot that says "running" for longer than this is not believed
const MOVED_OFTEN = 3;
const SHA = /^[0-9a-f]{40}$/u;
const NEXT_RUN = `$t=(Get-ScheduledTaskInfo -TaskName '${RC_SLOT_TASK}').NextRunTime; if($t){$t.ToUniversalTime().ToString('o')}`;
const STEP_TEXT = { snapshot: 'recording the frozen commit', gates: 'running the release checks', promote: 'merging into master',
  release: 'building and publishing', verify: 'verifying the published release' };
const short = (text, max = 160) => { const s = String(text ?? '').replace(/\s+/gu, ' ').trim(); return s.length > max ? `${s.slice(0, max - 3)}...` : s; };
const uae = (ms) => new Date(ms + 4 * HOUR).toISOString().slice(11, 16);
const attempt = async (fn) => { try { return await fn(); } catch { return null; } };
const list = (values, cap = 8) => `${values.slice(0, cap).join(', ')}${values.length > cap ? ` and ${values.length - cap} more` : ''}`;

export function nextVersion(tag) {
  const m = /^v(\d+\.\d+\.\d+-rc\.)(\d+)$/u.exec(tag ?? '');
  return m ? `${m[1]}${Number(m[2]) + 1}` : null;
}

// Hours from freeze to verified, of the releases that finished. Durations are what happened, repairs included.
export function pastDurations(packetsDir) {
  const out = [];
  let names = [];
  try { names = fs.readdirSync(packetsDir).filter((n) => /^rc-[a-z0-9-]+$/u.test(n)); } catch { return out; }
  for (const name of names) {
    try {
      const read = (file) => JSON.parse(fs.readFileSync(path.join(packetsDir, name, file), 'utf8'));
      const progress = read('progress.json');
      if (progress.supersededAt) continue; // ended without a release
      const end = Date.parse(progress.completedAt);
      const ms = end - Date.parse(read('packet.json').rcCadence.frozenAt);
      if (ms > 0) out.push({ end, ms });
    } catch { /* not a finished release */ }
  }
  return out.sort((a, b) => b.end - a.end).slice(0, 5).map((d) => d.ms);
}

// Pure: where the next release stands. nextRun (ms) is the slot's next scheduled start.
export function releaseState({ tag, slot, packets, durations, nextRun, now, notesPr = null }) {
  const version = nextVersion(tag);
  const status = slot?.status ?? null;
  const at = Date.parse(status?.at);
  const packet = packets.filter((p) => p.version === version && !p.completed && p.supersededAt === null).sort((a, b) => b.frozenAt - a.frozenAt)[0];
  const refused = packets.filter((p) => p.version === version && p.supersededAt !== null).sort((a, b) => b.frozenAt - a.frozenAt)[0];
  // A frozen release is read from its own packet: later slot runs overwrite status.json. A slot that froze or released has done its part, so with
  // no packet open for the next version its commit belongs to the release before.
  const past = status?.outcome === 'frozen' || status?.outcome === 'released';
  const sha = packet ? packet.sha : past ? null : status?.gSha;
  const out = { latest: tag, next: version, sha: SHA.test(sha) ? sha : null, frozen: Boolean(packet), blockers: [], nextAttempt: nextRun ?? null };
  if (packet) {
    out.stage = `frozen at ${uae(packet.frozenAt)}, now ${STEP_TEXT[packet.step] ?? packet.step}`;
    if (packet.stopped) out.blockers.push('the release was stopped by hand');
    if (packet.status === 'escalated') out.blockers.push(`the ${packet.step} step stopped: ${short(packet.reason)}`);
  } else if (status?.outcome === 'running' && now - at < SLOT_FRESH) out.stage = `preparing since ${uae(at)}: checks, release notes, then freeze${notesPr ? `; the notes are in pull request #${notesPr}` : ''}`;
  else if (status?.outcome === 'running') { out.stage = 'unknown'; out.blockers.push(`the last attempt has said "running" since ${uae(at)}`); }
  else if (past && refused) { out.stage = 'not started; its last freeze was refused'; out.blockers.push(`the freeze at ${uae(refused.frozenAt)} was refused; the next slot tries again`); }
  else if (past) out.stage = 'not started; the one before it is finished with the slot';
  else if (status) { out.stage = `not started; the last attempt at ${uae(at)} ended as ${status.outcome}`; out.blockers.push(short(status.reason)); }
  else out.stage = 'unknown';

  // An estimate only from finished releases, and only when nothing holds it.
  const from = packet ? packet.frozenAt : status?.outcome === 'running' && now - at < SLOT_FRESH ? now : nextRun;
  if (durations.length && Number.isFinite(from) && !(packet && out.blockers.length)) {
    const [low, high] = [Math.min(...durations), Math.max(...durations)];
    out.eta = { from: from + low, to: from + high, late: Boolean(packet) && now > from + high, firm: Boolean(packet), basis: durations.length };
  } else out.eta = null;
  return out;
}

// Pure: open, waiting, claimed, verified and released per tier. `released` is the backlog text at the latest release tag.
export function tierProgress({ text, released, claims }) {
  const items = parseBacklog(text);
  const tiers = classify(items, { text, dependsOn: parseDependencies });
  const ticked = new Set(items.filter((i) => i.ticked).map((i) => i.id));
  const shipped = released === null ? null : new Set(parseBacklog(released).filter((i) => i.ticked).map((i) => i.id));
  const held = new Map((claims ?? []).filter((c) => c.state !== 'done').map((c) => [c.id, c]));
  const tierOf = (id) => tiers.get(id)?.tier ?? null;
  const waitsFor = (i) => parseDependencies(i.body).filter((d) => d !== i.id && !ticked.has(d));
  const rows = [1, 2, 3].map((tier) => {
    const mine = items.filter((i) => tierOf(i.id) === tier);
    const done = mine.filter((i) => i.ticked);
    const open = mine.filter((i) => !i.ticked);
    const parked = open.filter((i) => isDeferred(i.body));
    const waiting = open.filter((i) => !isDeferred(i.body) && waitsFor(i).length);
    return { tier, name: TIERS[tier], total: mine.length, done: done.length, verified: done.filter((i) => i.verified).length,
      released: shipped && done.filter((i) => shipped.has(i.id)).length, open: open.length, parked: parked.length, waiting: waiting.length,
      claimed: claims === null ? null : open.filter((i) => held.has(i.id)).map((i) => i.id) };
  });
  const open = items.filter((i) => !i.ticked && !isDeferred(i.body));
  return { rows,
    urgent: open.filter((i) => tierOf(i.id) === 1 && !held.has(i.id)).map((i) => ({ id: i.id, waitsFor: waitsFor(i) })),
    lower: [...held.values()].filter((c) => tierOf(c.id) === 3 && !ticked.has(c.id)).map((c) => ({ id: c.id, reason: c.priorityReason ?? null })),
    postponed: open.map((i) => ({ id: i.id, tier: tierOf(i.id), ...deferralOf(i.body) })).filter((d) => d.moved >= MOVED_OFTEN)
      .sort((a, b) => a.tier - b.tier || b.moved - a.moved),
    sinceRelease: shipped && items.filter((i) => i.ticked && !shipped.has(i.id)).map((i) => i.id) };
}

// ref: where the backlog is read. The report runs from a checkout that follows develop; the dashboard names origin/develop itself.
export async function readDelivery({ root, factory, now, run, tag, ref = 'HEAD' }) {
  const git = (...args) => run('git', args, root);
  const slotDir = path.join(path.dirname(factory), 'rcslot');
  const packetsDir = path.join(factory, 'packets');
  const [nextRun, text, released, coverage] = await Promise.all([
    attempt(async () => { const ms = Date.parse((await run('powershell', ['-NoProfile', '-NonInteractive', '-Command', NEXT_RUN], root)).trim()); return Number.isFinite(ms) ? ms : null; }),
    attempt(() => git('show', `${ref}:docs/BACKLOG.md`)),
    attempt(() => git('show', `${tag}:docs/BACKLOG.md`)),
    attempt(async () => { const c = JSON.parse(await run(process.execPath, [path.join(root, 'tools', 'blackbox', 'coverage-status.mjs'), '--json'], root)); return Number.isFinite(c.rows) ? c : null; }),
  ]);
  // The slot's own output names the notes pull request it waits for.
  const notesPr = await attempt(() => /\/pull\/(\d+)\s*$/u.exec(fs.readFileSync(path.join(slotDir, 'last-output.txt'), 'utf8').trimEnd())?.[1] ?? null);
  const release = await attempt(() => releaseState({ notesPr, tag, slot: readSlot(slotDir), packets: rcPackets(packetsDir, path.join(factory, 'jobs')), durations: pastDurations(packetsDir), nextRun, now }));
  const claims = await attempt(() => (claimsDir(root) ? readClaims(root) : null)); // no store is unknown, not "nobody"
  const progress = text ? await attempt(() => tierProgress({ text, released, claims })) : null;
  // What the release carries: items ticked since the last tag, and merged pull requests, at the commit the slot works on.
  if (release?.latest && (release.sha || !release.frozen)) {
    const at = release.sha ?? ref;
    release.pulls = await attempt(async () => (await git('log', `${tag}..${at}`, '--merges', '--format=%s')).split('\n')
      .map((s) => /^Merge pull request #(\d+) /u.exec(s)?.[1]).filter(Boolean).map(Number));
    const then = release.sha ? await attempt(() => git('show', `${at}:docs/BACKLOG.md`)) : text;
    release.items = then && released ? await attempt(() => tierProgress({ text: then, released, claims: null }).sinceRelease) : null;
  }
  const workers = await attempt(() => {
    const w = JSON.parse(fs.readFileSync(path.join(factory, 'workers.json'), 'utf8'));
    return { at: Date.parse(w.generatedAt), ...w.counts, stopped: w.workers.filter((x) => x.status === 'escalated').map((x) => x.packet) };
  });
  const fixes = await attempt(() => JSON.parse(fs.readFileSync(path.join(root, 'tools', 'factory', 'learn', 'ci-fixes.json'), 'utf8')));
  return { release, progress, coverage, workers, fixes, idle: claims && claims.filter((c) => c.state === 'stale').map((c) => c.id) };
}

// The report's lines, as { title, lines: [[label, text]] }.
export function deliverySections(d, now) {
  const rel = [];
  const r = d.release;
  if (!r?.next) rel.push(['unknown', 'The next release could not be read.']);
  else {
    const label = r.stage === 'unknown' ? 'unknown' : 'verified';
    rel.push([label, `Next release: ${r.next}. Stage: ${r.stage}.`]);
    rel.push(r.items && r.pulls ? ['verified', `It carries ${r.pulls.length} merged pull request(s) and ${r.items.length} finished item(s) since ${r.latest}${r.items.length ? `: ${list(r.items, 12)}` : ''}.${r.frozen ? '' : ' Not frozen yet, so this can still grow.'}`]
      : ['unknown', 'What it carries could not be read.']);
    rel.push(['verified', r.blockers.length ? `Held by: ${r.blockers.join('; ')}.` : 'Nothing is recorded as holding it.']);
    rel.push(r.nextAttempt ? ['verified', `Next scheduled attempt: ${uae(r.nextAttempt)} UAE. The watchdog can start one sooner.`] : ['unknown', 'The next scheduled attempt could not be read.']);
    const e = r.eta;
    rel.push(!e ? ['unknown', `Publication time: no estimate${r.blockers.length ? ' while it is held' : ''}.`]
      : e.late ? ['stale', `Publication time: later than usual; the last ${e.basis} releases would have been out by ${uae(e.to)} UAE.`]
        : ['unknown', `Publication estimate: ${e.firm ? `${uae(e.from)} to ${uae(e.to)}` : `not before ${uae(e.from)}`} UAE, from the last ${e.basis} release(s)${e.firm ? '' : '; the commit is not frozen yet'}.`]);
  }

  const pri = [];
  const p = d.progress;
  if (!p) pri.push(['unknown', 'The backlog could not be read.']);
  else {
    for (const t of p.rows) {
      pri.push(['verified', `${t.tier}. ${t.name}: ${t.open} open`
        + ` (${t.claimed ? `${t.claimed.length} being worked on` : 'work in progress unknown'}, ${t.waiting} waiting for another item, ${t.parked} parked); ${t.done} finished, ${t.verified} of them marked verified and ${t.released ?? 'unknown'} released.`]);
    }
    if (p.rows[0].done === 0) pri.push(['verified', 'The urgent list was drawn up on 23 December from open items, so urgent work finished before then is counted under the other two.']);
    if (p.urgent.length) pri.push(['verified', `Urgent and nobody on it: ${list(p.urgent.map((u) => (u.waitsFor.length ? `${u.id} (waits for ${u.waitsFor[0]})` : u.id)), 10)}.`]);
    if (p.lower.length) pri.push(['verified', `Lower-value work still being done: ${list(p.lower.map((l) => `${l.id}${l.reason ? ` (${short(l.reason, 60)})` : ''}`), 10)}.`]);
    if (p.postponed.length) pri.push(['verified', `Postponed ${MOVED_OFTEN} times or more: ${p.postponed.length}, most urgent first: ${list(p.postponed.map((x) => `${x.id} (${x.moved} times)`), 6)}.`]);
  }
  const c = d.coverage;
  if (!c) pri.push(['unknown', 'Blackbox coverage: no reading yet.']);
  else {
    pri.push(['verified', `Blackbox coverage of ${c.rows} collections: ${c.implemented} built, ${c.released ?? 'unknown'} released${c.releasedTag ? ` in ${c.releasedTag}` : ''}, ${c.verified} verified on a real recording, ${c.blocked.length} of the built ones cannot be verified yet, ${c.missing.length} missing.`]);
    if (c.stageGaps?.length) pri.push(['verified', `Steps from recording to investigation still open: ${c.stageGaps.length}.`]);
  }

  const idle = [];
  const w = d.workers;
  const label = w && now - w.at <= HOUR / 2 ? 'verified' : w ? 'stale' : 'unknown';
  idle.push([label, w ? `Unattended workers: ${w.running} running, ${w.waiting} waiting, ${w.escalated} stopped${w.stopped.length ? ` (${list(w.stopped, 5)})` : ''}.` : 'Unattended workers could not be read.']);
  if (d.idle === null) idle.push(['unknown', 'Claims could not be read.']);
  else idle.push(['verified', d.idle.length ? `Claimed, but no commit for 3 days: ${list(d.idle, 10)}.` : 'No claimed item has been without a commit for 3 days.']);
  const { released = [], kept = [], failed } = d.abandoned ?? {};
  if (released.length) idle.push(['verified', `Reservations ended, because nobody had worked on them for 5 days and nothing would be lost: ${list(released.map((c) => c.id), 10)}. They can be taken again.`]);
  for (const c of kept.slice(0, 5)) idle.push(['verified', `${c.id} is reserved by ${c.branch}, quiet for 5 days or more, and stays reserved: ${c.why}. To free it: node tools/factory/factory.mjs claim release --bl ${c.id} --reason "<why>"`]);
  if (kept.length > 5) idle.push(['verified', `${kept.length - 5} more quiet reservations are not listed.`]);
  if (failed) idle.push(['unknown', `Quiet reservations could not be checked: ${failed}`]);
  const recent = (d.fixes ?? []).filter((f) => now - Date.parse(f.mergedAt) < 24 * HOUR);
  if (recent.length) idle.push(['verified', `Corrections merged in the last 24 hours: ${recent.map((f) => `${f.title} (#${f.pr})`).join('; ')}. Their effect is under "What keeps going wrong".`]);
  // One line for the dashboard's button; the lists open behind it.
  const eta = !r?.eta || r.eta.late ? '' : `, ${r.eta.firm ? 'about' : 'not before'} ${uae(r.eta.from)} UAE`;
  const headline = [r?.next ? `Next ${r.next.replace(/^.*(?=rc\.)/u, '')}: ${r.stage}${eta}` : 'Next release unknown',
    p ? `open: ${p.rows[0].open} urgent, ${p.rows[1].open} Blackbox, ${p.rows[2].open} other` : 'priorities unknown'].join(' · ');
  return { headline, release: rel, priorities: pri, workers: idle };
}
