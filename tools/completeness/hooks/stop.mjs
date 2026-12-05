// Stop hook: runs the completeness checker in agent mode; new gaps block the stop (exit 2) up to 3 times per session.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { runHook, changedFiles, runChecker, formatQuestions } from './lib.mjs';

const MAX_BLOCKS = 3;

await runHook(async (ev) => {
  const files = changedFiles();
  if (files && files.length === 0) return; // nothing changed: instant and silent
  const sid = String(ev.session_id || 'nosession').replace(/[^A-Za-z0-9_-]/g, '_');
  const counter = path.join(os.tmpdir(), `unravis-completeness-stop-${sid}.json`);
  const res = await runChecker('agent');
  if (!res || res.ok) { fs.rmSync(counter, { force: true }); return; }
  let n = 0;
  try { n = JSON.parse(fs.readFileSync(counter, 'utf8')).blocks || 0; } catch { /* first block */ }
  if (ev.stop_hook_active || n >= MAX_BLOCKS) {
    // loop guard: let the agent stop, but make the owner see what is unresolved
    const list = res.questions.map((q, i) => `${i + 1}. ${q}`).join('\n');
    return { out: { systemMessage: `UNRESOLVED GATE QUESTIONS\n${list}` } };
  }
  fs.writeFileSync(counter, JSON.stringify({ blocks: n + 1 }));
  return { block: formatQuestions(`COMPLETENESS GATE: you cannot stop yet (block ${n + 1} of ${MAX_BLOCKS}). Answer these, or fix the work:`, res.questions) };
});
