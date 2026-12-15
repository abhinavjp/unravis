#!/usr/bin/env node
// Continuous marker pre-flight (no build): verifies every non-doc marker for rc.N in
// docs/requirements/rc-scope.json occurs in at least one tracked non-test source file
// under web/src, cmd, or internal.
//   node tools/requirements/markers-sources.mjs --rc 92 [--scope docs/requirements/rc-scope.json] [--root .] [--json]
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { normalizeMarker } from './check.mjs';
import { loadHaystack } from './proto-coverage.mjs';

const EXCLUDED_RE = /(?:_test\.go$|\.test\.[^/]+$|(?:^|\/)(?:tests|testdata|docs|\.forge)\/|^web\/dist\/)/i;

function isIncludedSource(relPath) {
  const rel = relPath.replace(/\\/g, '/');
  if (!/^(?:web\/src|cmd|internal)\//.test(rel)) return false;
  return !EXCLUDED_RE.test(rel);
}

function listTrackedSources(root) {
  const out = execFileSync('git', ['ls-files', '-z', '--', 'web/src', 'cmd', 'internal'], {
    cwd: root,
    encoding: 'utf8',
    windowsHide: true,
    maxBuffer: 64 * 1024 * 1024,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  return out.split('\0').filter(Boolean).filter(isIncludedSource);
}

/**
 * Scan tracked non-test source files under web/src, cmd, and internal for every
 * non-doc marker of rc.<rc> in scopePath. Returns missing [{ id, marker }].
 */
export function scanMarkersInSources({ rc, scopePath = 'docs/requirements/rc-scope.json', root = process.cwd() }) {
  const absScope = isAbsolute(scopePath) ? scopePath : join(root, scopePath);
  if (!existsSync(absScope)) return [];
  const scopeAll = JSON.parse(readFileSync(absScope, 'utf8'));
  const scope = scopeAll[`rc.${rc}`];
  if (!scope) return [];

  const items = (scope.items ?? []).filter((it) => it.kind !== 'doc' && (it.markers ?? []).length > 0);
  if (!items.length) return [];

  const haystacks = [];
  for (const rel of listTrackedSources(root)) {
    const abs = join(root, rel);
    if (!existsSync(abs)) continue;
    haystacks.push(loadHaystack(abs));
  }

  const missing = [];
  for (const it of items) {
    for (const marker of it.markers ?? []) {
      const needle = normalizeMarker(marker);
      if (!haystacks.some((h) => h.includes(needle))) {
        missing.push({ id: it.id, marker });
      }
    }
  }
  return missing;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const a = process.argv.slice(2);
  const g = (k, d) => (a.includes(k) ? a[a.indexOf(k) + 1] : d);
  const rc = Number(g('--rc'));
  if (!rc) {
    console.error('usage: markers-sources.mjs --rc <n> [--scope file] [--root dir] [--json]');
    process.exit(2);
  }
  const missing = scanMarkersInSources({
    rc,
    scopePath: g('--scope', 'docs/requirements/rc-scope.json'),
    root: g('--root', process.cwd()),
  });
  if (a.includes('--json')) {
    console.log(JSON.stringify(missing, null, 2));
  } else {
    for (const m of missing) console.error(`MARKER-MISSING-SOURCE ${m.id}: "${m.marker}"`);
    console.log(missing.length ? `rc.${rc} source markers FAILED: ${missing.length} missing` : `rc.${rc} source markers passed`);
  }
  process.exit(missing.length ? 1 : 0);
}
