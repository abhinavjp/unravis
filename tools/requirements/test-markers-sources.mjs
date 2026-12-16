import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { scanMarkersInSources } from './markers-sources.mjs';

function makeTempRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'markers-sources-test-'));
  execFileSync('git', ['init'], { cwd: dir, stdio: 'ignore' });
  return dir;
}

function writeAndTrack(dir, rel, content) {
  const abs = path.join(dir, rel);
  fs.mkdirSync(path.dirname(abs), { recursive: true });
  fs.writeFileSync(abs, content, 'utf8');
  execFileSync('git', ['add', rel], { cwd: dir, stdio: 'ignore' });
}

test('found marker in tracked non-test source file returns empty list', () => {
  const dir = makeTempRepo();
  try {
    writeAndTrack(
      dir,
      'docs/requirements/rc-scope.json',
      JSON.stringify({
        'rc.92': {
          items: [
            { id: 'BL-1', kind: 'ui', markers: ['Export Bundle'] },
            { id: 'BL-2', kind: 'cli', markers: ['--verify-bundle'] },
          ],
        },
      }),
    );
    writeAndTrack(dir, 'web/src/lib/Export.svelte', '<button>Export\n  Bundle</button>');
    writeAndTrack(dir, 'cmd/audit-explorer/main.go', 'const flag = "--verify-bundle"');

    const missing = scanMarkersInSources({ rc: 92, root: dir });
    assert.deepEqual(missing, []);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('missing marker is reported with id and marker', () => {
  const dir = makeTempRepo();
  try {
    writeAndTrack(
      dir,
      'docs/requirements/rc-scope.json',
      JSON.stringify({
        'rc.92': {
          items: [{ id: 'BL-10', kind: 'ui', markers: ['Never Built Button'] }],
        },
      }),
    );
    writeAndTrack(dir, 'web/src/App.svelte', '<div>Something else</div>');

    const missing = scanMarkersInSources({ rc: 92, root: dir });
    assert.deepEqual(missing, [{ id: 'BL-10', marker: 'Never Built Button' }]);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('marker only in a test file or excluded folder counts as missing', () => {
  const dir = makeTempRepo();
  try {
    writeAndTrack(
      dir,
      'docs/requirements/rc-scope.json',
      JSON.stringify({
        'rc.92': {
          items: [
            { id: 'BL-20', kind: 'cli', markers: ['Go Test Only Marker'] },
            { id: 'BL-21', kind: 'ui', markers: ['Web Test Only Marker'] },
            { id: 'BL-22', kind: 'ui', markers: ['Tests Dir Marker'] },
            { id: 'BL-23', kind: 'cli', markers: ['Testdata Dir Marker'] },
            { id: 'BL-24', kind: 'ui', markers: ['Dist Only Marker'] },
          ],
        },
      }),
    );
    writeAndTrack(dir, 'cmd/audit-explorer/main_test.go', 'const a = "Go Test Only Marker"');
    writeAndTrack(dir, 'web/src/App.test.ts', 'const b = "Web Test Only Marker"');
    writeAndTrack(dir, 'web/src/tests/helper.js', 'const c = "Tests Dir Marker"');
    writeAndTrack(dir, 'internal/foo/testdata/sample.txt', 'Testdata Dir Marker');
    writeAndTrack(dir, 'web/dist/index.html', '<div>Dist Only Marker</div>');

    const missing = scanMarkersInSources({ rc: 92, root: dir });
    assert.deepEqual(missing, [
      { id: 'BL-20', marker: 'Go Test Only Marker' },
      { id: 'BL-21', marker: 'Web Test Only Marker' },
      { id: 'BL-22', marker: 'Tests Dir Marker' },
      { id: 'BL-23', marker: 'Testdata Dir Marker' },
      { id: 'BL-24', marker: 'Dist Only Marker' },
    ]);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('doc-kind items are skipped', () => {
  const dir = makeTempRepo();
  try {
    writeAndTrack(
      dir,
      'docs/requirements/rc-scope.json',
      JSON.stringify({
        'rc.92': {
          items: [
            { id: 'BL-30', kind: 'doc', markers: ['Doc Only Heading'] },
            { id: 'BL-31', kind: 'ui', markers: ['Real UI Label'] },
          ],
        },
      }),
    );
    writeAndTrack(dir, 'web/src/App.svelte', '<span>Real UI Label</span>');

    const missing = scanMarkersInSources({ rc: 92, root: dir });
    assert.deepEqual(missing, []);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
