// Coverage profile -> the declarations a test package executed. Pure functions, no I/O.

/** Parse a Go coverage profile (any mode). Returns Map(repo path -> [[startLine, endLine]]) of blocks that ran at least once. */
export function coveredBlocks(text, modulePath) {
  const out = new Map();
  const prefix = modulePath + '/';
  for (const line of text.split('\n')) {
    const m = /^(.+?):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$/.exec(line.trim());
    if (!m || Number(m[4]) === 0) continue;
    const file = m[1].startsWith(prefix) ? m[1].slice(prefix.length) : m[1] === modulePath ? '' : null;
    if (file === null) continue;
    let a = out.get(file);
    if (!a) out.set(file, a = []);
    a.push([Number(m[2]), Number(m[3])]);
  }
  return out;
}

/** Declaration ids (`path#key`) of the functions and methods whose line range contains the start of a covered block. */
export function coveredDecls(blocks, files) {
  const ids = new Set();
  for (const f of files) {
    const b = blocks.get(f.path);
    if (!b || f.error) continue;
    const fns = (f.decls || []).filter((d) => (d.kind === 'func' || d.kind === 'method') && d.line && d.end).sort((x, y) => x.line - y.line);
    for (const [s] of b) {
      // the innermost function that contains the block start (declarations are not nested, so the last one starting at or before it)
      let lo = 0, hi = fns.length - 1, hit = -1;
      while (lo <= hi) { const mid = (lo + hi) >> 1; if (fns[mid].line <= s) { hit = mid; lo = mid + 1; } else hi = mid - 1; }
      if (hit >= 0 && s <= fns[hit].end) ids.add(`${f.path}#${fns[hit].key}`);
    }
  }
  return ids;
}
