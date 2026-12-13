const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');

// BL-1089 (BBC-15): the browser must not offer to save a database password. Every database password box keeps type=password and
// autocomplete="new-password", has a neutral name (db-cred-...), has no id or name that says "password" or "user", the box that holds a login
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
const passwordInputs = (src) => inputs(src).filter((t) => /\stype="password"/.test(t) || /\stype=\{[^}]*'password'[^}]*\}/.test(t));

// Explicit lists. A file with a password input must be in exactly one of them, so a new database form cannot slip through unchecked.
// DATABASE: every password input here must be type=password, autocomplete="new-password", name db-secret-* or none, no password/user in id/name.
// Field (BlackboxStatusField) is the shared box of BlackboxStatusSqlSetup/DbChange/Guide; those files hold no raw <input>, so Field covers them.
const DATABASE = ['BlackboxStatusField.svelte', 'BlackboxStatusSqlSetup.svelte', 'BlackboxStatusDbChange.svelte', 'BlackboxStatusGuide.svelte', 'ConnectionsDrawer.svelte', 'BlackboxRedisConnect.svelte', 'blackboxCheck/ConnectionsSection.svelte', 'blackboxCheck/SetupCheck.svelte', 'blackboxCheck/CheckConnection.svelte', 'wizard/MongoConnectFields.svelte', 'wizard/SqlServerForm.svelte', 'sources/SqlConnectionForm.svelte', 'wizard/RedisCaseCard.svelte'];
// NON-DATABASE: password boxes that are not database passwords, and why each is exempt.
const NON_DATABASE = {
  'CaseKeyCard.svelte': 'the case key (app passphrase) that unlocks a case',
  'CaseKeyPage.svelte': 'changes the case key (app passphrase)',
  'CreateWizard.svelte': 'sets the new case key (app passphrase)',
  'EnterCase.svelte': 'enters the case key to open a case',
  'MasterKeySetup.svelte': 'sets the app master key',
  'MasterKeyUnlock.svelte': 'unlocks with the app master key',
  'servers/ConnectStep.svelte': 'SSH login of a server (password/passphrase), not a database',
  'sources/LaneRunner.svelte': 'lane runner login password, not a database',
  'BlackboxAdd.svelte': 'the blackbox (app) key typed when adding a case',
  'BlackboxPanel.svelte': 'the blackbox (app) key change box',
};

test('BBC-15 the status forms and the Connections drawer exist and are checked below', () => {
  for (const name of ['ConnectionsDrawer.svelte', 'BlackboxStatusField.svelte']) assert.ok(all.map(rel).includes(name), name);
  const missing = DATABASE.filter((n) => !all.map(rel).includes(n));
  if (missing.length) console.log('# secret-fields: not in this checkout, so not asserted: ' + missing.join(', '));
});

test('BBC-15 the shared status field: password boxes are type=password, new-password, named db-cred-<id>; login-name boxes are off and db-account', () => {
  const src = read(path.join(components, 'BlackboxStatusField.svelte'));
  const [tag] = inputs(src).filter((t) => /autocomplete=/.test(t));
  assert.ok(tag, 'the text/password box');
  assert.match(tag, /autocomplete=\{type === 'password' \? 'new-password' : 'off'\}/);
  assert.match(src, /credName = \$derived\(type === 'password' \? 'db-cred-' \+ id : undefined\)/);
  assert.match(src, /accountName = \$derived\(type === 'text' && \/-usr\$\/\.test\(id\) \? 'db-account' : undefined\)/);
  assert.match(tag, /name=\{credName \?\? accountName\}/);
  assert.match(tag, /type=\{show \? 'text' : type\}/, 'the Show password box still works');
  // The ids of the database forms carry neither word, so the names built from them cannot either.
  const form = ['BlackboxStatusSqlSetup', 'BlackboxStatusDbChange'].map((n) => read(path.join(components, n + '.svelte'))).join('\n');
  for (const id of [...form.matchAll(/<Field id="([^"]+)"/g)].map((m) => m[1])) assert.ok(!/password|user/i.test(id), id);
  for (const id of ['f-pw', 'm-pw', 'r-pw', 'f-usr', 'm-usr', 'r-usr']) assert.ok(!/password|user/i.test('db-cred-' + id) && !/password|user/i.test(id), id);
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
  assert.equal(attr(secret, 'name'), 'db-cred-source');
  assert.equal(attr(secret, 'id'), 'source-cred');
  const account = inputs(src).find((t) => /name="db-account"/.test(t));
  assert.ok(account);
  assert.equal(attr(account, 'autocomplete'), 'off');
  assert.equal(attr(account, 'id'), 'source-account');
  assert.match(src, /<label for="source-cred">Password<\/label>/);
  assert.match(src, /<label for="source-account">Username<\/label>/);
});

test('BBC-15 every database password box (explicit list): type=password, new-password, a neutral name, no password/user in id or name', () => {
  let checked = 0;
  for (const name of DATABASE) {
    const file = path.join(components, name);
    if (!fs.existsSync(file)) continue;
    const src = read(file);
    const boxes = passwordInputs(src);
    for (const tag of boxes) {
      checked++;
      const id = attr(tag, 'id'), nm = attr(tag, 'name');
      assert.equal(attr(tag, 'autocomplete'), 'new-password', name + ': ' + tag);
      assert.ok(nm === undefined || /db-(?:cred|secret)-/.test(nm), name + ' needs a db-cred- (or, where not rendered by the e2e scan, db-secret-) name or none: ' + tag);
      for (const v of [id, nm]) assert.ok(!v || !/password|user/i.test(v.replace(/db-(?:cred|secret)-/g, '')), name + ': ' + v);
    }
    if (boxes.length) assert.ok(!/<form[\s>]/.test(src), name + ' wraps a database password box in a <form>');
  }
  assert.ok(checked >= 1, 'at least one database box was checked');
});

test('BBC-15 non-database password boxes are listed with a reason; any other file with a password input fails', () => {
  for (const [name, why] of Object.entries(NON_DATABASE)) assert.ok(why && !DATABASE.includes(name), name);
  const unlisted = all.filter((f) => !DATABASE.includes(rel(f)) && !(rel(f) in NON_DATABASE) && passwordInputs(read(f)).length).map(rel);
  assert.deepEqual(unlisted, [], 'password input in a file in neither DATABASE nor NON_DATABASE; add it to the right list: ' + unlisted.join(', '));
});

test('BBC-15 no login-name box of a database form leaves autocomplete on', () => {
  for (const file of all) {
    const src = read(file);
    if (!passwordInputs(src).length) continue;
    for (const tag of inputs(src).filter((t) => /autocomplete="(username|email)"/.test(t))) assert.fail(rel(file) + ' offers username autocomplete: ' + tag);
  }
});
