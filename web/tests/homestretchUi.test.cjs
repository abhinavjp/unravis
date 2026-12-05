const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

// Homestretch, the Releases app page (cmd/unravis-releases/ui). It is plain JavaScript with no build step and is served with a
// strict Content-Security-Policy (no inline script, no style="" attribute, no data: image), so these tests check the rules the
// page must keep and load the small helper file into a sandbox to check its words and times.

const repo = path.resolve(__dirname, '..', '..');
const dir = path.join(repo, 'cmd/unravis-releases/ui');
const read = (f) => fs.readFileSync(path.join(dir, f), 'utf8').replace(/\r\n/g, '\n');
const html = read('index.html');

test('index.html names Homestretch and every file it loads exists', () => {
  assert.match(html, /<title>Homestretch<\/title>/);
  const refs = [...html.matchAll(/(?:src|href)="([^"#]+)"/g)].map((m) => m[1]).filter((u) => !/^https?:/.test(u));
  assert.ok(refs.length >= 8, 'few files referenced');
  for (const f of refs) assert.ok(fs.existsSync(path.join(dir, f)), f);
});

test('csp: no inline script, no style attribute, no data: address anywhere in the page files', () => {
  assert.doesNotMatch(html, /<script(?![^>]*\bsrc=)[^>]*>/);
  assert.doesNotMatch(html, /\son[a-z]+=/);
  for (const f of fs.readdirSync(dir).filter((n) => /\.(js|css|html)$/.test(n))) {
    const t = read(f).split(String.fromCharCode(10)).filter((l) => !/^\s*\/\//.test(l)).join(String.fromCharCode(10));
    assert.doesNotMatch(t, /\sstyle="/, f + ' writes a style attribute');
    assert.doesNotMatch(t, /\sstyle='/, f + ' writes a style attribute');
    assert.doesNotMatch(t, /url\(\s*['"]?data:/, f + ' uses a data: address');
  }
});

test('every icon the page draws exists in the sprite', () => {
  const have = new Set([...html.matchAll(/<symbol id="i-([\w-]+)"/g)].map((m) => m[1]));
  const used = new Set();
  for (const f of ['app.js', 'util.js', 'appearance.js', 'detail.js', 'ops.js']) {
    for (const m of read(f).matchAll(/\bico\('([\w-]+)'/g)) used.add(m[1]);
  }
  for (const s of ['passed', 'failed', 'running', 'waiting', 'stopped', 'skipped', 'unknown']) used.add(s);
  const missing = [...used].filter((n) => !have.has(n));
  assert.deepEqual(missing, []);
});

test('page files are valid JavaScript', () => {
  for (const f of fs.readdirSync(dir).filter((n) => n.endsWith('.js'))) {
    assert.doesNotThrow(() => new vm.Script(read(f), { filename: f }), f);
  }
});

test('the release status words: withdrawn, stopped at the failed step, verify failed', () => {
  const sb = { document: { getElementById: () => null, createElement: () => ({}) } };
  vm.createContext(sb);
  vm.runInContext(read('legacy-core.js') + '\n;globalThis.__t = LegacyCore;', sb, { filename: 'legacy-core.js' });
  const c = sb.__t;
  assert.deepEqual(Array.from(c.status({ withdrawn: true })), ['Withdrawn', 'warn']);
  assert.deepEqual(Array.from(c.status({ verify: 'failed' })), ['Verify failed', 'bad']);
  assert.deepEqual(Array.from(c.status({ steps: [{ name: 'Sign', state: 'failed' }] })), ['Stopped at Sign', 'bad']);
  assert.deepEqual(Array.from(c.status({ verify: 'passed', onFeed: true })), ['Live, verified', 'ok']);
  assert.equal(c.STEPS.length, 7);
  assert.equal(c.link('https://evil.example/x', 't'), null, 'only the project\'s own GitHub links are made clickable');
});

test('util: text is escaped, durations and ages read in plain words', () => {
  const sb = { document: { querySelector: () => null, querySelectorAll: () => [] }, Date, Math, isFinite, String, Array };
  vm.createContext(sb);
  vm.runInContext(read('util.js') + '\n;globalThis.__t = { esc, dur, rel, norm, subject, short, wfName, md };', sb, { filename: 'util.js' });
  const t = sb.__t;
  assert.equal(t.esc('<a href="x">&\'</a>'), '&lt;a href=&quot;x&quot;&gt;&amp;&#39;&lt;/a&gt;');
  assert.equal(t.dur(null), '–');
  assert.equal(t.dur(42000), '42 s');
  assert.equal(t.dur(125000), '2 min 5 s');
  assert.equal(t.dur(3 * 3600e3 + 120e3), '3 h 2 min');
  assert.equal(t.norm('not-recorded'), 'unknown');
  assert.equal(t.rel(Date.now() - 5000), 'just now');
  assert.equal(t.rel(Date.now() - 2 * 86400e3), '2 days ago');
  assert.equal(t.rel(''), 'not recorded');
  assert.equal(t.subject({ pr: 12 }), 'PR 12');
  assert.equal(t.subject({ branch: 'develop' }), 'Push to develop');
  assert.equal(t.wfName('fast-gate.yml'), 'Fast gate');
  assert.equal(t.short('0123456789abcdef'), '0123456');
  assert.doesNotMatch(t.md('# <b>x</b>\n- **y** `<i>`'), /<b>x|<i>/, 'markdown from a run summary is escaped first');
});

test('the theme system: every attribute the page sets has a rule layer and a saved default', () => {
  const css = read('tokens.css') + read('appearance.css') + read('components.css');
  assert.match(css, /@layer reset, tokens, style, palette, font, density, overrides, components/);
  for (const a of ['data-style', 'data-palette', 'data-font', 'data-density', 'data-mode']) assert.match(html, new RegExp(a + '="'), a);
  assert.match(read('appearance-boot.js'), /rm-appearance/);
});

test('the pages read only the program routes; the one write is Data.act, and no page file writes', () => {
  const data = read('data.js');
  const pages = read('app.js') + read('ops.js') + read('detail.js') + read('util.js');
  assert.doesNotMatch(pages, /method:\s*['"]/i, 'only data.js may choose a method');
  const posts = [...data.matchAll(/method:\s*['"](\w+)['"]/g)].map((m) => m[1]);
  assert.deepEqual(posts, ['POST'], 'data.js has exactly one POST (the action route)');
  assert.ok(data.includes("'/api/action/'"), 'the POST goes to the action route only');
  for (const route of ['/api/projects', '/api/overview', '/api/runs', '/api/run', '/api/run/log', '/api/machines', '/api/snapshot', '/api/queue', '/api/policy', '/api/holds', '/api/activity']) assert.ok(data.includes(route), route);
  assert.doesNotMatch(read('ops.js'), /\bfetch\(/, 'ops.js goes through Data only');
});

// ---------- the queue, rules, holds and activity pages, with fixture data ----------
const NOW = '2026-11-27T10:00:00Z';
function ops(extra) {
  const calls = []; let renders = 0; const answers = []; let reply = { ok: true, message: 'Done.' };
  const main = {};
  const sb = {
    document: { querySelector: (q) => (q === '#main' ? main : null), querySelectorAll: () => [] }, Date, Math, isFinite, String, Array, Object, JSON, Promise, setTimeout, navigator: { clipboard: { writeText: () => Promise.resolve() } },
    render: () => { renders++; }, route: () => ({ name: 'machines' }), go: () => {},
    D: { loaded: true, pid: 'unravis', projects: [{ id: 'unravis', name: 'Unravis' }, { id: 'brain', name: 'Brain' }], ops: { queue: null, policy: null, holds: null, activity: null, err: {}, old: false, loaded: true } },
    Data: { act: async (id, project, args) => { calls.push(JSON.parse(JSON.stringify({ id, project, args }))); return answers.length ? answers.shift() : reply; }, refreshOps: async () => {} },
  };
  vm.createContext(sb);
  vm.runInContext(read('util.js') + '\n' + read('ops.js') + '\n;globalThis.__ops = Ops;', sb, { filename: 'ops.js' });
  Object.assign(sb.D.ops, extra || {});
  const click = async (data, tag) => {
    const t = { tagName: tag || 'BUTTON', dataset: data, closest: (q) => (q === '[data-ops]' ? t : null) };
    main.onclick({ target: t });
    for (let i = 0; i < 6; i++) await new Promise((r) => setImmediate(r));
  };
  const type = (key, value, checked) => { const t = { dataset: { in: key }, value, checked }; main.oninput({ target: t }); };
  sb.__ops.bind();
  return { sb, Ops: sb.__ops, calls, answers, setReply: (r) => { reply = r; }, click, type, renders: () => renders };
}
const req = (o) => Object.assign({ id: 'q1', kind: 'pr', repo: 'abhinavjp/unravis', label: 'PR 321: tidy the footer', workflow: 'ci.yml', state: 'queued', priority: 1, priorityLabel: 'Normal', enqueuedAt: NOW, number: 321, sha: '0123456789abcdef' }, o);
const queueFixture = () => ({
  ciFound: true, now: NOW, paused: false, counts: { queued: 2, running: 1, waiting: 1, done: 2 },
  running: [req({ id: 'r1', state: 'running', claimedBy: 'bp-pc-7', claimedAt: NOW, label: 'develop push' })],
  queued: [req({ id: 'a1', label: 'PR 400: <img src=x onerror=alert(1)>', why: { code: 'ready', text: 'A machine is free and will take it next.' } }),
    req({ id: 'a2', label: 'PR 401', waiting: true, labels: ['windows', 'gpu'], why: { code: 'no-machine', text: 'No machine has the labels windows and gpu.' } })],
  done: [req({ id: 'd1', state: 'done', conclusion: 'failure', runId: '9001', finishedAt: NOW }), req({ id: 'd3', state: 'done', conclusion: 'success', runId: '9002', finishedAt: NOW }), req({ id: 'd2', state: 'done', conclusion: 'superseded', display: 'Replaced by a newer push.', finishedAt: NOW })],
});

test('queue page: every job says where it is or why it waits, with real buttons, and text from the store is escaped', () => {
  const { Ops } = ops({ queue: queueFixture() });
  const h = Ops.viewQueue();
  assert.match(h, /Now and next/); assert.match(h, /bp-pc-7/);
  assert.match(h, /A machine is free and will take it next\./);
  assert.match(h, /No machine has the labels windows and gpu\./);
  assert.match(h, /Needs a machine with/);
  assert.match(h, /Add a machine/);
  for (const w of ['Move to top', 'Cancel', 'Retry', 'Pause the queue', 'Starts next', 'Waiting', 'Replaced']) assert.ok(h.includes(w), w);
  assert.match(h, /Pull requests from forks never run on your machines/);
  assert.doesNotMatch(h, /<img src=x/, 'a hostile job name is escaped');
  assert.doesNotMatch(h, /\sstyle=/);
  assert.match(h, /data-ops="retry" data-id="9001"/, 'Retry carries the run id of the failed job');
  assert.doesNotMatch(h, /data-ops="retry" data-id="9002"/, 'a job that passed is not offered a Retry');
  assert.match(h, /Queue order and commands/);
  assert.match(h, /<strong>1 running · 2 waiting<\/strong>/, 'the counts line');
  assert.match(h, /Recently finished/);
});

test('queue page: a paused queue says so and offers Resume; an empty queue reads well', () => {
  const q = queueFixture(); q.paused = true; q.pausedReason = 'Paused from this page.';
  let h = ops({ queue: q }).Ops.viewQueue();
  assert.match(h, /The queue is paused/); assert.match(h, /Resume the queue/); assert.doesNotMatch(h, /Pause the queue/);
  const empty = { ciFound: true, now: NOW, paused: false, counts: { queued: 0, running: 0, waiting: 0, done: 0 }, running: [], queued: [], done: [] };
  h = ops({ queue: empty }).Ops.viewQueue();
  assert.match(h, /Nothing is waiting or running/); assert.match(h, /No job has finished here yet/);
});

test('pages say why there is nothing to show: loading, no store, an old program, a failed read', () => {
  assert.match(ops({ loaded: false }).Ops.viewQueue(), /Loading/);
  assert.match(ops({ old: true }).Ops.viewHolds(), /Update Homestretch to use this page\./);
  assert.match(ops({ queue: { ciFound: false } }).Ops.viewQueue(), /No check records found/);
  assert.match(ops({ activity: null, err: { activity: 'The activity log could not be opened.' } }).Ops.viewActivity(), /could not be opened/);
  const part = Object.assign(queueFixture(), { error: 'The queue file is half written.' });
  assert.match(ops({ queue: part }).Ops.viewQueue(), /half written/);
});

const policyFixture = () => ({
  ciFound: true, now: NOW,
  projects: [{ project: 'abhinavjp/unravis', mode: 'only', machines: ['bp-pc-7'], text: 'Only bp-pc-7', explicit: true, impact: { queued: 2, stranded: [], noMachine: 0, machines: [] }, impactLine: '' }, { project: 'abhinavjp/brain', mode: 'any', machines: [], text: 'Any machine', explicit: false, impact: { queued: 0, stranded: [], noMachine: 0, machines: [] }, impactLine: '' }],
  machines: [{ name: 'bp-pc-7', state: 'ready', labels: ['windows'], slots: 2, running: 1, lastSeen: NOW, seenAgo: '1 min ago', drainAsked: false, denied: [] }, { name: 'bp-pc-9', state: 'draining', labels: ['windows'], slots: 1, running: 0, lastSeen: NOW, seenAgo: '2 min ago', drainAsked: true, denied: ['abhinavjp/unravis'] }],
});

test('machine rules: the matrix shows allowed and not allowed in words, the drawer drains and allows', async () => {
  const t = ops({ policy: policyFixture() });
  const m = t.Ops.machinesExtra();
  assert.match(m, /Who may build what/); assert.match(m, /Allowed/); assert.match(m, /Not allowed/); assert.match(m, /the default/);
  assert.match(m, /label/i);
  assert.match(t.Ops.machineActs({ id: 'bp-pc-9' }), /data-ops="m-resume"/, 'a draining machine offers Resume');
  assert.match(t.Ops.machineActs({ id: 'bp-pc-7' }), /Pause…/);
  assert.match(t.Ops.machineActs({ id: 'bp-pc-7' }), /Rules…/);
  await t.click({ ops: 'modal-pause', name: 'bp-pc-7' });
  let d = t.Ops.machinesExtra();
  assert.match(d, /role="dialog"/); assert.match(d, /Take out of service/);
  assert.match(d, /Finishes its running jobs, then stops/, 'the text says the running jobs finish');
  t.type('pchoice', 'drain');
  await t.click({ ops: 'mp-go' });
  assert.deepEqual(t.calls.map((c) => [c.id, c.project, c.args]), [['machines.drain', 'unravis', { name: 'bp-pc-7' }]]);
  await t.click({ ops: 'm-resume', name: 'bp-pc-9' });
  assert.equal(t.calls[1].id, 'machines.resume');
});

test('the Pause dialog keeps Shift+Tab and Tab inside it, treating a radio group as one stop', async () => {
  const t = ops({ policy: policyFixture() });
  await t.click({ ops: 'modal-pause', name: 'bp-pc-7' });
  t.type('pchoice', 'drain');
  const mk = (id, extra) => Object.assign({ id, offsetParent: {}, focused: false, focus() { this.focused = true; sb.document.activeElement = this; } }, extra);
  const sb = t.sb;
  const radios = ['new', 'hold', 'drain'].map((v) => mk('r-' + v, { type: 'radio', name: 'pchoice', checked: v === 'drain' }));
  const go = mk('go', { type: 'submit' }); const cancel = mk('cancel', { type: 'submit' });
  const all = [...radios, go, cancel];
  const dlg = { contains: (x) => all.includes(x), querySelectorAll: (q) => (q.startsWith('input[type="radio"]') ? radios : all) };
  sb.document.querySelector = (q) => (q === '.dlg' ? dlg : null);
  const press = (shiftKey) => { let prevented = false; t.Ops.trapTab({ key: 'Tab', shiftKey, preventDefault() { prevented = true; } }); return prevented; };
  sb.document.activeElement = radios[2];
  assert.equal(press(true), true, 'Shift+Tab from the checked radio, the first stop, wraps to the last control');
  assert.equal(sb.document.activeElement, cancel);
  sb.document.activeElement = cancel;
  assert.equal(press(false), true, 'Tab from the last control wraps to the checked radio');
  assert.equal(sb.document.activeElement, radios[2]);
  sb.document.activeElement = go;
  assert.equal(press(true), false, 'Shift+Tab inside the dialog is left alone');
  sb.document.activeElement = { id: 'behind' };
  assert.equal(press(true), true, 'focus outside the dialog is pulled back in');
});

test('closing a dialog returns focus to the same machine and action, even when the list moved', async () => {
  const t = ops({ policy: policyFixture() });
  const sb = t.sb;
  const btn = (ops, name) => ({ dataset: { ops, name }, focused: false, focus() { this.focused = true; sb.document.activeElement = this; } });
  const first = btn('modal-pause', 'bp-pc-7'); const other = btn('modal-pause', 'bp-pc-9');
  sb.document.querySelectorAll = (q) => (q === '[data-ops^="modal-"]' ? [first, other] : []);
  sb.document.activeElement = first;
  await t.click({ ops: 'modal-pause', name: 'bp-pc-7' });
  const moved = btn('modal-pause', 'bp-pc-7'); const sibling = btn('modal-pause', 'bp-pc-9');
  sb.document.querySelectorAll = (q) => (q === '[data-ops^="modal-"]' ? [sibling, moved] : []);
  await t.click({ ops: 'modal-close' });
  assert.equal(moved.focused, true, 'focus goes back to the machine and action that opened it');
  assert.equal(sibling.focused, false, 'not to whatever now sits at the old position');
});

test('machine rules: Set policy runs a dry run first, shows the stranded jobs, and saves only with base and the same ids', async () => {
  const t = ops({ policy: policyFixture() });
  await t.click({ ops: 'pol-open', project: 'abhinavjp/brain' });
  await t.click({ ops: 'pol-mode', mode: 'only' });
  assert.match(t.Ops.machinesExtra(), /Pick at least one machine/, 'an empty Only list cannot be checked');
  await t.click({ ops: 'pol-mach', name: 'bp-pc-9' });
  t.answers.push({ ok: false, status: 409, message: 'Refused: 2 queued jobs would have no machine.', dryRun: true, impact: { queued: 3, stranded: ['q7', 'q8'], strandedCount: 2, noMachine: 0, base: 'BASE1', line: '2 queued jobs would have no machine.' } });
  await t.click({ ops: 'pol-check' });
  assert.deepEqual(t.calls[0], { id: 'policy.set', project: 'unravis', args: { project: 'abhinavjp/brain', mode: 'only', machines: ['bp-pc-9'], dryRun: true } });
  let h = t.Ops.machinesExtra();
  assert.match(h, /2 queued jobs would have/); assert.match(h, /q7/); assert.match(h, /I understand they will wait/);
  assert.match(h, /data-ops="save"[^>]*disabled/, 'Save stays off until the stranding is acknowledged');
  t.type('ack', '', true);
  t.Ops.state.edit.ack = true;
  t.answers.push({ ok: true, message: 'Policy for abhinavjp/brain is now Only bp-pc-9.' });
  await t.click({ ops: 'save' });
  assert.deepEqual(t.calls[1].args, { project: 'abhinavjp/brain', mode: 'only', machines: ['bp-pc-9'], confirm: true, base: 'BASE1', stranded: ['q7', 'q8'] });
  assert.equal(t.Ops.state.edit, null); assert.equal(t.Ops.state.note.kind, 'ok');
  assert.match(t.Ops.state.note.text, /now Only bp-pc-9/);
});

test('machine rules: a rule that moved since the dry run is shown again, not saved over; refusals are shown in plain words', async () => {
  const t = ops({ policy: policyFixture() });
  await t.click({ ops: 'pol-open', project: 'abhinavjp/unravis' });
  await t.click({ ops: 'pol-mode', mode: 'any' });
  t.answers.push({ ok: true, message: 'Dry run.', impact: { queued: 0, stranded: [], strandedCount: 0, base: 'B1', line: 'No queued job loses its machine.' } });
  await t.click({ ops: 'pol-check' });
  assert.match(t.Ops.machinesExtra(), /No queued job loses its machine/);
  t.answers.push({ ok: false, status: 409, message: 'Refused: the rules changed.', impact: { stranded: ['z'], strandedCount: 1, base: 'B2', line: '1 queued job would have no machine.' } });
  await t.click({ ops: 'save' });
  assert.equal(t.Ops.state.edit.impact.base, 'B2'); assert.equal(t.Ops.state.edit.moved, true);
  assert.match(t.Ops.state.note.text, /rules changed while you were looking/);
  t.answers.push({ ok: false, status: 403, message: 'This page has no action key. Open the link printed by unravis-releases.', error: 'no-key' });
  await t.click({ ops: 'save' });
  assert.equal(t.Ops.state.note.kind, 'bad'); assert.match(t.Ops.state.note.text, /no action key/);
});

test('queue actions send the registry ids with the right arguments, and a refusal is shown', async () => {
  const t = ops({ queue: queueFixture() });
  await t.click({ ops: 'top', id: 'a2' });
  await t.click({ ops: 'pause' });
  await t.click({ ops: 'resume' });
  await t.click({ ops: 'cancel', id: 'a1' });
  assert.match(t.Ops.viewQueue(), /Take this job out of the queue/);
  t.type('reason', 'wrong branch');
  await t.click({ ops: 'cancel-yes', id: 'a1' });
  await t.click({ ops: 'retry', id: '9001' });
  assert.match(t.Ops.viewQueue(), /Run this job again/);
  await t.click({ ops: 'retry-yes', id: '9001' });
  assert.deepEqual(t.calls.map((c) => [c.id, c.args]), [['queue.top', { id: 'a2' }], ['queue.pause', {}], ['queue.resume', {}], ['queue.cancel', { id: 'a1', reason: 'wrong branch' }], ['queue.retry', { run: '9001' }]]);
  assert.ok(t.calls.every((c) => c.project === 'unravis'));
  t.setReply({ ok: false, status: 404, message: 'There is no such action.' });
  await t.click({ ops: 'pause' });
  assert.equal(t.Ops.state.note.kind, 'bad');
  assert.match(t.Ops.state.note.text, /Update Homestretch to use this action./);
  t.setReply({ ok: false, status: 409, message: 'That job already finished.', error: 'finished' });
  await t.click({ ops: 'top', id: 'a2' });
  assert.match(t.Ops.state.note.text, /already finished/);
});

const holdFixture = () => ({
  ciFound: true, now: NOW,
  active: [{ id: 'h1', project: 'unravis', reason: 'Demo on Friday', owner: 'nachi', state: 'active', start: NOW, end: '2026-11-28T10:00:00Z' }],
  upcoming: [{ id: 'h2', project: 'all', reason: 'Year-end freeze', owner: 'abhinav', state: 'upcoming', start: '2026-12-20T00:00:00Z', end: '2027-01-02T00:00:00Z' }],
  lifted: [{ id: 'h0', project: 'brain', reason: 'Old', owner: 'nachi', state: 'lifted', start: NOW, end: NOW, liftedBy: 'abhinav', liftReason: 'demo moved' }], ended: [],
});

test('holds: the page, the Overview line, lift with a reason, and start a hold with the chosen length', async () => {
  const t = ops({ holds: holdFixture() });
  const h = t.Ops.viewHolds();
  assert.match(h, /1 hold blocks promotion\./); assert.match(h, /<td data-l="Project">Unravis<\/td>/); assert.match(h, /Demo on Friday/); assert.match(h, /Owner: nachi/);
  assert.match(h, /data-ops="lift" data-id="h1"[^>]*>Lift hold/); assert.match(h, /data-ops="lift" data-id="h2"[^>]*>Cancel hold/); assert.match(h, /All projects/); assert.match(h, /Lifted by abhinav · demo moved/);
  assert.match(h, /Checks, the queue and candidate releases keep going/);
  assert.match(ops({ holds: Object.assign(holdFixture(), { active: [] }) }).Ops.viewHolds(), /No hold is active\.<\/b> Holds stop Promote only/);
  // The Overview lists active holds under "needs attention" (app.js), fed by Ops.activeHolds.
  assert.deepEqual(t.Ops.activeHolds().map((x) => [x.id, x.owner, x.reason]), [['h1', 'nachi', 'Demo on Friday']]);
  assert.equal(ops({ holds: Object.assign(holdFixture(), { active: [] }) }).Ops.activeHolds().length, 0);
  assert.equal(ops({}).Ops.activeHolds().length, 0);
  assert.match(read('app.js'), /Ops\.activeHolds\(\)\.map[\s\S]{0,200}Promotion held for[\s\S]{0,200}href="#\/holds">See the hold/);
  await t.click({ ops: 'lift', id: 'h1' });
  assert.match(t.Ops.viewHolds(), /Lift this hold now\?/);
  t.type('reason', 'demo moved');
  await t.click({ ops: 'lift-yes', id: 'h1' });
  assert.deepEqual(t.calls[0], { id: 'hold.lift', project: 'unravis', args: { id: 'h1', reason: 'demo moved' } });
  const f = { target: { closest: (q) => (q === '[data-ops="hold-form"]' ? {} : null) }, preventDefault() {} };
  t.type('hold-reason', '   ');
  t.sb.document.querySelector = () => null;
  t.sb.__ops.state.hold.hours = '3d';
  t.type('hold-project', 'all');
  t.type('hold-hours', '3d');
  t.type('hold-reason', 'Audit week');
  const main = {}; t.sb.document.querySelector = (q) => (q === '#main' ? main : null);
  t.Ops.bind(); main.onsubmit(f);
  for (let i = 0; i < 6; i++) await new Promise((r) => setImmediate(r));
  assert.deepEqual(t.calls[1], { id: 'hold.add', project: 'unravis', args: { all: true, until: '3d', reason: 'Audit week' } });
});

test('holds: a hold without a reason is not sent', async () => {
  const t = ops({ holds: holdFixture() });
  const main = {}; t.sb.document.querySelector = (q) => (q === '#main' ? main : null); t.Ops.bind();
  main.onsubmit({ target: { closest: () => ({}) }, preventDefault() {} });
  assert.equal(t.calls.length, 0); assert.match(t.Ops.state.note.text, /Say why/);
});

test('activity: newest first, from where, a source filter, outcome and escaped text', async () => {
  const entries = [
    { time: '2026-11-27T09:00:00Z', actor: 'cli', person: 'abhinav', action: 'queue.pause', reason: 'deploy' },
    { time: '2026-11-27T09:30:00Z', actor: 'ui', person: 'nachi', action: 'policy.set', target: 'abhinavjp/unravis', outcome: 'refused', detail: '<b>2 stranded</b>' },
    { time: '2026-11-27T09:40:00Z', actor: 'claude', action: 'hold.add', target: 'h1', reason: 'Demo' }];
  const t = ops({ activity: { ciFound: true, now: NOW, skipped: 1, order: 'oldest-first', entries } });
  let h = t.Ops.viewActivity();
  const hold = h.indexOf('put a hold on h1'), refused = h.indexOf('Refused: change not made'), paused = h.indexOf('abhinav paused the queue');
  assert.ok(hold > 0 && hold < refused && refused < paused, 'newest entry first');
  assert.match(h, /Refused: change not made\./); assert.match(h, /<span class="chip warn">Refused<\/span>/);
  assert.match(h, /Reason: &lt;b&gt;2 stranded&lt;\/b&gt;\./); assert.doesNotMatch(h, /<b>2 stranded/);
  assert.match(h, /1 line of the log could not be read and was left out/);
  assert.match(h, /Not recorded/, 'an entry with no person says so');
  assert.match(h, /<span class="chip">Claude<\/span>/); assert.match(h, /<span class="chip">Command line<\/span>/);
  await t.click({ ops: 'actor', actor: 'cli' });
  h = t.Ops.viewActivity();
  assert.match(h, /abhinav paused the queue/); assert.doesNotMatch(h, /Refused: change not made/); assert.doesNotMatch(h, /put a hold on h1/);
  await t.click({ ops: 'actor', actor: 'all' });
  const empty = ops({ activity: { ciFound: true, now: NOW, skipped: 0, entries: [] } }).Ops.viewActivity();
  assert.match(empty, /No recorded changes yet\./);
});

test('tab numbers and the Overview queue card come from the answers, and stay blank until there is one', () => {
  assert.deepEqual(Object.assign({}, ops({}).Ops.counts()), { queue: '', holds: '', activity: '' });
  const t = ops({ queue: queueFixture(), holds: holdFixture(), activity: { ciFound: true, entries: [{}, {}] } });
  assert.deepEqual(Object.assign({}, t.Ops.counts()), { queue: 3, holds: 2, activity: 2 });
  // The Overview Queue fold takes its counts line from the answer (app.js) and its detail from Ops.queueDetail.
  assert.equal(ops({}).Ops.queueDetail(), '', 'nothing to say until there is an answer');
  assert.equal(ops({ queue: { ciFound: false } }).Ops.queueDetail(), '');
  assert.equal(ops({ old: true, queue: queueFixture() }).Ops.queueDetail(), '');
  const detail = t.Ops.queueDetail();
  assert.match(detail, /A machine is free and will take it next\./, 'why the next job waits, or that it starts next');
  assert.doesNotMatch(detail, /The queue is paused/);
  const paused = Object.assign(queueFixture(), { paused: true, queued: [] });
  assert.match(ops({ queue: paused }).Ops.queueDetail(), /The queue is paused\. Nothing new starts\./);
  assert.match(read('app.js'), /const run = D\.ops\?\.queue\?\.counts\?\.running[\s\S]{0,200}const wait = D\.ops\?\.queue\?\.counts\?\.queued/);
  assert.match(read('app.js'), /fold\('overview-queue', 'Queue'[\s\S]{0,400}Open the queue[\s\S]{0,300}Ops\.queueDetail\(\)/);
});

test('every Ops button action in the markup has a handler, and the key shortcuts match the tabs', () => {
  const src = read('ops.js');
  const used = new Set([...src.matchAll(/data-ops="([\w-]+)"/g)].map((m) => m[1]));
  const handled = new Set([...src.matchAll(/case '([\w-]+)'/g)].map((m) => m[1]));
  const lone = [...used].filter((u) => !handled.has(u) && u !== 'hold-form');
  assert.deepEqual(lone, []);
  const app = read('app.js');
  assert.match(app, /q: 'queue'/); assert.match(app, /h: 'holds'/); assert.match(app, /a: 'activity'/);
  assert.match(read('index.html'), /<script src="ops.js"><\/script>/);
});

test('times in the future read as how far away they are, not "just now"', () => {
  const soon = new Date(Date.now() + 3 * 3600e3 + 60e3).toISOString();
  const h = ops({ holds: Object.assign(holdFixture(), { active: [{ id: 'h1', project: 'unravis', reason: 'Demo', owner: 'nachi', state: 'active', start: NOW, end: soon }] }) });
  const endCell = (html) => /<td class="num" data-l="Ends">([\s\S]*?)<\/td>/.exec(html)[1];
  assert.match(endCell(h.Ops.viewHolds()), />in 3 h<\/time>/);
  assert.doesNotMatch(endCell(h.Ops.viewHolds()), /just now|ago/);
  const far = new Date(Date.now() + 3 * 86400e3 + 3600e3).toISOString();
  const f = ops({ holds: Object.assign(holdFixture(), { active: [{ id: 'h1', project: 'unravis', reason: 'Demo', owner: 'nachi', state: 'active', start: NOW, end: far }] }) });
  assert.match(endCell(f.Ops.viewHolds()), />in 3 days<\/time>/);
  assert.match(endCell(f.Ops.viewHolds()), new RegExp(`datetime="${far}"`), 'the exact time stays in the tooltip and datetime');
});

test('holds: a lifted hold shows when it was lifted, not its planned end; narrow tables carry cell labels', () => {
  const fx = holdFixture(); fx.lifted[0].end = '2099-01-01T00:00:00Z'; fx.lifted[0].liftedAt = NOW;
  const h = ops({ holds: fx }).Ops.viewHolds();
  assert.doesNotMatch(h, /2099/, 'the planned end of a lifted hold is not shown as when it ended');
  assert.match(h, /Ended or lifted/);
  assert.match(h, /class="tbl qt"/); assert.match(h, /data-l="Lifted"/); assert.match(h, /data-l="Why"/);
  const a = ops({ activity: { ciFound: true, now: NOW, entries: [{ time: NOW, actor: 'ui', person: 'nachi', action: 'hold.add', target: 'h1' }] } }).Ops.viewActivity();
  assert.match(a, /class="tbl qt activity-table"/); for (const l of ['When', 'Who / From', 'Why']) assert.ok(a.includes(`data-l="${l}"`), l);
  assert.match(a, /nachi put a hold on h1/, 'what it was done to is in the sentence');
});

test('machines: the machine names in the grid open the rules dialog, and this PC finds its rules under the name "local"', () => {
  const pol = policyFixture(); pol.machines = [{ name: 'local', state: 'ready', labels: [], slots: 1, running: 0, lastSeen: NOW, seenAgo: '1 min ago', drainAsked: false, denied: [] }];
  const t = ops({ policy: pol });
  assert.match(t.Ops.machinesExtra(), /class="thbtn" data-ops="modal-rules" data-name="local"/);
  assert.match(t.Ops.machineActs({ id: 'm-9ebd7193', self: true }), /Rules…/, 'the enrolled id of this PC is matched to local');
  assert.match(t.Ops.machineActs({ id: 'm-other', self: false }), /Who may build what, below/);
});

test('server messages start with a capital letter and the impact headline is not repeated', async () => {
  const t = ops({ queue: queueFixture() });
  t.setReply({ ok: false, status: 409, message: 'that job already finished.', error: 'finished' });
  await t.click({ ops: 'top', id: 'a2' });
  assert.match(t.Ops.state.note.text, /^That job already finished/);
  t.setReply({ ok: false, status: 409, message: 'abhinavjp/unravis: any machine -> any except these: local', error: 'x' });
  await t.click({ ops: 'top', id: 'a2' });
  assert.match(t.Ops.state.note.text, /^abhinavjp\/unravis/, 'a project path is not capitalised');
  const pol = policyFixture();
  const s = ops({ policy: pol });
  s.answers.push({ ok: false, status: 409, message: 'Refused.', dryRun: true, impact: { queued: 3, base: 'b1', line: 'Unique-headline-xyz: 2 queued jobs could not run.', stranded: ['q1', 'q2'], strandedCount: 2, noMachine: 0 } });
  await s.click({ ops: 'pol-open', project: 'abhinavjp/unravis' });
  await s.click({ ops: 'pol-mode', mode: 'only' });
  await s.click({ ops: 'pol-mach', name: 'bp-pc-9' });
  await s.click({ ops: 'pol-check' });
  const d = s.Ops.machinesExtra();
  assert.equal((d.match(/2 queued jobs would have no machine/g) || []).length, 1, 'the headline appears once');
  assert.doesNotMatch(d, /Unique-headline-xyz/, 'the server line is not repeated under its own headline');
});

// W-05: the page says when its data is old. util.js and data.js run in a sandbox with a fake clock and a fake fetch, so the
// real Data.tick / loadSlow / loadFast and the real chip and note words are the code under test.
function dataSandbox(hash = '') {
  const clock = { t: Date.parse('2026-11-27T14:00:00') };
  class FakeDate extends Date { static now() { return clock.t; } }
  const net = { snapshot: 'ok', fast: 'ok', runsUrls: [], branchDown: false };
  const json = (body, status = 200) => ({ ok: status < 400, status, json: async () => body });
  const fetch = async (url) => {
    const p = String(url).split('?')[0];
    if (p === '/api/projects') return json({ projects: [{ id: 'u', name: 'Unravis', ciFound: true }] });
    if (p === '/api/snapshot') { if (net.snapshot === 'down') throw new TypeError('Failed to fetch'); return json({ at: 'x', releases: [{ version: 'rc.1' }], feeds: [] }); }
    if (net.fast === 'down') throw new TypeError('Failed to fetch');
    if (p === '/api/overview') return json({ now: 1, branches: [] });
    if (p === '/api/runs') {
      net.runsUrls.push(String(url));
      const q = new URLSearchParams(String(url).split('?')[1] || '');
      if (q.get('branch') && net.branchDown) throw new TypeError('Failed to fetch');
      return q.get('branch') ? json({ runs: [{ id: 'r1', branch: q.get('branch') }], total: 7 }) : json({ runs: [], total: 0 });
    }
    return json({ machines: [], updated: 0 });
  };
  const sb = { document: { querySelector: () => null, querySelectorAll: () => [], visibilityState: 'visible', addEventListener() {} }, Date: FakeDate, Math, isFinite, String, Array, Set, JSON, Object, Promise, Error, TypeError, URLSearchParams,
    fetch, AbortController, setTimeout, clearTimeout, setInterval: () => 0, addEventListener() {}, history: {}, sessionStorage: {}, localStorage: { getItem: () => '', setItem() {} }, location: { hash, pathname: '/', search: '' } };
  vm.createContext(sb);
  vm.runInContext(read('util.js') + '\n' + read('data.js') + '\n;globalThis.__t = { D, Data, Fresh, POLL, plainReason };', sb, { filename: 'data.js' });
  const kinds = [];
  sb.__t.Data.start((k) => kinds.push(k));
  return { ...sb.__t, clock, net, kinds };
}
const settle = () => new Promise((r) => setTimeout(r, 5));
const tick = async (h, slow) => { await h.Data.tick(slow); await settle(); };

test('W-05 loadSlow: a failed releases read keeps the old snapshot and its read time, and says why in plain words', async () => {
  const h = dataSandbox(); await settle();
  const first = h.D.snapshotAt; assert.ok(first > 0 && h.D.snapshot && h.D.snapshot.releases.length === 1);
  h.clock.t += 31000; h.net.snapshot = 'down'; await tick(h, true);
  assert.ok(h.D.snapshot, 'the old snapshot stays');
  assert.equal(h.D.snapshotAt, first, 'the read time does not move on a failed read');
  assert.match(h.D.snapshotErr, /could not reach the unravis-releases program on this PC/);
  assert.doesNotMatch(h.D.snapshotErr, /Failed to fetch/);
  h.clock.t += 31000; h.net.snapshot = 'ok'; await tick(h, true);
  assert.equal(h.D.snapshotErr, ''); assert.ok(h.D.snapshotAt > first, 'a good read moves the time and clears the error');
});

test('W-05 loadFast: a failed runs read keeps the read time; a failure that starts or ends redraws once, a repeat does not', async () => {
  const h = dataSandbox(); await settle();
  const at = h.D.at; assert.ok(at > 0);
  h.kinds.length = 0; h.clock.t += 4000; h.net.fast = 'down'; await tick(h, false);
  assert.equal(h.D.at, at); assert.match(h.D.err, /could not reach/); assert.deepEqual(Array.from(h.kinds), ['error']);
  h.kinds.length = 0; h.clock.t += 4000; await tick(h, false);
  assert.deepEqual(Array.from(h.kinds), ['tick'], 'the same failure again only repaints the header');
  h.kinds.length = 0; h.net.fast = 'ok'; await tick(h, false);
  assert.equal(h.D.err, ''); assert.deepEqual(Array.from(h.kinds), ['data'], 'recovery redraws so the note goes away');
});

test('W-05 words of a failed read: the server answer is kept, a request that never arrived is explained', () => {
  const h = dataSandbox();
  assert.equal(h.plainReason(Object.assign(new Error('The server answered 502.'), { status: 502 })), 'The server answered 502.');
  assert.doesNotMatch(h.plainReason(new TypeError('Failed to fetch')), /fetch/i);
});

test('W-05 note: names the time of the old read and the reason; Releases shows both reads, other pages only runs and machines', async () => {
  const h = dataSandbox(); await settle();
  assert.equal(h.Fresh.noteHtml('releases', h.clock.t), '', 'nothing failed: no note');
  const at = h.Fresh.clock(h.D.snapshotAt);
  h.clock.t += 61000; h.net.snapshot = 'down'; await tick(h, true);
  const rel = h.Fresh.noteHtml('releases', h.clock.t);
  assert.ok(rel.includes(`<b>Showing releases as read at ${at}.</b>`), rel);
  assert.match(rel, /Could not refresh: Homestretch could not reach the unravis-releases program on this PC\. It may have been closed\./);
  assert.match(rel, /data-check/, 'a Check again button');
  assert.equal(h.Fresh.noteHtml('overview', h.clock.t), '', 'the releases read is not a problem of the Overview page');
  h.net.fast = 'down'; await tick(h, true);
  const both = h.Fresh.noteHtml('releases', h.clock.t);
  assert.match(both, /Showing releases as read at .+ and runs and machines as read at .+\./);
  assert.equal((both.match(/class="stale-note"/g) || []).length, 1, 'one merged note, not two');
  assert.match(h.Fresh.noteHtml('machines', h.clock.t), /Showing runs and machines as read at/);
});

test('W-05 chip: shows the older read time and warns after 3 polls of either read (12 s runs, 90 s releases)', async () => {
  const h = dataSandbox(); await settle();
  assert.equal(h.POLL.warnAfter * h.POLL.fast, 12000); assert.equal(h.POLL.warnAfter * h.POLL.slow, 90000);
  const t0 = h.clock.t;
  assert.equal(h.Fresh.chip(t0 + 5000).stale, false);
  assert.match(h.Fresh.chip(t0 + 5000).text, /^Updated /);
  assert.equal(h.Fresh.chip(t0 + 12000).stale, false, 'exactly 3 poll periods is still fine');
  assert.equal(h.Fresh.chip(t0 + 13000).stale, true, 'runs older than 3 fast polls');
  // the runs read is fresh again at t0+80 s, but the releases read is 80 s old: still quiet; at 91 s it warns
  h.D.at = t0 + 80000;
  assert.equal(h.Fresh.chip(t0 + 81000).stale, false);
  const old = h.Fresh.chip(t0 + 91000);
  assert.equal(old.stale, true); assert.equal(old.text, 'Data is 2 min old', 'the age of the older read (releases)');
  assert.match(old.title, /Releases read at .+\. Runs and machines read at .+\./);
  assert.equal(h.Fresh.chip(t0 + 200000).text, 'Data is 3 min old');
});

test('W-05 wiring: the page source draws the note under the Releases heading, the chip with its warning style, and re-reads on Check again', () => {
  const app = read('app.js');
  assert.match(app, /Fresh\.noteHtml\('releases', Date\.now\(\)\)/);
  assert.match(app, /Fresh\.chip\(Date\.now\(\)\)/);
  assert.match(app, /\$\$\('\[data-check\]', main\)\.forEach/);
  assert.match(read('components.css'), /\.stale-note\{/);
  assert.match(read('components.css'), /\.fresh\.stale\{color:var\(--warn\)/);
});

// ---------- W-22 keyboard and dialogs, W-23 time limit and focus on redraw ----------
// A small fake of the parts of the document that a11y.js touches, so the real helper code is the code under test.
function fakeDom() {
  const doc = { activeElement: null, listeners: [], addEventListener(t, f) { this.listeners.push([t, f]); } };
  const el = (id, extra) => {
    const e = Object.assign({ id, offsetParent: {}, isConnected: true, removed: false, focused: false, attrs: {},
      focus() { this.focused = true; doc.activeElement = this; },
      contains(x) { return x === this || (this.kids || []).some((k) => k === x || (k.contains && k.contains(x))); },
      getAttribute(n) { return this.attrs[n]; }, getAttributeNames() { return Object.keys(this.attrs); } }, extra);
    return e;
  };
  const layer = { kids: [], toasts: [], contains(x) { return this.kids.includes(x); }, querySelector(q) { return q === '.scrim' ? this.kids[0] || null : null; },
    insertAdjacentHTML(_where, html) {
      const ctl = { dlg: el('dlg'), close: el('dlgc'), copy: el('copy') };
      ctl.dlg.kids = [ctl.copy, ctl.close];
      ctl.dlg.querySelectorAll = () => [ctl.copy, ctl.close];
      const scrim = el('scrim', { kids: [ctl.dlg, ctl.copy, ctl.close], html, ctl, remove() { layer.kids = layer.kids.filter((k) => k !== scrim); },
        querySelector(q) { return q === '#dlgc' ? ctl.close : q === '.dlg' ? ctl.dlg : null; } });
      layer.kids.push(scrim);
    } };
  doc.getElementById = (id) => (id === 'layer' ? layer : (doc.byId && doc.byId[id]) || null);
  doc.body = el('body');
  return { doc, layer, el };
}
function a11ySandbox() {
  const d = fakeDom();
  const sb = { document: d.doc, Array, String, Object };
  vm.createContext(sb);
  vm.runInContext(read('a11y.js') + '\n;globalThis.__a = A11y;', sb, { filename: 'a11y.js' });
  return { ...d, A11y: sb.__a };
}
const keyEvent = (key, extra) => { const e = Object.assign({ key, shiftKey: false, ctrlKey: false, metaKey: false, altKey: false, repeat: false, prevented: false, target: null, preventDefault() { this.prevented = true; } }, extra); return e; };

test('W-22 rows: Enter and Space both open a row; Space does not scroll the page, and keeps its own meaning on a button inside the row', () => {
  const { A11y, el } = a11ySandbox();
  const row = el('r'); const inner = el('b'); const opened = [];
  A11y.onActivate(row, (e) => opened.push(e.key));
  const space = keyEvent(' ', { target: row }); row.onkeydown(space);
  assert.deepEqual(opened, [' ']); assert.equal(space.prevented, true, 'Space is cancelled so the page does not scroll');
  const enter = keyEvent('Enter', { target: row }); row.onkeydown(enter);
  assert.deepEqual(opened, [' ', 'Enter']); assert.equal(enter.prevented, false, 'Enter is left alone');
  const onButton = keyEvent(' ', { target: inner }); row.onkeydown(onButton);
  assert.equal(opened.length, 2, 'Space on a control inside the row is that control\'s own'); assert.equal(onButton.prevented, false);
  row.onkeydown(keyEvent(' ', { target: row, ctrlKey: true })); row.onkeydown(keyEvent('a', { target: row })); row.onkeydown(keyEvent(' ', { target: row, repeat: true }));
  assert.equal(opened.length, 2, 'a shortcut, another key or a held key does not open the row');
});

test('W-22 rows: every clickable row in app.js goes through the one helper, and no row listens for Enter alone', () => {
  const app = read('app.js');
  assert.equal((app.match(/A11y\.onActivate\(tr, (open|pick)\)/g) || []).length, 2, 'the run rows and the release rows');
  assert.doesNotMatch(app, /tr\.onkeydown\s*=/, 'a row key handler written by hand');
  assert.match(html, /<script src="a11y\.js"><\/script>\s*<script src="appearance\.js">/, 'a11y.js loads before the files that use it');
});

test('W-22 dialog: focus goes to the Close button, Tab and Shift+Tab stay inside, Escape closes and focus returns to what opened it', () => {
  const { A11y, doc, layer, el } = a11ySandbox();
  const opener = el('opener'); doc.activeElement = opener;
  const s = A11y.Layer.open('<div class="scrim">', { focus: '#dlgc' });
  assert.equal(A11y.Layer.isOpen(), true); assert.equal(doc.activeElement, s.ctl.close, 'focus moves into the dialog');
  const press = (shiftKey) => { const e = keyEvent('Tab', { shiftKey }); A11y.Layer.onTab(e); return e.prevented; };
  assert.equal(press(false), true); assert.equal(doc.activeElement, s.ctl.copy, 'Tab from the last control wraps to the first');
  assert.equal(press(true), true); assert.equal(doc.activeElement, s.ctl.close, 'Shift+Tab from the first control wraps to the last');
  assert.equal(press(true), false, 'Shift+Tab between controls is left to the browser');
  doc.activeElement = opener; assert.equal(press(false), true); assert.equal(doc.activeElement, s.ctl.copy, 'focus behind the dialog is pulled back in');
  assert.equal(A11y.Layer.escape(), true, 'Escape closes it and says so'); assert.equal(A11y.Layer.isOpen(), false);
  assert.equal(opener.focused, true); assert.equal(doc.activeElement, opener, 'focus returns to the element that opened the dialog');
  assert.equal(A11y.Layer.escape(), false, 'Escape with nothing open is left for the page'); assert.equal(layer.kids.length, 0);
});

test('W-22 dialog: a second dialog keeps the first opener, onClose runs once, and a redrawn opener is found again by its data- attributes', () => {
  const { A11y, doc, el } = a11ySandbox();
  const row = (v) => el('', { attrs: { 'data-dlg': 'promote', 'data-v': v }, tagName: 'BUTTON' });
  const old = row('1.0.0-rc.2'); doc.activeElement = old;
  doc.body.contains = () => true;
  let closed = 0;
  A11y.Layer.open('a', { onClose: () => { closed++; } });
  A11y.Layer.open('b');
  assert.equal(closed, 1, 'replacing a dialog runs the first one\'s onClose'); assert.equal(A11y.Layer.isOpen(), true);
  old.isConnected = false; // the page was redrawn while the dialog was open
  const fresh = row('1.0.0-rc.2'); doc.body.querySelector = (q) => (q === 'button[data-dlg="promote"][data-v="1.0.0-rc.2"]' ? fresh : null);
  assert.equal(A11y.Layer.close(), true);
  assert.equal(fresh.focused, true, 'focus goes to the same button in the new page, not to nothing');
});

test('W-22 dialogs in app.js: both use the shared helper, carry role, aria-modal and a label, and Escape asks the helper first', () => {
  const app = read('app.js');
  assert.equal((app.match(/A11y\.Layer\.open\(/g) || []).length, 2, 'the release action dialog and the keyboard list');
  assert.equal((app.match(/role="dialog" aria-modal="true" aria-labelledby="dlgt"/g) || []).length, 2);
  assert.match(app, /if \(A11y\.Layer\.escape\(\)\) return;/);
  assert.doesNotMatch(app, /\$\('#layer'\)\.innerHTML\s*=/, 'nothing wipes the layer (and its toasts) by hand any more');
});

test('W-23 focusKey: a control without an id is found again by its tag and data- attributes', () => {
  const { A11y, doc, el } = a11ySandbox();
  const root = { contains: (x) => x !== doc.body, querySelector: null };
  const withId = el('lq'); assert.deepEqual(JSON.parse(JSON.stringify(A11y.focusKey(withId, root))), { id: 'lq' });
  const tr = el('', { tagName: 'TR', attrs: { 'data-href': '#/run/a"b', 'data-q': 'x'.repeat(200) } });
  assert.equal(A11y.focusKey(tr, root).sel, 'tr[data-href="#/run/a\\"b"]', 'a long search text is not part of the key, quotes are escaped');
  assert.equal(A11y.focusKey(el('', { tagName: 'DIV' }), root), null, 'nothing to find it by');
  assert.equal(A11y.focusKey(doc.body, root), null);
  assert.equal(A11y.focusBack({ sel: '[' }, { querySelector() { throw new Error('bad selector'); } }), null, 'a bad selector never throws');
});

test('W-23 render: focus and scroll are noted before the redraw and restored after; an unchanged page is not rewritten', () => {
  const app = read('app.js');
  const i = app.indexOf('function render()'); const body = app.slice(i, app.indexOf('function landOnSection'));
  assert.match(body, /A11y\.focusKey\(active, main\)/); assert.match(body, /A11y\.focusBack\(where, main\)/);
  assert.match(body, /const scroll = samePage \? \[scrollX, scrollY\] : null/); assert.match(body, /scrollTo\(scroll\[0\], scroll\[1\]\)/);
  assert.match(body, /if \(!\(samePage && markup === lastMarkup\)\) main\.innerHTML = markup;/);
  assert.ok(body.indexOf('main.innerHTML = markup') < body.indexOf('A11y.focusBack(where, main)'), 'restored after the markup is written');
});

// The time limit: a fetch that never answers is cut off by an AbortController. Timers are fake, so no test waits 20 seconds.
function timeoutSandbox() {
  const timers = []; const aborted = []; let calls = [];
  class FakeAbort { constructor() { this.signal = { aborted: false, listeners: [], addEventListener(_t, f) { this.listeners.push(f); } }; } abort() { this.signal.aborted = true; this.signal.listeners.forEach((f) => f()); aborted.push(1); } }
  const fetch = (url, opts) => { calls.push({ url, opts }); return new Promise((_ok, bad) => { opts.signal.addEventListener('abort', () => bad(Object.assign(new Error('The operation was aborted.'), { name: 'AbortError' }))); }); };
  const sb = { document: { querySelector: () => null, querySelectorAll: () => [], visibilityState: 'visible', addEventListener() {} }, Date, Math, isFinite, String, Array, Set, JSON, Object, Promise, Error, TypeError, URLSearchParams,
    fetch, AbortController: FakeAbort, setTimeout: (f, ms) => { timers.push({ f, ms, live: true }); return timers.length - 1; }, clearTimeout: (n) => { if (timers[n]) timers[n].live = false; },
    setInterval: () => 0, addEventListener() {}, history: {}, sessionStorage: {}, localStorage: { getItem: () => '', setItem() {} }, location: { hash: '', pathname: '/', search: '' } };
  vm.createContext(sb);
  vm.runInContext(read('util.js') + '\n' + read('data.js') + '\n;globalThis.__t = { D, Data, LIMIT, plainReason };', sb, { filename: 'data.js' });
  return { ...sb.__t, timers, aborted, calls: () => calls };
}

test('W-23 time limit: a read that never answers is cut off after 20 seconds (60 for the releases read) with a plain message', async () => {
  const h = timeoutSandbox();
  assert.equal(h.LIMIT.read, 20000); assert.equal(h.LIMIT.snapshot, 60000);
  const p = h.Data.api('/api/runs', { project: 'u' });
  const q = h.Data.api('/api/snapshot');
  assert.deepEqual(h.timers.map((t) => t.ms), [20000, 60000], 'the two reads get their own limits');
  assert.equal(h.calls()[0].opts.signal.aborted, false);
  h.timers[0].f(); // the 20 seconds pass for the first read only
  await assert.rejects(p, (e) => e.message === 'The server did not answer in time.' && e.timedOut === true);
  assert.equal(h.calls()[1].opts.signal.aborted, false, 'the slower releases read is still waiting');
  assert.equal(h.plainReason(Object.assign(new Error('The server did not answer in time.'), { timedOut: true })), 'The server did not answer in time.', 'the message is shown as it is');
  h.timers[1].f(); await assert.rejects(q, /did not answer in time/);
});

test('W-23 time limit: a read that answers clears its timer, and a timed out poll frees the next one with the old data kept', async () => {
  const h = timeoutSandbox();
  h.D.snapshot = { releases: [{ version: 'rc.1' }] }; h.D.snapshotAt = 123;
  const tick = h.Data.tick(true);
  await new Promise((r) => setImmediate(r));
  const live = h.timers.filter((t) => t.live); assert.ok(live.length >= 2, 'the projects and snapshot reads are waiting');
  live.forEach((t) => t.f());
  await tick;
  assert.match(h.D.snapshotErr, /did not answer in time/); assert.equal(h.D.snapshotAt, 123); assert.ok(h.D.snapshot, 'the old snapshot stays');
  assert.equal(h.timers.filter((t) => t.live).length, 0, 'no timer is left behind');
  const next = h.Data.tick(true); await new Promise((r) => setImmediate(r));
  assert.ok(h.calls().length > 2, 'the next poll starts instead of waiting for a hung one for good');
  h.timers.filter((t) => t.live).forEach((t) => t.f()); await next;
});

test('branch runs: the poll asks for the branch with own=1 and keeps the page and the total', async () => {
  const h = dataSandbox('#/runs?branch=develop'); await settle();
  const asked = h.net.runsUrls.filter((u) => /branch=develop/.test(u));
  assert.ok(asked.length >= 1, 'the branch read is made');
  assert.match(asked[0], /own=1/); assert.match(asked[0], /limit=200/);
  assert.equal(h.D.branchRuns.develop.total, 7); assert.equal(h.D.branchRuns.develop.runs.length, 1);
});

test('branch runs: no branch in the address, no branch read', async () => {
  const h = dataSandbox('#/runs'); await settle();
  assert.equal(h.net.runsUrls.filter((u) => /branch=/.test(u)).length, 0);
  assert.equal(Object.keys(h.D.branchRuns).length, 0);
});

test('branch runs: a failed read drops the old entry instead of showing stale counts', async () => {
  const h = dataSandbox('#/runs?branch=develop'); await settle();
  assert.ok(h.D.branchRuns.develop);
  h.net.branchDown = true; assert.equal(await h.Data.loadBranch(), true, 'losing the entry is a change');
  assert.equal(h.D.branchRuns.develop, undefined);
  assert.equal(await h.Data.loadBranch(), false, 'a repeat failure changes nothing');
});

test('branch runs: odd branch names are plain keys and never touch Object.prototype', async () => {
  for (const name of ['__proto__', 'constructor', 'toString']) {
    const h = dataSandbox('#/runs?branch=' + name); await settle();
    assert.equal(Object.getPrototypeOf(h.D.branchRuns), null, 'the map has no prototype to pollute (' + name + ')');
    assert.equal(({}).total, undefined); assert.equal(({}).runs, undefined);
  }
});

// BL-891: the Overview shows how many pull requests in a row agree with GitHub, for all branches and for each base branch.
function streakRowsFn() {
  const src = read('app.js');
  const a = src.indexOf('const streakRows = (s) => {');
  const b = src.indexOf('\n  };\n', a);
  assert.ok(a > 0 && b > a, 'streakRows is in app.js');
  const esc = (x) => String(x).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  return vm.runInNewContext('(esc) => {' + src.slice(a, b + 5).replace(/^const streakRows = /, 'return ') + '}', {})(esc);
}

test('BL-891 streak rows: all branches first, then develop, then other bases, each as N of the gate', () => {
  const rows = streakRowsFn()({ gate: 20, streak: 3, streakByBase: { master: 0, develop: 5, 'release/1': 2 } });
  const labels = [...rows.matchAll(/class="streak-label">([^<]*)</g)].map((m) => m[1]);
  assert.deepEqual(labels, ['All branches', 'Into develop', 'Into master', 'Into release/1']);
  assert.match(rows, /5 of 20 in a row agree/); assert.match(rows, /None in a row yet\./);
  assert.equal((rows.match(/<i class="on">/g) || []).length, 3 + 5 + 0 + 2);
  assert.doesNotMatch(rows, /\sstyle=/);
});

test('BL-891 streak rows: an old report without streakByBase shows only All branches; a met gate says so; a long streak stops at the gate', () => {
  const f = streakRowsFn();
  const none = f({ gate: 20, streak: 0 });
  assert.equal((none.match(/class="streak-label"/g) || []).length, 1);
  const met = f({ gate: 20, streak: 25, gateMet: true, streakByBase: { develop: 25 } });
  assert.match(met, /Gate met/); assert.match(met, /20 of 20/); assert.doesNotMatch(met, /25 of/);
});

test('BL-891 streak rows: a branch name is escaped, never written as markup', () => {
  const rows = streakRowsFn()({ gate: 20, streak: 0, streakByBase: { '<img src=x>': 1 } });
  assert.doesNotMatch(rows, /<img/); assert.match(rows, /&lt;img/);
});
