// The prototype's views are retained for labelled previews. Real data is
// projected from the collector, including its explicit unknown and proof flags.
const LIVE = window.__LIVE__;
const displayNumber = (n) => n?.unknown ? 'unknown' : n?.text ?? 'unknown';
const sourceNote = (n) => {
  const when = n?.observedAt ? dayTime(n.observedAt) : 'unknown time';
  return `${n?.source ?? 'unknown source'}, ${when}${n?.unknown || n?.sampleSize == null ? '' : `, n = ${n.sampleSize}`}${n?.sample ? ' (sample)' : ''}`;
};
const labelled = (n) => `${esc(displayNumber(n))}${n?.sample ? ' <span class="sm">sample</span>' : ''}`;
const roundKey = (r) => `${r.item}/${r.roundId}/${r.revision}`;

// ---- desk rows: one projection of the collector's desk for the live To-do and for the prototype's own views ----
const roundRef = (r) => LIVE.details.rounds.filter((x) => !x.unknown && x.roundId === r.roundId).length > 1
  ? `${r.item}~${r.roundId}~${r.revision}` : r.roundId;
const deskKind = (r) => { try { const k = JSON.parse(r.key); return Array.isArray(k) ? k[0] : null; } catch { return null; } };
const planClaude = (item) => LIVE.details.plan.find((a) => a.item === item && a.kind === 'claude' && !a.sample);
function deskRows(F) {
  const rows = LIVE.desk.items.map((r, index) => {
    const approval = r.requestTemplate?.kind === 'approve-prototype';
    const round = r.round === undefined ? null : LIVE.details.rounds.find((x) => x.item === r.item && x.roundId === r.round &&
      x.status === 'pending' && (r.revision === undefined || x.revision === r.revision));
    // A time hint is the source's own estimate; without one the card says unknown.
    const time = Number.isSafeInteger(r.estimateMinutes) && r.estimateMinutes > 0 ? `about ${r.estimateMinutes} min` : 'unknown';
    const base = { id: `desk-${index}`, item: r.item ?? null, sample: !!r.sample, time };
    const title = r.title ?? round?.round?.title ?? r.why ?? 'Needs you';
    if (approval) return { ...base, rank: 0, kind: 'approve', type: 'item', title,
      why: r.why ?? 'This build needs your approval.', path: `approve/${encodeURIComponent(r.item)}`, btn: 'Review and approve' };
    if (round) { const id = FACTS_READY ? roundRef(round) : roundKey(round); return { ...base, rank: 1, kind: 'round', type: 'round', round: id, title,
      why: r.why ?? 'A decision round needs your answer.', path: `decisions/${encodeURIComponent(id)}`, btn: 'Answer',
      line: `Decision waiting: ${round.round.questions?.length ?? 0} question${round.round.questions?.length === 1 ? '' : 's'}` }; }
    if (deskKind(r) === 'live-test') return { ...base, rank: 2, kind: 'live', type: 'item', title, why: r.why ?? 'Your live test is waiting.',
      btn: 'Ask Claude to write the steps', act: act(`live-${r.item}`, { kind: 'ask', title, why: r.why ?? '', prompt: '' }) };
    return { ...base, rank: 3, kind: r.kind ?? 'you', type: r.item && F?.byId?.[r.item] ? 'item' : 'other', title,
      why: r.why ?? 'This item needs your attention.', btn: 'Open',
      path: r.item && F?.byId?.[r.item] ? `work/${encodeURIComponent(r.item)}` : 'work' };
  });
  rows.sort((a, b) => a.rank - b.rank || a.sample - b.sample);
  rows.forEach((r, k) => { r.startHere = k === 0; });
  return rows;
}
// The prototype's card drawn with the live wiring: a missing estimate reads
// "unknown", and the live-test Ask button posts only a real planned request.
const protoInboxCard = inboxCard, protoDeskCard = deskCard;
const wireCard = (r, html) => {
  let out = r.time === 'unknown' ? html.replace('<span class="tm"></span>', '<span class="tm">time unknown</span>') : html;
  const long = /^about (\d+) min$/u.exec(r.time ?? '');
  if (long && Number(long[1]) > 30) out = out.replace('a few minutes', `about ${long[1]} min`);
  const plan = r.kind === 'live' ? planClaude(r.item) : null;
  if (plan) out = out.replace(/data-act="[^"]*" data-fk="[^"]*"/u, `data-live-plan="${esc(plan.id)}"`);
  return out;
};
inboxCard = (r) => wireCard(r, protoInboxCard(r));
deskCard = (r, blocked) => wireCard(r, protoDeskCard(r, blocked));
function projectLive(F) {
  const raw = LIVE;
  F.sample = !!raw.sample;
  F.state = { level: raw.state.word === 'Healthy' ? 'green' : raw.state.word === 'Stuck' || raw.state.word === 'Problem' ? 'red' : 'amber',
    word: raw.state.word, sentence: raw.state.sentence, link: null };
  F.items = raw.items.map((item) => {
    const rows = item.gates.map((g) => {
      const state = g.status === 'failed' ? 'fail' : g.status === 'proven' || g.status === 'unproven' ? 'pass' : 'open';
      return { stage: g.stage, name: g.name, kind: GATE_KIND[g.name] ?? '', state,
        rec: g.status === 'unknown' && !g.at && !g.note ? null : g, rev: g.rev, revState: g.status === 'proven' ? 'current' : 'no revision',
        ev: { kind: g.status === 'proven' ? 'record' : 'none', text: g.label, href: null },
        at: g.at ?? null, sample: !!g.sample, status: g.status, label: g.label, evidence: g.evidence };
    });
    const truth = item.absorbedBy ? 'absorbed' : item.truth === 'unknown' ? 'unknown' : item.truth;
    const unmet = rows.filter((r) => r.status !== 'proven');
    const failed = rows.filter((r) => r.status === 'failed');
    const unproven = rows.filter((r) => r.status === 'unproven');
    const notRec = rows.filter((r) => r.status === 'unknown');
    const line = truth === 'verified' ? 'Verified: all required checks proven'
      : truth === 'merged-unverified' ? 'Delivered, checks not proven'
        : truth === 'failing' ? 'A check failed' : truth === 'unknown' ? 'Status unknown'
          : truth === 'absorbed' ? `Folded into ${item.absorbedBy}` : 'In progress';
    const i = { ...item, rawTitle: item.title, ktitle: cutw(item.title, 50), rows, unmet, failed, unproven, notRec,
      truth, group: truth, line, why: '', stagesView: item.stages, mergedLine: item.merged ? 'Delivered' : '',
      nextKey: failed.length ? 'failed' : 'missing', history: item.history ?? [], blockers: item.blockers ?? [] };
    const phrase = itemPhrase(i);
    return { ...i, phrase: phrase[0], tone: phrase[1], facts: {
      ...cardFacts(i, phrase[1], false), sample: !!item.sample || rows.some((r) => r.sample), owner: null,
    } };
  });
  F.byId = Object.fromEntries(F.items.map((i) => [i.item, i]));
  F.cols = Object.fromEntries(COLS.map(([id]) => [id, F.items.filter((i) => i.lane === id)]));
  F.colN = Object.fromEntries(raw.lanes.map((lane) => [lane.id, lane.count.unknown ? '?' : lane.count.values[0]]));
  F.merged = F.items.filter((i) => i.merged === true && !i.absorbedBy);
  F.verified = F.merged.filter((i) => i.truth === 'verified');
  F.mergedUnv = F.merged.filter((i) => i.truth === 'merged-unverified');
  F.failing = F.items.filter((i) => i.truth === 'failing');
  F.rounds = raw.details.rounds.filter((r) => !r.unknown && r.round).map((r) => ({
    ...r, id: roundKey(r), title: r.round.title ?? `Round ${r.roundId}`, questions: r.round.questions ?? [],
    status: typeof r.status === 'string' && r.status ? r.status : 'unknown',
    answeredAt: r.answers?.submittedAt, sample: !!r.sample,
  }));
  F.needs = deskRows(F);
  F.needsN = raw.desk.count.unknown ? '?' : raw.desk.count.values[0];
  F.board = F.items.map((item) => ({ group: item.group, type: 'item', key: item.item, item }));
  F.blocked = F.failing.map((i) => ({ item: i.item, title: i.title, why: i.line }));
  F.fig = {};
}

