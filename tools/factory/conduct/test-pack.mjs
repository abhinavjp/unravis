import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { verify } from './autonomy.mjs';
import { pack } from './pack.mjs';
import stages from '../stages.json' with { type: 'json' };

const digest = (text) => createHash('sha256').update(text).digest('hex');
const tree = 'a'.repeat(40);
const day = 86400000;
const start = Date.parse('2026-01-01T00:00:00.000Z');

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-pack-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const dir = path.join(root, 'shadow');
  const out = path.join(root, 'evidence');
  const files = new Map();
  const calls = [];
  const run = (command, args) => {
    calls.push([command, args]);
    assert.ok(command === 'git' || command === process.execPath, 'only git reads and node tests are allowed');
    if (command === process.execPath) return { status: 0, stdout: 'TAP version 13\nok 1 - dispatch\n# pass 1\n# fail 0\n# todo 0\n' };
    if (args[0] === 'status') return { status: 0, stdout: '' };
    if (args[0] === 'rev-parse') return { status: 0, stdout: `${tree}\n` };
    if (args[0] === 'show') {
      const text = files.get(args[1]);
      return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
    }
    throw new Error(`unexpected git command ${args[0]}`);
  };
  const options = { root, run, now: () => start + 10 * day, getFacts: async () => ({}),
    reality: () => ({ events: [], complete: true }) };
  function makeShadow(n, step = 600000, wrong = false, advance = false, incomplete = false) {
    fs.mkdirSync(dir, { recursive: true });
    let previous = '0'.repeat(64), date, seq = 0, text = '';
    const save = () => {
      if (!date) return;
      fs.writeFileSync(path.join(dir, `${date}.jsonl`), text);
      fs.writeFileSync(path.join(dir, `${date}.tail`), JSON.stringify({ seq, hash: previous }));
    };
    for (let i = 0; i < n; i++) {
      const timestamp = new Date(start + i * step).toISOString();
      const newDate = timestamp.slice(0, 10);
      if (newDate !== date) { save(); date = newDate; seq = 0; text = ''; }
      const action = { key: 'wrong', kind: 'auto', item: 'example',
        command: { type: 'advance', from: 'implement', head: tree } };
      const planned = { key: JSON.stringify(['example', 'advance', 'implement']), kind: 'auto', item: 'example',
        command: { type: 'advance', from: 'implement', head: tree } };
      const move = { item: 'example', from: 'implement', head: tree,
        gates: stages.requiredGates.implement.map((name) => ({ name, state: 'success' })) };
      const first = i === 0;
      const line = `${JSON.stringify({ version: 1, timestamp, scheduled: true,
        plan: wrong && first ? [action] : advance && first ? [planned] : [],
        opportunities: { complete: !incomplete, items: advance && first ? [move] : [] }, seq: ++seq, prev: previous })}\n`;
      previous = digest(line);
      text += line;
    }
    save();
    if (advance) options.reality = () => ({ complete: options.advanceComplete === true, events: [{ at: new Date(start + 1000).toISOString(),
      key: JSON.stringify(['example', 'advance', 'implement']), item: 'example', from: 'implement', head: tree,
      result: 'done', actor: 'factory', evidence: 'history' }] });
    if (wrong) options.reality = () => ({ complete: true, events: [{ at: new Date(start + 1000).toISOString(),
      key: 'wrong', item: 'example', from: 'implement', head: tree, result: 'wrong', reason: 'derivation-error',
      passTimestamp: new Date(start).toISOString(), evidence: 'history' }] });
  }
  function approve() {
    const round = JSON.parse(fs.readFileSync(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url)));
    Object.assign(round, { item: 'factory-complete', roundId: 'R1', revision: 1 });
    round.idOrder = round.idOrder.map((id) => id === 'FAC-Q3' ? 'FAC-L1' : id);
    const question = round.questions.find((entry) => entry.id === 'q-autonomy');
    question.ids = ['FAC-L1'];
    question.choices.find((choice) => choice.id === 'l3').out = 'APPROVED';
    const answers = makeAnswers(round, { 'q-autonomy': { status: 'answered', selected: ['l3'] } });
    files.set('origin/develop:.forge/factory-complete/decisions/R1.round.json', JSON.stringify(round));
    files.set('origin/develop:.forge/factory-complete/decisions/R1.answers.json', JSON.stringify(answers));
  }
  return { root, dir, out, files, options, calls, makeShadow, approve };
}

