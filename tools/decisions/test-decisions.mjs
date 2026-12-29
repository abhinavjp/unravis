// Offline tests: temp dirs only, no browser. Run: node tools/decisions/test-decisions.mjs
import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { FactoryError } from '../factory/lib/cli-util.mjs';
import { init, readState } from '../factory/lib/state.mjs';
import { validateRound } from './lib/round.mjs';
import { extractRound, renderRound } from './lib/render.mjs';
import { makeAnswers, validateAnswers } from './lib/answers.mjs';
import { chatText, parseChat } from './lib/chat.mjs';
import { startServer } from './lib/serve.mjs';
import * as store from './lib/store.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const CLI = path.join(here, 'decisions.mjs');
const load = (name) => JSON.parse(fs.readFileSync(path.join(here, 'fixtures', name), 'utf8'));
const clone = (value) => structuredClone(value);
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'decisions-test-'));
after(() => fs.rmSync(tmp, { recursive: true, force: true }));

function newRoot(items = ['demo-item']) {
  const root = fs.mkdtempSync(path.join(tmp, 'root-'));
  for (const item of items) init(root, item, `Demo ${item}`);
  return root;
}
function cli(root, ...args) {
  const run = spawnSync(process.execPath, [CLI, '--root', root, ...args], { encoding: 'utf8', timeout: 30000 });
  // A run that hangs is killed after 30 s and fails here, rather than holding the test for ever.
  if (run.error?.code === 'ETIMEDOUT') assert.fail(`decisions ${args.join(' ')} did not finish within 30 s`);
  if (run.error) throw run.error;
  return { code: run.status, out: run.stdout, err: run.stderr };
}
function problemsOf(round) {
  return validateRound(round).problems.map((p) => `${p.path} ${p.message}`).join('\n');
}
function request(port, method, urlPath, { headers = {}, body } = {}) {
  return new Promise((resolve) => {
    const req = http.request({ host: '127.0.0.1', port, method, path: urlPath, headers }, (res) => {
      let text = '';
      res.on('data', (chunk) => { text += chunk; });
      res.on('end', () => resolve({ status: res.statusCode, text }));
    });
    req.on('error', (error) => resolve({ status: 0, text: error.code }));
    req.end(body);
  });
}
const json = (value) => JSON.stringify(value);
const JSON_TYPE = { 'Content-Type': 'application/json' };
const answersPath = (root, id = 'R1') => path.join(root, '.forge', 'demo-item', 'decisions', `${id}.answers.json`);
const withDemoItem = (round) => ({ ...clone(round), item: 'demo-item' });
const stored = (root, fixture = 'round-basic.json') => store.publish(root, 'demo-item', load(fixture));

// ---------- validator ----------
const basic = load('round-basic.json');
const bulk = load('round-bulk.json');
const claudeRound = () => ({
  ...clone(basic), origin: 'claude-asks', because: 'Choose a direction.',
  questions: basic.questions.map((q) => ({ ...clone(q), because: `Reason for ${q.id}.` })),
});
assert.equal(problemsOf(basic), '');
assert.equal(problemsOf(bulk), '');
assert.equal(validateRound(basic).warnings.length, 0);

// Older hand-built rounds: numeric round id, per-choice star ratings, a visual HTML field. They must stay valid.
const legacy = clone(basic);
legacy.rounds[0].id = 1;
legacy.questions[0].visual = '<div class="vis3"><div class="vcol">A</div></div>';
legacy.questions[0].choices[0].ratings = [['Security', 2], ['Simple', 4]];
assert.equal(problemsOf(legacy), '');
assert.match(renderRound(legacy), /window.WIZARD = /u);

let bad = clone(basic); delete bad.questions[0].recommendation;
assert.match(problemsOf(bad), /questions\[0\]\.recommendation/u);
bad = clone(basic); bad.questions[1].id = 'q-color';
assert.match(problemsOf(bad), /duplicate question id: q-color/u);
bad = clone(basic); bad.rounds[0].questionIds.pop();
assert.match(problemsOf(bad), /question q-sizes is in no round/u);
bad = clone(basic); bad.questions[0].visual = '<p>hi</p><script>alert(1)</script>';
assert.match(problemsOf(bad), /questions\[0\]\.visual/u);
bad = clone(basic); bad.questions[0].visual = '<img src=x onerror=alert(1)>';
assert.match(problemsOf(bad), /questions\[0\]\.visual/u);
bad = clone(basic); bad.questions[0].why = 'a <script> b';
assert.match(problemsOf(bad), /questions\[0\]\.why/u);
bad = clone(basic); bad.questions[0].choices[1].id = 'blue';
assert.match(problemsOf(bad), /duplicate choice id/u);
bad = clone(basic); bad.questions[0].choices[1].recommended = true;
assert.match(problemsOf(bad), /at most one recommended/u);
bad = clone(basic); bad.questions[0].widgets[0].src = 'missing-key';
assert.match(problemsOf(bad), /widgets\[0\]\.src/u);
bad = clone(basic); bad.questions[1].choices = [];
assert.match(problemsOf(bad), /questions\[1\]\.choices/u);
bad = clone(basic); delete bad.questions[2].items;
assert.match(problemsOf(bad), /requires at least one item/u);
bad = clone(basic); bad.deps[0].ids.push('NOPE');
assert.match(problemsOf(bad), /unknown output id/u);
bad = clone(basic); bad.images.big = 'data:image/png;base64,' + 'A'.repeat(6 * 1024 * 1024);
assert.match(problemsOf(bad), /6 MB/u);
bad = clone(basic); bad.rounds[0].questionIds = ['q-color'];
assert.equal(problemsOf(bad).includes('q-extras is in no round'), true);
bad = clone(basic); bad.questions.pop(); bad.rounds[0].questionIds.pop(); bad.deps = [];
assert.equal(problemsOf(bad), '');
assert.equal(validateRound(bad).warnings.length, 1, '2 questions in a round is only a warning');

