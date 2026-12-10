// Adapt the API's explicit proof and unknown flags to the prototype model.
// The prototype's renderers, layout, CSS and interaction paths stay intact.
const LIVE = window.__LIVE__;
const originalGateRows = gateRows;
gateRows = (item, approvals) => {
  const rows = originalGateRows(item, approvals);
  const observed = LIVE.items.find((i) => i.item === item.item);
  if (!observed || item.sv || item.simMerged) return rows;
  return rows.filter((row) => observed.gates.some((g) => g.stage === row.stage && g.name === row.name) ||
    row.rec?.sample || row.rec?.synthetic).map((row) => {
    const gate = observed.gates.find((g) => g.stage === row.stage && g.name === row.name);
    if (row.rec?.synthetic || row.rec?.sample && !gate?.sample) return row;
    if (!gate) return { ...row, liveLabel: 'Unknown' };
    const state = gate.status === 'failed' ? 'fail' : gate.status === 'proven' || gate.status === 'unproven' ? 'pass' : row.state === 'later' ? 'later' : 'open';
    const rec = gate.status === 'unknown' ? null : { ...gate, note: [gate.note, gate.manual ? 'hand-recorded' : ''].filter(Boolean).join(' ') };
    return { ...row, state, rec, at: gate.at ?? null, rev: gate.rev, sample: !!gate.sample, liveLabel: gate.label,
      revState: gate.status === 'proven' ? 'current' : row.revState,
      ev: gate.status === 'proven'
        ? { kind: 'record', text: gate.evidence.join(', ') || gate.label, href: null }
        : { kind: 'none', text: gate.label, href: null } };
  });
};
const originalGateRowHtml = gateRowHtml;
gateRowHtml = (row, item) => {
  const html = originalGateRowHtml(row, item);
  return row.liveLabel && (row.rec?.manual || row.liveLabel === 'Unknown')
    ? html.replace(/(<span class="gr">)[^<]+(<\/span>)/, `$1${esc(row.liveLabel)}$2`) : html;
};
truthWords.unknown = 'Unknown';
TRUTH_UI.unknown = ['unk', '', 'var(--muted)'];
STAGE_WORD.unknown = 'unknown';
GROUPS.push(['unknown', 'Unknown']);
const originalCardFacts = cardFacts;
cardFacts = (item, tone, conductorOn) => {
  const facts = originalCardFacts(item, tone, conductorOn);
  facts.sample ||= !!item.sample || item.rows.some((row) => row.sample);
  if (!item.merged && !conductorOn) facts.owner =
    item.sampleNeed || LIVE.desk.items.some((row) => row.item === item.item) ? 'Waits for you' : 'unknown';
  return facts;
};
const originalItemPhrase = itemPhrase;
itemPhrase = (item) => item.merged && !item.failed.length && !item.unproven.length &&
  item.rows.some((row) => row.liveLabel === 'Unknown')
  ? ['Checks unknown', 'warn'] : originalItemPhrase(item);
let modelPreview = null;
const originalDerive = derive;
derive = (item, approvals, changes) => {
  const result = originalDerive(item, approvals, changes);
  const raw = LIVE.items.find((i) => i.item === item.item);
  const deskItem = LIVE.desk.items.some((row) => row.item === item.item);
  // This preview deliberately adds an approval to the import item. Allow the
  // prototype to construct that labelled sample even if its real status is unknown.
  const sampleApproval = modelPreview === 'needs' && item.item === 'import-popup' &&
    result.truth === 'in-progress';
  if (raw && !item.simMerged && !item.sv && !result.failed.length &&
      !sampleApproval && (raw.merged === null && !deskItem || item.blockers.length && !deskItem && raw.merged !== true)) {
    result.truth = result.group = 'unknown';
    result.line = 'Status unknown';
  }
  if (raw && raw.truth === 'merged-unverified' && !item.sv && result.rows.some((r) => r.liveLabel === 'Unknown')) {
    result.line = 'Delivered, checks not proven';
  }
  if (raw && !item.sv && !item.simMerged && raw.merged === true && !raw.pullRequest) {
    result.mergedLine = 'Reported delivered; pull request details unknown';
    result.stagesView.merge = 'merged';
  }
  if (raw && raw.truth === 'verified' && !item.sv && !item.simMerged) {
    result.truth = result.group = 'verified';
    result.line = 'Verified: all required checks proven on the delivered version';
    result.unmet = [];
  }
  return result;
};
const originalItemPane = itemPane;
itemPane = (F, id) => {
  let html = originalItemPane(F, id)
    .replace('<h3>What happens next</h3><p>undefined</p>', '<h3>What happens next</h3><p>Status unknown.</p>')
    .replaceAll('Waiting since Invalid Date:', 'Waiting since unknown:')
    .replace('Nothing does it by itself yet: the automatic mover (conductor) is not built', 'Automatic mover status: unknown')
    .replace('Marked merged in the evidence report. This item has no pull request link, so there is no merge date and no merged commit.',
      'Reported as delivered. The pull request and merged commit are unknown.');
  if (F.byId[id]?.truth === 'verified' && !F.byId[id]?.sv) html = html.replace(
    'Sample: the conductor recorded every check on the merged commit.', 'Every required check is proven for this item.');
  if (F.sc === 'real' && !LIVE.sources.items.complete) html = html.replace('No checks apply yet.', 'Checks: unknown.');
  return html;
};