const prototypeInbox = inboxHome, prototypeBoard = boardHome, prototypeThree = threeNumbers;
inboxHome = (F) => {
  if (F.firstRun || F.loading || FACTS_READY && !LIVE.desk.count.unknown) return prototypeInbox(F);
  const count = LIVE.desk.count;
  const cards = deskRows(F).map(inboxCard).join('');
  return `<h2 id="h-needs">To do <span data-testid="desk-count" title="${esc(sourceNote(count))}">${labelled(count)}</span></h2>${cards ? `<ul class="cards">${cards}</ul>` : ''}${count.unknown ? '<p class="calm">Unknown: the desk could not be fully read.</p>' : !cards ? '<p class="calm">Nothing needs you.</p>' : ''}`;
};
// While the collector cannot establish a figure the prototype's own board draws it as "unknown".
const protoDeliveredLine = deliveredLine;
deliveredLine = (F) => F.sc === 'real' && FACTS_READY && !RAW_READY && (LIVE.numbers.proven.unknown || F.colN.done === 'unknown')
  ? '<p class="dline" data-testid="delivered-line">Delivered checks: unknown.</p>' : protoDeliveredLine(F);
boardHome = (F) => {
  if (RAW_READY || F.firstRun || F.loading) return prototypeBoard(F);
  if (FACTS_READY && F.sc === 'real') return prototypeBoard({ ...F, colN: Object.fromEntries(LIVE.lanes.map((lane) =>
    [lane.id, lane.count.unknown ? 'unknown' : lane.count.values[0]])) });
  // A preview state is a labelled sample: the prototype draws it as it is.
  if (FACTS_READY) return prototypeBoard(F);
  const unplaced = FACTS_READY ? [] : F.items.filter((item) => !item.lane);
  return `<div class="cols4" data-testid="board">${LIVE.lanes.map((lane) => {
    const entries = (F.cols[lane.id] ?? []).filter((item) => !item.absorbedBy);
    const proof = LIVE.numbers.proven;
    const delivered = lane.id !== 'done' ? '' : proof.unknown
      ? '<p class="dline" data-testid="delivered-line">Delivered checks: unknown.</p>'
      : proof.values[1] === 0 ? '<p class="lane-empty">Nothing delivered yet.</p>'
        : `<p class="dline" data-testid="delivered-line">${esc(proof.values[1])} delivered, ${esc(proof.values[0])} proven.${proof.sample ? ' <span class="sm">sample</span>' : ''}</p>`;
    const shown = lane.id === 'done' && !SHOWALL ? entries.slice(0, 5) : entries;
    const more = lane.id === 'done' && entries.length > 5
      ? `<div class="drows"><button type="button" class="lnk" data-showall aria-expanded="${SHOWALL}">${SHOWALL ? 'Show fewer' : `Show all ${entries.length}`}</button></div>` : '';
    return `<section class="c4 lane-${esc(lane.id)}"><div class="lh"><h3>${esc(lane.label)} <span data-testid="col-n-${esc(lane.id)}" title="${esc(sourceNote(lane.count))}">${labelled(lane.count)}</span></h3><p class="hint">${esc(lane.hint)}</p></div>${delivered}${shown.length ? `<ul class="rows">${shown.map((i) => homeItem(i, lane.id)).join('')}</ul>${more}` : lane.id === 'done' && !lane.count.unknown ? '' : `<p class="lane-empty">${lane.count.unknown ? 'Unknown' : 'Nothing here'}</p>`}</section>`;
  }).join('')}${unplaced.length ? `<section class="c4"><h3>Unknown lane</h3><ul class="rows">${unplaced.map((i) => homeItem(i, '')).join('')}</ul></section>` : ''}</div>`;
};
threeNumbers = (F) => {
  if (RAW_READY || F.firstRun || F.loading) return prototypeThree(F);
  if (FACTS_READY && F.sc === 'real') {
    const unknown = (html, id) => html.replace(new RegExp(`(data-testid="three-${id}"[\\s\\S]*?)<span class="big">[\\s\\S]*?</span><span class="sub">`, 'u'),
      '$1<span class="big">unknown</span><span class="sub">');
    let html = prototypeThree(F);
    if (LIVE.numbers.proven.unknown) html = unknown(html, 'verified');
    if (LIVE.numbers.speed.unknown) html = unknown(html, 'speed');
    if (LIVE.numbers.handsOff.unknown) html = unknown(html, 'hands');
    return html;
  }
  if (FACTS_READY) return prototypeThree(F);
  const cell = (id, path, name, n, detail) => `<li><a href="${H(path)}" data-testid="three-${id}" title="${esc(sourceNote(n))}"><span class="lab">${name}</span><span class="big">${labelled(n)}</span><span class="sub">${esc(detail)} ${esc(sourceNote(n))}</span></a></li>`;
  if (F.sc === 'source') return `<ul class="three" aria-label="Three numbers">${cell('verified', 'evidence', 'Proven', LIVE.numbers.proven, 'Delivered items proven.')}<li><a href="${H('efficiency')}" data-testid="three-speed"><span class="lab">Speed</span><span class="big">unknown</span><span class="sub">GitHub could not be read (sample).</span></a></li>${cell('hands', 'health', 'Hands-off', LIVE.numbers.handsOff, 'Share of moves made by the factory.')}</ul>`;
  if (F.sc !== 'real' && (F.sc === 'healthy' || !LIVE.numbers.speed.unknown)) {
    const speed = LIVE.numbers.speed.unknown ? [240, 720] : LIVE.numbers.speed.values;
    const copy = { ...F, three: { ...F.three, speed: { st: 'ok', pr: speed[0], ci: speed[1], over: false } },
      speedSample: LIVE.numbers.speed.unknown };
    return prototypeThree(copy);
  }
  return `<ul class="three" aria-label="Three numbers">${cell('verified', 'evidence', 'Proven', LIVE.numbers.proven, 'Delivered items proven.')}${cell('speed', 'efficiency', 'Speed', LIVE.numbers.speed, 'Check and full CI.')}${cell('hands', 'health', 'Hands-off', LIVE.numbers.handsOff, 'Share of moves made by the factory.')}</ul>`;
};

