const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// BL-1089 (BBC-15): the browser must not offer to save a database password. Every database password box keeps type=password and
// autocomplete="new-password", has a neutral name (db-secret-...), has no id or name that says "password" or "user", the box that holds a login
// name says autocomplete="off" and name="db-account", and no <form> wraps database credential boxes. This reads the Svelte source: no browser.

const components = path.resolve(__dirname, '..', 'src', 'components');
const files = (dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => e.isDirectory() ? files(path.join(dir, e.name)) : e.name.endsWith('.svelte') ? [path.join(dir, e.name)] : []);
const all = files(components);
const rel = (f) => path.relative(components, f).split(path.sep).join('/');
const read = (f) => fs.readFileSync(f, 'utf8');
/** Every <input ...> tag of a file (a tag may hold > inside {...}, so braces are skipped). */
function inputs(src) {
  const out = [];
  for (let at = src.indexOf('<input'); at !== -1; at = src.indexOf('<input', at + 1)) {
    let depth = 0, i = at;
    for (; i < src.length; i++) { const c = src[i]; if (c === '{') depth++; else if (c === '}') depth--; else if (c === '>' && depth === 0) break; }
    out.push(src.slice(at, i + 1));
  }
  return out;
}
const attr = (tag, name) => { const m = new RegExp('\\s' + name + '=(?:"([^"]*)"|\\{([^}]*)\\})').exec(tag); return m ? (m[1] ?? m[2]) : undefined; };
const passwordInputs = (src) => inputs(src).filter((t) => /\stype="password"/.test(t));

// The database password boxes of the app. Files that do not exist in this checkout are listed by the packet but cannot be asserted; the scan below
// covers every .svelte under src/components that has one, so a file added later is held to the same rules.
const KNOWN = ['ConnectionsDrawer.svelte', 'BlackboxStatusField.svelte', 'BlackboxStatusGuide.svelte', 'wizard/MongoConnectFields.svelte', 'sources/SqlConnectionForm.svelte', 'wizard/SqlServerForm.svelte', 'BlackboxRedisConnect.svelte', 'blackboxCheck/ConnectionsSection.svelte', 'blackboxCheck/SetupCheck.svelte', 'blackboxCheck/CheckConnection.svelte'];

test('BBC-15 the status forms and the Connections drawer exist and are checked below', () => {
  for (const name of ['ConnectionsDrawer.svelte', 'BlackboxStatusField.svelte']) assert.ok(all.map(rel).includes(name), name);
  // Names of the packet's list that are not in this checkout are not hidden: they are named so the gap is seen.
  const missing = KNOWN.filter((n) => !all.map(rel).includes(n));
  if (missing.length) console.log('# secret-fields: not in this checkout, so not asserted: ' + missing.join(', '));
});

test('BBC-15 the shared status field: password boxes are type=password, new-password, named db-secret-<id>; login-name boxes are off and db-account', () => {
  const src = read(path.join(components, 'BlackboxStatusField.svelte'));
  const [tag] = inputs(src).filter((t) => /autocomplete=/.test(t));
  assert.ok(tag, 'the text/password box');
  assert.match(tag, /autocomplete=\{type === 'password' \? 'new-password' : 'off'\}/);
  assert.match(src, /secretName = \$derived\(type === 'password' \? 'db-secret-' \+ id : undefined\)/);
  assert.match(src, /accountName = \$derived\(type === 'text' && \/-usr\$\/\.test\(id\) \? 'db-account' : undefined\)/);
  assert.match(tag, /name=\{secretName \?\? accountName\}/);
  assert.match(tag, /type=\{show \? 'text' : type\}/, 'the Show password box still works');
  // The ids of the database forms carry neither word, so the names built from them cannot either.
  const form = ['BlackboxStatusSqlSetup', 'BlackboxStatusDbChange'].map((n) => read(path.join(components, n + '.svelte'))).join('\n');
  for (const id of [...form.matchAll(/<Field id="([^"]+)"/g)].map((m) => m[1])) assert.ok(!/password|user/i.test(id), id);
  for (const id of ['f-pw', 'm-pw', 'r-pw', 'f-usr', 'm-usr', 'r-usr']) assert.ok(!/password|user/i.test('db-secret-' + id) && !/password|user/i.test(id), id);
  assert.match(src, /type === 'password'}<label class="showpw"><input type="checkbox" bind:checked=\{show\}/, 'the Show password toggle is kept');
  assert.match(src, /<label for=\{id\}>\{label\}<\/label>/, 'every box keeps its label');
});

