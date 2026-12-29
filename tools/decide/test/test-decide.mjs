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
  store.revise(third, demo(), { from: DEMO }); // even the same words again: a new version needs its own answers
  assert.throws(() => store.approval(third, 'keep-days'), refused('stale'));
  assert.equal(store.outcome(third).waiting, false);
});

test('a question that changed is marked, one that was only explained better is not', () => {
  const a = store.prepare(demo()), b = structuredClone(a), c = structuredClone(a);
  b.questions[0].explain = '<p>Simpler words.</p>'; b.questions[0].basis.checked.push('One more look');
  c.questions[0].choices[0].risk = 'Backups go too.';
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
