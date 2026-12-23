import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { measure, decide, WARN, HARD } from './token-guard.mjs';

const line = (id, input, cw = 0, cr = 0) => JSON.stringify({ type: 'assistant', message: { id, usage: { input_tokens: input, cache_creation_input_tokens: cw, cache_read_input_tokens: cr, output_tokens: 5 } } });

test('measure counts distinct message ids and takes the last message context', () => {
  const m = measure([line('a', 1, 2, 3), line('a', 1, 2, 4), JSON.stringify({ type: 'user' }), 'not json', line('b', 10, 20, 30)]);
  assert.deepEqual(m, { turns: 2, context: 60 });
  assert.deepEqual(measure([]), { turns: 0, context: 0 });
});
test('below the limits there is no message', () => {
  assert.equal(decide({ turns: 10, context: 1000 }, 'none'), null);
  assert.equal(decide({ turns: WARN.turns - 1, context: WARN.context - 1 }, 'none'), null);
});
test('warn fires once, then hard fires once more', () => {
  const w = decide({ turns: 5, context: 160000 }, 'none');
  assert.equal(w.level, 'warn');
  assert.equal(w.message, 'Token budget: this session is at 160k context and 5 turns. Write a handoff file (decisions, state, next step, paths) and continue in a fresh session (CLAUDE.md, Token budget). In a project thread: ask the coordinator to start it from that file, take no new work here, then end the turn. This is said once per limit.');
  assert.equal(decide({ turns: 6, context: 170000 }, 'warn'), null);
  const h = decide({ turns: 7, context: HARD.context }, 'warn');
  assert.equal(h.level, 'hard');
  assert.match(h.message, /Past the hard limit/);
  assert.equal(decide({ turns: 8, context: 260000 }, 'hard'), null);
  assert.equal(decide({ turns: WARN.turns, context: 1 }, 'none').level, 'warn');
  assert.equal(decide({ turns: HARD.turns, context: 1 }, 'none').level, 'hard');
});
test('the script prints one JSON line once per level and never fails', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tg-test-'));
  const tp = path.join(dir, 't.jsonl'); fs.writeFileSync(tp, line('a', 160000) + '\n');
  const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'token-guard.mjs');
  const sid = `test-${process.pid}-${Date.now()}`;
  const run = (input) => spawnSync(process.execPath, [script], { input, encoding: 'utf8', windowsHide: true });
  try {
    assert.equal(run(JSON.stringify({ session_id: sid, transcript_path: tp, hook_event_name: 'Stop', stop_hook_active: true })).stdout, '', 'not while another stop hook is active');
    const a = run(JSON.stringify({ session_id: sid, transcript_path: tp, hook_event_name: 'Stop' }));
    assert.equal(a.status, 0);
    assert.equal(a.stdout.trim().split('\n').length, 1);
    // The reason of a block reaches the agent; a systemMessage alone reaches only the person.
    assert.equal(JSON.parse(a.stdout).decision, 'block');
    assert.match(JSON.parse(a.stdout).reason, /160k context and 1 turns/);
    assert.equal(run(JSON.stringify({ session_id: sid, transcript_path: tp })).stdout, '');
    for (const bad of ['', 'garbage', JSON.stringify({ session_id: 'x', transcript_path: path.join(dir, 'missing') })]) {
      const r = run(bad); assert.equal(r.status, 0); assert.equal(r.stdout, '');
    }
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
    fs.rmSync(path.join(os.tmpdir(), 'unravis-token-guard', `${sid.replace(/[^A-Za-z0-9_-]/g, '')}.json`), { force: true });
  }
});
