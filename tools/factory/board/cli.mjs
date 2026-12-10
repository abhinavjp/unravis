import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { collectSnapshot, validateSnapshot } from './collect.mjs';
import { main as serve } from './server.mjs';
import { findRoot, parseArgs, requireValid } from '../lib/cli-util.mjs';

export async function main(args = [], { collector = collectSnapshot, output = process.stdout, ...options } = {}) {
  const { positionals: [command], values } = parseArgs(args, { json: 'flag', port: 'value' }, [0, 1]);
  if (command === 'serve') return serve(args, options);
  requireValid(command === undefined && values.port === undefined, 'Usage: factory board [--json] [--root DIR]');
  const snapshot = await collector({ root: findRoot(values.root) });
  if (validateSnapshot(snapshot).length) throw new Error('Invalid snapshot');
  output.write(`${JSON.stringify(snapshot, null, 2)}\n`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).catch((error) => {
    process.stderr.write(`board: ${error.message}\n`);
    process.exitCode = 2;
  });
}
