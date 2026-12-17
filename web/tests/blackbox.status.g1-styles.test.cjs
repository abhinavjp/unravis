const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// G1 fidelity: the status overview cards, header actions, result box and cap-status follow the approved prototype's CSS.
const root = path.resolve(__dirname, '..');
const read = (relative) => fs.readFileSync(path.join(root, relative), 'utf8').replace(/\r\n/g, '\n');
const proto = read('prototype/blackbox-status-charts-PROTOTYPE.html');
const overview = read('src/components/BlackboxStatusOverview.svelte');
const detail = read('src/components/BlackboxStatusDetail.svelte');
const dialog = read('src/components/BlackboxStatusDialog.svelte');
const pick = read('src/components/BlackboxRecordPick.svelte');

test('G1-1: cards grow with their text and nothing is clamped (prototype .card, .card-line)', () => {
  assert.match(proto, /\.card \{ width: 100%; height: auto; min-height: 136px;/);
  assert.match(overview, /\.card \{ width: 100%; height: auto; min-height: 136px;[^}]*overflow: visible; overflow-wrap: anywhere; \}/);
  assert.match(overview, /\.card-line \{ font-size: 12px; line-height: 1\.4; color: var\(--text-2\); align-self: start; overflow-wrap: anywhere; \}/);
  assert.doesNotMatch(overview, /line-clamp|-webkit-box/);
  assert.doesNotMatch(overview, /overflow: hidden/);
});

test('G1-2: the header actions do not wrap on a desktop, wrap on a phone, and keep the default justification (prototype .hl-act)', () => {
  assert.match(overview, /\.hl-act \{ position: relative; flex: none; margin-left: auto; display: flex; gap: var\(--space-2\); align-items: center; \}/);
  assert.doesNotMatch(overview, /\.hl-act \{ position: relative[^}]*(flex-wrap|justify-content)/);
  assert.match(overview, /@media \(max-width: 600px\) \{[\s\S]*\.hl-act \{ grid-column: 1 \/ -1; margin-left: 0; flex-wrap: wrap; \}/, 'on a phone the row wraps (prototype line 502)');
});

test('G1-3: the result in #res has the prototype padding, size and tone backgrounds (prototype line 239)', () => {
  assert.match(proto, /#res \.result \{ font-size: 14px; padding: var\(--space-3\); \}/);
  assert.match(detail, /\.bb-status-pop #res \.result\) \{ font-size: 14px; padding: var\(--space-3\); \}/);
  assert.match(detail, /\.bb-status-pop #res \.result\.good\) \{ background: color-mix\(in srgb, var\(--tone-ok\) 12%, transparent\); \}/);
  assert.match(detail, /\.bb-status-pop #res \.result\.bad\) \{ background: color-mix\(in srgb, var\(--bad\) 12%, transparent\); \}/);
  assert.match(detail, /\.bb-status-pop #res \.result \.r-ico svg\) \{ width: 20px; height: 20px; \}/);
});

test('G1-4: the clean Save bar status is span.cap-status.good, without the msg and ok classes', () => {
  assert.match(proto, /class="cap-status' \+ \(msg \? ' good' : ''\)/);
  assert.match(pick, /<span class="cap-status" class:good=\{!bad && message !== ''\} class:bad /);
  assert.doesNotMatch(pick, /class:ok=/);
  assert.match(detail, /\.bb-status-pop \.cap-status\.good\) \{ color: var\(--tone-ok\); font-weight: 600; \}/);
});

test('G1-5: the overview footer offers no Check this PC button (the prototype overview has Close and, for another server, the admin note only)', () => {
  assert.doesNotMatch(dialog, /button\('doctor-foot'/);
  assert.match(dialog, /: !card \|\| !screen \? !item\.thisPc && cards\.some\(needsYou\) \? \[adminButton\] : \[\]/);
  assert.match(proto, /right: !pc && need\.length \? NOTEBTN\('admin'\) : ''/);
});

test('N1: phone rules match the prototype (summary touch targets :412,:417-418; select not forced to 100% :223,:387; card chip not squeezed :111,:182)', () => {
  assert.match(proto, /\.cap summary, \.cap-custom summary \{ min-height: 44px; \}/);
  assert.match(proto, /\.fold > summary \{ min-height: 44px; \}/);
  assert.match(detail, /dialog\.bb-status-pop\.pop \.cap summary\), :global\(dialog\.bb-status-pop\.pop \.cap-custom summary\) \{ min-height: 44px; \}/);
  assert.match(detail, /:global\(\.bb-status-pop \.fold > summary\), :global\(\.bb-status-pop \.fold\.btnfold > summary\) \{ min-height: 44px; \}/);
  assert.match(detail, /:global\(\.bb-status-pop \.fld select\) \{ box-sizing: border-box; color: var\(--text\); font: inherit; \}/);
  assert.doesNotMatch(detail, /\.fld select\) \{ box-sizing: border-box; width: 100%/);
  assert.match(overview, /dialog\.bb-status-pop\.pop \.card \.chip\) \{ min-height: auto; \}/);
});

test('Q1: the ticks of the save rows keep their size when the label wraps (flex: none, min-width: auto)', () => {
  const d = fs.readFileSync(path.join(__dirname, '..', 'src/components/BlackboxStatusDetail.svelte'), 'utf8');
  assert.ok(/:global\(\.bb-status-pop \.showpw input\[type="checkbox"\]\) \{ min-width: auto; \}/.test(d));
  assert.ok(!/\.showpw input\[type="checkbox"\]\) \{[^}]*flex: none/.test(d));
});