// ---------- render ----------
const html = renderRound(basic);
assert.deepEqual(extractRound(html), basic);
const tricky = clone(basic); tricky.title = 'a </script><b>x</b> \u2028 \u2029 $& end';
const trickyHtml = renderRound(tricky);
assert.equal(trickyHtml.includes('</script><b>'), false);
assert.equal(trickyHtml.includes('\u2028'), false);
assert.deepEqual(extractRound(trickyHtml), tricky);
assert.throws(() => renderRound(bad = { ...basic, questions: [] }), FactoryError);
for (const [, code] of html.matchAll(/<script>([\s\S]*?)<\/script>/gu)) new vm.Script(code); // page script parses
for (const testid of ['save', 'saved', 'copy', 'block', 'start', 'to-final']) assert.ok(html.includes(`'${testid}'`) || html.includes(`"${testid}"`), testid);
assert.ok(html.includes('window.__DECISIONS__'));

// ---------- recordDecision ----------
{
  const root = newRoot();
  const { recordDecision } = await import('../factory/lib/state.mjs');
  recordDecision(root, 'demo-item', '.forge/demo-item/decisions/R1.answers.json', '1 answered, 0 not-sure, 0 unanswered');
  const state = readState(root, 'demo-item');
  assert.deepEqual(state.decisions, [{ ref: '.forge/demo-item/decisions/R1.answers.json', summary: '1 answered, 0 not-sure, 0 unanswered' }]);
  assert.equal(state.history.at(-1).event, 'decision recorded');
  assert.throws(() => recordDecision(root, 'demo-item', '', 'x'), FactoryError);
}

// ---------- publish / revisions / build ----------
{
  const root = newRoot();
  const first = stored(root);
  assert.equal(first.roundId, 'R1'); assert.equal(first.revision, 1);
  assert.equal(store.publish(root, 'demo-item', load('round-bulk.json')).roundId, 'R2');
  const again = store.publish(root, 'demo-item', load('round-basic.json'), { roundId: 'R1' });
  assert.equal(again.revision, 2);
  const dir = path.join(root, '.forge', 'demo-item', 'decisions');
  assert.equal(JSON.parse(fs.readFileSync(path.join(dir, 'R1.r1.round.json'), 'utf8')).revision, 1);
  assert.equal(JSON.parse(fs.readFileSync(path.join(dir, 'R1.round.json'), 'utf8')).revision, 2);
  assert.throws(() => store.publish(root, 'demo-item', load('round-basic.json'), { roundId: 'R9' }), (e) => e.code === 1);
  assert.throws(() => store.publish(root, 'other-item', load('round-basic.json')), (e) => e.code === 1); // no .forge/other-item
  assert.throws(() => store.publish(root, 'demo-item', { ...load('round-basic.json'), item: 'other-item' }), (e) => e.code === 1);
  assert.equal(cli(root, 'publish', 'other-item', path.join(here, 'fixtures/round-basic.json')).code, 1);
  const built = cli(root, 'build', 'demo-item', 'R1');
  assert.equal(built.code, 0);
  const file = built.out.trim();
  assert.equal(file, path.join(dir, 'R1.html'));
  assert.equal(extractRound(fs.readFileSync(file, 'utf8')).revision, 2);
  const pub = cli(root, 'publish', 'demo-item', path.join(here, 'fixtures/round-bulk.json'));
  assert.equal(pub.code, 0); assert.match(pub.out.trim(), /R3\.round\.json$/u);
  assert.equal(cli(root, 'validate', path.join(here, 'fixtures/round-basic.json')).code, 0);
  assert.equal(cli(root, 'nonsense').code, 2);
  assert.equal(cli(root, 'status').code, 0);
  assert.match(cli(root, 'status', 'demo-item').out, /R1 r2 \| 0\/3 answered/u);
}

// ---------- answers validation + never-approval ----------
{
  const round = withDemoItem({ ...basic, roundId: 'R1', revision: 1 });
  const all = makeAnswers(round, {});
  assert.deepEqual(validateAnswers(all, round), []);
  assert.ok(all.answers.every((a) => a.status === 'unanswered'));
  const outs = all.answers.flatMap((a) => Object.values(a.out));
  assert.ok(outs.every((text) => text.startsWith('NOT ANSWERED (not approved)')), outs.join('|'));
  const unsure = makeAnswers(round, { 'q-color': { status: 'not-sure' }, 'q-sizes': { status: 'not-sure' } });
  assert.ok(Object.values(unsure.answers[0].out).every((t) => t.startsWith('NOT SURE')));
  assert.equal(unsure.block.includes('BLUE'), false);
  assert.deepEqual(validateAnswers(unsure, round), []);
  assert.deepEqual(validateAnswers(load('answers-basic.json'), round), []);
  const forged = clone(all); forged.answers[0].out['OUT-COLOR'] = 'BLUE';
  assert.match(JSON.stringify(validateAnswers(forged, round)), /unanswered must emit/u);
  const noText = makeAnswers(round, { 'q-color': { status: 'custom', custom: 'x' } }); noText.answers[0].custom = '';
  assert.match(JSON.stringify(validateAnswers(noText, round)), /custom answer text is required/u);
  const dupe = clone(all); dupe.answers.push(clone(dupe.answers[0]));
  assert.match(JSON.stringify(validateAnswers(dupe, round)), /appears twice/u);
  const missing = clone(all); missing.answers.pop();
  assert.match(JSON.stringify(validateAnswers(missing, round)), /q-sizes is missing/u);
  const badSel = clone(all); badSel.answers[0].status = 'answered'; badSel.answers[0].selected = ['purple'];
  assert.match(JSON.stringify(validateAnswers(badSel, round)), /existing choice ids/u);
  const big = clone(all); big.block = 'x'.repeat(1024 * 1024);
  assert.match(JSON.stringify(validateAnswers(big, round)), /1 MB/u);
  const bulkRound = withDemoItem({ ...bulk, roundId: 'R1', revision: 1 });
  assert.deepEqual(validateAnswers(load('answers-bulk.json'), bulkRound), []);
}

