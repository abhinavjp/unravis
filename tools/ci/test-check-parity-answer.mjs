import assert from 'node:assert/strict';
import { isUiFile, judgeValue, parityProblems, paritySection } from './check-parity-answer.mjs';

const known = new Set(['BL-610', 'OPS-03', 'OPS-S1']);
const ui = ['web/src/components/Servers.svelte'];
const body = (lines) => '## What\nx\n\n## Parity\n' + lines.join('\n') + '\n\n## Other\ny\n';

// Which files count.
assert(isUiFile('web/src/components/X.svelte'));
assert(isUiFile('web/src/lib/api.ts'));
assert(!isUiFile('web/src/lib/api.test.ts'));
assert(!isUiFile('web/src/types.d.ts'));
assert(!isUiFile('internal/server/server.go'));
assert(!isUiFile('docs/BACKLOG.md'));

// No UI change: nothing to answer, even with no body.
assert.deepEqual(parityProblems({ files: ['internal/x.go'], body: '', knownIds: known }), []);

// UI change, no section.
assert.match(parityProblems({ files: ui, body: '## What\nx', knownIds: known })[0], /no "## Parity" section/);

// The template as shipped (empty values and comments) fails on all three lines.
const template = '## Parity\n<!-- explain -->\n- CLI:\n- MCP:\n- Code mode:\n';
assert.equal(parityProblems({ files: ui, body: template, knownIds: known }).length, 3);

// Good answers.
const good = body(['- CLI: `unravis servers list`', '- MCP: no: the agent reads this through the Blackbox tools', '- Code mode: later: BL-610 and OPS-03 add the binding']);
assert.deepEqual(parityProblems({ files: ui, body: good, knownIds: known }), []);
assert.deepEqual(parityProblems({ files: ui, body: body(['- CLI: `a b`', '- MCP: `c d`', '- Code mode: later: OPS-S1 security first']), knownIds: known }), []);

// Bad answers.
assert.match(judgeValue('no: short', known), /shorter/);
assert.match(judgeValue('later: BL-9999 someday', known), /BL-9999 is not in/);
assert.match(judgeValue('yes', known), /backticked/);
assert.match(judgeValue('', known), /empty/);
const missing = parityProblems({ files: ui, body: body(['- CLI: `unravis x y`', '- MCP: no: not a thing the agent needs']), knownIds: known });
assert.deepEqual(missing.map((p) => /Code mode/.test(p)), [true]);

// One-line exemption for a restyle.
assert.deepEqual(parityProblems({ files: ui, body: body(['No new capability: only moved the button and changed colours']), knownIds: known }), []);
assert.match(parityProblems({ files: ui, body: body(['No new capability: n/a']), knownIds: known })[0], /reason/);

// Comments hide nothing and add nothing: a filled-in line inside a comment does not count.
assert.equal(paritySection('## Parity\n<!-- - CLI: `x y z` -->\n').length, 0);
// CRLF bodies (GitHub sends them) work.
assert.deepEqual(parityProblems({ files: ui, body: good.replace(/\n/g, '\r\n'), knownIds: known }), []);
console.log('check-parity-answer: ok');
