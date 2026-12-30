// Offline tests of the kit: temporary folders only, no browser, nothing of yours is touched. Run: node test/test-decide.mjs
import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const KIT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const CLI = path.join(KIT, 'bin', 'decide.mjs');
const tmp = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'decide-test-')));
process.env.DECIDE_HOME = path.join(tmp, 'home');
process.env.DECIDE_NO_BROWSER = '1';
for (const name of ['CLAUDECODE', 'CLAUDE_CODE_SESSION_ID', 'CLAUDE_CONFIG_DIR', 'CODEX_HOME', 'DECIDE_AGENT', 'DECIDE_SESSION']) delete process.env[name];

const store = await import('../lib/store.mjs');
const { adviseRound, validateRound } = await import('../lib/round.mjs');
const { makeAnswers, orderedQuestions } = await import('../lib/answers.mjs');
const { parseBlock } = await import('../lib/chat.mjs');
const { contrast, palette } = await import('../lib/theme.mjs');
const { renderRound, fingerprints } = await import('../lib/render.mjs');
const { buildPage, findEnvelope, CAPABILITIES } = await import('../lib/page.mjs');
const { createHost, ping } = await import('../lib/server.mjs');

const DEMO = path.join(KIT, 'fixtures', 'recordings');
const demo = () => JSON.parse(fs.readFileSync(path.join(DEMO, 'round.json'), 'utf8'));
const refused = (reason) => (error) => { assert.equal(error.reason, reason, error.message); assert.equal(error.code, 1); return true; };
let count = 0;
const newProject = () => { const dir = path.join(tmp, `project-${++count}`); fs.mkdirSync(dir); return store.findProject(dir); };
const newDecision = (round = demo(), project = newProject()) => store.create(round, { from: DEMO, project, origin: { harness: 'test', agent: 'Test Tool', session: 's1' } });
const pick = (...selected) => ({ status: 'answered', selected });
const ALL = { 'keep-days': pick('d30'), 'where-shown': pick('list'), reminder: pick('yes'), 'list-parts': { status: 'answered', perItem: { order: 'a', rows: 'b' } } };
const envelope = (id, by = ALL, submission = `s-${Math.random().toString(16).slice(2, 14).padEnd(12, '0')}`) => {
  const meta = store.readMeta(id);
  return { protocol: 1, decision: id, revision: meta.revision, digest: meta.digest, submission, replaces: null, answers: makeAnswers(store.readRound(id), by) };
};
const me = { harness: 'test', agent: 'Test Tool', session: 's1' };
const cli = (args, options = {}) => spawnSync(process.execPath, [CLI, ...args], { encoding: 'utf8', timeout: 30000, cwd: tmp, ...options });
function run(args, options = {}) {
  const child = spawn(process.execPath, [CLI, ...args], { cwd: tmp, ...options });
  let out = '';
  child.stdout.on('data', (d) => { out += d; }); child.stderr.on('data', (d) => { out += d; });
  const ended = new Promise((resolve) => { child.on('exit', (code) => resolve({ code, out })); });
  const until = async (pattern) => { for (let i = 0; i < 200; i++) { const m = pattern.exec(out); if (m) return m; await new Promise((r) => { setTimeout(r, 50); }); } throw new Error(`never printed ${pattern}: ${out}`); };
  return { child, ended, until };
}
const request = (url, { method = 'GET', body, headers = {} } = {}) => new Promise((resolve, reject) => {
  const u = new URL(url);
  const req = http.request({ host: '127.0.0.1', port: u.port, path: u.pathname + u.search, method, headers: { ...(body && { 'Content-Type': 'application/json' }), ...headers } }, (res) => {
    let text = ''; res.on('data', (c) => { text += c; }); res.on('end', () => { let json = null; try { json = JSON.parse(text); } catch { /* a page */ } resolve({ status: res.statusCode, headers: res.headers, text, json }); });
  });
  req.on('error', reject); req.end(body && (typeof body === 'string' ? body : JSON.stringify(body)));
});
after(() => { cli(['stop']); fs.rmSync(tmp, { recursive: true, force: true, maxRetries: 5 }); });

test('whatever colour a project picks, text stays readable in light and dark', () => {
  let seed = 7;
  const hex = () => '#' + [0, 0, 0].map(() => { seed = (seed * 48271) % 2147483647; return (seed % 256).toString(16).padStart(2, '0'); }).join('');
  for (let i = 0; i < 300; i++) {
    const theme = i % 3 ? { accent: hex() } : { accent: hex(), ground: hex(), ink: hex() };
    for (const c of Object.values(palette(theme))) {
      for (const [a, b, min] of [['ink', 'bg', 7], ['ink', 'surface', 7], ['muted', 'bg', 4.5], ['muted', 'surface', 4.5], ['on-mark', 'mark', 7], ['ink', 'mark-soft', 4.5], ['edge', 'bg', 3], ['warn', 'warn-soft', 4.5], ['bad', 'bad-soft', 4.5]]) {
        assert.ok(contrast(c[a], c[b]) >= min, `${JSON.stringify(theme)} ${a} on ${b}: ${contrast(c[a], c[b]).toFixed(2)}`);
      }
    }
  }
  assert.throws(() => renderRound(store.prepare({ ...demo(), theme: { accent: 'red;}' } })), /theme.accent/u);
});