// ---------- serve ----------
{
  const root = newRoot();
  stored(root);
  const server = await startServer({ root, item: 'demo-item', roundId: 'R1', timeoutMin: 1 });
  const { port } = server;
  const own = { Host: `127.0.0.1:${port}` };
  assert.match(server.url, /^http:\/\/127\.0\.0\.1:\d+\/$/u);
  const page = await request(port, 'GET', '/');
  assert.equal(page.status, 200);
  assert.equal(extractRound(page.text).roundId, 'R1');
  assert.deepEqual(JSON.parse((await request(port, 'GET', '/api/ping')).text), { ok: true });
  assert.equal((await request(port, 'GET', '/nope')).status, 404);
  assert.equal((await request(port, 'GET', '/api/answers')).status, 404);

  const good = load('answers-basic.json');
  const stale = { ...clone(good), revision: 2 };
  const res = await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json(stale) });
  assert.equal(res.status, 409);
  assert.match(JSON.parse(res.text).error, /revision/u);
  assert.equal((await request(port, 'POST', '/api/answers', { headers: { 'Content-Type': 'text/plain' }, body: json(good) })).status, 415);
  assert.equal((await request(port, 'POST', '/api/answers', { headers: { ...JSON_TYPE, Origin: 'http://evil.example' }, body: json(good) })).status, 403);
  assert.equal((await request(port, 'POST', '/api/answers', { headers: { ...JSON_TYPE, Host: 'evil.example' }, body: json(good) })).status, 403);
  assert.equal((await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: '{nope' })).status, 400);
  const huge = await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json({ pad: 'x'.repeat(1100 * 1024) }) });
  assert.ok(huge.status === 413 || huge.status === 0, `oversize got ${huge.status}`);
  const invalid = clone(good); invalid.answers[0].status = 'answered'; invalid.answers[0].selected = [];
  assert.equal((await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json(invalid) })).status, 400);
  // A request path that URL cannot read is refused; it must not throw out of the handler and end the server.
  assert.equal((await request(port, 'GET', '//[')).status, 400);
  assert.equal((await request(port, 'GET', '/api/ping')).status, 200, 'a bad path does not stop the server');
  // A body that names no round (an array, or an object with no roundId) is not a round mismatch: it gets the plain 400.
  for (const body of [[], [clone(good)], (({ roundId, ...rest }) => rest)(clone(good))]) {
    const bad = await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json(body) });
    assert.equal(bad.status, 400, bad.text);
    assert.match(JSON.parse(bad.text).error, /round id/iu, bad.text);
  }
  // The page serves R1: valid answers for another round of the item are not stored by it.
  stored(root); // R2
  const otherRound = makeAnswers(store.readRound(root, 'demo-item', 'R2'));
  const other = await request(port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json(otherRound) });
  assert.equal(other.status, 409, other.text);
  assert.match(JSON.parse(other.text).error, /round R1, not R2/u);
  assert.equal(fs.existsSync(answersPath(root, 'R2')), false, 'answers for another round are not stored');
  assert.equal(fs.existsSync(answersPath(root)), false, 'nothing written by refused posts');
  assert.deepEqual(readState(root, 'demo-item').decisions, []);

  const ok = await request(port, 'POST', '/api/answers', {
    headers: { ...JSON_TYPE, ...own, Origin: `http://127.0.0.1:${port}` }, body: json(good) });
  assert.equal(ok.status, 200);
  assert.equal(JSON.parse(ok.text).path, answersPath(root));
  assert.equal(await Promise.race([server.done, new Promise((r) => setTimeout(() => r('hung'), 3000))]), 'submitted');
  assert.deepEqual(JSON.parse(fs.readFileSync(answersPath(root), 'utf8')), good);
  const { decisions, history } = readState(root, 'demo-item');
  assert.equal(decisions.length, 1);
  assert.deepEqual(decisions[0], { ref: '.forge/demo-item/decisions/R1.answers.json', summary: '3 answered, 0 not-sure, 0 unanswered' });
  assert.equal(history.at(-1).event, 'decision recorded');
  assert.equal((await request(port, 'GET', '/api/ping')).status, 0, 'server stopped');
  assert.match(cli(root, 'status', 'demo-item').out, /R1 r1 \| 3\/3 answered/u);

  const keeper = await startServer({ root, item: 'demo-item', roundId: 'R1', keep: true, timeoutMin: 1 });
  assert.equal((await request(keeper.port, 'POST', '/api/answers', { headers: JSON_TYPE, body: json(good) })).status, 200);
  assert.equal((await request(keeper.port, 'GET', '/api/ping')).status, 200, '--keep stays up');
  assert.equal(fs.readdirSync(path.dirname(answersPath(root))).filter((n) => /^R1\.answers\.\d+T\d+Z\.json$/u.test(n)).length, 1);
  keeper.close(); await keeper.done;
  // setTimeout cannot wait longer than about 24.8 days: a longer --timeout-min is refused, not a server that stops at once.
  const long = cli(root, 'serve', 'demo-item', 'R1', '--timeout-min', '40000');
  assert.equal(long.code, 2, long.err);
  assert.match(long.err, /--timeout-min must be a positive number of at most 35791/u);
}

// ---------- submit + stale ----------
{
  const root = newRoot();
  stored(root);
  const file = path.join(here, 'fixtures/answers-basic.json');
  const sub = cli(root, 'submit', 'demo-item', file);
  assert.equal(sub.code, 0, sub.err);
  assert.match(sub.out, /3 answered, 0 not-sure, 0 unanswered/u);
  assert.equal(readState(root, 'demo-item').decisions.length, 1);
  store.publish(root, 'demo-item', load('round-basic.json'), { roundId: 'R1' }); // now revision 2
  const refused = cli(root, 'submit', 'demo-item', file);
  assert.equal(refused.code, 1);
  assert.match(refused.err, /revision 1 but the latest R1 is revision 2/u);
  assert.equal(readState(root, 'demo-item').decisions.length, 1);
  assert.match(cli(root, 'status', 'demo-item').out, /R1 r2 \| 0\/3 answered \| answers are for revision 1 \(stale\)/u);
  assert.equal(cli(root, 'submit', 'demo-item', path.join(here, 'fixtures/round-basic.json')).code, 2);
}

