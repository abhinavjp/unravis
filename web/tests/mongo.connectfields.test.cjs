const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const read = (rel) => fs.readFileSync(path.join(__dirname, '..', rel), 'utf8');
const fields = read('src/components/wizard/MongoConnectFields.svelte');
const classify = read('src/components/wizard/MongoClassify.svelte');
const { SOURCES_TEXT } = loadTypeScript('src/lib/copy/wizardSourcesCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');

const inOrder = (order) => order.every((n) => n >= 0) && order.every((n, i) => i === 0 || n > order[i - 1]);

test('fields: the labels are the shared Mongo words and the ids keep their names', () => {
  assert.match(fields, /uri: SOURCES_TEXT\.mongoUri, user: SOURCES_TEXT\.mongoUser, password: SOURCES_TEXT\.mongoPassword, auth: SOURCES_TEXT\.mongoAuth/);
  for (const id of ['uri', 'user', 'pass', 'auth', 'tls', 'ca']) assert.match(fields, new RegExp('id="\\{uid\\}-' + id + '"'), id);
});

test('fields: the order is address, encryption, extras, user, password, login database', () => {
  const at = (re) => fields.search(re);
  assert.ok(inOrder([at(/id="\{uid\}-uri"/), at(/id="\{uid\}-tls"/), at(/@render middle/), at(/id="\{uid\}-user"/), at(/id="\{uid\}-pass"/), at(/\{@render authField\(\)\}/)]));
});

test('fields: the encryption choice is shown only when the host passes showTls', () => {
  assert.match(fields, /showTls = false/);
  assert.match(fields, /\{#if showTls\}[\s\S]*id="\{uid\}-tls"[\s\S]*\{\/if\}\s*\{@render middle/);
  assert.match(classify, /<MongoConnectFields[^>]* showTls /);
});

test('fields: the login database sits under More options unless the host keeps it in the row', () => {
  assert.match(fields, /<summary>\{SOURCES_TEXT\.mongoMoreOptions\}<\/summary>/);
  assert.match(fields, /moreOptions = true/);
  assert.match(classify, /moreOptions=\{false\}/);
});

test('fields: the password is a caller-owned bound prop and is never kept', () => {
  assert.match(fields, /password = \$bindable\(''\)/);
  assert.match(fields, /bind:value=\{password\}/);
  assert.doesNotMatch(fields, /let password|localStorage|sessionStorage|console\.|\$effect|\{@html/);
  assert.match(classify, /bind:password/);
});

test('fields: Classify keeps its own state, tab order and Enter handling', () => {
  assert.match(classify, /let uri = \$state\(prefill\)/);
  assert.ok(inOrder([classify.search(/id="\{uid\}-saved"/), classify.search(/<MongoConnectFields/), classify.search(/id="\{uid\}-coll"/), classify.search(/<\/MongoConnectFields>/)]));
  assert.match(classify, /onkey=\{onKey\}/);
  assert.doesNotMatch(classify, /id="\{uid\}-(uri|user|pass|auth|tls)"/);
});

test('fields: the new words pass the copy lint', () => {
  const keys = ['mongoMoreOptions', 'mongoShowPassword', 'mongoHidePassword'];
  for (const k of keys) assert.ok(SOURCES_TEXT[k], k);
  const deck = loadTypeScript('src/lib/copy/deck.ts');
  assert.deepEqual(lintScreenStrings(keys.map((k) => ({ id: 'wizard.sources.' + k, text: SOURCES_TEXT[k] })), deck.terms ?? []), []);
});