test('BBC-15 the Connections drawer: no <form>, a group with an Enter handler, a type=button Add button, neutral names and ids', () => {
  const src = read(path.join(components, 'ConnectionsDrawer.svelte'));
  assert.ok(!/<form[\s>]/.test(src) && !/<\/form>/.test(src), 'no form element');
  assert.ok(!/type="submit"/.test(src));
  assert.match(src, /<div class="source-form" role="group" aria-label="New connection" onkeydown=\{onFormKeys\}>/);
  assert.match(src, /function onFormKeys\(/);
  assert.match(src, /event\.key !== 'Enter'/);
  const add = /<button[^>]*data-add-source[^>]*>/.exec(src)[0];
  assert.match(add, /type="button"/);
  assert.match(add, /onclick=\{addSource\}/);
  const [secret] = passwordInputs(src);
  assert.equal(attr(secret, 'autocomplete'), 'new-password');
  assert.equal(attr(secret, 'name'), 'db-secret-source');
  assert.equal(attr(secret, 'id'), 'source-secret');
  const account = inputs(src).find((t) => /name="db-account"/.test(t));
  assert.ok(account);
  assert.equal(attr(account, 'autocomplete'), 'off');
  assert.equal(attr(account, 'id'), 'source-account');
  assert.match(src, /<label for="source-secret">Password<\/label>/);
  assert.match(src, /<label for="source-account">Username<\/label>/);
});

test('BBC-15 every database password box in src/components: type=password, autocomplete new-password, a neutral name, and no password/user in its id or name', () => {
  let checked = 0;
  const excluded = [];
  for (const file of all) {
    const src = read(file);
    let dbBoxes = 0;
    for (const tag of passwordInputs(src)) {
      // One rule: a case-key box is an app passphrase, not a database password. Its id has "ck" as a word part (ck-..., ...-ck, or -ck
      // followed by digits such as -ck2, as in CreateWizard's "{uid}-ck" and "{uid}-ck2") or "case-key", or the file name starts with CaseKey.
      // Excluded boxes are listed in the failure message so the exclusion is visible.
      const ckId = attr(tag, 'id') ?? '';
      if (/(^|-)ck\d*(-|$)/.test(ckId) ||ckId.includes('case-key') || path.basename(file).startsWith('CaseKey')) { excluded.push(rel(file) + ' [' + ckId + ']'); continue; }
      checked++; dbBoxes++;
      const id = attr(tag, 'id'), name = attr(tag, 'name');
      assert.equal(attr(tag, 'autocomplete'), 'new-password', rel(file) + ': ' + tag);
      // The shared field names its box with a rule (not a literal); the others carry a literal db-secret-... name.
      assert.ok(name === undefined ? false : /^db-secret-/.test(name) || /db-secret-/.test(name), rel(file) + ' needs a db-secret- name: ' + tag);
      for (const v of [id, name]) assert.ok(!v || !/password|user/i.test(v.replace(/db-secret-/g, '')), rel(file) + ': ' + v);
    }
    if (dbBoxes) assert.ok(!/<form[\s>]/.test(src), rel(file) + ' wraps a database password box in a <form> (excluded case-key boxes: ' + (excluded.join(', ') || 'none') + ')');
  }
  assert.ok(checked >= 1, 'at least one database box was checked (excluded case-key boxes: ' + (excluded.join(', ') || 'none') + ')');
  console.log('# secret-fields: excluded case-key boxes: ' + (excluded.join(', ') || 'none'));
});

test('BBC-15 no login-name box of a database form leaves autocomplete on', () => {
  for (const file of all) {
    const src = read(file);
    if (!passwordInputs(src).length) continue;
    for (const tag of inputs(src).filter((t) => /autocomplete="(username|email)"/.test(t))) assert.fail(rel(file) + ' offers username autocomplete: ' + tag);
  }
});
