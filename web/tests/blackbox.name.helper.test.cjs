const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBFLOW-1, 2 and 3: one name rule, one set of words and one dash offer for the Place wizard, the Add form and the case card.
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const { checkName, suggestName, nameWords, DEFAULT_RECORDER_NAME } = loadTypeScript('src/lib/blackboxName.ts');
const { NAME_COPY, blackboxNameCopyEntries } = loadTypeScript('src/lib/copy/blackboxNameCopy.ts');
const { nameProblem, NAME_MAX } = loadTypeScript('src/lib/blackbox.ts');
const { BBW_TEXT } = loadTypeScript('src/lib/copy/blackboxWizardCopy.ts');
const { BB_TEXT } = loadTypeScript('src/lib/copy/blackboxCopy.ts');
const { WIZ } = loadTypeScript('src/lib/copy/sourceWizardCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('the default name passes the Blackbox rule and has no space', () => {
  assert.equal(DEFAULT_RECORDER_NAME, 'this-pc');
  assert.equal(nameProblem(DEFAULT_RECORDER_NAME), null);
  assert.equal(NAME_MAX, 63);
});

test('the words come from one place and say the same thing for every problem', () => {
  assert.equal(checkName('').words, NAME_COPY.empty);
  assert.equal(checkName('a'.repeat(64)).words, NAME_COPY.long);
  assert.equal(checkName('bad name').words, NAME_COPY.space);
  assert.equal(checkName('bad!').words, NAME_COPY.chars);
  assert.equal(checkName('-lead').words, NAME_COPY.chars);
  assert.equal(checkName('server-1').problem, null);
  assert.equal(nameWords('x y', 'chars'), NAME_COPY.space);
});

test('Add keeps the name optional, but a typed name follows the same rule', () => {
  assert.deepEqual(checkName('', true), { problem: null, words: null, suggestion: null });
  assert.equal(checkName('   ', true).problem, null);
  assert.equal(checkName('bad name', true).words, NAME_COPY.space);
});

test('a refused name gets the same name with dashes, and only when that passes', () => {
  assert.equal(suggestName('This PC'), 'This-PC');
  assert.equal(suggestName('server 1'), 'server-1');
  assert.equal(checkName('server 1').suggestion, 'server-1');
  assert.equal(suggestName('  web  a  '), 'web-a');
  assert.equal(suggestName('--web--'), 'web');
  assert.equal(suggestName('server-1'), null, 'a good name needs no offer');
  assert.equal(suggestName('!!!'), null, 'nothing useful is left');
  assert.equal(checkName('').suggestion, null);
  const long = suggestName('a '.repeat(60));
  assert.ok(long.length <= NAME_MAX);
  assert.equal(nameProblem(long), null);
});

test('a server machine id with a dot or an underscore can be turned into a Blackbox name', () => {
  for (const id of ['web_01.example.com', 'App_Server.1', 'db.prod_2']) {
    assert.notEqual(nameProblem(id), null, id + ' is turned down as it is');
    const offer = suggestName(id);
    assert.ok(offer, id);
    assert.equal(nameProblem(offer), null, offer);
  }
  assert.equal(suggestName('web_01.example.com'), 'web-01-example-com');
});

test('the wizard and the panel copy are the same words as the shared copy', () => {
  assert.equal(BBW_TEXT['review.name'], NAME_COPY.label);
  assert.equal(BBW_TEXT['step.name.help'], NAME_COPY.hint);
  assert.equal(BBW_TEXT['name.space'], NAME_COPY.space);
  assert.equal(BBW_TEXT['name.limit'], NAME_COPY.limit);
  assert.equal(BB_TEXT.addName, NAME_COPY.label);
  assert.equal(BB_TEXT.addNameHelp, NAME_COPY.optionalNote + ' ' + NAME_COPY.hint);
  assert.equal(WIZ.blackbox.nameLabel, NAME_COPY.label);
  assert.equal(WIZ.blackbox.nameHint, NAME_COPY.hint);
});

test('the name copy passes the copy lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxNameCopyEntries(), deck.terms), []);
});

test('the wizard, Add and the case card all use the one helper, the one limit and the one default', () => {
  for (const file of ['src/components/blackboxWizard/StepName.svelte', 'src/components/BlackboxAdd.svelte', 'src/components/sourcewiz/BlackboxCard.svelte']) {
    const s = read(file);
    assert.match(s, /checkName\(/, file);
    assert.match(s, /NAME_COPY\.useSuggested/, file);
    assert.match(s, /data-testid="name-suggest"/, file);
    assert.match(s, /maxlength=\{NAME_MAX\}/, file);
    assert.doesNotMatch(s, /maxlength="60"/, file);
  }
  const card = read('src/components/sourcewiz/BlackboxCard.svelte');
  assert.match(card, /DEFAULT_RECORDER_NAME/);
  assert.doesNotMatch(card, /'This PC'/);
});

test('one noun and one label: Blackbox and Name', () => {
  assert.equal(NAME_COPY.label, 'Name');
  assert.equal(WIZ.tiles.blackbox.name, 'Blackbox');
  assert.equal(WIZ.blackbox.heading, 'Blackbox');
  assert.doesNotMatch(WIZ.blackbox.nameLabel, /Name it|optional/);
  assert.doesNotMatch(BB_TEXT.addName, /optional/);
});
