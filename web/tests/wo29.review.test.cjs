// Whole-code review WO-29 (web/src/components, part 1): the fixes read from the component sources.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

const root = path.join(__dirname, '..');
const read = (name) => fs.readFileSync(path.join(root, 'src/components', name), 'utf8').replace(/\r\n/g, '\n');
const fn = (source, start, end) => {
  const from = source.indexOf(start);
  assert.ok(from >= 0, start + ' is in the source');
  const to = source.indexOf(end, from + start.length);
  return source.slice(from, to < 0 ? undefined : to);
};

test('WO29-F01: a ledger write that fails after another case opened does not put its error on the new case', () => {
  const panel = read('LedgerPanel.svelte');
  for (const [start, end] of [['async function add(', 'function addKey('], ['async function reuse(', 'async function remove('], ['async function remove(', 'function focusNow(']]) {
    const body = fn(panel, start, end);
    assert.match(body, /const cid = ledger\.caseId;/, start + ' notes the case it writes to');
    const caught = body.slice(body.indexOf('catch (error)'));
    assert.match(caught, /^catch \(error\) \{ if \(ledger\.caseId === cid\) /, start + ' shows its error only while the same case is open');
  }
});

test('WO29-F02: the export download address is let go only after the browser has had time to read it', () => {
  const save = fn(read('ExportPanel.svelte'), 'async function save()', '</script>');
  const m = /setTimeout\(\(\) => URL\.revokeObjectURL\(url\), ([\d_]+)\)/.exec(save);
  assert.ok(m, 'the object URL is revoked on a timer');
  assert.ok(Number(m[1].replace(/_/g, '')) >= 10000, 'revoked at once, a browser can cancel the download');
});

test('WO29-F03: a second throttled answer on the case key page restarts the wait instead of keeping the old timer', () => {
  const refused = fn(read('CaseKeyPage.svelte'), 'function refused(', 'async function submit(');
  const clear = refused.indexOf('if (waitTimer) clearTimeout(waitTimer);');
  const set = refused.indexOf('waitTimer = setTimeout(');
  assert.ok(clear >= 0 && set > clear, 'the old timer is cleared before a new one is set');
});

test('WO29-F04: the payload viewer clears its "Copied" timer when it closes', () => {
  const viewer = read('PayloadViewer.svelte');
  assert.match(viewer, /import \{ onDestroy \} from 'svelte';/);
  assert.match(viewer, /onDestroy\(\(\) => clearTimeout\(timer\)\);/);
});

test('WO29-F05: Blackbox lanes do not stay on "loading" when the read they started is cancelled with nothing to read next', () => {
  const lanes = read('BlackboxLanes.svelte');
  const effect = fn(lanes, '$effect(() => {\n    const ids = [...chosen];', 'onDestroy(');
  assert.match(effect, /if \(present !== true \|\| !\(to > from\)\) \{ if \(untrack\(\(\) => status\) === 'loading'\) status = 'idle'; return; \}/);
});

test('WO29-F06: a record picker answer for a replaced read is dropped, not written over the newer choice', () => {
  const pick = read('BlackboxRecordPick.svelte');
  const load = fn(pick, 'Promise.all([loadItemsOnce(abort.signal), blackboxApi.recordGet(area, abort.signal)]).then(([items, view]) => {', 'return () => abort.abort();');
  const guard = load.indexOf('if (abort.signal.aborted) return;');
  assert.ok(guard >= 0 && guard < load.indexOf('catalog = items.catalog;'), 'the answer is checked before it is used');
});