const originalModel = model;
model = (sc) => {
  const previousPreview = modelPreview;
  modelPreview = sc;
  let F;
  try { F = originalModel(sc); } finally { modelPreview = previousPreview; }
  if (F.loading) return F;
  if (F.firstRun) {
    // The first-run preview invents an empty factory. Missing observations do
    // not mean its hub is down or that GitHub rejected a read.
    F.problems = F.problems.filter((p) => !['hub', 'gh'].includes(p.key));
    F.blocked = F.blocked.filter((r) => r.problem !== 'hub');
    F.board = F.board.filter((r) => r.row?.problem !== 'hub');
    F.hub = { ...F.hub, ok: true, running: 0, waiting: 0 };
    F.hubWaiting = 0;
    F.blockedN = F.blocked.length;
    F.blindN = F.problems.filter((p) => p.cls === 'blind').length;
    F.noteN = F.problems.filter((p) => p.cls === 'note').length;
    F.blockedUnknown = F.blindN > 0;
    F.blockedShow = F.blockedUnknown ? (F.blockedN ? `${F.blockedN}+` : '?') : String(F.blockedN);
    F.unhealthy = F.blockedN + F.blindN + F.noteN;
    F.fig.blocked = F.blockedShow;
    F.fig.board = F.board.length;
    F.fig.health = F.unhealthy;
    F.fig.jobs = 0;
    F.state = homeState(F);
    return F;
  }
  // No hub reachability or ledger was supplied. An absent observation is not
  // evidence that a hub is down. Keep the explicitly invented hub previews.
  if (!['hub', 'several', 'disconnected'].includes(sc)) {
    F.problems = F.problems.filter((p) => p.key !== 'hub');
    F.blocked = F.blocked.filter((r) => r.problem !== 'hub');
    F.board = F.board.filter((r) => r.row?.problem !== 'hub');
    F.blockedN = F.blocked.length;
    F.blockedUnknown = true;
    F.blockedShow = F.blockedN ? `${F.blockedN}+` : '?';
    F.blindWhy = 'the factory could not be fully read';
    F.unhealthy = F.problems.length;
  }
  if (sc === 'real') {
    F.problems = F.problems.filter((p) => p.key !== 'gh');
    if (LIVE.state.word === 'Cannot tell') F.problems.push({ cls: 'blind', key: 'unknown',
      t: LIVE.state.sentence, d: 'Some factory observations are unknown or stale.' });
    for (const h of LIVE.details.health) F.problems.push({ cls: 'note', key: 'observed',
      t: h.title ?? h.reason ?? h.why ?? 'Health observation', d: h.why ?? '' });
    F.blindN = F.problems.filter((p) => p.cls === 'blind').length;
    F.noteN = F.problems.filter((p) => p.cls === 'note').length;
    F.unhealthy = F.blockedN + F.blindN + F.noteN;
    F.plan = LIVE.details.plan.length ? LIVE.details.plan.map((a) => ({
      text: a.why ?? a.id ?? a.kind ?? 'unknown', kind: a.kind ?? 'wait',
      lvl: '', detail: '', state: 'unknown',
    })) : [{ text: 'not measured yet', kind: 'wait', lvl: '', detail: '', state: 'unknown' }];
    F.level = 'unknown';
    const actualRounds = window.__REPO__.rounds;
    F.rounds = actualRounds;
    F.pendingRounds = actualRounds.filter((r) => r.status === 'pending');
    F.needs = LIVE.desk.items.map((r, index) => {
      const round = actualRounds.find((v) => v.item === r.item && v.id === `${r.item}/${r.round}/${r.revision}`);
      const path = round ? `decisions/${encodeURIComponent(round.id)}` : r.item && F.byId[r.item] ? `work/${encodeURIComponent(r.item)}` : 'health';
      return { id: `desk-${index}`, kind: round ? 'round' : 'live', type: round ? 'round' : 'item',
        item: r.item, title: r.title ?? round?.title ?? r.why ?? 'Needs you',
        why: r.why ?? (round ? 'A decision round needs your answer.' : 'This item needs your attention.'),
        line: r.why ?? 'Needs you', path, btn: round ? 'Answer' : 'Open', sample: !!r.sample };
    });
    F.needsN = LIVE.desk.count.unknown ? '?' : LIVE.desk.count.values[0];
    F.decPending = F.needs.filter((r) => r.kind === 'round').length;
    F.liveN = F.needs.length - F.decPending;
    F.needsSplit = F.needsN === '?' ? 'unknown' : `${F.needsN}`;
    const deskItems = new Set(F.needs.map((r) => r.item).filter(Boolean));
    F.board = F.board.filter((r) => r.group !== 'waiting-you' || r.type === 'item' && !deskItems.has(r.item?.item));
    F.needs.forEach((r) => F.board.unshift({ group: 'waiting-you', type: r.type, key: r.id, row: r, item: r.item ? F.byId[r.item] : null }));
    F.state = { level: LIVE.state.word === 'Healthy' ? 'green' : ['Stuck', 'Problem'].includes(LIVE.state.word) ? 'red' : 'amber',
      word: LIVE.state.word, sentence: LIVE.state.sentence, link: null };
    F.sample = !!LIVE.sample;
    F.unplaced = F.items.filter((item) => LIVE.items.find((raw) => raw.item === item.item)?.lane == null);
    const cards = Object.values(F.cols).flat();
    F.cols = Object.fromEntries(Object.keys(F.cols).map((lane) =>
      [lane, cards.filter((item) => LIVE.items.find((raw) => raw.item === item.item)?.lane === lane)]));
    F.colN = Object.fromEntries(LIVE.lanes.map((l) => [l.id, l.count.unknown ? '?' : l.count.values[0]]));
    F.fig = { ...F.fig, needs: F.needsN, colPlan: F.colN.plan, colBuild: F.colN.build,
      colCheck: F.colN.check, colDone: F.colN.done };
  } else {
    const actualRounds = window.__REPO__.rounds;
    F.rounds = F.rounds.map((round) => round.sample ? round : actualRounds.find((r) => r.id === round.id) ?? round);
    F.pendingRounds = F.rounds.filter((round) => round.status === 'pending');
    const samples = F.needs.filter((row) => row.sample);
    F.needs = [...samples, ...F.real.needs];
    F.needsN = LIVE.desk.count.unknown ? '?' : LIVE.desk.count.values[0] + samples.length;
    F.decPending = F.needs.filter((r) => ['approve', 'round', 'answer'].includes(r.kind)).length;
    F.liveN = F.needs.filter((r) => r.kind === 'live').length;
    F.needsSplit = F.needsN === '?' ? 'unknown' : `${F.needsN}`;
    F.board = F.board.filter((row) => row.group !== 'waiting-you' || row.row?.sample);
    F.real.needs.forEach((row) => F.board.push({ group: 'waiting-you', type: row.type, key: row.id, row,
      item: row.item ? F.byId[row.item] : null }));
    F.fig.needs = F.needsN;
    F.fig.decisions = F.decPending;
    F.fig.board = F.board.length;
    if (!['hub', 'several', 'disconnected'].includes(sc)) F.state = homeState(F);
  }
  if (!F.usageSample) {
    const load = LIVE.details.hubLoad;
    F.usage = { five: load.fiveHour.unknown ? null : load.fiveHour.values[0],
      week: load.sevenDay.unknown ? null : load.sevenDay.values[0] };
    F.usageKnown = !load.fiveHour.unknown && !load.sevenDay.unknown;
  }
  return F;
};