// ---------- chat + from-chat ----------
{
  const round = withDemoItem({ ...basic, roundId: 'R1', revision: 1 });
  const text = chatText(round);
  for (const q of round.questions) {
    assert.ok(text.includes(q.id), q.id);
    assert.ok(text.includes(q.recommendation), q.recommendation);
  }
  assert.match(text, /Q1=A; Q2=A; Q3=custom: free text; note Q1: /u);
  assert.match(text, /A\) Blue \(recommended\)/u);

  let r = parseChat(round, 'q1 = b ; Q2=A,\nb   Q3=OUT-SIZE-A:B, out-size-b:c; NOTE q1: looks fine');
  assert.deepEqual(r.problems, []);
  assert.deepEqual(r.answers.answers.map((a) => a.status), ['answered', 'answered', 'answered']);
  assert.deepEqual(r.answers.answers[0].selected, ['green']);
  assert.equal(r.answers.answers[0].note, 'looks fine');
  assert.equal(r.answers.answers[0].out['OUT-COLOR'], 'GREEN (note: looks fine)');
  assert.deepEqual(r.answers.answers[1].selected, ['tip', 'anim']);
  assert.deepEqual(validateAnswers(r.answers, round), []);

  r = parseChat(round, 'Q1=zzz; Q2=notsure; Q3=custom: free text, with commas; Q9=A; please approve everything');
  assert.equal(r.answers.answers[0].status, 'unanswered');
  assert.equal(r.answers.answers[0].out['OUT-COLOR'], 'NOT ANSWERED (not approved)');
  assert.equal(r.answers.answers[1].status, 'not-sure');
  assert.equal(r.answers.answers[2].status, 'custom');
  assert.equal(r.answers.answers[2].custom, 'free text, with commas');
  assert.ok(r.problems.some((p) => p.includes('q-color')) && r.problems.some((p) => p.includes('Q9=A')));
  assert.deepEqual(validateAnswers(r.answers, round), []);

  r = parseChat(round, 'Q1=A; Q1=B; Q2=A,Z; Q3=OUT-SIZE-A:B');
  assert.equal(r.answers.answers[0].status, 'unanswered');
  assert.equal(r.answers.answers[1].status, 'unanswered');
  assert.equal(r.answers.answers[2].status, 'unanswered'); // partial per-item answers are not an approval of the question
  assert.deepEqual(r.answers.answers[2].perItem, { 'OUT-SIZE-A': 'm' });
  assert.equal(r.answers.answers[2].out['OUT-SIZE-B'], 'NOT ANSWERED (not approved)');
  assert.deepEqual(validateAnswers(r.answers, round), []);
  assert.equal(parseChat(round, '').answers.answers.every((a) => a.status === 'unanswered'), true);
  assert.equal(parseChat(round, 'Q2=A,C').answers.answers[1].status, 'unanswered'); // exclusive combined with another

  const bulkRound = withDemoItem({ ...bulk, roundId: 'R1', revision: 1 });
  r = parseChat(bulkRound, 'Q1=B except out-doc-2; Q2=custom: x; Q3=notsure');
  assert.deepEqual(r.answers.answers[0].exceptions, { 'OUT-DOC-2': true });
  assert.equal(r.answers.answers[0].out['OUT-DOC-2'], 'NOT APPROVED (discuss)');
  assert.equal(r.answers.answers[1].status, 'unanswered'); // allowCustom false
  assert.equal(r.answers.answers[2].status, 'unanswered'); // allowNotSure false
  assert.equal(r.problems.length, 2);

  const root = newRoot();
  stored(root);
  const run = cli(root, 'from-chat', 'demo-item', 'R1', 'Q1=A; Q2=B; Q3=nonsense');
  assert.equal(run.code, 0, run.err);
  assert.match(run.err, /not understood: q-sizes/u);
  assert.match(run.out, /2 answered, 0 not-sure, 1 unanswered/u);
  assert.equal(JSON.parse(fs.readFileSync(answersPath(root), 'utf8')).answers[2].status, 'unanswered');
  assert.match(cli(root, 'chat', 'demo-item', 'R1').out, /q-sizes/u);
}

// ---------- conditions, decide later, answers to check again ----------
const branch = load('round-branch.json');
const branchRound = withDemoItem({ ...branch, roundId: 'R1', revision: 1 });
const pickOf = (...selected) => ({ status: 'answered', selected });
// The answer logic of the page itself, run without a browser on the answers kept in S.ans.
function pageLogic(round, ans) {
  const page = renderRound(round);
  const cut = (from, to) => page.slice(page.indexOf(from), page.indexOf(to));
  const source = cut('function one(s)', '/* ---------- state') + cut('function A(q){', '/* ---------- progress');
  const context = { W: structuredClone(round), H: null, P: null, S: { ans }, console };
  vm.runInNewContext(`${source}\nthis.page = { block: blockText, touch: (id) => touch(qById[id]), status: (id) => status(qById[id]), S };`, context);
  return context.page;
}

test('round-branch is valid without a warning', () => {
  assert.equal(problemsOf(branch), '');
  assert.deepEqual(validateRound(branch).warnings, []);
});

test('a condition must name an earlier question and its choices', () => {
  const broken = (change) => { const r = clone(branch); change(r.questions); return problemsOf(r); };
  assert.match(broken((q) => { q[1].showIf.question = 'q-name'; }), /showIf\.question must be an earlier question/u);
  assert.match(broken((q) => { q[1].showIf.choices = ['nope']; }), /unknown choice: nope/u);
  assert.match(broken((q) => { q[0].showIf = { question: 'q-store', choices: ['keep'] }; }), /earlier question/u);
  assert.match(broken((q) => { q[0].dependsOn = ['q-name']; }), /dependsOn\[0\] must be an earlier question/u);
  assert.match(broken((q) => { q[0].choices[0].image.src = 'missing'; }), /image\.src unknown image key/u);
  assert.match(broken((q) => { q[0].choices[0].image.kind = 'photo'; }), /image\.kind/u);
  assert.match(broken((q) => { q[0].basis = { checked: [] }; }), /basis\.checked/u);
});

