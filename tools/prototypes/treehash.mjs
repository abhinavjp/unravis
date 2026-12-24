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
const git = (args, input) => execFileSync('git', args, { input, windowsHide: true, maxBuffer: 128 * 1024 * 1024 });
const hashOf = (globs, paths, hash) => sha256([...new Set(paths.filter(p => globs.some(g => matches(p, g))))].sort().map(p => p + '\0' + hash(p)).join('\n'));

// One git program reads every file: one program per file took minutes on a busy PC, and the look for changed screens was cut off (BL-1323).
function blobHashes(ids) {
  const out = ids.length ? git(['cat-file', '--batch'], ids.join('\n') + '\n') : Buffer.alloc(0);
  const hashes = new Map();
  let at = 0;
  for (const id of ids) {
    const end = out.indexOf(10, at);
    const [name, type, size] = out.subarray(at, end).toString('utf8').split(' ');
    if (end < 0 || name !== id || type !== 'blob') throw new Error(`git could not read ${id} as a file`);
    hashes.set(id, sha256(out.subarray(end + 1, end + 1 + Number(size))));
    at = end + 1 + Number(size) + 1;
  }
  if (at !== out.length) throw new Error('git sent more than the files asked for');
  return hashes;
}

export function treeHash(globs, ref = null) {
  if (!ref) return hashOf(globs, git(['ls-files', '-z', '--cached', '--others', '--exclude-standard']).toString('utf8').split('\0').filter(Boolean), p => sha256(readFileSync(p)));
  const files = new Map(git(['ls-tree', '-r', '-z', ref]).toString('utf8').split('\0').filter(Boolean)
    .map(line => { const tab = line.indexOf('\t'); return [line.slice(tab + 1), line.slice(0, tab).split(' ')[2]]; }));
  const wanted = [...files.keys()].filter(p => globs.some(g => matches(p, g)));
  // Two unreadable names can look the same here, and one of the files would be left out of the hash without a word.
  if (wanted.some(p => p.includes('\uFFFD'))) throw new Error('a file of this screen has a name that is not UTF-8');
  const hashes = blobHashes([...new Set(wanted.map(p => files.get(p)))]);
  return hashOf(globs, wanted, p => hashes.get(files.get(p)));
}
