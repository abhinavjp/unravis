// Exercise the real CLI with an offline observer and read-only command runner.
import fs from 'node:fs';
import path from 'node:path';
import { cli } from '../../conduct.mjs';

const root = process.argv[process.argv.indexOf('--root') + 1];
const facts = JSON.parse(fs.readFileSync(path.join(root, 'observation.json'), 'utf8'));
const run = (command, args) => {
  if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--git-path') {
    return { status: 0, stdout: '.git/factory/gate-result.json\n' };
  }
  if (command === 'git' && args[0] === 'rev-parse' && args[1] === 'HEAD') {
    return { status: 0, stdout: `${facts.fixtureHead}\n` };
  }
  if (command === 'git' && args[0] === 'rev-parse' && args[1].startsWith('HEAD:')) {
    return { status: 0, stdout: `${'a'.repeat(40)}\n` };
  }
  if (command === 'git' && args[0] === 'show') {
    const hashes = Object.fromEntries(['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'].map((name) => [name, 'a'.repeat(40)]));
    return { status: 0, stdout: args[1].endsWith('autonomy.json') ? '{"level":2}' : JSON.stringify({ subject: { treeHash: hashes } }) };
  }
  if (command === 'git' && args[0] === 'status') return { status: 0, stdout: '' };
  if (command === 'git' && args[0] === 'diff') {
    return { status: 0, stdout: facts.fixtureDiff };
  }
  throw new Error('Unexpected command in dry-run');
};
process.exitCode = await cli(process.argv.slice(2), { run, getFacts: () => facts, getLedger: () => [] });