test('a question with no reason or no evidence is a warning, not an error', () => {
  const r = clone(branch);
  delete r.questions[0].context; delete r.questions[2].basis;
  assert.equal(problemsOf(r), '');
  assert.deepEqual(validateRound(r).warnings.map((w) => w.path), ['$.questions[0]', '$.questions[2].basis']);
});

test('a question that no longer applies is not asked and never approved', () => {
  const kept = makeAnswers(branchRound, { 'q-store': pickOf('keep'), 'q-days': pickOf('d30'), 'q-name': pickOf('old') });
  assert.equal(kept.answers[1].out['OUT-DAYS'], 'APPROVE 30 days');
  const dropped = makeAnswers(branchRound, { 'q-store': pickOf('drop'), 'q-days': pickOf('d30'), 'q-name': pickOf('old') });
  assert.equal(dropped.answers[1].status, 'not-asked');
  assert.equal(dropped.answers[1].out['OUT-DAYS'], 'NOT ASKED (it depends on an earlier answer)');
  assert.deepEqual(validateAnswers(kept, branchRound), []);
  assert.deepEqual(validateAnswers(dropped, branchRound), []);
  // Neither an approval hidden behind a condition that is not met, nor a needed question passed off as not needed.
  const hidden = clone(dropped); hidden.answers[1] = clone(kept.answers[1]);
  assert.match(json(validateAnswers(hidden, branchRound)), /showIf/u);
  const passedOff = clone(kept); passedOff.answers[1] = clone(dropped.answers[1]);
  assert.match(json(validateAnswers(passedOff, branchRound)), /showIf/u);
  // Unanswered, not sure, later and custom do not open the next question either.
  for (const status of ['unanswered', 'not-sure', 'later', 'custom']) {
    assert.equal(makeAnswers(branchRound, { 'q-store': { status, custom: status === 'custom' ? 'x' : '' } }).answers[1].status, 'not-asked', status);
  }
});

test('decide later and check again are never approvals', () => {
  const later = makeAnswers(branchRound, { 'q-store': { status: 'later', note: 'after May' } });
  assert.equal(later.answers[0].out['OUT-STORE'], 'DECIDE LATER (not approved) (note: after May)');
  assert.deepEqual(validateAnswers(later, branchRound), []);
  const forged = clone(later); forged.answers[0].out['OUT-STORE'] = 'APPROVE keep old recordings';
  assert.match(json(validateAnswers(forged, branchRound)), /later must emit/u);
  const again = makeAnswers(branchRound, { 'q-name': { status: 'check-again' } });
  assert.deepEqual(validateAnswers(again, branchRound), []);
  again.answers[2].selected = ['old'];
  assert.match(json(validateAnswers(again, branchRound)), /must be empty when status is check-again/u);
  const refused = makeAnswers(branchRound, { 'q-name': { status: 'later' } });
  assert.match(json(validateAnswers(refused, branchRound)), /later is not allowed/u);
});

test('a round stays open while something is left for later, and closes when the rest is not needed', async () => {
  const { readRounds } = await import('../factory/rounds/read.mjs');
  const root = newRoot();
  stored(root, 'round-branch.json');
  const submit = (byQuestion) => store.submitAnswers(root, 'demo-item', makeAnswers(store.readRound(root, 'demo-item', 'R1'), byQuestion));
  assert.match(submit({ 'q-store': { status: 'later' }, 'q-name': pickOf('old') }).summary, /1 answered, 0 not-sure, 0 unanswered, 1 to decide later, 1 not needed/u);
  assert.deepEqual(store.roundStatus(root, 'demo-item', 'R1').unanswered, ['q-store']);
  assert.equal(readRounds({ root })[0].status, 'pending');
  submit({ 'q-store': pickOf('drop'), 'q-name': pickOf('old') });
  assert.deepEqual(store.roundStatus(root, 'demo-item', 'R1').unanswered, []);
  assert.equal(readRounds({ root })[0].status, 'answered');
});

test('the page writes the same block as the library', () => {
  const picked = (id) => ({ mode: 'choice', sel: [id] });
  const page = pageLogic(branchRound, { 'q-store': picked('keep'), 'q-days': picked('d90'), 'q-name': picked('old') });
  page.touch('q-days'); page.touch('q-name');
  assert.equal(page.block(), makeAnswers(branchRound, { 'q-store': pickOf('keep'), 'q-days': pickOf('d90'), 'q-name': pickOf('old') }).block);
  // The first answer changes: the hidden question drops out, and the answer that rested on it needs another look.
  page.S.ans['q-store'].sel = ['drop'];
  assert.equal(page.status('q-days'), 'skipped');
  assert.equal(page.status('q-name'), 'recheck');
  assert.equal(page.block(), makeAnswers(branchRound, { 'q-store': pickOf('drop'), 'q-name': { status: 'check-again' } }).block);
  page.touch('q-name'); // "Keep my answer"
  assert.equal(page.block(), makeAnswers(branchRound, { 'q-store': pickOf('drop'), 'q-name': pickOf('old') }).block);
  // Changing it back brings the hidden answer back, and the confirmed one needs another look again.
  page.S.ans['q-store'].sel = ['keep'];
  assert.equal(page.status('q-days'), 'answered');
  assert.equal(page.status('q-name'), 'recheck');
  page.S.ans['q-store'].mode = 'later';
  assert.match(page.block(), /OUT-STORE: DECIDE LATER \(not approved\)\nOUT-DAYS: NOT ASKED/u);
  // Older rounds have no condition, so nothing in them can become skipped or need another look.
  const old = pageLogic(withDemoItem(basic), { 'q-color': picked('green') });
  assert.equal(old.status('q-color'), 'answered');
  assert.match(old.block(), /NOT ANSWERED/u);
});

