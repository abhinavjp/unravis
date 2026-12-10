import { pathToFileURL } from 'node:url';
import path from 'node:path';
import { collectSnapshot, validateSnapshot } from './collect.mjs';
import { parseArgs } from '../lib/cli-util.mjs';

export async function main(args = [], { collector = collectSnapshot, output = process.stdout } = {}) {
  const { values } = parseArgs(args, { once: 'flag' }, [0]);
  const snapshot = await collector({ root: values.root });
  if (validateSnapshot(snapshot).length) return 1;
  output.write(`${JSON.stringify(snapshot, null, 2)}\n`);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code; }, (error) => {
    process.stderr.write(`board: ${error.message}\n`);
    process.exitCode = 1;
  });
}