const originalInbox = inboxHome;
inboxHome = (F) => {
  const html = originalInbox(F);
  if (F.firstRun || F.loading || !LIVE.desk.count.unknown || F.needs.length) return html;
  return html.replace(/<p class="calm">[\s\S]*?<\/p>/, '<p class="empty">Unknown: the desk could not be fully read.</p>');
};
const originalDelivered = deliveredLine;
deliveredLine = (F) => F.sc === 'real' && LIVE.numbers.proven.unknown
  ? '<p class="dline" data-testid="delivered-line">Delivered checks: unknown.</p>' : originalDelivered(F);
const originalColBody = colBody;
colBody = (F, k) => {
  const html = originalColBody(F, k).replace('Not running. Nothing moves these by itself yet; you start each step.',
    F.sc === 'real' ? 'Automatic mover status: unknown.' : 'Not running. Nothing moves these by itself yet; you start each step.');
  return F.sc === 'real' && LIVE.lanes.find((lane) => lane.id === k)?.count.unknown
    ? html.replace('Nothing here', 'Unknown') : html;
};
const originalBoardHome = boardHome;
boardHome = (F) => {
  const html = originalBoardHome(F);
  if (F.sc !== 'real' || !F.unplaced?.length) return html;
  return html + `<section aria-label="Work with unknown lane"><h3>Unknown lane</h3><div class="boardwide">${F.unplaced.map((item) => itemRow(item, null)).join('')}</div></section>`;
};
const originalGroupedBoard = groupedBoard;
groupedBoard = (F, sel, cap) => F.sc === 'real' && !F.board.length && !LIVE.sources.items.complete
  ? '<p class="empty">Work items: unknown.</p>' : originalGroupedBoard(F, sel, cap);