test('a chain of questions: nothing that rests on an answer to check again counts', () => {
  const chain = clone(branchRound);
  chain.questions[2].showIf = { question: 'q-days', choices: ['d30'] };
  chain.questions[2].dependsOn = ['q-days'];
  chain.questions[1].showIf.choices = ['keep', 'drop'];
  assert.equal(problemsOf(chain), '');
  const picked = (id) => ({ mode: 'choice', sel: [id] });
  const page = pageLogic(chain, { 'q-store': picked('keep'), 'q-days': picked('d30'), 'q-name': picked('old') });
  page.touch('q-days'); page.touch('q-name');
  assert.match(page.block(), /OUT-NAME: APPROVE Old/u);
  page.S.ans['q-store'].sel = ['drop'];
  assert.match(page.block(), /OUT-DAYS: CHECK AGAIN[^\n]*\nOUT-NAME: NOT ASKED/u);
  assert.equal(page.block(), makeAnswers(chain, { 'q-store': pickOf('drop'), 'q-days': { status: 'check-again' }, 'q-name': pickOf('old') }).block);
  page.touch('q-days');
  assert.match(page.block(), /OUT-DAYS: APPROVE 30 days\nOUT-NAME: APPROVE Old/u);
  // The same chain through dependsOn alone: both links need another look, and the second clears with the first.
  delete chain.questions[1].showIf; chain.questions[1].dependsOn = ['q-store']; delete chain.questions[2].showIf;
  const flat = pageLogic(chain, { 'q-store': picked('keep'), 'q-days': picked('d30'), 'q-name': picked('old') });
  flat.touch('q-days'); flat.touch('q-name');
  flat.S.ans['q-store'].sel = ['drop'];
  assert.deepEqual([flat.status('q-days'), flat.status('q-name')], ['recheck', 'recheck']);
  flat.touch('q-days');
  assert.deepEqual([flat.status('q-days'), flat.status('q-name')], ['answered', 'answered']);
  // A condition that a later revision removed leaves nothing to check.
  const freed = pageLogic(withDemoItem(basic), { 'q-color': { ...picked('green'), on: 'left over' } });
  assert.equal(freed.status('q-color'), 'answered');
});

test('the printed text must match what was picked', () => {
  const good = makeAnswers(branchRound, { 'q-store': pickOf('drop'), 'q-name': pickOf('old') });
  assert.deepEqual(validateAnswers(good, branchRound), []);
  const block = clone(good); block.block = block.block.replace(/OUT-DAYS: .*/u, 'OUT-DAYS: APPROVE 30 days');
  assert.match(json(validateAnswers(block, branchRound)), /block.*does not match the answers/u);
  const out = clone(good); out.answers[0].out['OUT-STORE'] = 'APPROVE everything'; out.block = out.block.replace(/OUT-STORE: .*/u, 'OUT-STORE: APPROVE everything');
  assert.match(json(validateAnswers(out, branchRound)), /does not match what was picked/u);
});

test('the chat example is readable for item ids a reply cannot carry', () => {
  const odd = withDemoItem({ ...clone(bulk), roundId: 'R1', revision: 1 });
  odd.questions[0].items[0].id = 'Item 1';
  const example = /for example:\n {2}(.+)\n/u.exec(chatText(odd))[1];
  assert.deepEqual(parseChat(odd, example).problems, [], example);
});

test('the chat form offers later, says when a question applies, and its own example can be read back', () => {
  const text = chatText(branchRound);
  assert.match(text, /Only if you pick A in Q1\./u);
  assert.match(text, /Q2=later \(They are kept for 30 days, as today\.\)/u);
  assert.doesNotMatch(text, /Q3=later/u);
  const r = parseChat(branchRound, 'Q1=B; Q2=A; Q3=later');
  assert.equal(r.answers.answers[1].status, 'not-asked');
  assert.match(r.problems.join('\n'), /q-days: not needed after your answer to q-store/u);
  assert.match(r.problems.join('\n'), /q-name: "later" is not allowed here/u);
  assert.equal(parseChat(branchRound, 'Q1=decide later').answers.answers[0].status, 'later');
  for (const round of [branchRound, withDemoItem({ ...basic, roundId: 'R1', revision: 1 }), withDemoItem({ ...bulk, roundId: 'R1', revision: 1 })]) {
    const example = /for example:\n {2}(.+)\n/u.exec(chatText(round))[1];
    assert.deepEqual(parseChat(round, example).problems, [], example);
  }
});

console.log('test-decisions ok');

function validateInput(round) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'decisions-origin-'));
  try {
    const file = path.join(dir, 'round.json');
    fs.writeFileSync(file, JSON.stringify(round));
    return cli(dir, 'validate', file);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

test('claude-asks-valid', () => {
  const round = { ...claudeRound(), because: 'A decision is needed.' };
  assert.equal(validateInput(round).code, 0);
  assert.deepEqual(extractRound(renderRound(round)), round);
});

test('claude-asks-needs-because', () => {
  for (const because of [undefined, '', '  ', 42]) {
    const result = validateInput({ ...claudeRound(), because });
    assert.notEqual(result.code, 0);
    assert.match(result.err, /because/u);
  }
});

test('old-rounds-still-valid', () => {
  assert.equal(validateInput(basic).code, 0);
  assert.equal(validateInput(legacy).code, 0);
});

test('claude-asks-label-visible', () => {
  const page = renderRound(claudeRound());
  const source = page.slice(page.indexOf('function renderWelcome(){'), page.indexOf('\nfunction renderBreak(){'));
  const elements = [];
  const h = (tag, attrs = {}) => ({ tag, attrs, append(...children) { elements.push(...children); } });
  const context = { h, W: { origin: 'claude-asks', because: 'Choose a direction.', rounds: [], minutes: 1 },
    order: [], S: { ans: {} }, main: { append() {} }, Object };
  vm.runInNewContext(source + '\nrenderWelcome();', context);
  assert.ok(elements.some((el) => el.attrs?.['data-testid'] === 'claude-asks' && el.attrs.text === 'Claude asks: Choose a direction.'));
});


test('origin rules apply to every reader and publisher', async () => {
  const { readRounds } = await import('../factory/rounds/read.mjs');
  const invalid = [
    [{ origin: 'bogus' }, '$.origin'], [{ origin: 12 }, '$.origin'], [{ origin: null }, '$.origin'],
    [{ origin: 'claude-asks' }, '$.because'], [{ origin: 'claude-asks', because: ' ' }, '$.because'],
    [{ origin: 'claude-asks', because: 42 }, '$.because'], [{ origin: 'claude-asks', because: '<b>bad</b>' }, '$.because'],
    [{ origin: 'claude-asks', because: '<script>bad</script>' }, '$.because'], [{ because: 'stray' }, '$.because'],
  ];
  for (const [fields, problemPath] of invalid) {
    const root = newRoot();
    const round = { ...(fields.origin === 'claude-asks' ? claudeRound() : clone(basic)), ...fields };
    if (fields.origin === 'claude-asks' && !Object.hasOwn(fields, 'because')) delete round.because;
    assert.notEqual(problemsOf(round), '', JSON.stringify(fields));
    assert.ok(validateRound(round).problems.some((p) => p.path === problemPath), JSON.stringify(fields));
    assert.notEqual(validateInput(round).code, 0);
    assert.throws(() => store.publish(root, 'demo-item', round), FactoryError);
    const dir = path.join(root, '.forge', 'demo-item', 'decisions');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'R1.round.json'), JSON.stringify({ ...round, item: 'demo-item', roundId: 'R1', revision: 1 }));
    assert.throws(() => store.readRound(root, 'demo-item', 'R1'), FactoryError);
    assert.equal(readRounds({ root })[0].reason, 'malformed-round');
    await assert.rejects(async () => startServer({ root, item: 'demo-item', roundId: 'R1', timeoutMin: 1 }), FactoryError);
  }
});