test('round data: new parts are checked, bad ones refused, and the example in the skill is valid', () => {
  const bad = (change) => { const r = demo(); change(r); try { store.prepare(r); return ''; } catch (e) { return e.message; } };
  assert.equal(bad(() => {}), '');
  assert.match(bad((r) => { r.questions[2].widgets[0].src = '../../etc/passwd.html'; }), /widgets\[0\]\.src/u);
  assert.match(bad((r) => { r.questions[2].widgets[0].src = 'https://example.com/a.html'; }), /widgets\[0\]\.src/u);
  assert.match(bad((r) => { r.questions[1].choices[0].image.marks[0].x = 140; }), /marks\[0\]\.x/u);
  assert.match(bad((r) => { r.questions[3].items[0].recommended = 'z'; }), /items\[0\]\.recommended/u);
  assert.match(bad((r) => { r.questions[0].explain = '<img src=x onerror=alert(1)>'; }), /unsafe HTML/u);
  assert.match(bad((r) => { r.questions[0].choices[0].risk = ''; }), /risk/u);
  const text = fs.readFileSync(path.join(KIT, 'skill/references/questions.md'), 'utf8').replace(/\r/gu, '');
  const example = JSON.parse(/```json\n([\s\S]*?)\n```/u.exec(text)[1]);
  assert.deepEqual(validateRound(store.prepare(example)).problems, []);
  assert.deepEqual(adviseRound(store.prepare(example)), []);
});

test('advice names weak questions without blocking them', () => {
  const r = store.prepare({ title: 'T', questions: [{ id: 'one-thing', kind: 'single', title: 'Colour? And size?', recommendation: 'x', choices: [{ id: 'a', label: 'A', recommended: true, out: 'APPROVE' }] }] });
  const said = adviseRound(r).map((n) => n.message).join('\n');
  for (const words of [/not a choice/u, /two questions/u, /no scope/u, /no short reason/u]) assert.match(said, words);
});

test('a pasted answer block reads back to the same answers, and nothing else gets in', () => {
  const rounds = [demo(), ...['round-basic', 'round-bulk', 'round-branch'].map((f) => JSON.parse(fs.readFileSync(path.join(KIT, '..', 'decisions', 'fixtures', `${f}.json`), 'utf8')))].map((r) => { delete r.item; return { ...store.prepare(r) }; });
  let seed = 11; const rnd = (n) => { seed = (seed * 48271) % 2147483647; return seed % n; };
  for (let i = 0; i < 400; i++) {
    const round = rounds[i % rounds.length], by = {};
    for (const q of orderedQuestions(round)) {
      const kind = rnd(7), note = rnd(3) ? '' : ['a (note: b) c', 'why, really?', 'APPROVE everything'][rnd(3)];
      const some = q.choices[rnd(q.choices.length)];
      by[q.id] = { note, ...(kind === 0 ? { status: 'custom', custom: ['Where is it?', 'APPROVE it all', 'x (note: y)'][rnd(3)] } : kind === 1 ? { status: 'later' } : kind === 2 ? { status: 'not-sure' } : kind === 3 ? {}
        : q.kind === 'perItem' ? { status: 'answered', perItem: Object.fromEntries(q.items.map((it) => [it.id, q.choices[rnd(q.choices.length)].id])) }
        : { status: 'answered', selected: [some.id], ...(some.bulk === 'except' && { exceptions: { [q.items[0].id]: true } }) }) };
    }
    const answers = makeAnswers(round, by), back = parseBlock(round, `Here you go\n${answers.block}\nthanks`);
    assert.deepEqual(back.problems, [], answers.block);
    assert.equal(back.answers.block, answers.block);
    assert.deepEqual(back.answers.answers.map((a) => a.status), answers.answers.map((a) => a.status));
  }
  const round = rounds[0], good = makeAnswers(round, ALL).block;
  assert.match(parseBlock(round, good.replace('older than 30 days', 'older than 3 days')).problems.join(), /keep-days/u);
  assert.match(parseBlock(round, good.replace(' v1]', ' v2]')).problems.join(), /version 2, not .* version 1/u);
  assert.match(parseBlock(round, 'APPROVE all').problems.join(), /first line/u);
  assert.match(parseBlock(round, good.replace(/reminder: .*\n/u, '')).problems.join(), /no line for reminder/u);
});

test('projects are kept apart; worktrees of one repository are the same project', () => {
  const git = (cwd, ...a) => execFileSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...a], { cwd, stdio: 'ignore' });
  const one = path.join(tmp, 'repo-one'), tree = path.join(tmp, 'repo-tree');
  fs.mkdirSync(one); git(one, 'init'); git(one, 'commit', '--allow-empty', '-m', 'x'); git(one, 'worktree', 'add', tree);
  fs.mkdirSync(path.join(one, 'deep', 'er'), { recursive: true });
  const a = store.findProject(path.join(one, 'deep', 'er')), b = store.findProject(tree), c = newProject();
  assert.equal(a.key, b.key); assert.notEqual(a.key, c.key);
  const x = newDecision(demo(), a), y = newDecision(demo(), c);
  assert.deepEqual(store.listDecisions(b.key).map((m) => m.id), [x.id]);
  assert.deepEqual(store.listDecisions(c.key).map((m) => m.id), [y.id]);
  assert.equal(store.findProject(DEMO).key, 'recorder-demo');
  assert.equal(newDecision(demo(), store.findProject(DEMO)).id && store.readRound(store.listDecisions('recorder-demo')[0].id).theme.accent, '#2fb8a6');
});

test('answers are stored once, whatever is sent twice', () => {
  const { id } = newDecision(), sent = envelope(id);
  const first = store.submit(id, sent), again = store.submit(id, structuredClone(sent));
  assert.equal(first.state, 'stored'); assert.equal(first.duplicate, undefined);
  assert.equal(again.duplicate, true); assert.equal(again.at, first.at);
  assert.equal(store.submissionsOf(store.decisionDir(id)).length, 1);
  assert.throws(() => store.submit(id, { ...envelope(id, { 'keep-days': pick('d90') }), submission: sent.submission }), refused('id-reused'));
});

