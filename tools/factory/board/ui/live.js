// The prototype's views are retained for labelled previews. Real data is
// projected from the collector, including its explicit unknown and proof flags.
const LIVE = window.__LIVE__;
const displayNumber = (n) => n?.unknown ? 'unknown' : n?.text ?? 'unknown';
const sourceNote = (n) => {
  const when = n?.observedAt ? dayTime(n.observedAt) : 'unknown time';
  return `${n?.source ?? 'unknown source'}, ${when}${n?.sampleSize == null ? '' : `, n = ${n.sampleSize}`}${n?.sample ? ' (sample)' : ''}`;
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
        rec: g.status === 'unknown' ? null : g, rev: g.rev, revState: g.status === 'proven' ? 'current' : 'no revision',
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
  if (F.sc !== 'real' || RAW_READY) return prototypeInbox(F);
  const count = LIVE.desk.count;
  const cards = F.needs.map((r) => `<li class="card" data-testid="inbox-card"><p class="ct"><b>${esc(r.title)}</b>${r.sample ? ' ' + chip('sample', 'amber') : ''}</p><p class="cw">${esc(r.why)}</p>${r.path ? `<a class="btn ask" href="${H(r.path)}">${esc(r.btn)}</a>` : ''}</li>`).join('');
  return `<h2 id="h-needs">To do <span data-testid="desk-count" title="${esc(sourceNote(count))}">${labelled(count)}</span></h2>${cards ? `<ul class="cards">${cards}</ul>` : `<p class="calm">${count.unknown ? 'Unknown: the desk could not be fully read.' : 'Nothing needs you.'}</p>`}`;
};
boardHome = (F) => {
  if (F.sc !== 'real' || RAW_READY) return prototypeBoard(F);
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
  }).join('')}</div>`;
};
threeNumbers = (F) => {
  if (F.sc !== 'real' || RAW_READY) return prototypeThree(F);
  const cell = (id, path, name, n, detail) => `<li><a href="${H(path)}" data-testid="three-${id}" title="${esc(sourceNote(n))}"><span class="lab">${name}</span><span class="big">${labelled(n)}</span><span class="sub">${esc(detail)} ${esc(sourceNote(n))}</span></a></li>`;
  return `<ul class="three" aria-label="Three numbers">${cell('verified', 'evidence', 'Proven', LIVE.numbers.proven, 'Delivered items proven.')}${cell('speed', 'efficiency', 'Speed', LIVE.numbers.speed, 'Check and full CI.')}${cell('hands', 'health', 'Hands-off', LIVE.numbers.handsOff, 'Share of moves made by the factory.')}</ul>`;
};

// Views with no corresponding source in the snapshot must not display the
// prototype's historical counts or its invented conductor plan.
function liveItemPane(F, id) {
  const i = F.byId[id];
  if (!i) return '<p class="empty">Select a work item on the left to see its story.</p>';
  const rows = i.rows.map((r) => `<li class="gate"><span class="gn"><b>${esc(STAGE_NAME[r.stage] ?? r.stage)}:</b> ${esc(gateText(r.name))}</span><span class="gr">${esc(r.label)}</span>${r.rev ? `<span class="gm">Revision: ${esc(r.rev)}</span>` : ''}${r.evidence?.length ? `<span class="gm">Evidence: ${esc(r.evidence.join(', '))}</span>` : ''}${r.sample ? ' <span class="sm">sample</span>' : ''}</li>`).join('');
  return `<h2 id="pane-h" tabindex="-1">${esc(i.title)}</h2><p class="slug">${esc(i.item)}</p><p data-testid="pane-line">${esc(i.line)}${i.sample ? ' (sample)' : ''}</p><h3>Checks</h3><ul class="gates">${rows || '<li class="small">No checks apply yet.</li>'}</ul>`;
}
const prototypePane = itemPane;
itemPane = (F, id) => F.sc === 'real' && !RAW_READY ? liveItemPane(F, id) : prototypePane(F, id);
function liveWork(F, route) {
  const sel = route.id && F.byId[route.id] ? route.id : F.items[0]?.item;
  return `<h1 id="h1" tabindex="-1">Work</h1>${lead('Every item the factory tracks, with its story. Pick one on the left to read it; nothing here runs anything.')}<div class="split"><section class="list" aria-label="Work board"><div class="boardwide" data-testid="board">${F.items.map((i) => `<a class="irow" href="${H('work/' + encodeURIComponent(i.item))}"><span class="rt"><span class="t">${esc(i.ktitle)}${i.sample ? ' ' + chip('sample', 'amber') : ''}</span><span class="ln">${esc(i.line)}</span></span></a>`).join('') || '<p class="empty">Work items: unknown or none observed.</p>'}</div></section><aside class="pane" aria-label="Work item detail" data-testid="pane">${liveItemPane(F, sel)}</aside></div>`;
}
function liveDecisions(F, route) {
  const selected = F.rounds.find((r) => r.id === route.id) ?? F.rounds[0];
  const entries = F.rounds.map((r) => `<tr><th><a href="${H('decisions/' + encodeURIComponent(r.id))}">${esc(r.roundId)}</a></th><td>${esc(r.item)}</td><td>${esc(r.status)}${r.sample ? ' (sample)' : ''}</td></tr>`).join('');
  const detail = selected ? `<h2 id="pane-h">${esc(selected.title)}</h2><p>${esc(selected.status)}</p><ol>${selected.questions.map((q) => `<li>${esc(q.title ?? q.id)}</li>`).join('')}</ol>` : '<p class="empty">No rounds observed.</p>';
  return `<h1 id="h1">Decisions</h1>${lead('Your answers and approvals live here.')}<div class="split"><section class="list"><table class="tbl"><thead><tr><th>Round</th><th>Item</th><th>Status</th></tr></thead><tbody>${entries}</tbody></table></section><aside class="pane" data-testid="pane">${detail}</aside></div>`;
}
function liveEvidence(F) {
  return `<h1 id="h1">Evidence</h1>${lead('Every check the factory recorded, and whether it can be proven.')}<ul class="egroups">${F.items.map((i) => `<li><details class="eitem" data-testid="evidence-item"><summary>${esc(i.title)}${i.sample ? ' (sample)' : ''}</summary>${liveItemPane(F, i.item)}</details></li>`).join('')}</ul>`;
}
function liveHealth() {
  const u = LIVE.details.hubLoad;
  return `<h1 id="h1">Health</h1>${lead('Is anything stuck or unreadable?')}<section><h2 class="sub">Problems now</h2>${LIVE.details.health.map((h) => `<p>${esc(h.title ?? h.reason ?? h.why ?? JSON.stringify(h))}${h.sample ? ' (sample)' : ''}</p>`).join('') || '<p>See the state line for current observations.</p>'}</section><section data-testid="hub-load"><h2 class="sub">Hub lane load (proxy)</h2><p>${esc(u.label)}</p><ul class="bars"><li>Last 5 hours: ${labelled(u.fiveHour)} <span class="small">${esc(sourceNote(u.fiveHour))}</span></li><li>Last 7 days: ${labelled(u.sevenDay)} <span class="small">${esc(sourceNote(u.sevenDay))}</span></li></ul></section><section><h2 class="sub">Automatic mover (conductor) and autonomy</h2><ul>${LIVE.details.plan.map((a) => `<li>${esc(a.kind)}: ${esc(a.why ?? a.id ?? 'unknown')}${a.sample ? ' (sample)' : ''}</li>`).join('') || '<li>No plan rows observed.</li>'}</ul></section>`;
}
function liveEfficiency() {
  return `<h1 id="h1">Efficiency</h1>${lead('How fast the checks are and how much the factory does by itself.')}<section><h2 class="sub">Speed</h2><p>${labelled(LIVE.numbers.speed)}. ${esc(sourceNote(LIVE.numbers.speed))}</p></section><section><h2 class="sub">Hands-off</h2><p>${labelled(LIVE.numbers.handsOff)}. ${esc(sourceNote(LIVE.numbers.handsOff))}</p></section>`;
}
function liveUnavailable(title, message) {
  return `<h1 id="h1">${title}</h1><p class="empty">${message}</p>`;
}
const LIVE_PAGES = { work: liveWork, decisions: liveDecisions, evidence: liveEvidence, health: liveHealth,
  efficiency: liveEfficiency, jobs: () => liveUnavailable('Jobs', 'Job details are not available in this snapshot.'),
  activity: () => liveUnavailable('Activity', 'Activity is not available in this snapshot.'),
  approve: () => liveUnavailable('Approval', 'Approval is not available on this read-only board.') };

const prototypeModel = model;
model = (sc) => {
  const result = prototypeModel(sc);
  if (sc === 'real' && !RAW_READY) { projectLive(result); result.real = result; }
  return result;
};

// A draft can be inspected, but this read-only server has no action backend.
const prototypeComposer = viewComposer, prototypeAction = viewAction;
function markReadOnlyDialog() {
  if (!RAW_READY) return;
  const notice = document.createElement('p');
  notice.setAttribute('role', 'status');
  notice.textContent = 'Read-only board: this draft cannot be saved or sent.';
  dlg().appendChild(notice);
  dlg().querySelectorAll('[type="submit"], [data-send]').forEach((button) => { button.disabled = true; });
}
viewComposer = (...args) => { prototypeComposer(...args); markReadOnlyDialog(); };
viewAction = (...args) => { prototypeAction(...args); markReadOnlyDialog(); };
