import test from 'node:test';
import assert from 'node:assert/strict';
import { foldTranscript, combine, weight, render, overLimit } from './usage-report.mjs';

const asst = (id, usage, tools = []) => JSON.stringify({ type: 'assistant', timestamp: '2026-12-13T10:00:00Z', message: { id, usage, content: tools.map((name) => ({ type: 'tool_use', name })) } });
const lines = [
  asst('m1', { input_tokens: 10, cache_creation_input_tokens: 1000, cache_read_input_tokens: 0, output_tokens: 50 }, ['Bash']),
  asst('m1', { input_tokens: 10, cache_creation_input_tokens: 1000, cache_read_input_tokens: 0, output_tokens: 50 }, ['Bash']), // streamed copy
  asst('m2', { input_tokens: 5, cache_creation_input_tokens: 0, cache_read_input_tokens: 150000, output_tokens: 20 }, ['mcp__hearthbot__no_reply_needed']),
  JSON.stringify({ type: 'user', message: { content: [{ type: 'tool_result', content: 'x'.repeat(500) }] } }),
  'not json',
];
test('a message counts once, buckets by context size and finds status-only turns', () => {
  const r = foldTranscript(lines);
  assert.equal(r.turns, 2);
  assert.equal(r.cr, 150000);
  assert.equal(r.toolChars, 500);
  assert.equal(r.buckets['100-200k'].turns, 1);
  assert.equal(r.buckets['<50k'].turns, 1);
  assert.equal(r.chatterTurns, 1);
  assert.equal(r.peak, 150005);
});
test('combine and render print shares of the cost-equivalent', () => {
  const r = foldTranscript(lines); r.id = 'abc';
  const tot = combine([r]);
  assert.equal(tot.cost, weight(tot));
  const text = render(tot, [r], 5);
  assert.match(text, /cache read/);
  assert.match(text, /status-only turns/);
  assert.match(text, /abc/);
});
test('a session past the context or turn limit is flagged for handoff', () => {
  assert.equal(overLimit({ peak: 300000, turns: 10 }), true);
  assert.equal(overLimit({ peak: 100000, turns: 4000 }), true);
  assert.equal(overLimit({ peak: 100000, turns: 100 }), false);
});
