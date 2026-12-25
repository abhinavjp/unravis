// Token-budget guard, a Claude Code hook (Stop). Reads { session_id, transcript_path, hook_event_name } from stdin, measures the session transcript and,
// when it crosses a limit, stops the agent from ending its turn once, with the reason: write a handoff and move to a fresh session (CLAUDE.md, Token budget).
// Until 23 Dec 2026 it printed a systemMessage, which only the person sees: the agent never got the warning, and from 16 to 23 Dec sessions that
// passed the hard limit made 97% of the PC's token cost (BL-REV-07). `decision: block` is the form whose reason reaches the agent.
// Warns once per level per session (state in os.tmpdir()/unravis-token-guard/<session_id>.json). Always exits 0 and prints nothing on any error.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

export const WARN = { context: 150000, turns: 2000 };
export const HARD = { context: 250000, turns: 3000 };
const RANK = { none: 0, warn: 1, hard: 2 };

/** Transcript lines -> { turns, context }: distinct assistant message ids, and input + cache write + cache read of the last assistant message. */
export function measure(lines) {
  const seen = new Set();
  let turns = 0, context = 0, anon = 0;
  for (const line of lines) {
    let o; try { o = JSON.parse(line); } catch { continue; }
    const m = o && o.message;
    if (!o || o.type !== 'assistant' || !m || !m.usage) continue;
    const key = m.id || o.requestId || `anon-${anon++}`;
    if (!seen.has(key)) { seen.add(key); turns++; }
    const u = m.usage;
    context = (u.input_tokens || 0) + (u.cache_creation_input_tokens || 0) + (u.cache_read_input_tokens || 0);
  }
  return { turns, context };
}

/** { level: 'warn'|'hard', message } when a limit is crossed that has not been announced yet (lastLevel: 'none'|'warn'|'hard'), else null. */
export function decide({ turns, context }, lastLevel = 'none') {
  const level = context >= HARD.context || turns >= HARD.turns ? 'hard' : context >= WARN.context || turns >= WARN.turns ? 'warn' : null;
  if (!level || RANK[level] <= (RANK[lastLevel] || 0)) return null;
  const lead = level === 'hard' ? 'Token budget: Past the hard limit, this session is' : 'Token budget: this session is';
  return { level, message: `${lead} at ${Math.round(context / 1000)}k context and ${turns} turns. Write a handoff file (decisions, state, next step, paths) and continue in a fresh session (CLAUDE.md, Token budget). In a project thread: ask the coordinator to start it from that file, take no new work here, then end the turn. This is said once per limit.` };
}

function main() {
  const input = JSON.parse(fs.readFileSync(0, 'utf8'));
  const id = String(input.session_id || '').replace(/[^A-Za-z0-9_-]/g, '');
  if (!id || !input.transcript_path) return;
  const result = measure(fs.readFileSync(input.transcript_path, 'utf8').split('\n').filter(Boolean));
  const dir = path.join(os.tmpdir(), 'unravis-token-guard'), file = path.join(dir, `${id}.json`);
  let last = 'none'; try { last = JSON.parse(fs.readFileSync(file, 'utf8')).level || 'none'; } catch { /* first run */ }
  const d = decide(result, last);
  // stop_hook_active: another Stop hook already made this turn go on. Say it at the next stop, so that hooks never keep each other going.
  if (!d || input.stop_hook_active) return;
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(file, JSON.stringify({ level: d.level }));
  process.stdout.write(JSON.stringify({ decision: 'block', reason: d.message, systemMessage: d.message }) + '\n');
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try { main(); } catch { /* a hook must never break a session */ }
  process.exit(0);
}