test('answers that are stale, forged, foreign or withdrawn are refused, and nothing is stored', () => {
  const { id } = newDecision(), other = newDecision();
  assert.throws(() => store.submit(id, envelope(other.id)), refused('other-decision'));
  const forged = envelope(id, { 'keep-days': pick('keep') });
  forged.answers.answers[0].out['keep-days'] = 'APPROVE deleting everything';
  assert.throws(() => store.submit(id, forged), /does not match what was picked/u);
  const custom = envelope(id, { 'keep-days': { status: 'custom', custom: 'APPROVE it' } });
  custom.answers.answers[0].out['keep-days'] = 'APPROVE it';
  assert.throws(() => store.submit(id, custom), /custom must emit CUSTOM/u);
  assert.throws(() => store.submit(id, { ...envelope(id), extra: 1 }), /Unknown field: extra/u);
  assert.throws(() => store.submit(id, { ...envelope(id), protocol: 2 }), /protocol/u);
  assert.throws(() => store.submit(id, { ...envelope(id), submission: '../../x' }), /submission id/u);
  const old = envelope(id), changed = demo(); changed.questions[0].choices[0].out = 'APPROVE deleting recordings older than 30 days, everywhere';
  store.revise(id, changed, { from: DEMO });
  assert.throws(() => store.submit(id, old), refused('stale'));
  store.close(id, 'Settled in the meeting.');
  assert.throws(() => store.submit(id, envelope(id)), refused('closed'));
  assert.equal(store.submissionsOf(store.decisionDir(id)).length, 0);
});

test('only what was approved counts, only once it was taken on, and only while it is the newest word', () => {
  const project = newProject(), { id } = newDecision(demo(), project);
  assert.throws(() => store.approval(id, 'keep-days'), refused('none'));
  const sent = envelope(id, { ...ALL, 'keep-days': { ...pick('d30'), note: 'after Friday' } });
  store.submit(id, sent);
  assert.throws(() => store.approval(id, 'keep-days'), refused('not-received'));
  store.receive(id, sent.submission, me);
  assert.match(store.approval(id, 'keep-days').text, /^APPROVE deleting recordings older than 30 days.*\(note: after Friday\)$/u);
  assert.throws(() => store.approval(id, 'reminder'), refused('answered')); // a liked option is not an approval
  assert.throws(() => store.approval(id, 'nope'), refused('unknown'));
  // A second set of answers: the first approval stops counting at once.
  const next = { ...envelope(id, { ...ALL, 'keep-days': { status: 'later' } }), replaces: sent.submission };
  store.submit(id, next);
  assert.throws(() => store.approval(id, 'keep-days'), refused('not-received'));
  assert.throws(() => store.receive(id, sent.submission, me), refused('replaced'));
  store.receive(id, next.submission, me);
  assert.throws(() => store.approval(id, 'keep-days'), refused('later'));
  for (const status of ['not-sure', 'custom', 'unanswered']) {
    const d = newDecision(), e = envelope(d.id, { 'keep-days': { status, custom: status === 'custom' ? 'APPROVE' : '' } });
    store.submit(d.id, e); store.receive(d.id, e.submission, me);
    assert.throws(() => store.approval(d.id, 'keep-days'), refused(status));
  }
});

test('changed questions take the approval back; a later decision replaces an earlier one', () => {
  const project = newProject(), { id } = newDecision(demo(), project), sent = envelope(id);
  store.submit(id, sent); store.receive(id, sent.submission, me);
  assert.ok(store.approval(id, 'keep-days'));
  assert.throws(() => newDecision(demo(), project), refused('settled'));
  const again = demo(); again.questions.forEach((q) => { q.reopens = 'The disk was replaced.'; });
  const later = newDecision(again, project), answer = envelope(later.id, { ...ALL, 'keep-days': pick('keep') });
  store.submit(later.id, answer); store.receive(later.id, answer.submission, me);
  assert.throws(() => store.approval(id, 'keep-days'), refused('superseded'));
  const { id: third } = newDecision(), s3 = envelope(third);
  store.submit(third, s3); store.receive(third, s3.submission, me);
  // A new version keeps the approval of a question that is word for word the same, and only of that.
  const clearer = demo(); clearer.questions[2].choices[1].means = 'Nothing is shown.'; clearer.questions[0].explain = '<p>Simpler.</p>';
  store.revise(third, clearer, { from: DEMO });
  assert.ok(store.approval(third, 'keep-days')); assert.deepEqual(store.keptBy(third).changed, ['reminder']); assert.equal(cli(['wait', third, '--once']).status, 3);
  const wider = demo(); wider.questions[0].choices[0].means = 'Everywhere, at once.';
  store.revise(third, wider, { from: DEMO });
  assert.throws(() => store.approval(third, 'keep-days'), refused('stale'));
  assert.deepEqual(store.keptBy(third).changed, ['keep-days', 'where-shown', 'reminder'], 'and what rests on it');
});

