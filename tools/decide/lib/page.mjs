// A claude.ai page for one decision: a folder to publish as a private artifact. The page keeps its answers in its own
// database and hands them to the chat beside it; the session that asked reads them there and writes a receipt back.
import fs from 'node:fs';
import path from 'node:path';
import { chatText } from './chat.mjs';
import { renderRound } from './render.mjs';
import * as store from './store.mjs';
import { roundFiles } from './round.mjs';
import { parseJson, readJsonIf, requireAllowed, requireValid, writeJson } from './util.mjs';

// Only the owner of the page may answer. Without rules, anyone it is shared with could.
export const CAPABILITIES = { db: { rules: ['submissions', 'receipts', 'drafts'].map((name) => ({ path: name, read: 'admin', write: 'owner' })) } };
const esc = (s) => String(s).replace(/[&<>"']/gu, (c) => `&#${c.charCodeAt(0)};`);

const MARKER = '.decide-page.json'; // names the files this tool wrote, so that a folder of somebody else's is never touched
export function buildPage(id, out) {
  const mine = readJsonIf(path.join(out, MARKER));
  requireAllowed(mine || !fs.existsSync(out) || !fs.readdirSync(out).length, `${out} already holds other files. Name a new folder.`, 'not-empty');
  for (const file of mine?.files ?? []) fs.rmSync(path.join(out, file), { force: true });
  const meta = store.readMeta(id), round = store.readRound(id);
  let html = renderRound(round, { host: { kind: 'claude', agent: 'Claude', decision: id, revision: meta.revision, digest: meta.digest, prints: store.prints(id), draft: null } });
  const title = '<title>Decision wizard</title>\n';
  requireValid(html.includes(title), 'page.html has no title slot');
  html = html.replace(title, () => `<title>${esc(round.title)}</title>\n<meta name="claude:search" content="A decision page: one question at a time, with options, a suggested pick, a custom answer and Not sure, then a review and a Send button that returns the answers to the chat. Like a guided form or short survey.">\n`);
  fs.mkdirSync(out, { recursive: true });
  fs.writeFileSync(path.join(out, 'index.html'), html);
  const files = ['index.html', ...roundFiles(round)];
  for (const file of roundFiles(round)) { fs.mkdirSync(path.dirname(path.join(out, file)), { recursive: true }); fs.copyFileSync(path.join(store.filesDir(id), file), path.join(out, file)); }
  writeJson(path.join(out, MARKER), { decision: id, files });
  return { meta, files, chat: chatText(round) };
}

// The envelope inside whatever the database tool saved: the document itself, a line of JSON around it, or the envelope alone.
export function findEnvelope(text) {
  const seen = [];
  const look = (value, depth = 0) => {
    if (!value || depth > 6) return;
    if (typeof value === 'string') { if (value.startsWith('{')) { try { look(JSON.parse(value), depth + 1); } catch { /* plain text */ } } return; }
    if (typeof value !== 'object') return;
    if (value.protocol && value.submission && value.answers) { seen.push(value); return; }
    Object.values(value).forEach((v) => look(v, depth + 1));
  };
  try { look(parseJson(text, 'file')); } catch { for (const line of String(text).split('\n')) look(line.trim()); }
  const ids = new Set(seen.map((e) => e.submission));
  requireValid(ids.size === 1, ids.size ? 'More than one set of answers in this file: give the newest alone' : 'No answers from a decision page in this file');
  return seen[0];
}
