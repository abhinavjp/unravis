// BL-1163: "Pick items one by one" and the SQL check groups never re-open after the person closes them. The real listFold action runs
// against a stand-in <details> that behaves as a browser's does: a change of `open` queues ONE toggle event for later, and changes made
// before it runs share it. The test decides when that event lands, so every order is tried on purpose instead of 1 run in 25.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const picker = fs.readFileSync(path.join(__dirname, '../src/components/BlackboxStatusRecordPicker.svelte'), 'utf8');

class Details {
  #open = false; #queued = false; #listeners = new Set();
  get open() { return this.#open; }
  set open(v) { if (v !== this.#open) { this.#open = v; this.#queued = true; } }
  addEventListener(_type, fn) { this.#listeners.add(fn); }
  removeEventListener(_type, fn) { this.#listeners.delete(fn); }
  land() { if (this.#queued) { this.#queued = false; for (const fn of this.#listeners) fn(); } }
}

/** One picker on the page. `custom` is the picker's own default; redraw() is what Svelte does after any state change. */
function picture(custom, key = 'sql') {
  const { capList, listFold } = loadTypeScript('src/lib/blackboxListFolds.svelte.ts', {});
  // The component's own expression, so this test cannot pass on a rule the screen does not use.
  const expression = /use:listFold=\{\{ key: area, initial: ([^}]+) \}\}/.exec(picker)[1];
  const args = () => ({ key, initial: new Function('capList', 'area', 'custom', `return ${expression}`)(capList, key, p.custom) });
  const p = {
    custom, capList,
    mount() { p.action?.destroy(); p.el = new Details(); p.action = listFold(p.el, args()); },
    redraw() { p.action.update(args()); },
    land() { p.el.land(); p.redraw(); },
    click() { p.el.open = !p.el.open; }
  };
  p.mount();
  return p;
}

for (const late of [false, true]) {
  const when = late ? 'before the toggle event of the first open lands' : 'after the first open settled';
  const closed = () => {
    const p = picture(true);
    assert.equal(p.el.open, true, 'Custom opens the list by itself');
    if (!late) p.land();
    p.click();
    p.land();
    assert.equal(p.el.open, false);
    return p;
  };
  test(`closed ${when}: stays closed when the picker is drawn again after a save or a discard`, () => {
    const p = closed();
    p.mount();
    p.land();
    assert.equal(p.el.open, false);
  });
  test(`closed ${when}: stays closed when a starting point is chosen and then undone`, () => {
    const p = closed();
    p.custom = false; p.redraw();
    p.custom = true; p.redraw(); p.land();
    assert.equal(p.el.open, false);
  });
}

test('the list still opens for Custom when the person never touched it, also when Custom comes later', () => {
  const p = picture(false);
  assert.equal(p.el.open, false);
  p.custom = true; p.redraw(); p.land();
  assert.equal(p.el.open, true);
  assert.equal(p.capList.sql, undefined, 'an open by default is not the choice of the person');
});

test('pressing Custom again opens a list the person had closed', () => {
  assert.match(picker, /if \(action\.type === 'start' && action\.id === 'custom' && !capList\[area\]\) delete capList\[area\];/);
  const p = picture(true);
  p.land(); p.click(); p.land();
  p.custom = false; p.redraw();
  delete p.capList.sql; p.custom = true; p.redraw(); p.land();
  assert.equal(p.el.open, true);
});

test('a list the person opened stays open over a new drawing, and a later close wins', () => {
  const p = picture(false);
  p.click(); p.land();
  p.mount(); p.land();
  assert.equal(p.el.open, true);
  p.click(); p.land();
  p.mount(); p.land();
  assert.equal(p.el.open, false);
});

test('the charts link can open a list the person had closed', () => {
  const p = picture(true);
  p.land(); p.click(); p.land();
  p.capList.sql = true; p.redraw(); p.land();
  assert.equal(p.el.open, true);
});