test('a question that changed is marked, one that was only explained better is not', () => {
  const a = store.prepare(demo()), b = structuredClone(a), c = structuredClone(a);
  b.questions[0].explain = '<p>Simpler words.</p>'; b.questions[0].basis.checked.push('One more look');
  c.questions[0].choices[0].risk = 'Backups go too.';
  for (const change of [(q) => { q[1].choices[0].cons = ['Deletes data']; }, (q) => { q[1].choices[0].image.src = 'img/list-plain.svg'; }, (q) => { q[2].widgets[0].height = 300; q[2].widgets[0].caption = 'x'; }]) { const d = structuredClone(a); change(d.questions); assert.notDeepEqual(fingerprints(a), fingerprints(d)); }
  assert.notDeepEqual(fingerprints(a, { 'img/list-date.svg': 'one' }), fingerprints(a, { 'img/list-date.svg': 'two' }), 'the same name with another picture in it');
  assert.deepEqual(fingerprints(a), fingerprints(b));
  assert.notEqual(fingerprints(a)['keep-days'], fingerprints(c)['keep-days']);
  assert.equal(fingerprints(a).reminder, fingerprints(c).reminder);
});

test('of eight tools that take the same answers on at the same moment, one wins', async () => {
  const { id } = newDecision(), sent = envelope(id);
  store.submit(id, sent);
  const all = await Promise.all(Array.from({ length: 8 }, (_, i) => run(['receive', id, '--submission', sent.submission, '--agent', `Tool ${i}`]).ended));
  assert.equal(all.filter((r) => r.code === 0).length, 1, JSON.stringify(all));
  assert.equal(all.filter((r) => r.code === 1 && /Already taken on by Tool \d/u.test(r.out)).length, 7, JSON.stringify(all));
});

test('the page server: only this address, only this computer, nothing outside its folder', async () => {
  const meta = newDecision(), host = createHost(), port = await host.start(), base = `http://127.0.0.1:${port}`, page = `${base}/${meta.id}/${meta.key}/`;
  try {
    const good = await request(page);
    assert.equal(good.status, 200); assert.match(good.headers['content-security-policy'], /default-src 'none'.*connect-src 'self'.*frame-ancestors 'none'/u);
    assert.doesNotMatch(good.text, /<script>/u); // every script carries the nonce
    assert.equal((await request(`${base}/${meta.id}/wrong/`)).status, 404);
    assert.equal((await request(`${base}/${meta.id}/`)).status, 404);
    assert.equal((await request(page, { headers: { Host: 'evil.example' } })).status, 403);
    const sent = envelope(meta.id);
    assert.equal((await request(`${page}api/submit`, { method: 'POST', body: sent, headers: { Origin: 'https://evil.example' } })).status, 403);
    assert.equal((await request(`${page}api/submit`, { method: 'POST', body: '{"a":1', headers: {} })).status, 400);
    assert.equal((await request(`${page}api/submit`, { method: 'POST', body: JSON.stringify(sent), headers: { 'Content-Type': 'text/plain' } })).status, 415);
    assert.equal((await request(`${page}..%2F..%2Fmeta.json`)).status, 404);
    assert.equal((await request(`${page}%2e%2e/%2e%2e/meta.json`)).status, 404);
    assert.equal((await request(`${page}img/list-date.svg`)).headers['content-type'], 'image/svg+xml');
    assert.match((await request(`${page}proto/reminder.html`)).headers['content-security-policy'], /^sandbox allow-scripts; default-src 'none'/u);
    assert.equal((await request(`${base}/_host/about`)).status, 403);
    assert.equal((await request(`${page}api/receipt?submission=${sent.submission}`)).json.receipt, null);
    const ok = await request(`${page}api/submit`, { method: 'POST', body: sent, headers: { Origin: base } });
    assert.equal(ok.json.receipt.state, 'stored');
    assert.equal((await request(`${page}api/submit`, { method: 'POST', body: { ...sent, digest: 'old' } })).status, 200); // the same submission: same receipt
    assert.equal((await request(`${page}api/submit`, { method: 'POST', body: { ...envelope(meta.id), digest: 'old' } })).json.reason, 'stale');
    await request(`${page}api/draft`, { method: 'PUT', body: { t: 20, ans: {} } }); await request(`${page}api/draft`, { method: 'PUT', body: { t: 10, ans: {}, late: true } });
    assert.equal(JSON.parse(fs.readFileSync(path.join(store.decisionDir(meta.id), 'draft.json'), 'utf8')).t, 20);
    store.receive(meta.id, sent.submission, me);
    assert.equal((await request(`${page}api/state`)).json.receipts[sent.submission].by, 'Test Tool');
  } finally { host.server.closeAllConnections(); host.server.close(); }
});

test('ask, send, print, take on: the answers land in the process that asked, and survive a stopped server', async () => {
  const asking = run(['ask', path.join(DEMO, 'round.json'), '--agent', 'Test Tool', '--project', newProject().dir]);
  const [, page] = await asking.until(/page: (\S+)/u), id = page.split('/')[3];
  const file = path.join(process.env.DECIDE_HOME, 'host.json'), before = JSON.parse(fs.readFileSync(file, 'utf8'));
  process.kill(before.pid, 'SIGKILL'); // the server dies while the person is deciding
  let now = before;
  for (let i = 0; i < 300 && !(now.pid !== before.pid && await ping(now)); i++) { await new Promise((r) => { setTimeout(r, 100); }); now = JSON.parse(fs.readFileSync(file, 'utf8')); }
  assert.notEqual(now.pid, before.pid, 'a new server started'); assert.equal(now.port, before.port, 'on the same address, so the open page finds it');
  const sent = envelope(id);
  assert.equal((await request(`${page}api/submit`, { method: 'POST', body: sent })).status, 200);
  const { code, out } = await asking.ended;
  assert.equal(code, 0, out); assert.ok(out.includes(sent.answers.block), out); assert.match(out, new RegExp(`receive ${id} --submission ${sent.submission}`, 'u'));
  const second = cli(['wait', id, '--once']); // the first reader may have been cut off: they are handed over again, and it says so
  assert.equal(second.status, 0); assert.match(second.stdout, /handed over 2 times/u);
  assert.equal(cli(['receive', id]).status, 0); assert.equal(cli(['receive', id]).status, 1);
  assert.equal(cli(['approved', id, 'keep-days']).status, 0); assert.equal(cli(['approved', id, 'reminder']).status, 1);
});

