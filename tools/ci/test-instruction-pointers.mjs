// Agent instructions must not send an agent to a file that is not there: every repository path written in
// backticks in these files has to exist. A wrong pointer costs a search on every session that follows it.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const FILES = ['CLAUDE.md', 'docs/prototypes/skill/SKILL.md', 'tools/factory/README.md'];
const REPO_PATH = /^(docs|tools|web|cmd|internal|testdata|desktop|\.github|\.claude)\/[\w.\-/]+$/;

export function pointers(text) {
  return [...text.matchAll(/`([^`\n]+)`/g)].flatMap((m) => m[1].split(/\s+/)).filter((t) => REPO_PATH.test(t));
}

assert.deepEqual(pointers('see `docs/a.md` and `node tools/b.mjs --x`, not `<slug>/c` or `owner/repo`'), ['docs/a.md', 'tools/b.mjs']);

const dead = FILES.flatMap((f) => pointers(fs.readFileSync(path.join(root, f), 'utf8'))
  .filter((p) => !fs.existsSync(path.join(root, p))).map((p) => `${f}: ${p}`));
assert.deepEqual(dead, [], `dead path(s) in agent instructions:\n${dead.join('\n')}`);
console.log(`instruction pointers: ok (${FILES.length} files)`);
