import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
export const sha256 = data => createHash('sha256').update(data).digest('hex');
export function matches(path, glob) {
  let re = '^';
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i];
    if (c === '*') {
      if (glob[i + 1] === '*') { i++; if (glob[i + 1] === '/') { i++; re += '(?:.*/)?'; } else re += '.*'; }
      else re += '[^/]*';
    } else re += c.replace(/[\\^$+?.()|{}\[\]]/g, '\\$&');
  }
  return new RegExp(re + '$').test(path);
}
const git = (...args) => execFileSync('git', args, { windowsHide: true, maxBuffer: 128 * 1024 * 1024 });
export function treeHash(globs, ref = null) {
  const files = (ref ? git('ls-tree', '-r', '-z', '--name-only', ref) : git('ls-files', '-z', '--cached', '--others', '--exclude-standard'))
    .toString('utf8').split('\0').filter(Boolean).filter(p => globs.some(g => matches(p, g))).sort();
  return sha256([...new Set(files)].map(p => p + '\0' + sha256(ref ? git('show', `${ref}:${p}`) : readFileSync(p))).join('\n'));
}