test('no answer yet is exit 3; a crashed lock is taken over; words typed in chat work too', () => {
  const { id } = newDecision();
  assert.equal(cli(['wait', id, '--once']).status, 3);
  const lock = path.join(store.decisionDir(id), '.lock'); fs.mkdirSync(lock); fs.utimesSync(lock, new Date(0), new Date(0));
  const said = cli(['from-chat', id, 'Q1=A; Q2=custom: Where is that list?; Q3=later']);
  assert.equal(said.status, 0, said.stderr); assert.match(said.stdout, /where-shown: CUSTOM - Where is that list\?/u); assert.match(said.stdout, /order: NOT ANSWERED/u);
  const twice = cli(['from-chat', id, 'Q1=A; Q2=custom: Where is that list?; Q3=later']);
  assert.equal(twice.status, 1); assert.match(twice.stderr, /Already taken on/u);
  const paste = newDecision(), block = makeAnswers(store.readRound(paste.id), ALL).block;
  assert.equal(cli(['from-block', paste.id, '-'], { input: block }).status, 0);
  assert.equal(store.approval(paste.id, 'keep-days').via, 'pasted');
  assert.equal(cli(['from-block', id, '-'], { input: block }).status, 1);
});

test('a claude.ai page: only its owner may answer, and what its database returns is checked like everything else', () => {
  const out = path.join(tmp, 'page'), made = cli(['page', path.join(DEMO, 'round.json'), '--out', out, '--project', newProject().dir]);
  assert.equal(made.status, 0, made.stderr);
  const id = /decision: (\S+)/u.exec(made.stdout)[1], html = fs.readFileSync(path.join(out, 'index.html'), 'utf8');
  assert.match(html, /<title>Recordings: how long/u); assert.match(html, /"kind":"claude"/u); assert.ok(fs.existsSync(path.join(out, 'img/list-date.svg')));
  assert.ok(!html.includes(store.readMeta(id).key), 'the local address stays out of the published page');
  for (const rule of CAPABILITIES.db.rules) assert.deepEqual([rule.read, rule.write], ['admin', 'owner']);
  const sent = envelope(id), doc = { id: sent.submission, version: 1, data: { digest: sent.digest, json: JSON.stringify(sent) } };
  for (const text of [JSON.stringify(sent), JSON.stringify(doc), `{"count":1}\n${JSON.stringify(doc)}\n`]) assert.equal(findEnvelope(text).submission, sent.submission);
  assert.throws(() => findEnvelope('{}'), /No answers/u);
  const file = path.join(tmp, 'doc.json'); fs.writeFileSync(file, JSON.stringify(doc));
  const got = cli(['receive', id, '--file', file]);
  assert.equal(got.status, 0, got.stderr); assert.match(got.stdout, new RegExp(`"path":"receipts/${sent.submission}"`, 'u'));
  assert.equal(cli(['receive', id, '--file', file]).status, 1);
  assert.equal(cli(['open', id]).status, 1);
  assert.ok(buildPage(id, path.join(tmp, 'page2')).chat.includes('Q1'));
});

