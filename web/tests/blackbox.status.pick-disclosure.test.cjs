const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// BL-1089: the status What to record picker follows the approved prototype's recBody (lines 1051-1072): one line, then the list behind
// "Pick items one by one", and each SQL check theme as its own group with a live "N of M on" chip. The wizard picker is not changed.
const root = path.resolve(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');
const proto = read('prototype/blackbox-status-charts-PROTOTYPE.html');
const picker = read('src/components/BlackboxStatusRecordPicker.svelte');
const rows = read('src/components/BlackboxStatusRecordRows.svelte');
const pick = read('src/components/BlackboxRecordPick.svelte');
const copy = read('src/lib/copy/blackboxChecksCopy.ts');
const wizard = read('src/components/blackboxChecks/CheckPicker.svelte');

test('BL1089-1: the prototype still has the disclosure, the group chip and the one line', () => {
  assert.match(proto, /<summary>Pick items one by one<\/summary>/);
  assert.match(proto, /class="cap-grp"/);
  assert.match(proto, /is a good start\. You can leave it as it is\./);
});

test('BL1089-2: the list sits in <details id="cap-list"> named exactly Pick items one by one, open for Custom or when the person opened it', () => {
  assert.match(copy, /pickOneByOne: 'Pick items one by one'/);
  assert.match(picker, /<details id="cap-list" class="cap-list" data-cl=\{area\} use:listFold=\{\{ key: area, initial: !!capList\[area\] \|\| custom \}\}>/);
  assert.doesNotMatch(picker, /<details id="cap-list"[^>]* open=/); // one owner: no reactive open attribute
  assert.match(picker, /<summary>\{T\.pickOneByOne\}<\/summary>/);
  const folds = fs.readFileSync(path.join(__dirname, '..', 'src', 'lib', 'blackboxListFolds.svelte.ts'), 'utf8');
  assert.match(folds, /if \(!!capList\[args\.key\] !== el\.open\) capList\[args\.key\] = el\.open;/);
  assert.match(folds, /update\s*\(\s*next:/);
  assert.match(folds, /if\s*\(!prev\s*&&\s*next\.initial\s*&&\s*!el\.open\)\s*\{\s*skip\s*=\s*true;\s*el\.open\s*=\s*true;\s*\}/);
  assert.match(folds, /prev\s*=\s*next\.initial;/);
  assert.doesNotMatch(picker, /<summary[^>]*onclick/);
  assert.match(picker, /const custom = \$derived\(view\.pick === 'custom'\)/);
});

test('BL1089-3: the one line and the shorter SQL hint use the prototype words', () => {
  assert.match(copy, /goodStart: \(name: string\): string => name \+ ' is a good start\. You can leave it as it is\.'/);
  assert.match(copy, /ownList: 'Your own list\.'/);
  assert.match(copy, /sqlGlossShort: 'Counters are numbers Windows keeps\. Checks are questions the recorder asks\. Load is the extra work on the server\.'/);
  assert.match(picker, /<p class="cap-one" id="cap-one">/);
  assert.match(picker, /T\.sqlGlossShort/);
});

test('BL1089-4: each SQL check theme is a closed <details class="cap-grp"> whose summary is the theme and a live "N of M on" chip', () => {
  assert.match(rows, /<details class="cap-grp" data-cl="\{area\}\.\{i\}" use:listFold=\{\{ key: area \+ '\.' \+ i, initial: !!capList\[area \+ '\.' \+ i\] \}\}>/);
  assert.doesNotMatch(rows, /<details class="cap-grp"[^>]* open=/);

  assert.doesNotMatch(rows, /<summary[^>]*onclick/);
  assert.match(rows, /\{group\.label\} <span class="chip" data-chip="g\{i\}">\{T\.groupOn\(n, group\.rows\.length\)\}<\/span>/);
  assert.match(rows, /group\.rows\.filter\(on\)\.length/);
  assert.match(copy, /groupOn: \(on: number, total: number\): string => on \+ ' of ' \+ total \+ ' on'/);
});

test('BL1089-5: How often moves into the disclosure, after the list', () => {
  assert.match(picker, /\{@render tail\?\.\(\)\}/);
  assert.match(pick, /\{#snippet tail\(\)\}[\s\S]*id="p-every"[\s\S]*\{\/snippet\}/);
});

test('BL1089-6: the wizard picker is untouched (the prototype has no disclosure there)', () => {
  assert.doesNotMatch(wizard, /Pick items one by one|cap-list|cap-grp/);
  assert.match(copy, /sqlGloss: 'Counters are numbers Windows keeps about SQL Server\./);
});
