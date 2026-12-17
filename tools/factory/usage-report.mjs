// Where did the tokens go? Reads Claude Code transcripts (*.jsonl) and splits usage into fresh input, cache write, cache read and output, per session,
// by context size, and the share spent on pure status turns. Read only, deterministic, no network.
//   node tools/factory/usage-report.mjs <transcript-dir> [--top 10] [--since ISO] [--json]
// Cost-equivalent weights are Sonnet-class price ratios (fresh input 1, cache write 1.25, cache read 0.1, output 5); the plan's own usage-limit weighting is not
// published, so use the shares to rank causes, not as the bill. A turn is counted once per message id (streamed copies are dropped).
import fs from 'node:fs';
import path from 'node:path';
import readline from 'node:readline';
import { pathToFileURL } from 'node:url';

const CHATTER = new Set(['mcp__hearthbot__no_reply_needed', 'mcp__hearthbot__update_progress_checklist', 'mcp__claude-code-remote__send_message',
  'mcp__hearthbot__post_message', 'ScheduleWakeup', 'mcp__hearthbot__send_later']);
const BUCKETS = [[5e4, '<50k'], [1e5, '50-100k'], [2e5, '100-200k'], [4e5, '200-400k'], [Infinity, '>400k']];
// A session past either limit should hand off to a fresh one (CLAUDE.md, token budget): every further turn re-reads its whole context.
export const LIMITS = { peakContext: 250000, turns: 3000 };
export const overLimit = (r) => r.peak > LIMITS.peakContext || r.turns > LIMITS.turns;
export const weight = (r) => r.input + 1.25 * r.cw + 0.1 * r.cr + 5 * r.out;

/** One transcript's lines -> { turns, input, cw, cr, out, toolChars, buckets, chatterTurns, chatterCost, peak, first, last, tools }. */
export function foldTranscript(lines, since = '') {
  const r = { turns: 0, input: 0, cw: 0, cr: 0, out: 0, toolChars: 0, peak: 0, first: '', last: '', chatterTurns: 0, chatterCost: 0, tools: {}, buckets: {} };
  for (const [, name] of BUCKETS) r.buckets[name] = { turns: 0, cost: 0 };
  const seen = new Set();
  for (const line of lines) {
    let o; try { o = JSON.parse(line); } catch { continue; }
    if (since && o.timestamp && o.timestamp < since) continue;
    if (o.timestamp) { r.first ||= o.timestamp; r.last = o.timestamp; }
    const m = o.message;
    if (o.type === 'user' && Array.isArray(m?.content)) {
      for (const c of m.content) if (c.type === 'tool_result') r.toolChars += (typeof c.content === 'string' ? c.content : JSON.stringify(c.content ?? '')).length;
    }
    if (o.type !== 'assistant' || !m?.usage) continue;
    const key = m.id || o.requestId; if (key) { if (seen.has(key)) continue; seen.add(key); }
    const u = m.usage, t = { input: u.input_tokens || 0, cw: u.cache_creation_input_tokens || 0, cr: u.cache_read_input_tokens || 0, out: u.output_tokens || 0 };
    const ctx = t.input + t.cw + t.cr, cost = weight(t);
    r.turns++; r.input += t.input; r.cw += t.cw; r.cr += t.cr; r.out += t.out; r.peak = Math.max(r.peak, ctx);
    const b = BUCKETS.find(([lim]) => ctx < lim)[1]; r.buckets[b].turns++; r.buckets[b].cost += cost;
    const calls = (Array.isArray(m.content) ? m.content : []).filter((c) => c.type === 'tool_use');
    for (const c of calls) r.tools[c.name] = (r.tools[c.name] || 0) + 1;
    if (calls.length && calls.every((c) => CHATTER.has(c.name))) { r.chatterTurns++; r.chatterCost += cost; }
  }
  return r;
}