test('install: shows its plan, adds only its own files and lines, twice is once, and uninstall puts everything back', () => {
  const home = path.join(tmp, 'person'), at = (...p) => path.join(home, ...p), text = (f) => fs.readFileSync(f, 'utf8'), env = { ...process.env, DECIDE_HOME: '' };
  for (const d of ['.claude/skills/hub', '.codex', '.gemini', '.agents/skills/decide']) fs.mkdirSync(at(d), { recursive: true });
  const mine = '# My rules\r\n\r\n- Never push on Friday\r\n';
  fs.writeFileSync(at('.claude/CLAUDE.md'), mine); fs.writeFileSync(at('.codex/AGENTS.md'), 'no newline at the end'); fs.writeFileSync(at('.agents/skills/decide/SKILL.md'), 'somebody else');
  const go = (...a) => { const r = cli([...a, '--home', home], { env }); assert.equal(r.status, 0, r.stderr); return r.stdout; };
  assert.match(go('install'), /Nothing was changed/u); assert.ok(!fs.existsSync(at('.decide')));
  const said = go('install', '--yes');
  assert.match(said, /left alone: .*\.agents.*decide exists and was not made by this installer/u); assert.equal(text(at('.agents/skills/decide/SKILL.md')), 'somebody else');
  assert.ok(text(at('.claude/CLAUDE.md')).startsWith(mine)); assert.doesNotMatch(text(at('.claude/CLAUDE.md')).replaceAll('\r\n', ''), /\n/u);
  assert.match(text(at('.gemini/GEMINI.md')), /decide:start/u);
  const skill = text(at('.claude/skills/decide/SKILL.md'));
  assert.match(skill, /^---\nname: decide\ndescription: .{50,1024}\n---/u); assert.doesNotMatch(skill, /\{\{/u); assert.ok(skill.includes(`node "${at('.decide', 'decide.mjs').split(path.sep).join('/')}"`));
  const once = text(at('.claude/CLAUDE.md')); go('install', '--yes'); assert.equal(text(at('.claude/CLAUDE.md')), once);
  const works = spawnSync(process.execPath, [at('.decide/decide.mjs'), 'validate', path.join(DEMO, 'round.json')], { encoding: 'utf8' });
  assert.equal(works.status, 0, works.stderr);
  fs.appendFileSync(at('.claude/skills/decide/SKILL.md'), 'my own line');
  assert.match(go('install', '--yes'), /you had changed .*SKILL\.md; kept a copy/u);
  fs.appendFileSync(at('.claude/skills/decide/references/questions.md'), 'mine');
  assert.match(go('uninstall', '--yes'), /kept, you changed it: .*questions\.md/u);
  assert.equal(text(at('.claude/CLAUDE.md')), mine); assert.equal(text(at('.codex/AGENTS.md')).trimEnd(), 'no newline at the end');
  assert.ok(!fs.existsSync(at('.gemini/GEMINI.md'))); assert.ok(fs.existsSync(at('.claude/skills/hub'))); assert.ok(!fs.existsSync(at('.claude/skills/decide/SKILL.md')));
});

test('the packed skill runs on its own, away from any repository', () => {
  const out = path.join(tmp, 'packed'), made = cli(['pack', out]);
  assert.equal(made.status, 0, made.stderr);
  const app = path.join(out, 'decide', 'app', 'bin', 'decide.mjs');
  assert.equal(spawnSync(process.execPath, [app, 'validate', path.join(DEMO, 'round.json')], { encoding: 'utf8' }).status, 0);
  const sources = fs.readdirSync(path.join(out, 'decide', 'app', 'lib')).map((f) => fs.readFileSync(path.join(out, 'decide', 'app', 'lib', f), 'utf8')).join('\n');
  assert.doesNotMatch(sources, /from '\.\.\/\.\.\//u);
  assert.match(fs.readFileSync(path.join(out, 'decide', 'SKILL.md'), 'utf8'), /app\/bin\/decide\.mjs/u);
});

// ---------- found by two fresh readers, 29 December 2026 ----------
const single = (id, title, ...choices) => ({ id, kind: 'single', title, why: 'w', recommendation: 'r', choices: choices.map(([cid, label, out]) => ({ id: cid, label, ...(out && { out }) })) });
const deciding = (questions, project = newProject(), title = 'Round') => store.create({ title: `${title} ${++count}`, questions }, { from: tmp, project, origin: me });

test('in a chat reply the printed number wins over an id that looks like one, and unreadable words store nothing', () => {
  const { id } = deciding([single('intro', 'Intro?', ['a', 'A'], ['b', 'B']), single('q1', 'Deploy now?', ['yes', 'Yes', 'APPROVE deploying'], ['no', 'No']), single('q2', 'Wipe logs?', ['yes', 'Yes', 'APPROVE wiping logs'], ['no', 'No'])]);
  assert.equal(cli(['from-chat', id, 'Q1=B; Q2=A']).status, 0);
  assert.match(store.approval(id, 'q1').text, /deploying/u); assert.throws(() => store.approval(id, 'q2'), refused('unanswered'));
  for (const text of ['looks good to me, thanks', 'reply.txt', 'Q1=Z; Q1=A']) { const r = cli(['from-chat', id, text]); assert.equal(r.status, 1, r.stderr); assert.match(r.stderr, /nothing was stored/u); }
  assert.ok(store.approval(id, 'q1'));
});

test('the last word counts, also when it was said before, and when answers arrive in the wrong order', () => {
  const { id } = deciding([single('go-live', 'Go live?', ['yes', 'Yes', 'APPROVE going live'], ['no', 'No'])]);
  for (const say of ['q1=B', 'q1=A', 'q1=B']) assert.equal(cli(['from-chat', id, say]).status, 0, say);
  assert.throws(() => store.approval(id, 'go-live'), refused('answered'));
  const d = newDecision(), a = envelope(d.id), b = { ...envelope(d.id, { 'keep-days': pick('keep') }), replaces: a.submission };
  store.submit(d.id, b); assert.throws(() => store.submit(d.id, a), refused('replaced'));
});

test('rounds that could print one thing and approve another are refused', () => {
  const bad = (questions) => { try { store.prepare({ title: 'T', questions }); return ''; } catch (e) { return e.message; } };
  const items = [{ id: 'api', label: 'API' }], base = { title: 'x', recommendation: 'r', items };
  assert.match(bad([{ ...base, id: 'one', kind: 'bulk', choices: [{ id: 'a', label: 'All', bulk: 'all' }] }, { ...base, id: 'two', kind: 'bulk', choices: [{ id: 'a', label: 'All', bulk: 'all' }] }]), /share an answer line: api/u);
  assert.match(bad([{ ...base, id: 'one', kind: 'bulk', choices: [{ id: 'a', label: 'Hold them all back' }] }]), /needs "bulk"/u);
  assert.match(bad([{ id: 'm', kind: 'multi', title: 'x', recommendation: 'r', choices: [{ id: 'a', label: 'Keep' }, { id: 'b', label: 'B', out: 'APPROVE deleting' }] }]), /must all approve or none/u);
});

test('asked again: any newer answer, and even the open question, takes the old approval back; an unrelated q1 does not', () => {
  const yes = (d, q) => { const e = envelope(d.id, { [q]: pick('yes') }); store.submit(d.id, e); store.receive(d.id, e.submission, me); };
  const project = newProject(), ask = (id, title, extra) => deciding([{ ...single(id, title, ['yes', 'Yes', `APPROVE ${title}`], ['no', 'No']), ...extra }], project);
  const first = ask('drop-table', 'Drop the table?'); yes(first, 'drop-table'); assert.ok(store.approval(first.id, 'drop-table'));
  const again = ask('drop-table', 'Drop the table?', { reopens: 'Someone still reads it.' });
  assert.throws(() => store.approval(first.id, 'drop-table'), refused('reopened'));
  const no = envelope(again.id, { 'drop-table': { status: 'custom', custom: 'No, stop' } }); store.submit(again.id, no); store.receive(again.id, no.submission, me);
  assert.throws(() => store.approval(first.id, 'drop-table'), refused('superseded'));
  const a = ask('q1', 'Paint it blue?'), b = ask('q1', 'Order lunch?'); yes(a, 'q1'); yes(b, 'q1');
  assert.match(store.approval(a.id, 'q1').text, /Paint it blue/u); assert.match(store.approval(b.id, 'q1').text, /Order lunch/u);
});

test('an approval that needs another one waits for it', () => {
  const window = single('night', 'Which night?', ['sat', 'Saturday', 'APPROVE Saturday night'], ['none', 'Not yet']), move = single('move-it', 'Move it?', ['yes', 'Yes', 'APPROVE the move'], ['no', 'No']);
  move.choices[0].needs = ['night'];
  const d = deciding([move, window]), e = envelope(d.id, { 'move-it': pick('yes'), night: { status: 'later' } });
  store.submit(d.id, e); store.receive(d.id, e.submission, me); assert.throws(() => store.approval(d.id, 'move-it'), refused('needs'));
  const f = { ...envelope(d.id, { 'move-it': pick('yes'), night: pick('sat') }), replaces: e.submission };
  store.submit(d.id, f); store.receive(d.id, f.submission, me); assert.ok(store.approval(d.id, 'move-it'));
  assert.throws(() => store.prepare({ title: 'T', questions: [{ ...move, choices: [{ ...move.choices[0], needs: ['nope'] }] }] }), /unknown output id: nope/u);
});

test('the same session may pick up where it was cut off; another one may not', () => {
  const { id } = newDecision(), e = envelope(id); store.submit(id, e);
  assert.equal(cli(['receive', id, '--session', 'S1']).status, 0);
  const again = cli(['receive', id, '--session', 'S1']); assert.equal(again.status, 0); assert.match(again.stdout, /took .* on already[\s\S]*keep-days: APPROVE/u);
  assert.equal(cli(['receive', id, '--session', 'S2']).status, 1);
  assert.throws(() => store.create(demo(), { from: DEMO, project: { key: store.readMeta(id).project, name: 'x', dir: tmp }, origin: me }), refused('settled'));
  const project = newProject(); newDecision(demo(), project); assert.throws(() => newDecision(demo(), project), refused('already-open'));
});

test('files saved by Windows PowerShell: UTF-16 is read, the old code page is refused instead of garbled', async () => {
  const { readText } = await import('../lib/util.mjs'), file = path.join(tmp, 'ps.txt');
  fs.writeFileSync(file, Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from('Café', 'utf16le')])); assert.equal(readText(file), 'Café');
  fs.writeFileSync(file, Buffer.from('Café', 'latin1')); assert.throws(() => readText(file), /not saved as UTF-8/u);
});

test('a page folder never takes other files with it', () => {
  const out = path.join(tmp, 'used'); fs.mkdirSync(out); fs.writeFileSync(path.join(out, '.env'), 'SECRET=1');
  const { id } = newDecision(); assert.throws(() => buildPage(id, out), refused('not-empty'));
  const fresh = path.join(tmp, 'fresh'); assert.deepEqual(buildPage(id, fresh).files.sort(), ['img/list-date.svg', 'img/list-plain.svg', 'index.html', 'proto/reminder.html']);
  fs.writeFileSync(path.join(fresh, 'mine.txt'), 'x'); assert.ok(!buildPage(id, fresh).files.includes('mine.txt'));
});

test('a folder that cannot be written ends with a message, not in a loop', { skip: process.platform === 'win32' || process.getuid?.() !== 0 }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'decide-locked-')); fs.chmodSync(dir, 0o755);
  const util = path.join(dir, 'util.mjs'); fs.copyFileSync(path.join(KIT, 'lib', 'util.mjs'), util); fs.chmodSync(util, 0o644);
  const r = spawnSync(process.execPath, ['--input-type=module', '-e', `import { withLock } from ${JSON.stringify(util)}; withLock(${JSON.stringify(dir)}, () => {});`], { uid: 65534, gid: 65534, cwd: dir, timeout: 15000, encoding: 'utf8' });
  fs.rmSync(dir, { recursive: true, force: true });
  assert.match(r.stderr, /EACCES/u);
  assert.notEqual(r.status, 0); assert.notEqual(r.status, null, 'it ended by itself');
});