// Views with no corresponding source in the snapshot must not display the
// prototype's historical counts or its invented conductor plan.
function liveItemPane(F, id) {
  const i = F.byId[id];
  if (!i) return '<p class="empty">Select a work item on the left to see its story.</p>';
  const rows = i.rows.map((r) => `<li class="gate"><span class="gn"><b>${esc(STAGE_NAME[r.stage] ?? r.stage)}:</b> ${esc(gateText(r.name))}</span><span class="gr">${esc(r.label)}</span>${r.rec?.note ? `<span class="gm">${esc(r.rec.note)}</span>` : ''}${r.at ? `<span class="gm">${esc(dayTime(r.at))}</span>` : ''}${r.rev ? `<span class="gm">Revision: ${esc(r.rev)}</span>` : ''}${r.evidence?.length ? `<span class="gm">Evidence: ${esc(r.evidence.join(', '))}</span>` : ''}${r.sample ? ' <span class="sm">sample</span>' : ''}</li>`).join('');
  const notes = i.blockers.map((b) => `<p><b>Waiting since ${b.since && Number.isFinite(Date.parse(b.since)) ? esc(day(b.since)) : 'unknown'}:</b> ${esc(b.text)}</p>`).join('');
  return `<h2 id="pane-h" tabindex="-1">${esc(i.title)}</h2><p class="slug">${esc(i.item)}</p><p data-testid="pane-line">${esc(i.line)}${i.sample ? ' (sample)' : ''}</p>${notes}<h3>Checks</h3><ul class="gates">${rows || '<li class="small">No checks apply yet.</li>'}</ul><div class="foot">${planButtons(i.item)}</div>`;
}
const prototypePane = itemPane;
itemPane = (F, id) => FACTS_READY
  ? prototypePane(F, id).replace(/<button\b[^>]*\bdata-act="[^"]*"[^>]*>[\s\S]*?<\/button>/g, '') + planButtons(id)
  : liveItemPane(F, id);
