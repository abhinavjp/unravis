// Offline tests: temp dirs only, no browser. Run: node tools/decisions/test-decisions.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import { spawnSync } from 'node:child_process';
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

function newRoot(items = ['demo-item']) {
  const root = fs.mkdtempSync(path.join(tmp, 'root-'));
  for (const item of items) init(root, item, `Demo ${item}`);
  return root;
}
function cli(root, ...args) {
  const run = spawnSync(process.execPath, [CLI, '--root', root, ...args], { encoding: 'utf8' });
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
  assert.match(text, /Q1=B; Q2=A,C; Q3=custom: free text; Q4=notsure; note Q1: /u);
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

fs.rmSync(tmp, { recursive: true, force: true });
console.log('test-decisions ok');