const originalNumbers = threeNumbers;
const speedModel = (F, speed) => !speed.unknown && speed.values.length >= 2
  ? { st: 'ok', pr: speed.values[0], ci: speed.values[1],
    over: speed.values[0] > F.lim.fastGateSeconds || speed.values[1] > F.lim.fullCiSeconds }
  : { st: 'unknown' };
const speedDetails = (html, speed) => !speed.unknown && speed.values.length >= 2
  ? html.replace('Slowest pull request check, then full CI.', `${esc(speed.text)}. ${esc(speed.source)}. Slowest pull request check, then full CI.`)
  : html.replace('unknown</span><span class="sub">GitHub could not be read, so speed is not known.',
    `${esc(speed.unknown ? 'not measured yet' : speed.text)}${speed.sample ? ' <span class="sm">sample</span>' : ''}</span><span class="sub">${esc(speed.source)}.`);
threeNumbers = (F) => {
  if (F.sc !== 'real') {
    if (F.speedSample) {
      const pr = F.speed[0][1].p90, ci = F.speed[1][1].p90;
      return originalNumbers({ ...F, three: { ...F.three, speed: { st: 'ok', pr, ci,
        over: pr > F.lim.fastGateSeconds || ci > F.lim.fullCiSeconds } } });
    }
    if (F.firstRun || F.loading || ['source', 'several'].includes(F.sc)) return originalNumbers(F);
    const speed = LIVE.numbers.speed;
    return speedDetails(originalNumbers({ ...F, three: { ...F.three, speed: speedModel(F, speed) },
      speedSample: !!speed.sample }), speed);
  }
  const { proven: proof, speed, handsOff: hands } = LIVE.numbers;
  const t = {
    verified: { n: proof.unknown ? '?' : proof.values[0] ?? '?', m: proof.unknown ? '?' : proof.values[1] ?? '?' },
    speed: speedModel(F, speed),
    hands: hands.unknown ? { st: 'none' } : { st: 'sample', text: hands.text },
  };
  let html = originalNumbers({ ...F, three: t, speedSample: !!speed.sample, verifiedSample: !!proof.sample });
  if (proof.unknown) html = html.replace(`${dn('?')} of ${dn('?')}`, 'not measured yet');
  html = speedDetails(html, speed);
  if (!hands.unknown && !hands.sample) html = html.replace(`${dn(hands.text)}<span class="sm">sample</span>`, dn(hands.text));
  return html;
};