function liveWork(F, route) {
  const sel = route.id ?? F.items[0]?.item;
  const shown = F.items.filter((i) => FILTER === 'all' || FILTER === 'blocked' && i.truth === 'failing' ||
    FILTER === 'needs' && i.blockers.length || FILTER === 'merged' && i.truth === 'merged-unverified' ||
    FILTER === 'progress' && i.truth === 'in-progress');
  return `<h1 id="h1" tabindex="-1">Work</h1>${lead('Every item the factory tracks, with its story. Pick one on the left to read it; nothing here runs anything.')}<div class="split"><section class="list" aria-label="Work board"><div class="chips" role="group" aria-label="Filter the work board">${FILTERS.map(([key, label]) => `<button type="button" class="fchip" data-filter="${key}" aria-pressed="${FILTER === key}">${label}</button>`).join('')}</div><div class="boardwide" data-testid="board">${shown.map((i) => `<a class="irow" href="${H('work/' + encodeURIComponent(i.item))}"><span class="rt"><span class="t">${esc(i.ktitle)}${i.sample ? ' ' + chip('sample', 'amber') : ''}</span><span class="ln">${esc(i.line)}${i.lane ? '' : ' · Unknown lane'}</span></span></a>`).join('') || '<p class="empty">Work items: unknown or none observed.</p>'}</div></section><aside class="pane" aria-label="Work item detail" data-testid="pane">${liveItemPane(F, sel)}</aside></div>`;
}
function liveDecisions(F, route) {
  const rounds = LIVE.details.rounds.filter((r) => !r.unknown && r.round && r.status).map((r) => ({
    ...r, id: roundKey(r), title: r.round.title ?? `Round ${r.roundId}`, questions: r.round.questions ?? [],
  }));
  const selected = rounds.find((r) => r.id === route.id) ?? rounds[0];
  const entries = rounds.map((r) => `<tr><th><a href="${H('decisions/' + esc(r.id))}">${esc(r.roundId ?? r.id)}</a></th><td>${esc(r.item)}</td><td>${esc(r.status[0].toUpperCase() + r.status.slice(1))}${r.sample ? ' (sample)' : ''}</td></tr>`).join('');
  const detail = !selected ? '<p class="empty">No rounds observed.</p>'
    : selected.sample && selected.status === 'pending' ? roundPane(F, selected.id)
      : `<h2 id="pane-h">${esc(selected.title)}</h2><p>${esc(selected.status[0].toUpperCase() + selected.status.slice(1))}</p><ol>${selected.questions.map((q) => `<li>${esc(q.title ?? q.id)}${Array.isArray(q.choices) && q.choices.length ? `<ul>${q.choices.map((choice) => `<li>${esc(choice.label ?? choice.id)}</li>`).join('')}</ul>` : ''}</li>`).join('')}</ol>${answerDetails(selected)}${selected.status === 'pending' ? `<button type="button" class="btn ask" data-live-answer="${esc(selected.id)}" ${actionDisabled('answer', { item: selected.item, round: selected.roundId }) ? 'disabled' : ''}>Answer</button>` : ''}`;
  return `<h1 id="h1">Decisions</h1>${lead('Your answers and approvals live here.')}<div class="split"><section class="list"><table class="tbl"><thead><tr><th>Round</th><th>Item</th><th>Status</th></tr></thead><tbody>${entries}</tbody></table></section><aside class="pane" data-testid="pane">${detail}</aside></div>`;
}
function liveEvidence(F) {
  const matches = (r) => r.rec && (EFILTER === 'all' || EFILTER === 'fail' && r.status === 'failed' ||
    EFILTER === 'unproven' && r.status === 'unproven' || EFILTER === 'noev' && !r.evidence?.length);
  const items = F.items.map((i) => ({ ...i, rows: i.rows.filter(matches) })).filter((i) => i.rows.length);
  return `<h1 id="h1">Evidence</h1>${lead('Every check the factory recorded, and whether it can be proven.')}<div class="chips" role="group" aria-label="Filter checks">${EF.map(([key, label]) => `<button type="button" class="fchip" data-efilter="${key}" aria-pressed="${EFILTER === key}">${label}</button>`).join('')}</div><p>Other failures may be unknown.</p><ul class="egroups">${items.map((i) => `<li><details class="eitem" data-testid="evidence-item"><summary>${esc(i.title)}${i.sample ? ' (sample)' : ''}</summary>${liveItemPane({ ...F, byId: { ...F.byId, [i.item]: i } }, i.item)}</details></li>`).join('')}</ul>`;
}
function liveHealth(F) {
  const u = LIVE.details.hubLoad;
  const downPreview = ['hub', 'several'].includes(F.sc);
  const bar = (name, n) => `<li><span>${name}</span><b>${n.unknown || downPreview ? 'unknown' : esc(n.text) + '%'}</b></li>`;
  const hubs = Object.values(LIVE.facts?.hubs ?? {});
  const known = !downPreview && !F.firstRun && hubs.length > 0 && hubs.every((h) =>
    h?.reachable === true && (h.truncated === undefined || h.truncated === false) && Array.isArray(h.runningNow));
  const running = known ? `${hubs.reduce((n, h) => n + h.runningNow.length, 0)} running` : 'unknown';
  const source = LIVE.sources?.hub;
  const hubSources = source?.unknown ? [source] : Object.values(source ?? {});
  const hubDown = hubSources.some((s) => s?.unknown && /unreachable|network|timeout/i.test(s.reason ?? ''));
  const passAt = LIVE.sources?.conductor?.observedAt;
  const age = Date.parse(LIVE.capturedAt) - Date.parse(passAt);
  const liveness = LIVE.sources?.conductor?.liveness;
  const stale = liveness ? liveness.state === 'stale' : Number.isFinite(age) && age > 2 * 60 * 60 * 1000;
  const problems = [
    F.sc === 'hub' ? '<p>The hub does not answer (sample).</p>' : hubDown ? '<p>The hub is unreachable. Check the hub machine, then reload this page.</p>' : '',
    stale ? '<p>The automatic mover (conductor) is stale. Check its scheduled task and log.</p>' : '',
    ...LIVE.details.health.map((h) => `<p>${esc(h.title ?? h.reason ?? h.why ?? JSON.stringify(h))}${h.sample ? ' (sample)' : ''}</p>`),
  ].join('');
  return `<h1 id="h1">Health</h1>${lead('Is anything stuck or unreadable?')}<section><h2 class="sub">Problems now</h2>${problems || '<p>See the state line for current observations.</p>'}</section><section data-testid="hub-load"><h2 class="sub">Hub lane load (proxy)</h2><p>${esc(u.label)}</p><ul class="bars">${bar('Last 5 hours', u.fiveHour)}${bar('Last 7 days', u.sevenDay)}</ul></section><section><h2 class="sub">Automatic mover (conductor) and autonomy</h2><ul>${LIVE.details.plan.map((a) => `<li>${esc(a.kind)}: ${esc(a.why ?? a.id ?? 'unknown')}${a.sample ? ' (sample)' : ''} ${planButton(a)}</li>`).join('') || '<li>No plan rows observed.</li>'}</ul></section><section><h2 class="sub">If it stops</h2><p>The watchdog can restart housekeeping and start the local hub. Who restarts the automatic mover is not recorded. Check its scheduled task and log, then reload; ask Claude to investigate if needed.</p></section><section><h2 id="h-n">Running now</h2><p>Hub: ${running}.</p></section>`;
}
function liveEfficiency(F) {
  const timing = (kind, name, target, sample) => {
    const m = F.firstRun || LIVE.numbers.speed.unknown ? null : LIVE.details.timing[kind];
    const n = m?.n;
    const p90 = sample ?? m?.p90;
    return `<p>${name}: <b>${p90 == null ? 'not measured yet' : esc(mins(p90))}</b>${p90 == null ? '' : ` slowest 1 in 10${sample != null ? ' (sample)' : ''}, n = ${esc(n ?? 'unknown')} runs`}. Target ${target} min${p90 == null ? '' : `, ${p90 <= target * 60 ? 'within target' : 'over target'}`}.</p>`;
  };
  return `<h1 id="h1">Efficiency</h1>${lead('How fast the checks are and how much the factory does by itself.')}<section><h2 id="h-sp" class="sub">Speed</h2>${F.sc === 'source' ? '<p>GitHub could not be read.</p>' : ''}${timing('pr', 'Pull request check', 5, F.sc === 'healthy' && LIVE.numbers.speed.unknown ? 240 : null)}${timing('ci', 'Full CI', 15, F.sc === 'healthy' && LIVE.numbers.speed.unknown ? 720 : null)}<p class="small">${esc(sourceNote(LIVE.numbers.speed))}</p></section><section><h2 class="sub">Human touches and AI operations avoided</h2><p>not measured yet</p></section><section><h2 class="sub">Hands-off</h2><p>${labelled(LIVE.numbers.handsOff)}. ${esc(sourceNote(LIVE.numbers.handsOff))}</p></section>`;
}
function answerDetails(round) {
  return (round?.answers?.answers ?? []).map((a) => `<p>${Object.entries(a.out ?? {}).map(([k, v]) => `${esc(k)}: ${esc(typeof v === 'string' ? v : JSON.stringify(v))}`).join(', ')}${a.note ? ` ${esc(a.note)}` : ''}</p>`).join('');
}
function liveApprove(F, route) {
  const r = F.rounds.find((round) => round.item === route.id && round.status === 'answered');
  const a = LIVE.details.plan.find((entry) => entry.item === route.id && entry.requestTemplate?.kind === 'approve-prototype' && !entry.sample);
  const checks = LIVE.items.find((item) => item.item === route.id)?.gates.filter((g) =>
    ['goldfish-review', 'fidelity-gate'].includes(g.name)) ?? [];
  const t = a?.requestTemplate;
  const evidenceLink = (ref, rev, gate, index) => {
    if (!a || !/^[A-Za-z0-9_-]{1,128}$/.test(a.id) || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(rev ?? '') || typeof ref !== 'string' ||
        !/^[A-Za-z0-9_./-]+$/.test(ref) || ref.split('/').some((part) => !part || part === '.' || part === '..')) return esc(ref);
    const href = `/api/approval-evidence?id=${encodeURIComponent(a.id)}&revision=${encodeURIComponent(window.__BOARD_REVISION__)}&gate=${encodeURIComponent(gate)}&index=${index}`;
    return `<a class="xl" href="${esc(href)}" target="_blank" rel="noopener">${esc(ref)}</a>`;
  };
  const review = checks.length ? `<ul class="plain">${checks.map((g) => `<li>${esc(g.name)}: ${esc(g.label)}${g.rev ? `, revision <code>${esc(g.rev)}</code>` : ''}${g.rev !== t?.commit ? '. Not matched to this build.' : ''}${g.evidence?.length ? `. Evidence: ${g.evidence.map((ref, index) => evidenceLink(ref, g.rev, g.name, index)).join(', ')}` : '. No evidence recorded.'}</li>`).join('')}</ul>` : '<p>Review evidence was not observed for this build.</p>';
  const buildLink = a && /^[A-Za-z0-9_-]{1,128}$/.test(a.id) && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(t.commit ?? '') &&
    /^docs\/prototypes\/[A-Za-z0-9_./-]+\.html$/.test(t.path ?? '') && !t.path.split('/').some((part) => !part || part === '.' || part === '..');
  return `<h1 id="h1">Approval</h1>${a ? `<section><h2 class="sub">The exact revision</h2><dl class="rev"><div><dt>Prototype file</dt><dd><code>${esc(t.path ?? 'unknown')}</code></dd></div><div><dt>Commit</dt><dd><code>${esc(t.commit ?? 'unknown')}</code></dd></div><div><dt>Build hash (SHA-256)</dt><dd><code data-testid="build-hash">${esc(t.build)}</code></dd></div></dl>${buildLink ? `<p><a class="btn" href="/api/approval-build?id=${encodeURIComponent(a.id)}&amp;revision=${encodeURIComponent(window.__BOARD_REVISION__)}" target="_blank" rel="noopener">Open this exact build</a></p>` : ''}</section>` : '<p>The build revision is unknown.</p>'}<section><h2 class="sub">Review evidence</h2>${review}</section><section><h2>What approving records</h2>${a ? `<p>Records your approval for this exact build. Nothing else starts by itself.</p><label for="live-confirm">Type the first 8 characters of the build hash</label><input id="live-confirm" maxlength="8" autocomplete="off"><div class="foot"><button type="button" class="btn ask" data-live-approve="${esc(a.id)}" ${actionDisabled('approve', { actionId: a.id }) ? 'disabled' : ''}>Approve</button></div>` : ''}${r ? answerDetails(r) : '<p>an answer to this round was not observed</p>'}</section>`;
}
function liveJobs(F) {
  const ledger = F.firstRun ? { entries: 0, recent: [] } : LIVE.facts?.ledger;
  const jobs = Array.isArray(ledger?.recent) ? ledger.recent.filter((j) => j && typeof j === 'object') : [];
  const shown = jobs.filter((j) => jobMatch(j, JFILTER));
  const count = Number.isSafeInteger(ledger?.entries) ? String(ledger.entries) : 'unknown';
  return `<h1 id="h1">Jobs</h1>${lead('Small tasks done by helper workers, and what the ledger recorded.')}<div class="chips" role="group" aria-label="Filter jobs">${JF.map(([key, label]) => `<button type="button" class="fchip" data-jfilter="${key}" aria-pressed="${JFILTER === key}">${label}</button>`).join('')}</div><p>Jobs in the ledger: ${count}${F.firstRun ? ' (sample)' : ''}.</p>${shown.length ? `<div class="tscroll"><table class="tbl jobs"><thead><tr><th>Job</th><th>Result</th><th>Work item</th><th>What was recorded</th></tr></thead><tbody>${shown.map((j) => `<tr><th>${esc(j.id ?? 'unknown')}</th><td>${esc(j.outcome ?? 'unknown')}</td><td>${typeof j.item === 'string' && j.item ? `<a href="${H('work/' + encodeURIComponent(j.item))}">${esc(j.item)}</a>` : 'Not linked; the ledger has no work item.'}</td><td>${j.summary ? esc(j.summary) : j.notes ? `Notes: ${esc(j.notes)}` : 'No result summary recorded.'}${j.task ? `<span class="small">Task: ${esc(j.task)}</span>` : ''}</td></tr>`).join('')}</tbody></table></div>` : `<p>${count === 'unknown' ? 'The ledger could not be read.' : 'No matching jobs observed.'}</p>`}`;
}
function liveActivity(F) {
  const entries = AFILTER === 'you' ? [] : F.items.flatMap((i) => i.history.map((h) => ({ item: i.item, ...h })));
  const requests = [...actionEvents.values()].reverse().map((r) => `<li class="req"><p><b>${esc(r.title)}</b> ${chip(r.status)}</p><p class="small">${esc(r.message)}</p></li>`).join('');
  return `<h1 id="h1">Activity</h1><div class="chips" role="group" aria-label="Filter activity">${AF.map(([key, label]) => `<button type="button" class="fchip" data-afilter="${key}" aria-pressed="${AFILTER === key}">${label}</button>`).join('')}</div><div class="split"><section class="list"><p>Other activity may be unknown.</p>${entries.length ? `<ul style="overflow-wrap:anywhere">${entries.map((h) => `<li>${esc(h.item)}: ${esc(h.event ?? 'unknown')} ${esc(h.detail ?? '')}</li>`).join('')}</ul>` : '<p>No matching activity observed.</p>'}</section><aside class="pane" aria-label="Your requests"><h2 id="pane-h">Your requests</h2><p class="small">Last responses in this tab. Reloading does not show later request status.</p>${requests ? `<ul class="reqs">${requests}</ul>` : '<p>No requests in this tab.</p>'}</aside></div>`;
}
// ---- complete raw capture: the prototype's own views, fed by the collector's rounds and desk ----
function liveRound(r) {
  const answerOf = (q) => r.answers?.answers?.find((a) => (a.questionId ?? a.id) === q.id);
  const questions = (r.round.questions ?? []).map((q) => {
    const a = r.status === 'answered' ? answerOf(q) : null;
    if (!a) return { ...q, choices: q.choices ?? [] };
    const out = a.out && typeof a.out === 'object' ? (q.id in a.out ? a.out[q.id] : Object.values(a.out)[0]) : a.out;
    const id = typeof out === 'string' ? out : null;
    const chosen = (id && (q.choices ?? []).find((c) => c.id === id)) ||
      (id || a.status === 'custom' ? { id: id ?? 'custom', label: id ?? JSON.stringify(out) } : undefined);
    return { ...q, choices: q.choices ?? [], chosen, note: a.note ?? '' };
  });
  return { id: roundRef(r), item: r.item, roundId: r.roundId, revision: r.revision, live: true, title: r.round.title ?? `Round ${r.roundId}`,
    status: r.status === 'answered' ? 'answered' : r.status === 'superseded' ? 'superseded' : 'pending', sample: !!r.sample, kind: 'round',
    minutes: r.round.estimateMinutes ?? null, answeredAt: r.answers?.submittedAt, answered: r.answers ? { at: r.answers.submittedAt } : undefined,
    file: r.status === 'answered' ? `.forge/${r.item}/decisions/${r.roundId}.answers.json` : undefined, questions, source: r };
}
function adaptRaw(F) {
  F.rounds = LIVE.details.rounds.filter((r) => !r.unknown && r.round && ['pending', 'answered', 'superseded'].includes(r.status)).map(liveRound);
  F.pendingRounds = F.rounds.filter((r) => r.status === 'pending');
  F.needs = deskRows(F);
  F.needsN = F.needs.length;
  F.decPending = F.needs.filter((r) => r.kind === 'approve' || r.kind === 'round' || r.kind === 'answer').length;
  F.liveN = F.needs.filter((r) => r.kind === 'live').length;
  F.beginN = 0;
  F.needsSplit = [F.decPending ? plural(F.decPending, 'decision', 'decisions') : '', F.liveN ? plural(F.liveN, 'live test', 'live tests') : ''].filter(Boolean).join(', ');
  const desk = F.plan.find((r) => r.key === 'desk');
  if (desk) { desk.text = `Put ${plural(F.needsN, 'thing', 'things')} in Needs you`; desk.n = F.needsN; }
  F.fig.needs = F.needsN; F.fig.decisions = F.decPending;
  F.level2 = F.blockedN ? 'degraded' : F.needsN || F.notProvenN ? 'attention' : 'healthy';
  F.board = [...F.needs.map((r) => ({ group: 'waiting-you', type: r.type, key: r.id, row: r, item: r.item ? F.byId[r.item] : null })),
    ...F.board.filter((e) => e.group !== 'waiting-you')];
  F.boardItems = F.board.filter((r) => r.type === 'item' && r.item);
  F.touches = actionEvents.size;
  if (RAW_READY) F.state = homeState(F);
}
const protoRoundPane = roundPane;
roundPane = (F, id) => {
  const r = F.rounds.find((x) => x.id === id);
  if (!r?.live || r.status === 'answered') return protoRoundPane(F, id);
  const word = r.status[0].toUpperCase() + r.status.slice(1);
  return `<h2 id="pane-h" tabindex="-1">${esc(r.title)}</h2><p class="slug">${esc(r.id)} . item ${esc(r.item)}</p><p class="tline">${esc(word)}</p><ol class="qa">${r.questions.map((q) => `<li><b>${esc(q.title ?? q.id)}</b>${q.choices.length ? `<ul>${q.choices.map((c) => `<li>${esc(c.label ?? c.id)}${c.recommended ? ' (recommended)' : ''}</li>`).join('')}</ul>` : ''}</li>`).join('')}</ol>${r.status === 'pending' ? `<div class="foot"><button type="button" class="btn ask" data-live-answer="${esc(roundKey(r.source))}" ${actionDisabled('answer', { item: r.item, round: r.roundId }) ? 'disabled' : ''}>Answer</button></div>` : ''}`;
};
// What the prototype's table cannot say: a superseded round is not pending.
const rawDecisions = (F, route) => {
  const html = prototypeDecisions(F, route);
  return F.rounds.filter((r) => r.live && r.status === 'superseded').reduce((out, r) => out.replace(
    new RegExp(`(<th scope="row"><a href="[^"]*decisions/${r.id.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}"[\\s\\S]*?<span class="chip )amber">Pending</span>`, 'u'), '$1">Superseded</span>'), html);
};
const approvalAction = (id) => LIVE.details.plan.find((entry) => entry.item === id && entry.requestTemplate?.kind === 'approve-prototype' && !entry.sample);
const rawApprove = (F, route) => {
  let html = prototypeApprove(F, route);
  const a = approvalAction(route.id);
  if (!a) return html;
  const t = a.requestTemplate;
  const safeId = /^[A-Za-z0-9_-]{1,128}$/.test(a.id), sha = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/;
  if (safeId && sha.test(t.commit ?? '') && /^docs\/prototypes\/[A-Za-z0-9_./-]+\.html$/.test(t.path ?? '') && !t.path.split('/').some((part) => !part || part === '.' || part === '..')) {
    html = html.replace(/(<dt>Open this exact build<\/dt><dd><a class="btn" href=")[^"]*"/u,
      `$1/api/approval-build?id=${encodeURIComponent(a.id)}&amp;revision=${encodeURIComponent(window.__BOARD_REVISION__)}"`);
  }
  const hash8 = String(t.build ?? '').slice(0, 8);
  const confirm = `<div id="approve-confirm" class="confirm" data-testid="approve-confirm" role="group" aria-labelledby="ap-q" hidden><p id="ap-q" tabindex="-1"><b>Approve revision ${esc(hash8)}?</b></p><p class="small">Records your approval for this exact build. Nothing else starts by itself.</p><label for="live-confirm">Type the first 8 characters of the build hash</label><input id="live-confirm" maxlength="8" autocomplete="off"><div class="foot"><button type="button" class="btn ask" data-live-approve="${esc(a.id)}" ${actionDisabled('approve', { actionId: a.id }) ? 'disabled' : ''}>Yes, approve ${esc(hash8)}</button><button type="button" class="btn quiet" data-approve-cancel>Not yet</button></div></div>`;
  html = html.replace(/<div id="approve-confirm"[\s\S]*?<div class="foot">[\s\S]*?<\/div><\/div>/u, () => confirm);
  // Recorded review checks with evidence the server can open, placed in the prototype's own evidence fold.
  const checks = (LIVE.items.find((item) => item.item === route.id)?.gates ?? []).filter((g) =>
    ['goldfish-review', 'fidelity-gate'].includes(g.name) && (g.status !== 'unknown' || g.evidence?.length));
  if (checks.length) {
    const link = (ref, rev, gate, index) => !sha.test(rev ?? '') || typeof ref !== 'string' || !/^[A-Za-z0-9_./-]+$/.test(ref) || ref.split('/').some((part) => !part || part === '.' || part === '..') ? esc(ref)
      : `<a class="xl" href="${esc(`/api/approval-evidence?id=${encodeURIComponent(a.id)}&revision=${encodeURIComponent(window.__BOARD_REVISION__)}&gate=${encodeURIComponent(gate)}&index=${index}`)}" target="_blank" rel="noopener">${esc(ref)}</a>`;
    const list = `<h3>Recorded checks for this build</h3><ul class="plain">${checks.map((g) => `<li>${esc(g.name)}: ${esc(g.label)}${g.rev ? `, revision <code>${esc(g.rev)}</code>` : ''}${g.rev !== t.commit ? '. Not matched to this build.' : ''}${g.evidence?.length ? `. Evidence: ${g.evidence.map((ref, index) => link(ref, g.rev, g.name, index)).join(', ')}` : '. No evidence recorded.'}</li>`).join('')}</ul>`;
    html = html.replace(/(<h3>Screenshots of the overview<\/h3>)/u, () => `${list}$1`);
  }
  return html;
};
const rawActivity = (F, route) => {
  const html = prototypeActivity(F, route);
  if (!actionEvents.size) return html;
  const items = [...actionEvents.values()].reverse().map((r) => `<li class="req"><p><b>${esc(r.title)}</b> ${chip(r.status)}</p><p class="small">${esc(r.message)}</p></li>`).join('');
  return html.replace(/<span class="n">0<\/span><\/h2><p class="empty">No request yet\.[^<]*<\/p>/u, () => `<span class="n">${actionEvents.size}</span></h2><ul class="reqs">${items}</ul>`);
};
const rawHealth = (F, route) => {
  const html = prototypeHealth(F, route);
  const actions = LIVE.details.plan.filter((a) => !a.sample && ['claude', 'auto'].includes(a.kind) && !a.item);
  return actions.length ? `${html}<section><h2 class="sub">Planned actions you can start</h2><ul>${actions.map((a) => `<li>${esc(a.why ?? a.id)} ${planButton(a)}</li>`).join('')}</ul></section>` : html;
};
const LIVE_PAGES = { work: liveWork, decisions: liveDecisions, evidence: liveEvidence, health: liveHealth,
  efficiency: liveEfficiency, jobs: liveJobs, activity: liveActivity, approve: liveApprove };