test('row, day, span and false advance failures name the unmet rule', async (t) => {
  for (const [n, step, rule, wrong, reason] of [[99, 600000, 'seven-day', false, /99 rows/u],
    [100, 600000, 'seven-day', false, /distinct days/u], [100, 5400000, 'seven-day', false, /7 days/u],
    [144, 600000, 'replay-24h', false, /24 hours/u],
    [1153, 600000, 'seven-day', true, /1 false advances/u]]) {
    const f = fixture(t);
    f.makeShadow(n, step, wrong);
    await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out, rule }, f.options), reason);
    assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
  }
});

test('incomplete live reality is not converted into a clean log', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153, 600000, false, true);
  delete f.options.reality;
  await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options), /reality coverage is unknown/u);
  assert.match(fs.readFileSync(path.join(f.out, 'shadow-week-report.md'), 'utf8'), /unknown, counts are partial/u);
  assert.equal(fs.existsSync(path.join(f.out, 'shadow-log.jsonl')), false);
});

const draftOf = (f) => JSON.parse(fs.readFileSync(path.join(f.out, 'autonomy-l1.draft.json')));

test('seven-day rule: a window without planned advances still needs reality coverage', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153);
  f.options.reality = () => ({ events: [], complete: false });
  await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options), /reality coverage is unknown/u);
  assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
});

test('planned advance with incomplete reality still refuses', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153, 600000, false, true);
  await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options), /reality coverage is unknown/u);
  assert.match(fs.readFileSync(path.join(f.out, 'shadow-week-report.md'), 'utf8'), /unknown, counts are partial/u);
  assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
});

test('planned advance with complete reality records the count', async (t) => {
  const f = fixture(t);
  f.options.advanceComplete = true;
  f.makeShadow(1153, 600000, false, true);
  await pack({ level: 1, directory: f.dir, out: f.out }, f.options);
  const draft = draftOf(f);
  assert.equal(draft.advancePlans, 1);
  assert.equal(draft.realityRequired, true);
});

test('chain break or malformed line still refuses without planned advances', async (t) => {
  for (const damage of [(text) => text.replace(/\n/u, '\n{bad\n'), (text) => `${text.split('\n').slice(1).join('\n')}`]) {
    const f = fixture(t);
    f.makeShadow(1153);
    f.options.reality = () => ({ events: [], complete: false });
    const file = path.join(f.dir, '2026-01-02.jsonl');
    fs.writeFileSync(file, damage(fs.readFileSync(file, 'utf8')));
    await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options));
    assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
  }
});

test('draft needs committed approval and never overwrites a final', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153);
  await pack({ level: 1, directory: f.dir, out: f.out }, f.options);
  const draft = path.join(f.out, 'autonomy-l1.draft.json');
  const final = path.join(f.out, 'autonomy-l1.json');
  const data = JSON.parse(fs.readFileSync(draft));
  assert.equal(data.ownerRound, null);
  assert.equal(Object.hasOwn(data, 'ownerDecision'), false);
  assert.equal(data.shadowLogSha256, digest(fs.readFileSync(path.join(f.out, 'shadow-log.jsonl'))));
  await assert.rejects(pack({ finalize: true, out: f.out, round: 'R1' }, f.options), /committed round/u);
  f.approve();
  await pack({ finalize: true, out: f.out, round: 'R1' }, f.options);
  assert.equal(JSON.parse(fs.readFileSync(final)).ownerRound, 'R1');
  for (const name of ['autonomy-l1.json', 'shadow-log.jsonl', 'shadow-week-report.md']) {
    f.files.set(`origin/develop:docs/factory/vision/evidence/${name}`, fs.readFileSync(path.join(f.out, name), 'utf8'));
  }
  assert.equal(verify(1, f.options).valid, true);
  await pack({ level: 2, out: f.out }, f.options);
  f.files.set('origin/develop:docs/factory/vision/evidence/autonomy-l2.json',
    fs.readFileSync(path.join(f.out, 'autonomy-l2.draft.json'), 'utf8'));
  // Custom --out paths are not verifier authority paths; bind the fixture to the canonical location.
  const l2 = JSON.parse(f.files.get('origin/develop:docs/factory/vision/evidence/autonomy-l2.json'));
  l2.dispatcherResult.path = 'docs/factory/vision/evidence/dispatcher-result.tap';
  f.files.set('origin/develop:docs/factory/vision/evidence/autonomy-l2.json', JSON.stringify(l2));
  f.files.set('origin/develop:docs/factory/vision/evidence/dispatcher-result.tap',
    fs.readFileSync(path.join(f.out, 'dispatcher-result.tap'), 'utf8'));
  assert.equal(verify(2, f.options).valid, true);
  assert.equal(fs.existsSync(draft), false);
  const original = fs.readFileSync(final, 'utf8');
  await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options), /already exists/u);
  await assert.rejects(pack({ finalize: true, out: f.out, round: 'R1' }, f.options), /already exists/u);
  assert.equal(fs.readFileSync(final, 'utf8'), original);
});