export function combine(rows) {
  const tot = { sessions: rows.length, turns: 0, input: 0, cw: 0, cr: 0, out: 0, toolChars: 0, chatterTurns: 0, chatterCost: 0, buckets: {} };
  for (const [, name] of BUCKETS) tot.buckets[name] = { turns: 0, cost: 0 };
  for (const r of rows) {
    for (const k of ['turns', 'input', 'cw', 'cr', 'out', 'toolChars', 'chatterTurns', 'chatterCost']) tot[k] += r[k];
    for (const name of Object.keys(tot.buckets)) { tot.buckets[name].turns += r.buckets[name].turns; tot.buckets[name].cost += r.buckets[name].cost; }
  }
  tot.cost = weight(tot);
  return tot;
}

const f = (n) => (n >= 1e9 ? `${(n / 1e9).toFixed(2)}B` : n >= 1e6 ? `${(n / 1e6).toFixed(1)}M` : n >= 1e3 ? `${(n / 1e3).toFixed(0)}k` : String(Math.round(n)));
const pct = (a, b) => (b ? `${(100 * a / b).toFixed(1)}%` : 'n/a');

export function render(tot, rows, top) {
  const L = [`sessions ${tot.sessions}, turns ${f(tot.turns)}, fresh input ${f(tot.input)}, cache write ${f(tot.cw)}, cache read ${f(tot.cr)}, output ${f(tot.out)}, tool output ${f(tot.toolChars)} chars`,
    `raw tokens: cache read ${pct(tot.cr, tot.input + tot.cw + tot.cr + tot.out)}`,
    `cost-equivalent: cache read ${pct(0.1 * tot.cr, tot.cost)}, cache write ${pct(1.25 * tot.cw, tot.cost)}, output ${pct(5 * tot.out, tot.cost)}, fresh input ${pct(tot.input, tot.cost)}`,
    `status-only turns (no_reply, checklist, send_message, post_message, wakeups): ${tot.chatterTurns} of ${tot.turns} turns, ${pct(tot.chatterCost, tot.cost)} of cost`, '', 'cost by context size of the turn:'];
  for (const [name, b] of Object.entries(tot.buckets)) L.push(`  ${name.padEnd(9)} turns ${String(b.turns).padStart(6)}  ${pct(b.cost, tot.cost)}`);
  L.push('', `top ${top} sessions by cost:`);
  for (const r of [...rows].sort((a, b) => weight(b) - weight(a)).slice(0, top)) {
    const tp = Object.entries(r.tools).sort((a, b) => b[1] - a[1]).slice(0, 3).map(([k, v]) => `${k}:${v}`).join(' ');
    L.push(`  ${r.id} ${r.first.slice(5, 16)}..${r.last.slice(5, 16)} turns ${r.turns} peak ctx ${f(r.peak)} read ${f(r.cr)} out ${f(r.out)} tool out ${f(r.toolChars)} = ${pct(weight(r), tot.cost)} | ${tp}`);
  }
  const over = rows.filter(overLimit);
  L.push('', `sessions over the handoff limits (peak context > ${f(LIMITS.peakContext)} or turns > ${LIMITS.turns}): ${over.length}, ${pct(over.reduce((a, r) => a + weight(r), 0), tot.cost)} of cost`);
  return L.join('\n') + '\n';
}

async function main(argv) {
  const dir = argv[0];
  if (!dir || dir.startsWith('--')) { console.error('usage: usage-report.mjs <transcript-dir> [--top N] [--since ISO] [--json]'); return 2; }
  const opt = (n) => { const i = argv.indexOf(n); return i < 0 ? '' : argv[i + 1]; };
  const rows = [];
  for (const file of fs.readdirSync(dir).filter((n) => n.endsWith('.jsonl')).sort()) {
    const lines = [];
    for await (const l of readline.createInterface({ input: fs.createReadStream(path.join(dir, file)), crlfDelay: Infinity })) if (l) lines.push(l);
    const r = foldTranscript(lines, opt('--since')); r.id = file.slice(0, 8);
    if (r.turns) rows.push(r);
  }
  const tot = combine(rows);
  process.stdout.write(argv.includes('--json') ? JSON.stringify({ totals: tot, sessions: rows }, null, 1) + '\n' : render(tot, rows, Number(opt('--top')) || 10));
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) process.exit(await main(process.argv.slice(2)));
