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
  F.needs = raw.desk.items.map((r, index) => {
    const round = F.rounds.find((v) => v.item === r.item && v.roundId === r.round && v.revision === r.revision);
    return { id: `desk-${index}`, kind: r.kind === 'decision' ? 'round' : r.kind ?? 'you',
      type: round ? 'round' : 'item', item: r.item, title: r.title ?? round?.title ?? r.why ?? 'Needs you',
      why: r.why ?? (round ? 'A decision round needs your answer.' : 'This item needs your attention.'),
      path: round ? `decisions/${encodeURIComponent(round.id)}` : r.item && F.byId[r.item] ? `work/${encodeURIComponent(r.item)}` : null,
      btn: round ? 'Answer' : 'Open', sample: !!r.sample };
  });
  F.needsN = raw.desk.count.unknown ? '?' : raw.desk.count.values[0];
  F.board = F.items.map((item) => ({ group: item.group, type: 'item', key: item.item, item }));
  F.blocked = F.failing.map((i) => ({ item: i.item, title: i.title, why: i.line }));
  F.fig = {};
}

const prototypeInbox = inboxHome, prototypeBoard = boardHome, prototypeThree = threeNumbers;
inboxHome = (F) => {
  if (F.firstRun || F.loading) return prototypeInbox(F);
  const count = LIVE.desk.count;
  const cards = LIVE.desk.items.map((r) => {
    const approval = r.requestTemplate?.kind === 'approve-prototype';
    const round = LIVE.details.rounds.find((x) => x.item === r.item && x.roundId === r.round && x.status === 'pending');
    const path = approval ? `approve/${encodeURIComponent(r.item)}` : round ? `decisions/${encodeURIComponent(roundKey(round))}` : null;
    return `<li class="card" data-testid="inbox-card"><p class="ct"><b>${esc(r.title ?? round?.round?.title ?? r.why ?? 'Needs you')}</b></p><p class="cw">${esc(r.why ?? '')}</p>${path ? `<a class="btn ask" href="${H(path)}">${approval ? 'Review and approve' : 'Answer'}</a>` : ''}</li>`;
  }).join('');
  return `<h2 id="h-needs">To do <span data-testid="desk-count" title="${esc(sourceNote(count))}">${labelled(count)}</span></h2>${cards ? `<ul class="cards">${cards}</ul>` : ''}${count.unknown ? '<p class="calm">Unknown: the desk could not be fully read.</p>' : !cards ? '<p class="calm">Nothing needs you.</p>' : ''}`;
};
boardHome = (F) => {
  if (RAW_READY || F.firstRun || F.loading) return prototypeBoard(F);
  const unplaced = F.items.filter((item) => !item.lane);
  return `<div class="cols4" data-testid="board">${LIVE.lanes.map((lane) => {
    const entries = F.cols[lane.id] ?? [];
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
itemPane = (F, id) => RAW_READY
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
    h?.reachable === true && h.truncated === false && Array.isArray(h.runningNow));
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
const LIVE_PAGES = { work: liveWork, decisions: liveDecisions, evidence: liveEvidence, health: liveHealth,
  efficiency: liveEfficiency, jobs: liveJobs, activity: liveActivity, approve: liveApprove };

const prototypeModel = model;
model = (sc) => {
  const result = prototypeModel(sc);
  if (sc === 'real' && !RAW_READY) { projectLive(result); result.real = result; }
  if (sc !== 'real' && !RAW_READY) {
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
  if (sc === 'real' && RAW_READY && result.state.level === 'green' && LIVE.state.word !== 'Healthy') {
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

// Preserve the approved renderers, adapting only the incomplete live source.
for (const [name, page] of Object.entries(LIVE_PAGES)) {
  const original = { work: pageWork, decisions: pageDecisions, evidence: pageEvidence, health: pageHealth,
    efficiency: pageEfficiency, jobs: pageJobs, activity: pageActivity, approve: pageApprove }[name];
  const adapted = (F, route) => RAW_READY && !['decisions', 'health', 'approve', 'activity'].includes(name) ? original(F, route) : page(F, route);
  if (name === 'work') pageWork = adapted;
  else if (name === 'decisions') pageDecisions = adapted;
  else if (name === 'evidence') pageEvidence = adapted;
  else if (name === 'health') pageHealth = adapted;
  else if (name === 'efficiency') pageEfficiency = adapted;
  else if (name === 'jobs') pageJobs = adapted;
  else if (name === 'activity') pageActivity = adapted;
  else pageApprove = adapted;
}