test('replay rule requires a current report and preserves unknowns', async (t) => {
  const f = fixture(t);
  f.makeShadow(145);
  const request = { level: 1, directory: f.dir, out: f.out, rule: 'replay-24h' };
  await assert.rejects(pack(request, f.options), /Replay report JSON/u);
  fs.writeFileSync(path.join(f.out, 'replay-report.md'), 'report\n');
  const report = { base: tree, requested: 1, reviewed: 1, matched: 0, mismatched: 1, unverifiable: 0, unlinked: 0,
    results: [{ result: 'mismatched' }] };
  fs.writeFileSync(path.join(f.out, 'replay-report.json'), JSON.stringify(report));
  await assert.rejects(pack(request, f.options), /false advances/u);
  report.mismatched = 0; report.unverifiable = 1; report.results = [{ result: 'unverifiable' }];
  fs.writeFileSync(path.join(f.out, 'replay-report.json'), JSON.stringify(report));
  assert.match(await pack(request, f.options), /1 unverifiable \(not passes\)/u);
  assert.equal(JSON.parse(fs.readFileSync(path.join(f.out, 'autonomy-l1.draft.json'))).rule, 'replay-24h');
});

const replayRequest = (f) => ({ level: 1, directory: f.dir, out: f.out, rule: 'replay-24h' });
function writeReplay(f) {
  fs.mkdirSync(f.out, { recursive: true });
  fs.writeFileSync(path.join(f.out, 'replay-report.md'), 'report\n');
  const results = Array(60).fill(0).map((_, i) => ({ merge: i.toString(16).padStart(40, 'a'), result: 'matched' }));
  fs.writeFileSync(path.join(f.out, 'replay-report.json'), JSON.stringify({ base: tree, requested: 60, reviewed: 60,
    matched: 60, mismatched: 0, unverifiable: 0, unlinked: 0, synthetic: 0, results }));
}

test('replay-24h: steady window with unknown gate rows and no advances builds a draft', async (t) => {
  const f = fixture(t);
  f.makeShadow(145, 600000, false, false, true);
  f.options.reality = () => ({ events: [], complete: false });
  writeReplay(f);
  await pack(replayRequest(f), f.options);
  const draft = draftOf(f);
  assert.equal(draft.rule, 'replay-24h');
  assert.equal(draft.advancePlans, 0);
  assert.equal(draft.realityRequired, false);
  assert.equal(draft.incompleteRows, 145);
  assert.match(fs.readFileSync(path.join(f.out, 'shadow-week-report.md'), 'utf8'),
    /Rows with unknown gate results: 145 of 145\. Planned advances in the window: 0\. The shadow log proves steady running only; correctness rests on replay-report\.json\./u);
});

test('replay-24h: the same window with one planned advance still refuses', async (t) => {
  const f = fixture(t);
  f.makeShadow(145, 600000, false, true, true);
  writeReplay(f);
  await assert.rejects(pack(replayRequest(f), f.options), /reality coverage is unknown/u);
  assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
});

test('replay-24h: chain break or malformed line still refuses with unknown gate rows', async (t) => {
  for (const damage of [(text) => text.replace(/\n/u, '\n{bad\n'), (text) => text.split('\n').slice(1).join('\n')]) {
    const f = fixture(t);
    f.makeShadow(145, 600000, false, false, true);
    f.options.reality = () => ({ events: [], complete: false });
    writeReplay(f);
    const file = path.join(f.dir, '2026-01-02.jsonl');
    fs.writeFileSync(file, damage(fs.readFileSync(file, 'utf8')));
    await assert.rejects(pack(replayRequest(f), f.options));
    assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
  }
});

test('seven-day rule and default compaction still refuse unknown gate rows', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153, 600000, false, false, true);
  f.options.reality = () => ({ events: [], complete: false });
  await assert.rejects(pack({ level: 1, directory: f.dir, out: f.out }, f.options), /incomplete|reality coverage is unknown/u);
  assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l1.draft.json')), false);
});

