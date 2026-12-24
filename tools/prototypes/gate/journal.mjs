import { appendFileSync } from 'node:fs';
import { readFile, rename, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { stateReusable } from './incremental.mjs';
import { digest, safeShot, sha256 } from './runtime.mjs';

// Every clean state is written down the moment its pictures are on disk, so a run that breaks off (or ends with a few failures) is continued by
// running the same command into the same folder. Only a clean PASS is kept: anything else is captured again. The journal counts only for exactly
// the same gate, prototype, capture code, built app, commit and browser, and each state only while its pictures still hash to what was recorded.

export const jobKey = ({ state, theme, viewport }) => digest([state.id, state.fixture, state.path, theme, viewport]);

const parse = (line) => { try { return JSON.parse(line); } catch { return null; } }; // The last line of a killed run may be cut off.

async function intact(state, directory) {
  for (const side of ['proto', 'built', 'pair']) {
    const shot = state.shots?.[side];
    if (typeof shot !== 'string' || !safeShot(shot)) return false;
    try {
      if (sha256(await readFile(path.join(directory, shot))) !== state[side + 'Hash']) return false;
    } catch (error) {
      if (error.code === 'ENOENT') return false;
      throw error;
    }
  }
  return true;
}

export async function openJournal(directory, identity) {
  const file = path.join(directory, 'journal.jsonl');
  const header = identity && JSON.stringify({ journal: 1, ...identity });
  let lines = [];
  try { lines = (await readFile(file, 'utf8')).split('\n').filter(Boolean); } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  const states = new Map();
  let note = '';
  if (lines.length && lines[0] === header) {
    for (const line of lines.slice(1)) {
      const entry = parse(line);
      if (entry && stateReusable(entry.state)) states.set(entry.key, entry.state);
    }
    note = 'Resume: the journal holds ' + states.size + ' clean states';
  } else if (lines.length) note = 'Resume: journal ignored, the gate, prototype, built app, commit or browser changed';
  // Written afresh, so that a cut-off line cannot swallow the next one.
  await writeFile(file + '.tmp', [header || '', ...[...states].map(([key, state]) => JSON.stringify({ key, state }))].join('\n') + '\n');
  await rename(file + '.tmp', file);
  return {
    note,
    async take(job) {
      const state = states.get(jobKey(job));
      return state && await intact(state, directory) ? { ...structuredClone(state), resumed: true } : null;
    },
    add(result, job) {
      if (header && stateReusable(result)) appendFileSync(file, JSON.stringify({ key: jobKey(job), state: result }) + '\n');
    }
  };
}
