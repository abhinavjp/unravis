#!/usr/bin/env node
// Usage: node render.mjs <round.json> [--out file.html]   (standalone page, no server)
import fs from 'node:fs';
import { FactoryError, parseArgs, parseJson } from '../factory/lib/cli-util.mjs';
import { renderRound } from './lib/render.mjs';

try {
  const { positionals: [file], values } = parseArgs(process.argv.slice(2), { out: 'value' }, [1]);
  const html = renderRound(parseJson(fs.readFileSync(file, 'utf8'), file));
  if (values.out) fs.writeFileSync(values.out, html);
  else process.stdout.write(html);
} catch (error) {
  console.error(error.message);
  process.exitCode = error instanceof FactoryError ? error.code : 2;
}
