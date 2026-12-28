// BEST EFFORT, not a boundary: check-then-open cannot be made race-free in Node on Windows (a folder swapped for a junction between the
// lstat and the open is followed). Usage readings therefore never use this: they arrive over an owner-held loopback socket (conduct/cli-usage.mjs).
// Reads of files the worker wrote (<root>\outbox\...), by the owner's runner. The worker can plant links (Developer Mode lets a standard
// account create symlinks and junctions); a link to a UNC or WebDAV path would make the owner's process connect there and send the owner's
// credential. So nothing here ever opens a path through a link: the base and every component below it are lstat-ed (symlinks and
// junctions refused), UNC, device and traversal paths are refused before touching the disk, only regular files are opened, the
// opened descriptor must be the file that was checked (dev and ino), and reads are bounded. Any problem is null: never an error to follow.
import fs from 'node:fs';
import path from 'node:path';

export const MAX_TEXT = 1024 * 1024;
const NAME = /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/u;

/** Pure: why `file` may not be read as a path below `base`, or null. Never touches the disk. */
export function pathProblem(base, file) {
  if (typeof base !== 'string' || typeof file !== 'string' || !base || !file) return 'path missing';
  if (file.includes('\0') || base.includes('\0')) return 'path has a NUL';
  if (/^(?:\\\\|\/\/)/u.test(file) || /^(?:\\\\|\/\/)/u.test(base)) return 'UNC or device path';
  if (/^[\\/]{2}[?.][\\/]/u.test(file) || /^[A-Za-z]:(?![\\/])/u.test(file)) return 'device or drive-relative path';
  if (!path.isAbsolute(base) || !path.isAbsolute(file)) return 'path is not absolute';
  const rel = path.relative(path.resolve(base), path.resolve(file));
  if (!rel || rel.startsWith('..') || path.isAbsolute(rel)) return 'path is outside the base';
  if (rel.split(path.sep).some((part) => part.includes(':'))) return 'stream or drive syntax in a name';
  return null;
}

// Node reports a symlink and a junction as a symbolic link; Windows file attributes are not in its Stats.
const isLink = (st) => st.isSymbolicLink();

/** The lstat of `file` when `base` and every component below it is a real folder and the last is the wanted kind (regular file or folder). */
function checked(base, file, kind) {
  if (pathProblem(base, file)) return null;
  try {
    const parts = path.relative(path.resolve(base), path.resolve(file)).split(path.sep);
    let current = path.resolve(base), st = fs.lstatSync(current);
    if (isLink(st) || !st.isDirectory()) return null; // the base itself may have been swapped for a link
    for (const [i, part] of parts.entries()) {
      current = path.join(current, part);
      st = fs.lstatSync(current, { bigint: false });
      if (isLink(st)) return null;
      if (i < parts.length - 1 ? !st.isDirectory() : !(kind === 'file' ? st.isFile() : st.isDirectory())) return null;
    }
    return st;
  } catch { return null; }
}

/** The tail (at most maxBytes) of a regular file below base, or null. */
export function readTail(base, file, maxBytes = MAX_TEXT) {
  const seen = checked(base, file, 'file');
  if (!seen) return null;
  let fd = null;
  try {
    const before = fs.lstatSync(file, { bigint: true });
    fd = fs.openSync(file, 'r');
    const opened = fs.fstatSync(fd, { bigint: true });
    if (!opened.isFile() || opened.ino !== before.ino || opened.dev !== before.dev) return null;
    const size = Number(opened.size), n = Math.min(size, maxBytes), buf = Buffer.alloc(n);
    if (n) fs.readSync(fd, buf, 0, n, size - n);
    return buf.toString('utf8');
  } catch { return null; } finally { if (fd !== null) try { fs.closeSync(fd); } catch { /* closed */ } }
}

/** A JSON file below base, parsed; null when unsafe, bigger than maxBytes (a tail of JSON is not JSON) or unparsable. */
export function readJsonBelow(base, file, maxBytes = MAX_TEXT) {
  const seen = checked(base, file, 'file');
  if (!seen || seen.size > maxBytes) return null;
  const text = readTail(base, file, maxBytes);
  try { return text === null ? null : JSON.parse(text); } catch { return null; }
}

/** Names of the real folders directly in `dir` (below base) whose names are plain: no links, no odd characters. */
export function listFolders(base, dir) {
  if (!checked(base, dir, 'dir')) return null;
  try {
    return fs.readdirSync(dir).filter((name) => NAME.test(name) && checked(base, path.join(dir, name), 'dir') !== null);
  } catch { return null; }
}

/** True when `file` is a regular file below base reached through real folders only (no link, junction, UNC or device path). */
export const plainFileBelow = (base, file) => checked(base, file, 'file') !== null;
