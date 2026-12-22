// BL-1068: the glossary the command line and the AI tools serve is the screen's glossary.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import { OUTPUT, render } from '../glossary/generate.mjs';

test('internal/glossary/glossary.json matches web/src/lib/copy/deck.ts', async () => {
  const committed = fs.readFileSync(OUTPUT, 'utf8').replace(/\r\n/g, '\n');
  assert.equal(committed, await render(), 'run: node tools/glossary/generate.mjs');
});