const prototypeModel = model;
model = (sc) => {
  const result = prototypeModel(sc);
  if (sc === 'real' && !FACTS_READY) { projectLive(result); result.real = result; }
  if (sc === 'real' && FACTS_READY) adaptRaw(result);
  if (sc !== 'real' && !FACTS_READY) {
    const real = prototypeModel('real');
    projectLive(real);
    const samples = result.rounds.filter((r) => r.sample);
    result.rounds = [...samples, ...real.rounds];
    result.pendingRounds = result.rounds.filter((r) => r.status === 'pending');
    result.real = real;
    // Preview overrides may invent labelled states, but unmodified items
    // retain the collector's uncertainty rather than prototype assumptions.
    const previewCards = Object.values(result.cols).flat();
    result.items = (result.firstRun || result.loading ? [] : real.items).map((item) => {
      const card = previewCards.find((entry) => entry.item === item.item);
      if (!card || !(card.sampleNeed || card.sampleFail || card.sv || card.simMerged)) return item;
      return { ...card, lane: colOf(card), rows: card.rows.map((r) => ({
        ...r, status: r.state === 'fail' ? 'failed' : r.state === 'pass' ? 'unproven' : 'unknown',
        label: r.state === 'fail' ? 'Failed' : r.state === 'pass' ? 'Recorded, unproven' : 'Unknown',
        evidence: r.rec?.evidence ?? [],
      })) };
    });
    result.byId = Object.fromEntries(result.items.map((item) => [item.item, item]));
    result.cols = Object.fromEntries(COLS.map(([id]) => [id, result.items.filter((item) => item.lane === id)]));
    if (!['hub', 'several'].includes(sc)) {
      result.problems = result.problems.filter((p) => p.key !== 'hub');
      result.blocked = result.blocked.filter((r) => r.problem !== 'hub');
      result.blockedN = result.blocked.length;
      result.blockedUnknown = true;
      result.blindWhy = 'some factory observations are unknown';
      if (!result.firstRun && !result.loading) result.state = homeState(result);
    }
    if (result.firstRun) result.state = { level: 'green', word: 'All clear',
      sentence: 'A new factory with no work yet. Tell the factory what to build.', link: null };
  }
  if (sc === 'real' && FACTS_READY && (!RAW_READY || result.state.level === 'green') && LIVE.state.word !== 'Healthy') {
    result.state = { level: LIVE.state.word === 'Stuck' || LIVE.state.word === 'Problem' ? 'red' : 'amber',
      word: LIVE.state.word, sentence: LIVE.state.sentence, link: null };
  }
  if (connectionLost) {
    result.disconnected = true;
    result.state = { level: 'grey', word: 'Disconnected',
      sentence: 'The local server does not answer. This is the last capture; buttons that act are off.', link: null };
  }
  return result;
};

// Preserve the approved renderers. A complete raw capture is drawn by the
// prototype's own views; an incomplete one keeps the conservative live pages.
const prototypeDecisions = pageDecisions, prototypeApprove = pageApprove, prototypeActivity = pageActivity, prototypeHealth = pageHealth;
const complete = { decisions: rawDecisions, approve: rawApprove, activity: rawActivity, health: rawHealth };
for (const [name, page] of Object.entries(LIVE_PAGES)) {
  const original = { work: pageWork, decisions: pageDecisions, evidence: pageEvidence, health: pageHealth,
    efficiency: pageEfficiency, jobs: pageJobs, activity: pageActivity, approve: pageApprove }[name];
  const adapted = (F, route) => FACTS_READY ? (complete[name] ?? original)(F, route) : page(F, route);
  if (name === 'work') pageWork = adapted;
  else if (name === 'decisions') pageDecisions = adapted;
  else if (name === 'evidence') pageEvidence = adapted;
  else if (name === 'health') pageHealth = adapted;
  else if (name === 'efficiency') pageEfficiency = adapted;
  else if (name === 'jobs') pageJobs = adapted;
  else if (name === 'activity') pageActivity = adapted;
  else pageApprove = adapted;
}