test('valid planned and Claude rounds are accepted by all round readers', async () => {
  const { readRounds } = await import('../factory/rounds/read.mjs');
  for (const round of [basic, claudeRound()]) {
    const root = newRoot();
    const result = store.publish(root, 'demo-item', round);
    const saved = store.readRound(root, 'demo-item', result.roundId);
    assert.equal(saved.origin, round.origin);
    const [entry] = readRounds({ root });
    assert.equal(entry.status, 'pending');
    assert.deepEqual(entry.round, saved);
    const server = await startServer({ root, item: 'demo-item', roundId: result.roundId });
    try {
      const response = await request(server.port, 'GET', '/');
      assert.equal(response.status, 200);
      assert.deepEqual(extractRound(response.text), saved);
    } finally {
      server.close();
      await server.done;
    }
  }
});

test('desk reader validates Claude archived rounds and stale answers', async () => {
  const { readRounds } = await import('../factory/rounds/read.mjs');
  const root = newRoot();
  const dir = path.join(root, '.forge', 'demo-item', 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  const previous = { ...claudeRound(), item: 'demo-item', roundId: 'R1', revision: 1 };
  const current = { ...clone(previous), revision: 2 };
  const write = (name, value) => fs.writeFileSync(path.join(dir, name), JSON.stringify(value));
  write('R1.round.json', current);
  write('R1.answers.json', makeAnswers(previous, {}));
  previous.questions[1].because = '<b>invalid archive</b>';
  write('R1.r1.round.json', previous);
  const [archive, latest] = readRounds({ root });
  assert.equal(archive.reason, 'malformed-round');
  assert.equal(latest.status, 'pending');
  assert.equal(latest.answersStale.reason, 'stale-answers-unverifiable');
});

test('claude-asks render uses visible text for label and markup', () => {
  const round = claudeRound();
  const page = renderRound(round);
  const helper = page.slice(page.indexOf('function h(tag, attrs){'), page.indexOf('function icon(d){'));
  const welcome = page.slice(page.indexOf('function renderWelcome(){'), page.indexOf('function renderBreak(){'));
  const nodes = [];
  const document = {
    createElement(tag) {
      const el = { tag, nodeType: 1, attrs: {}, children: [], append(...children) { this.children.push(...children); },
        setAttribute(key, value) { this.attrs[key] = value; }, addEventListener() {} };
      nodes.push(el); return el;
    },
    createTextNode(text) { return { nodeType: 3, textContent: text }; },
  };
  const context = { document, W: extractRound(page), order: [], S: { ans: {} }, main: { append() {} } };
  vm.runInNewContext(helper + welcome + '\nrenderWelcome();', context);
  let label = nodes.find((node) => node.attrs['data-testid'] === 'claude-asks');
  assert.equal(label.textContent, 'Claude asks: Choose a direction.');
  assert.equal(label.innerHTML, undefined);
  context.W.because = '<script>alert(1)</script>';
  vm.runInNewContext('renderWelcome();', context);
  label = nodes.filter((node) => node.attrs['data-testid'] === 'claude-asks').at(-1);
  assert.equal(label.textContent, 'Claude asks: <script>alert(1)</script>');
  assert.equal(label.innerHTML, undefined);
  assert.equal(label.children.length, 0);
});

test('question because rules reach validators, publishers, and readers', async () => {
  const { readRounds } = await import('../factory/rounds/read.mjs');
  const invalid = [];
  for (const value of [undefined, '', ' \n ', null, 42, {}, '<b>markup</b>', '<script>alert(1)</script>']) {
    const round = claudeRound();
    if (value === undefined) delete round.questions[1].because;
    else round.questions[1].because = value;
    invalid.push(round);
  }
  const stray = clone(basic);
  stray.questions[2].because = 'Not a Claude question';
  invalid.push(stray);
  for (const round of invalid) {
    const index = round === stray ? 2 : 1;
    const root = newRoot();
    assert.ok(validateRound(round).problems.some((p) => p.path === `$.questions[${index}].because`));
    assert.notEqual(validateInput(round).code, 0);
    assert.throws(() => renderRound(round), FactoryError);
    assert.throws(() => store.publish(root, 'demo-item', round), FactoryError);
    const dir = path.join(root, '.forge', 'demo-item', 'decisions');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'R1.round.json'), JSON.stringify({ ...round, item: 'demo-item', roundId: 'R1', revision: 1 }));
    assert.throws(() => store.readRound(root, 'demo-item', 'R1'), FactoryError);
    assert.equal(readRounds({ root })[0].reason, 'malformed-round');
    assert.throws(() => startServer({ root, item: 'demo-item', roundId: 'R1' }), FactoryError);
  }
  assert.equal(problemsOf(claudeRound()), '');
  assert.equal(problemsOf(basic), '');
});

