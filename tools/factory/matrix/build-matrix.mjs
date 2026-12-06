// node tools/factory/matrix/build-matrix.mjs [--root R] [--out file]   Writes the derived matrix (stdout without --out). See README.md.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildMatrix, stringify } from './lib/matrix.mjs';

export const defaultRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

/** Tiny flag parser: valued flags and boolean flags; returns null on an unknown flag or a missing value. */
export function parseArgs(argv, valued, bool = []) {
  const out = {};
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (valued.includes(a)) { if (i + 1 >= argv.length) return null; out[a.slice(2)] = argv[++i]; }
    else if (bool.includes(a)) out[a.slice(2)] = true;
    else return null;
  }
  return out;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const args = parseArgs(process.argv.slice(2), ['--root', '--out']);
  if (!args) { console.error('usage: node tools/factory/matrix/build-matrix.mjs [--root R] [--out file]'); process.exit(2); }
  const text = stringify(buildMatrix(path.resolve(args.root || defaultRoot)));
  if (args.out) fs.writeFileSync(args.out, text); else process.stdout.write(text);
}