test('L2 binds TAP to subject and protects existing final evidence', async (t) => {
  const f = fixture(t);
  await pack({ level: 2, out: f.out }, f.options);
  const result = JSON.parse(fs.readFileSync(path.join(f.out, 'autonomy-l2.draft.json')));
  const tap = fs.readFileSync(path.join(f.out, 'dispatcher-result.tap'), 'utf8');
  assert.equal(result.subject.paths.length, 4);
  assert.equal(result.dispatcherResult.treeHash, tree);
  assert.equal(result.dispatcherResult.sha256, digest(tap));
  assert.match(tap, new RegExp(`^tree: ${tree}$`, 'mu'));
  assert.doesNotMatch(tap, /^# todo 0$/mu);
  assert.ok(f.calls.some(([command, args]) => command === process.execPath && args.join(' ') === '--test tools/factory/dispatch'));
  fs.writeFileSync(path.join(f.out, 'autonomy-l2.json'), 'final');
  await assert.rejects(pack({ level: 2, out: f.out }, f.options), /already exists/u);
  assert.equal(fs.readFileSync(path.join(f.out, 'autonomy-l2.json'), 'utf8'), 'final');
});

test('L2 retries only the Node directory loader failure and refuses failed tests', async (t) => {
  const f = fixture(t);
  const folder = path.join(f.root, 'tools/factory/dispatch');
  fs.mkdirSync(folder, { recursive: true });
  fs.writeFileSync(path.join(folder, 'test-one.mjs'), '');
  const run = f.options.run;
  let attempts = 0;
  f.options.run = (command, args, root) => {
    if (command !== process.execPath) return run(command, args, root);
    attempts++;
    if (attempts === 1) return { status: 1, stdout: "# Error: Cannot find module '/repo/tools/factory/dispatch'\n# Subtest: tools/factory/dispatch\n" };
    assert.deepEqual(args, ['--test', path.join('tools', 'factory', 'dispatch', 'test-one.mjs')]);
    return { status: 1, stdout: 'TAP version 13\nnot ok 1 - bad\n# pass 0\n# fail 1\n' };
  };
  await assert.rejects(pack({ level: 2, out: f.out }, f.options), /Dispatcher tests failed/u);
  assert.equal(attempts, 2);
  assert.equal(fs.existsSync(path.join(f.out, 'autonomy-l2.draft.json')), false);
});

test('L2 retries when Windows TAP text has doubled backslashes', async (t) => {
  const f = fixture(t);
  const folder = path.join(f.root, 'tools/factory/dispatch');
  fs.mkdirSync(folder, { recursive: true });
  fs.writeFileSync(path.join(folder, 'test-one.mjs'), '');
  const run = f.options.run;
  let attempts = 0;
  f.options.run = (command, args, root) => {
    if (command !== process.execPath) return run(command, args, root);
    attempts++;
    if (attempts === 1) return { status: 1, stdout: "# Error: Cannot find module 'D:\\\\Projects\\\\repo\\\\tools\\\\factory\\\\dispatch'\n# Subtest: tools\\\\factory\\\\dispatch\n" };
    assert.deepEqual(args, ['--test', path.join('tools', 'factory', 'dispatch', 'test-one.mjs')]);
    return { status: 1, stdout: 'TAP version 13\nnot ok 1 - bad\n# pass 0\n# fail 1\n' };
  };
  await assert.rejects(pack({ level: 2, out: f.out }, f.options), /Dispatcher tests failed/u);
  assert.equal(attempts, 2);
});

test('from narrows the window, is recorded, and invalid from throws', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153);
  const cut = new Date(start + 72 * 600000).toISOString();
  await pack({ level: 1, directory: f.dir, out: f.out, from: cut }, f.options);
  const draft = draftOf(f);
  assert.equal(draft.windowFrom, cut);
  const rows = fs.readFileSync(path.join(f.out, 'shadow-log.jsonl'), 'utf8').trimEnd().split('\n').map((l) => JSON.parse(l));
  assert.ok(rows.length > 0 && rows.length < 1153);
  assert.ok(rows.every((row) => row.timestamp >= cut));
  assert.match(fs.readFileSync(path.join(f.out, 'shadow-week-report.md'), 'utf8'), new RegExp(`Window start chosen by the operator: ${cut}\\.`, 'u'));
  for (const bad of ['nope', new Date(start + 10 * day).toISOString(), new Date(start + 11 * day).toISOString()]) {
    const g = fixture(t);
    g.makeShadow(1153);
    await assert.rejects(pack({ level: 1, directory: g.dir, out: g.out, from: bad }, g.options), /from must be an ISO timestamp before now/u);
  }
});

test('without from the draft and report carry no window start', async (t) => {
  const f = fixture(t);
  f.makeShadow(1153);
  await pack({ level: 1, directory: f.dir, out: f.out }, f.options);
  assert.equal(Object.hasOwn(draftOf(f), 'windowFrom'), false);
  assert.doesNotMatch(fs.readFileSync(path.join(f.out, 'shadow-week-report.md'), 'utf8'), /Window start/u);
});
