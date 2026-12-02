import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, realpathSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const MAX_OUTPUT = 256 * 1024 * 1024;
const nul = (buffer) => buffer.toString('utf8').split('\0').filter(Boolean);

export function git(root, args, { input, env, optional = false } = {}) {
  const result = spawnSync('git', args, {
    cwd: root, input, maxBuffer: MAX_OUTPUT, windowsHide: true,
    env: { ...process.env, GIT_NO_LAZY_FETCH: '1', GIT_OPTIONAL_LOCKS: '0', ...env },
  });
  if (result.error) throw result.error;
  if (result.status === 0) return result.stdout;
  if (optional) return undefined;
  throw new Error('git ' + args[0] + ' failed: ' + result.stderr.toString('utf8').trim());
}

export function revision(root, ref, optional = false) {
  return git(root, ['rev-parse', '--verify', '--end-of-options', ref + '^{commit}'], { optional })?.toString().trim();
}

function worktreeBytes(root, file) {
  const path = join(root, file);
  return worktreeStat(path)?.isFile() ? readFileSync(path) : undefined;
}

function worktreeStat(path) {
  try {
    return statSync(path);
  } catch (error) {
    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return undefined;
    throw error;
  }
}

export function repository(root, ref) {
  const cache = new Map();
  let temporary;
  const worktree = ref === 'WORKTREE';
  function bytes(file) {
    if (!cache.has(file)) {
      const data = worktree ? worktreeBytes(root, file) : git(root, ['show', ref + ':' + file], { optional: true });
      cache.set(file, data);
    }
    return cache.get(file);
  }
  function prefetch(files) {
    const paths = [...new Set(files)].filter((file) => !cache.has(file));
    if (worktree || paths.length < 3) return;
    const refs = paths.map((file) => ref + ':' + file);
    const metadata = git(root, ['cat-file', '--batch-check'], { input: refs.join('\n') + '\n' }).toString().trimEnd().split('\n');
    let batch = [];
    let argLength = 0;
    function flush() {
      if (!batch.length) return;
      // Git show concatenates raw blobs. Split its output at the sizes just read from the same immutable tree.
      const output = git(root, ['show', ...batch.map(({ ref }) => ref)]);
      let offset = 0;
      for (const { file, size } of batch) {
        cache.set(file, output.subarray(offset, offset + size));
        offset += size;
      }
      if (offset !== output.length) throw new Error('Git returned unexpected blob sizes');
      batch = [];
      argLength = 0;
    }
    for (const [index, file] of paths.entries()) {
      const entry = /^[0-9a-f]+ blob (\d+)$/.exec(metadata[index]);
      if (!entry) throw new Error('Expected a Git blob for ' + file);
      if (argLength + refs[index].length > 16_000) flush();
      batch.push({ file, ref: refs[index], size: Number(entry[1]) });
      argLength += refs[index].length + 3;
    }
    flush();
  }
  return {
    ref: worktree ? undefined : ref,
    bytes, prefetch,
    read: (file) => bytes(file)?.toString('utf8').replace(/^\uFEFF/, ''),
    has: (file) => worktree ? (worktreeStat(join(root, file))?.isFile() ?? false) : bytes(file) !== undefined,
    list(pathspec) {
      const files = worktree
        ? git(root, ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', ...pathspec])
        : git(root, ['ls-tree', '-r', '-z', '--name-only', ref, '--', ...pathspec]);
      return [...new Set(nul(files))].sort();
    },
    diskRoot() {
      if (worktree) return root;
      if (!temporary) {
        temporary = mkdtempSync(join(tmpdir(), 'unravis-completeness-tree-'));
        const objects = git(root, ['rev-parse', '--path-format=absolute', '--git-path', 'objects']).toString().trim();
        const env = { GIT_ALTERNATE_OBJECT_DIRECTORIES: objects };
        git(temporary, ['init', '--quiet']);
        git(temporary, ['-c', 'core.autocrlf=false', '-c', 'core.hooksPath=nonexistent-hooks',
          'checkout', '--quiet', '--detach', ref], { env });
        // Factory helpers can run Git from the snapshot after the checkout, too.
        writeFileSync(join(temporary, '.git/objects/info/alternates'), objects + '\n');
        for (const folder of ['node_modules', 'tools/node_modules', 'tools/e2e/node_modules']) {
          const installed = join(root, folder);
          const target = join(temporary, folder);
          if (worktreeStat(installed)?.isDirectory() && !worktreeStat(target) && worktreeStat(resolve(target, '..'))?.isDirectory()) {
            symlinkSync(installed, target, 'junction');
          }
        }
      }
      return temporary;
    },
    dispose() {
      if (!temporary) return;
      const directory = resolve(temporary);
      if (resolve(directory, '..') !== realpathSync(tmpdir()) && resolve(directory, '..') !== resolve(tmpdir())) {
        throw new Error('Refusing to remove a snapshot outside the temporary directory');
      }
      rmSync(directory, { recursive: true, force: true });
    },
  };
}

export function diffNames(root, base, head, localUntracked) {
  const refs = head === 'WORKTREE' ? [base] : [base, head];
  const tracked = nul(git(root, ['diff', '--name-only', '-z', '--no-renames', ...refs, '--']));
  const untracked = head === 'WORKTREE'
    ? localUntracked ?? nul(git(root, ['ls-files', '-z', '--others', '--exclude-standard'])) : [];
  return { files: [...new Set([...tracked, ...untracked])].sort(), untracked };
}

// When the merge-base is HEAD, status can answer the hook's no-op question in
// one process, including staged, unstaged and untracked paths.
export function worktreeStatus(root, base, relevant) {
  const status = nul(git(root, ['status', '--porcelain=v2', '-z', '--branch', '--no-ahead-behind',
    '--untracked-files=all', '--no-renames']));
  const untracked = status.filter((record) => record.startsWith('? ')).map((record) => record.slice(2));
  const irrelevant = status.includes('# branch.oid ' + base) && status.every((record) => {
    if (record.startsWith('# ')) return true;
    if (record.startsWith('? ')) return !relevant(record.slice(2));
    const ordinary = /^1 (?:\S+ ){7}([\s\S]+)$/.exec(record);
    return ordinary ? !relevant(ordinary[1]) : false;
  });
  return { irrelevant, untracked };
}

function patchPath(header) {
  if (!header.startsWith('"')) return header.replace(/\t$/, '');
  const quoted = header.slice(1, header.lastIndexOf('"'));
  const chunks = quoted.match(/\\[0-7]{3}|\\.|[^\\]+/g) ?? [];
  return Buffer.concat(chunks.map((chunk) => {
    if (/^\\[0-7]{3}$/.test(chunk)) return Buffer.from([parseInt(chunk.slice(1), 8)]);
    if (chunk.startsWith('\\')) return Buffer.from(JSON.parse('"' + chunk + '"'));
    return Buffer.from(chunk);
  })).toString();
}

export function diffLines(root, base, head, paths, untracked) {
  const changed = new Map(paths.map((file) => [file, []]));
  const newFiles = new Set(untracked);
  const tracked = paths.filter((file) => !newFiles.has(file));
  for (const file of paths) if (newFiles.has(file)) changed.set(file, null);
  if (!tracked.length) return changed;
  const refs = head === 'WORKTREE' ? [base] : [base, head];
  const patch = git(root, ['--literal-pathspecs', 'diff', '--no-ext-diff', '--no-textconv', '--no-color', '--no-renames',
    '--no-prefix', '--unified=0', ...refs, '--', ...tracked]).toString();
  let path;
  let remaining = 0;
  for (const line of patch.split('\n')) {
    if (remaining) {
      if (/^[+ ]/.test(line)) remaining--;
      continue;
    }
    if (line.startsWith('diff --git ')) path = undefined;
    else if (line.startsWith('+++ ')) path = patchPath(line.slice(4));
    else {
      const hunk = /^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@/.exec(line);
      if (!hunk) continue;
      const first = Number(hunk[1]);
      remaining = hunk[2] === undefined ? 1 : Number(hunk[2]);
      if (remaining) changed.get(path)?.push([first, first + remaining - 1]);
    }
  }
  return changed;
}