const originalJobs = pageJobs;
pageJobs = (F, route) => {
  let html = originalJobs(F, route);
  if (F.firstRun || F.conductorOn) return html;
  // The API has no job ledger. Retain its table, filters and design preview.
  html = html.replace('0 in the ledger, last known', 'unknown in the ledger')
    .replace(/The hub does not answer\. The counts below are the last ones the factory kept, [^.]+\./, 'Hub jobs: unknown. No ledger observation was supplied.')
    .replaceAll('<b>0</b> accepted', '<b>unknown</b> accepted')
    .replaceAll('<b>0</b> not accepted yet', '<b>unknown</b> not accepted yet')
    .replaceAll('<b>0</b> redone or dropped', '<b>unknown</b> redone or dropped')
    .replaceAll('of 0 jobs in the whole ledger', 'of unknown jobs in the whole ledger')
    .replace(/ Last known, [^.]+ ago\./g, '')
    .replace(/(data-testid="jchip-[^"]+">)0/g, '$1?')
    .replace(/Listed here: 0 of 0\. The snapshot keeps only the latest 0 of 0 jobs; the counts above cover all of them\./, 'Jobs: unknown. No ledger observation was supplied.')
    .replace('No job among the latest 0 matches.', 'Jobs: unknown.')
    .replace('which is why 0 jobs wait.', 'so the number waiting is unknown.');
  return html;
};
const originalWork = pageWork;
pageWork = (F, route) => {
  const html = originalWork(F, route);
  return F.sc === 'real' && !LIVE.sources.items.complete
    ? html.replace(' on the board', ' observed on the board, total unknown')
      .replace(/(data-testid="chip-(?:needs|merged|progress|all)">)[^<]*/g, '$1?') : html;
};
const originalOverview = pageOverview;
pageOverview = (F) => {
  const html = originalOverview(F);
  return F.sc === 'real' ? html.replace('not recorded yet</li>', 'unknown or not recorded yet</li>') : html;
};
const originalEvidence = pageEvidence;
pageEvidence = (F) => {
  const html = originalEvidence(F);
  if (F.sc !== 'real' || LIVE.sources.items.complete) return html;
  return html.replace(' check records</span>', ' observed check records; total unknown</span>')
    .replace('Nothing failed.', 'Other failures may be unknown.');
};
const originalDecisions = pageDecisions;
const originalRoundPane = roundPane;
roundPane = (F, id) => {
  const round = F.rounds.find((r) => r.id === id);
  if (!round || ['answered', 'pending'].includes(round.status)) return originalRoundPane(F, id);
  const status = round.status === 'superseded' ? 'Superseded' : 'Unknown';
  return `<h2 id="pane-h" tabindex="-1">${esc(round.title)}</h2><p class="slug">${esc(round.id)}</p><p class="tline">${chip(status)}</p><ol class="qa">${round.questions.map((q) => `<li><b>${esc(q.title)}</b></li>`).join('')}</ol>`;
};
pageDecisions = (F, route) => {
  let html = originalDecisions(F, route)
    .replaceAll('Prototype: the answer is saved in this browser.', 'Prototype: the answer would be saved in this browser. This read-only board saves nothing.')
    .replaceAll('about undefined min', 'time unknown');
  for (const round of F.rounds.filter((r) => !['answered', 'pending'].includes(r.status))) {
    const start = html.indexOf(`href="${H('decisions/' + round.id)}"`);
    const end = start < 0 ? -1 : html.indexOf('</tr>', start);
    if (end >= 0) {
      const label = round.status === 'superseded' ? 'Superseded' : 'Unknown';
      html = html.slice(0, start) + html.slice(start, end).replace('>Pending</span>', `>${label}</span>`) + html.slice(end);
    }
  }
  return F.sc === 'real' && LIVE.desk.count.unknown
    ? html.replace('0 waiting for you', 'unknown waiting for you')
      .replace('No decision is waiting for you.', 'Decisions waiting for you: unknown.')
      .replace('No rounds yet.', 'Decision rounds: unknown.') : html;
};
const originalActivity = pageActivity;
pageActivity = (F) => originalActivity(F)
  .replace('No request yet. Use Ask Claude, or any Ask button, and it appears here.', 'Requests: not measured yet.')
  .replace('Your requests <span class="n">0</span>', 'Your requests <span class="n">?</span>')
  .replace('No events yet.', LIVE.sources.items.complete ? 'No events yet.' : 'Events: unknown.');
const originalHealth = pageHealth;
pageHealth = (F) => {
  let html = originalHealth(F);
  if (F.firstRun || F.conductorOn) return html;
  for (const [name, value] of [['Last 5 hours', LIVE.details.hubLoad.fiveHour], ['Last 7 days', LIVE.details.hubLoad.sevenDay]]) {
    if (!value.unknown && !F.usageSample) {
      const pattern = new RegExp(`<li><span>${name}</span>[\\s\\S]*?</li>`);
      html = html.replace(pattern, `<li><span>${name}</span><b>${esc(value.values[0])}%${value.sample ? ' (sample)' : ''}</b><span class="small">${esc(value.source)}</span></li>`);
    }
  }
  if (F.sc === 'real') {
    for (const name of ['GitHub', 'Remote hub', 'Local hub']) {
      html = html.replace(`${icon('fail', '', 15, 'var(--red)')}<span><b>${name}</b> <span class="muted">Failed:</span>`,
        `${icon('unk', '', 15, 'var(--muted)')}<span><b>${name}</b> <span class="muted">Blind:</span>`);
    }
    html = html.replace(`${icon('ok', '', 15, 'var(--green)')}<span><b>Watchdog</b> <span class="muted">Read:</span> no run found`,
      `${icon('unk', '', 15, 'var(--muted)')}<span><b>Watchdog</b> <span class="muted">Blind:</span> unknown`);
    if (!LIVE.sources.items.complete) html = html.replace(`${S.items.length} read at capture`, `${S.items.length} observed; total unknown`);
  }
  if (!['hub', 'several'].includes(F.sc)) html = html
    .replaceAll('does not answer. Last known', 'unknown; not observed')
    .replaceAll('not reachable', 'unknown; not observed');
  if (F.sc !== 'source') html = html.replaceAll('rate limited, numbers show unknown', 'unknown; not observed');
  if (F.sc === 'real') html = html
    .replace('The automatic mover (the conductor) that would move work along by itself is not built',
      'The status of the automatic mover (the conductor) is unknown')
    .replace('so every move is manual.', 'so its activity is unknown.')
    .replace('(the conductor) not built: nothing plans or moves work by itself', '(the conductor) status is unknown')
    .replace(/could not be read\. Last known at capture: \d+ running, \d+ waiting\./,
      'was not observed; running and waiting counts are unknown.')
    .replace(/Hub<\/b> does not answer\. Last known: \d+ jobs not accepted, [^.]+\./,
      'Hub</b> status and job counts: unknown.')
    .replace(/Open pull requests: unknown, GitHub could not be read\. Last known at capture: \d+\./,
      'Open pull requests: unknown.');
  return html
    .replaceAll('No recovery action in the last watchdog run (unknown). Nothing needed one.', 'Recovery actions: unknown.')
    .replaceAll('not built, so nothing plans or moves items', 'unknown; not observed')
    .replaceAll('Today the automatic mover is <b>not built</b>', 'The automatic mover is <b>unknown</b>')
    .replaceAll('>undefined</td>', '>unknown</td>');
};
const originalEfficiency = pageEfficiency;
pageEfficiency = (F) => {
  const view = F.speedSample ? { ...F, gh: 'ok', speed: F.speed.map(([name, measure, ...rest]) =>
    [name, { ...measure, n: Number.isSafeInteger(measure.n) && measure.n >= 0 ? measure.n : 'unknown' }, ...rest]) } : F;
  let html = originalEfficiency(view)
  .replace('<b>8 to 10 min</b> for a full run, target 5 min. Not measured by this board', '<b>not measured yet</b> for a full run, target 5 min. Not measured by this board')
  .replace('0 of ? in the evidence report', 'unknown in the evidence report')
  .replace('0 were written afterwards from notes', 'unknown were written afterwards from notes')
  .replace('(all lanes, 0 jobs)', '(all lanes, unknown jobs)');
  if (!F.speedSample && !['source', 'several'].includes(F.sc)) {
    const speed = LIVE.numbers.speed;
    for (const [index, label] of ['Pull request check', 'Full CI'].entries()) {
      const value = F.firstRun || speed.unknown ? 'not measured yet' : `${mins(speed.values[index])}${speed.sample ? ' (sample)' : ''}. ${esc(speed.source)}`;
      html = html.replace(new RegExp(`<tr><th scope="row">${label}</th>[\\s\\S]*?</tr>`),
        `<tr><th scope="row">${label}</th><td colspan="3">${value}</td></tr>`);
    }
  }
  return html;
};

const originalApprove = pageApprove;
const honestApproval = (html, F, route) => {
  html = html.replace('Saved in this browser only.</p>', 'Prototype drafts would be saved in this browser only. This read-only board saves nothing.</p>');
  if (route.id !== 'factory-complete') return html;
  const answered = F.rounds.find((r) => r.item === 'factory-complete' && r.status === 'answered' &&
    (r.id === 'R1' || r.id?.split('/')[1] === 'R1'));
  const answerText = answered
    ? answered.questions.map((q) => `${esc(q.title)}: ${esc(q.chosen?.label ?? 'unknown')}`).join('; ') || 'unknown'
    : 'Unknown: an answer to this round was not observed.';
  html = html.replace(/<li><b>What you already answered \(round R1\)\.<\/b>[\s\S]*?<\/li>/,
    `<li><b>What you already answered (round R1).</b> ${answerText}</li>`);
  return html.replaceAll('sample-0000', 'unknown')
    .replace('Nothing starts by itself yet: the program that would move work along is not built, so you tell the factory when to begin.', 'This read-only board does not start work.')
    .replace('The simplified prototype you see here, not the real board. The page below says it has not been reviewed by an independent reader.', 'The read-only board built from the approved prototype.')
    .replace('not reviewed yet by an independent reader', 'review status unknown')
    .replace('stay open: nothing records them yet, because the automatic mover (conductor) is not built', 'have an unknown status when no check observation is available');
};
pageApprove = (F, route) => {
  if (route.id !== 'factory-complete' || F.byId[route.id]) return honestApproval(originalApprove(F, route), F, route);
  const placeholder = { item: route.id, title: route.id };
  return '<p class="warnline">Approval status: unknown. This item was not observed in the snapshot.</p>' +
    honestApproval(originalApprove({ ...F, byId: { ...F.byId, [route.id]: placeholder } }, route), F, route);
};

function disableActions() {
  document.querySelectorAll('#tell, [data-act], [data-send], [data-begin], [data-approve], [data-approve-open], [data-changes-open], [data-sim], [data-rst], [data-ack], [data-reset], [data-reset-confirm], #answer-form button[type="submit"], #changes-form button[type="submit"], #composer button[type="submit"]')
    .forEach((button) => { button.disabled = true; button.title = 'Read-only board: nothing is saved or sent.'; });
}
const originalOpenDialog = openDialog;
openDialog = (html, focus) => {
  originalOpenDialog(html
    .replace('Saving only adds the request to your list under Activity, in this browser.', 'Prototype drafts would be saved in this browser only. This read-only board saves nothing.')
    .replace('They save in this browser only. Nothing is sent or run.', 'Prototype drafts would be saved in this browser only. This read-only board saves, sends and runs nothing.'), focus);
  disableActions();
};
const originalTop = renderTop;
renderTop = (F, route) => { originalTop(F, route); $('ask').disabled = true; $('ask').title = 'Read-only board: requests cannot be saved or sent.'; };
const originalBanner = renderBanner;
renderBanner = (F) => {
  originalBanner(F);
  $('banner').innerHTML = $('banner').innerHTML
    .replace('Runs, hub and pull requests as of', 'Available observations as of')
    .replace('Buttons save in this browser only; nothing is sent or run.',
      'Prototype drafts would be saved in this browser only. This read-only board saves and sends nothing.');
  if (F.sc === 'real' && LIVE.sample) $('banner').innerHTML = $('banner').innerHTML
    .replace('Sample preview, not happening now.', 'Some data is sample, not a current observation.');
};
document.addEventListener('submit', (e) => { e.preventDefault(); e.stopImmediatePropagation(); }, true);
document.addEventListener('click', (e) => {
  if (e.target.closest?.('[data-send], [data-begin], [data-approve], [data-sim], [data-rst], [data-ack], [data-reset-confirm]')) {
    e.preventDefault(); e.stopImmediatePropagation();
  }
}, true);
