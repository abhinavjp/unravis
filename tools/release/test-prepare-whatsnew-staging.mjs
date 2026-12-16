// BL-721: Verify that Prepare-WhatsNew.ps1 stages and commits only its owned paths
// via New-OwnedPathsCommit and keeps two-space indentation in notes.json.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const readRepoFile = (relPath) => readFileSync(join(repoRoot, relPath), 'utf8');

test('BL-721: Prepare-WhatsNew.ps1 stages only owned paths and commits via New-OwnedPathsCommit', () => {
  const src = readRepoFile('tools/release/Prepare-WhatsNew.ps1');
  const match = src.match(/^\s*\$paths\s*=\s*@\(([^)]*)\)/m);
  assert.ok(match, 'Expected $paths = @(...) line in tools/release/Prepare-WhatsNew.ps1');

  const items = [...match[1].matchAll(/'([^']*)'|"([^"]*)"/g)].map((m) => m[1] ?? m[2]);
  assert.deepEqual(items, [
    'docs/whatsnew/fragments',
    'web/public/releases/notes.json',
    'web/public/whatsnew',
  ]);

  for (const forbidden of ['web/dist', 'cmd/unravis-setup/ui', 'cmd/unravis-lite/ui']) {
    assert.equal(match[0].includes(forbidden), false, `Owned $paths line must not include ${forbidden}`);
  }

  assert.match(src, /\bNew-OwnedPathsCommit\s+\$paths\b/);
});

test('BL-721: ReleaseLib.ps1 New-OwnedPathsCommit checks staged files and disables git hooks', () => {
  const src = readRepoFile('tools/release/ReleaseLib.ps1');
  const fnMatch = src.match(/^function New-OwnedPathsCommit\b[\s\S]*?^\}/m);
  assert.ok(fnMatch, 'Expected function New-OwnedPathsCommit in tools/release/ReleaseLib.ps1');

  const body = fnMatch[0];
  assert.match(body, /Get-PathsOutsideOwned/);
  assert.match(body, /git diff --cached --name-only/);
  assert.match(body, /core\.hooksPath=/);
});

test('BL-721: compile-notes.mjs and web/public/releases/notes.json preserve two-space indent and trailing newline', () => {
  const compileSrc = readRepoFile('tools/whatsnew/compile-notes.mjs');
  assert.match(compileSrc, /JSON\.stringify\(merged,\s*null,\s*2\)\s*\+\s*'\\n'/);
  assert.match(compileSrc, /writeFileSync\(o\.notes,\s*text\)/);

  const notesRaw = readRepoFile('web/public/releases/notes.json');
  assert.ok(
    notesRaw.replace(/\r\n/g, '\n').startsWith('{\n  "schema"'),
    'Expected web/public/releases/notes.json to start with {\\n  "schema"',
  );
  assert.doesNotThrow(() => JSON.parse(notesRaw));
});