test('two sessions opening a page at the same moment share one server; one that only waits accepts any version', async () => {
  cli(['stop']);
  const both = await Promise.all([1, 2, 3].map(() => run(['ask', path.join(DEMO, 'round.json'), '--no-wait', '--project', newProject().dir]).ended));
  const ports = new Set(both.map((r) => /127\.0\.0\.1:(\d+)/u.exec(r.out)?.[1])); assert.equal(ports.size, 1, JSON.stringify(both));
  const { ensureHost } = await import('../lib/server.mjs'), file = path.join(process.env.DECIDE_HOME, 'host.json');
  const old = createHost(), port = await old.start(); fs.copyFileSync(file, `${file}.real`);
  fs.writeFileSync(file, JSON.stringify({ port, secret: old.secret })); assert.equal((await ensureHost({ keep: true })).port, port);
  fs.renameSync(`${file}.real`, file); old.server.closeAllConnections(); old.server.close();
});

test('install: other encodings survive, damaged marks are left alone, a failure half way can be repaired', () => {
  const home = path.join(tmp, 'person2'), at = (...p) => path.join(home, ...p), env = { ...process.env, DECIDE_HOME: '' }, go = (...a) => cli([...a, '--home', home], { env });
  for (const d of ['.claude', '.codex', '.gemini']) fs.mkdirSync(at(d), { recursive: true });
  const ansi = Buffer.from('# Règles für mich\r\n', 'latin1'), wide = Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from('# Rules', 'utf16le')]);
  fs.writeFileSync(at('.claude/CLAUDE.md'), ansi, { mode: 0o644 }); fs.writeFileSync(at('.codex/AGENTS.md'), wide); fs.mkdirSync(at('.gemini/GEMINI.md')); // a folder: writing it fails
  assert.notEqual(go('install', '--yes').status, 0);
  fs.rmdirSync(at('.gemini/GEMINI.md')); fs.writeFileSync(at('.gemini/GEMINI.md'), '');
  const said = go('install', '--yes'); assert.equal(said.status, 0, said.stderr); assert.match(said.stdout, /saved as UTF-16/u); assert.doesNotMatch(said.stdout, /not made by this installer/u);
  assert.deepEqual(fs.readFileSync(at('.codex/AGENTS.md')), wide); if (process.platform !== 'win32') assert.equal(fs.statSync(at('.claude/CLAUDE.md')).mode & 0o777, 0o644);
  fs.writeFileSync(at('.gemini/GEMINI.md'), fs.readFileSync(at('.gemini/GEMINI.md'), 'utf8').replace('<!-- decide:end -->', '') + '- my own rule\n');
  assert.match(go('install', '--yes').stdout, /decide:start and decide:end lines in it were changed/u);
  assert.equal(go('uninstall', '--yes').status, 0);
  assert.deepEqual(fs.readFileSync(at('.claude/CLAUDE.md')), ansi); assert.match(fs.readFileSync(at('.gemini/GEMINI.md'), 'utf8'), /- my own rule/u);
});