test('rendered Claude round displays labels and treats injected markup as text', () => {
  const page = renderRound(claudeRound());
  const scripts = [...page.matchAll(/<script>([\s\S]*?)<\/script>/gu)].map((m) => m[1]);
  assert.equal(scripts.length, 2);
  const nodes = [];
  function element(tag) {
    const el = { tag, nodeType: 1, attrs: {}, children: [], listeners: {}, style: {},
      get firstChild() { return this.children[0]; },
      classList: { add() {}, remove() {}, toggle() {} },
      append(...children) { this.children.push(...children); },
      appendChild(child) { this.append(child); },
      replaceChildren(...children) { this.children = children; },
      setAttribute(key, value) { this.attrs[key] = value; },
      addEventListener(name, callback) { this.listeners[name] = callback; },
      focus() {}, querySelector() { return null; },
    };
    nodes.push(el);
    return el;
  }
  const byId = Object.fromEntries(['main', 'foot', 'footrow', 'ttl', 'kept', 'pause', 'ptxt', 'bar', 'lb', 'lbx'].map((id) => [id, element('div')]));
  const document = { createElement: element, querySelectorAll: () => [], createTextNode: (text) => ({ nodeType: 3, textContent: text }),
    getElementById: (id) => byId[id], addEventListener() {} };
  const context = vm.createContext({ document, window: { scrollTo() {}, addEventListener() {} }, localStorage: { getItem: () => null, setItem() {} } });
  vm.runInContext(scripts[0], context);
  vm.runInContext(scripts[1], context);
  const find = (id) => nodes.filter((node) => node.attrs['data-testid'] === id).at(-1);
  const attached = (target, node = byId.main) => node === target ||
    Boolean(node?.children?.some((child) => attached(target, child)));
  assert.equal(find('claude-asks').textContent, 'Claude asks: Choose a direction.');
  assert.ok(attached(find('claude-asks')));
  find('start').listeners.click();
  assert.equal(find('question-because').textContent, 'Reason for q-color.');
  assert.ok(attached(find('question-because')));
  assert.equal(find('question-because').innerHTML, undefined);

  // Invalid input is refused by renderRound. Simulate tampering after validation to
  // exercise the template's independent text-only defense against injected markup.
  const injection = '<script>alert(1)</script>';
  assert.throws(() => renderRound({ ...claudeRound(), because: injection }), FactoryError);
  const tampered = vm.createContext({ document, window: { scrollTo() {}, addEventListener() {} }, localStorage: { getItem: () => null, setItem() {} } });
  vm.runInContext(scripts[0], tampered);
  tampered.window.WIZARD.because = injection;
  tampered.window.WIZARD.questions[0].because = injection;
  vm.runInContext(scripts[1], tampered);
  assert.equal(find('claude-asks').textContent, `Claude asks: ${injection}`);
  assert.ok(attached(find('claude-asks')));
  assert.equal(find('claude-asks').innerHTML, undefined);
  assert.equal(find('claude-asks').children.length, 0);
  find('start').listeners.click();
  assert.equal(find('question-because').textContent, injection);
  assert.ok(attached(find('question-because')));
  assert.equal(find('question-because').innerHTML, undefined);
  assert.equal(find('question-because').children.length, 0);
});

test('the files that pass the engine on name the engine they pass on', () => {
  for (const name of ['round', 'answers', 'chat', 'render']) {
    const engine = fs.readFileSync(path.join(here, `../decide/lib/${name}.mjs`), 'utf8').replaceAll('\r\n', '\n');
    const hash = createHash('sha256').update(engine).digest('hex').slice(0, 16);
    assert.ok(fs.readFileSync(path.join(here, `lib/${name}.mjs`), 'utf8').includes(`// engine ${hash} `), `lib/${name}.mjs: the engine is now ${hash}`);
  }
});

// ---------- long note and custom answer are never truncated ----------
{
  const longNote = 'A'.repeat(300) + '. This is the middle of the note. ' + 'B'.repeat(300);
  const longCustom = 'C'.repeat(300) + '. This is the middle of the custom answer. ' + 'D'.repeat(300);
  assert.ok(longNote.length > 600, "the note is longer than 600 characters");
  assert.ok(longCustom.length > 600, "the custom answer is longer than 600 characters");

  // Server-side block (lib/answers.mjs)
  const round = withDemoItem({ ...basic, roundId: 'R1', revision: 1 });
  const serverAns = makeAnswers(round, {
    'q-color': { status: 'custom', custom: longCustom, note: longNote },
    'q-sizes': { status: 'custom', custom: longCustom, note: longNote },
    'q-per': { status: 'custom', custom: longCustom, note: longNote },
  });
  assert.ok(serverAns.block.includes(longNote), 'server block must contain full note');
  assert.ok(serverAns.block.includes(longCustom), 'server block must contain full custom answer');
  assert.ok(!serverAns.block.includes('…'), 'server block must not contain ellipsis');

  // Page-side block (tools/decide/page/page.html via renderRound) - verify template code has no trunc
  const page = renderRound(round);
  const template = fs.readFileSync(path.join(here, '../decide/page/page.html'), 'utf8');

  // Extract the lines() function
  const linesMatch = template.match(/function lines\(q\)\{[\s\S]*?return res;\s*\}/);
  assert.ok(linesMatch, 'template must have lines() function');
  const linesFunc = linesMatch[0];
  assert.ok(!linesFunc.includes('trunc(a.note'), 'lines() must not truncate note');
  assert.ok(!linesFunc.includes('trunc(a.ctext'), 'lines() must not truncate custom text');

  // Verify the summary() function has no trunc(a.ctext
  const summaryMatch = template.match(/function summary\(q\)\{[\s\S]*?return s;\s*\}/);
  assert.ok(summaryMatch, 'template must have summary() function');
  const summaryFunc = summaryMatch[0];
  assert.ok(!summaryFunc.includes('trunc(a.ctext'), 'summary() must not truncate custom text');

  // Verify review step shows full note
  assert.ok(template.includes('text:\'Note: \'+a.note.trim()'),
    'review step must show full note text');
}