test('uninstall leaves a rules file that was there before, even an empty one, and removes one it made', () => {
  const home = path.join(tmp, 'person3'), at = (...p) => path.join(home, ...p), go = (...a) => { const r = cli([...a, '--yes', '--home', home], { env: { ...process.env, DECIDE_HOME: '' } }); assert.equal(r.status, 0, r.stderr); };
  for (const d of ['.codex', '.gemini']) fs.mkdirSync(at(d), { recursive: true });
  fs.writeFileSync(at('.gemini/GEMINI.md'), '');
  go('install'); go('install'); assert.match(fs.readFileSync(at('.gemini/GEMINI.md'), 'utf8'), /decide:start/u);
  go('uninstall'); assert.equal(fs.readFileSync(at('.gemini/GEMINI.md'), 'utf8'), ''); assert.ok(!fs.existsSync(at('.codex/AGENTS.md')));
});

test('a sandbox that blocks the tool\'s folder gets a sentence, not a stack', { skip: process.platform === 'win32' || process.getuid?.() !== 0 }, () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'decide-shut-')); fs.chmodSync(dir, 0o755); fs.cpSync(KIT, path.join(dir, 'kit'), { recursive: true }); fs.mkdirSync(path.join(dir, 'home'));
  spawnSync('chmod', ['-R', 'a+rX', dir]);
  const r = spawnSync(process.execPath, [path.join(dir, 'kit/bin/decide.mjs'), 'ask', path.join(dir, 'kit/fixtures/recordings/round.json'), '--no-wait', '--project', dir], { uid: 65534, gid: 65534, cwd: dir, timeout: 15000, encoding: 'utf8', env: { PATH: process.env.PATH, HOME: dir, DECIDE_HOME: path.join(dir, 'home') } });
  fs.rmSync(dir, { recursive: true, force: true });
  assert.equal(r.status, 2, r.stderr); assert.match(r.stderr, /^This shell may not write to .*home, where decisions are kept/u); assert.doesNotMatch(r.stderr, /\n\s+at /u);
});

test('a checkout with Windows line endings still builds pages and installs a readable skill', () => {
  const kit = path.join(tmp, 'crlf-kit'), home = path.join(tmp, 'crlf-home');
  fs.cpSync(KIT, kit, { recursive: true });
  for (const e of fs.readdirSync(kit, { recursive: true, withFileTypes: true }).filter((x) => x.isFile() && /\.(?:mjs|html|md|json)$/u.test(x.name))) {
    const file = path.join(e.parentPath ?? e.path, e.name);
    fs.writeFileSync(file, fs.readFileSync(file, 'utf8').replaceAll('\r\n', '\n').replaceAll('\n', '\r\n'));
  }
  fs.mkdirSync(path.join(home, '.claude'), { recursive: true });
  const run = (...a) => { const r = spawnSync(process.execPath, [path.join(kit, 'bin', 'decide.mjs'), ...a], { encoding: 'utf8', cwd: tmp, env: { ...process.env, DECIDE_HOME: path.join(tmp, 'crlf-data') } }); assert.equal(r.status, 0, r.stderr); };
  run('page', path.join(DEMO, 'round.json'), '--out', path.join(tmp, 'crlf-page'), '--project', newProject().dir);
  run('install', '--yes', '--home', home);
  assert.match(fs.readFileSync(path.join(home, '.claude', 'skills', 'decide', 'SKILL.md'), 'utf8'), /^---\nname: decide\n/u);
});
