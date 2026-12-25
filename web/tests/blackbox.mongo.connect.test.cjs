const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const ts = require('typescript');
const { compile } = require('svelte/compiler');
const { render } = require('svelte/server');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The Connect Mongo popup: every state rendered by Svelte itself (server render, no DOM), plus a source-level look at what
// it never does with a typed sign-in, like the Redis popup test.
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8').split('\r\n').join('\n'); // a Windows checkout has CRLF
const whole = read('src/components/BlackboxMongoConnect.svelte');
const src = whole.replace(/<style>[\s\S]*<\/style>/, '');
const script = ((src.match(/<script[^>]*>([\s\S]*?)<\/script>/) || [])[1] || '').replace(/^\s*\/\/.*$/gm, '').replace(/\s\/\/ .*$/gm, '');
const { MONGOX_TEXT: T } = loadTypeScript('src/lib/copy/blackboxMongoConnectCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const mongo = loadTypeScript('src/lib/blackboxMongo.ts');

const svelteCache = new Map();
function loadSvelte(rel) {
  if (svelteCache.has(rel)) return svelteCache.get(rel);
  const compiled = compile(read(rel), { filename: path.basename(rel), generate: 'server' });
  const js = ts.transpileModule(compiled.js.code, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const held = { exports: {} };
  const load = (request) => {
    if (!request.startsWith('.')) return require(request);
    const target = path.posix.join(path.posix.dirname(rel), request);
    if (target.endsWith('lib/timeZone.svelte')) return { timeZone: { zone: 'UTC' } }; // the page-wide zone store uses runes; the render test only needs its zone
    if (target.endsWith('lib/appState.svelte')) return { app: { info: null }, openConnections() {}, openSidePanel() {} }; // the page store pulls in the whole app; the check box only calls these two on a click
    if (target.endsWith('.svelte') && !fs.existsSync(path.join(root, target))) return loadTypeScript(target + '.ts'); // a .svelte.ts store: loadTypeScript reads $state as a plain value
    return target.endsWith('.svelte') ? loadSvelte(target) : loadTypeScript(target + '.ts');
  };
  new Function('require', 'module', 'exports', js)(load, held, held.exports);
  svelteCache.set(rel, held.exports.default);
  return held.exports.default;
}

const html = (thisPc) => render(loadSvelte('src/components/BlackboxMongoConnect.svelte'), { props: { thisPc, open: true, onClose() {} } }).body;
const text = (h) => h.replace(/<!--[\s\S]*?-->/g, '').replace(/<[^>]+>/g, ' ').replace(/&#x27;|&#39;/g, "'").replace(/\s+/g, ' ');
const pc = (state, extra) => ({ mongoState: state, ...extra });

test('none: step 1 shows the address default, the user and password boxes and the Test and list databases button', () => {
  const h = html(pc('credential-needed', { mongoShowScript: true, mongoAclScript: 'S' }));
  const t = text(h);
  assert.match(t, /Test and list databases/);
  assert.match(t, /Step 1 of 4: Connection/);
  assert.match(h, /value="localhost:27017"/);
  assert.match(h, /type="password"/);
  assert.match(h, /autocomplete="new-password"/);
  assert.ok(t.includes(T.line?.none ?? mongo.mongoSectionOf(pc('credential-needed')).line));
  assert.ok(!/I accept this/.test(t), 'no tick unless the account is wide');
});

test('ok: the manage view with Replace, Check again and the saved sign-in line', () => {
  const t = text(html(pc('ok', { mongoHasCredential: true })));
  assert.match(t, new RegExp(T.manageTitle));
  assert.match(t, new RegExp(T.replace));
  assert.match(t, new RegExp(T.checkAgain));
  assert.match(t, new RegExp(T.remove));
  assert.ok(t.includes(T.hasPassword));
  assert.ok(!/Step 1 of 4/.test(t));
  assert.ok(!/Test and list databases/.test(t));
});

for (const [state, name] of [['auth-refused', 'refused'], ['down', 'down'], ['denied', 'denied']]) {
  test(`${name}: step 1 shows the recorder's own sentence and the Test button`, () => {
    const line = 'The recorder says: ' + name + '.';
    const t = text(html(pc(state, { mongoSay: line })));
    assert.ok(t.includes(line), 'the server sentence is shown as it comes');
    assert.match(t, /Test and list databases/);
    assert.ok(!/I accept this/.test(t));
  });
}

test('wide shows the tick and the fixed warning; the primary stays off until it is ticked', () => {
  const h = html(pc('wide'));
  const t = text(h);
  assert.match(h, /type="checkbox"/);
  assert.ok(t.includes(T.accept));
  assert.ok(t.includes(T.wide));
  assert.ok(t.includes('Next unlocks after a successful test. Press “Test and list databases” first.'), 'the note names the real button');
  assert.match(h, /class="primary-button[^"]*"[^>]*disabled/);
});

test('wide shows the tick and the saved request carries acceptWide only when ticked', () => {
  assert.deepEqual(mongo.mongoCredentialBody('localhost:27017', 'u', 'p', '', false), { address: 'localhost:27017', user: 'u', password: 'p' });
  assert.deepEqual(mongo.mongoCredentialBody('localhost:27017', 'u', 'p', '', true), { address: 'localhost:27017', user: 'u', password: 'p', acceptWide: true });
  assert.match(script, /mongoCredentialBody\(address, user, password, authDb, showTick && accepted\)/);
  assert.match(script, /if \(showTick && !accepted\) \{ fail\(T\.acceptSend\); return null; \}/);
  assert.match(src, /<input type="checkbox" bind:checked=\{accepted\}/);
});

test('the address default is localhost:27017 and a typed sign-in in the address is refused', () => {
  assert.match(script, /const DEFAULT_ADDRESS = 'localhost:27017'/);
  assert.equal(mongo.mongoBodyOk('user:pass@localhost:27017', 'u', 'p'), false);
  assert.equal(mongo.mongoBodyOk('localhost:27017', 'u', 'p'), true);
});

test('Test and list databases calls the credential route (the server tests, then seals) and then reads', () => {
  assert.match(script, /blackboxApi\.mongoCredential\(/);
  assert.match(script, /blackboxApi\.mongoCheck\(/);
  assert.match(script, /blackboxApi\.mongoClearCredential\(/);
  assert.ok(!/fetch\(/.test(src));
  assert.match(script, /connectedTo: \(host: string\): string => 'Connected to: ' \+ host/);
  assert.match(script, /testList: 'Test and list databases'/);
  assert.equal(mongo.mongoCredentialBody('h', 'u', 'p').address, 'h');
});

test('password box clears after submit, even when the call fails', () => {
  assert.match(script, /try \{ await blackboxApi\.mongoCredential\([^\n]*\); \}\s*finally \{ user = ''; password = ''; \}/);
  assert.match(script, /if \(!mongoBodyOk\(address, user, password\)\) \{ password = ''; fail\(T\.badInput\)/);
  assert.match(script, /function wipe\(\) \{[^}]*user = ''; password = '';/);
  assert.ok(!/\.trim\(\)\s*[;,)]?[^\n]*password|password[^\n]*\.trim\(\)/.test(script), 'the password is never trimmed');
});

test('no password in the DOM after save', () => {
  const h = html(pc('credential-needed', { mongoShowScript: true, mongoAclScript: 'S' }));
  assert.ok(!/<input[^>]*type="password"[^>]*value="[^"]/.test(h), 'the box renders empty');
  assert.ok(!/(aria-[a-z]+|title|data-[a-z-]+)=\{[^}]*\b(password|user|value|typed)\b[^}]*\}/.test(src));
  assert.ok(!/(aria-[a-z]+|title|data-[a-z-]+)="[^"]*\{[^}]*\b(password|user)\b[^}]*\}/.test(src));
  assert.ok(!/setAttribute\(/.test(src));
  assert.ok(!/\{@html/.test(src));
  assert.ok(!/console\./.test(src));
  assert.ok(!/localStorage|sessionStorage/.test(src));
  assert.ok(!/location\.|history\./.test(src), 'nothing goes into the address bar');
  assert.match(src, /bind:password/);
});

test('the sign-in boxes come from the shared Mongo fields and are never echoed into the page', () => {
  assert.match(src, /import MongoConnectFields from '\.\/wizard\/MongoConnectFields\.svelte'/);
  assert.equal((src.match(/<MongoConnectFields/g) || []).length, 1);
  assert.ok(!/type="password"|type=\{[^}]*password/.test(src), 'no second password box is made here');
  assert.match(read('src/components/wizard/MongoConnectFields.svelte'), /autocomplete="new-password"/);
});

test('a late answer and a second press do nothing', () => {
  assert.ok((script.match(/t [!=]== token/g) || []).length >= 10);
  assert.ok((script.match(/t !== token/g) || []).length >= 5);
  assert.match(script, /async function sendAndRead\(\)[^{]*\{\s*if \(busy\) return null;/);
  assert.match(script, /async function checkAgain\(\) \{\s*if \(busy\) return;/);
  assert.match(script, /async function removeSaved\(\) \{\s*if \(busy\) return;/);
});

test('keyboard and focus: the shared dialog, the result takes focus, Keep it takes focus, the step takes focus', () => {
  assert.match(src, /import WizardDialog from '\.\/blackboxWizard\/WizardDialog\.svelte'/);
  assert.match(src, /finished=\{true\}/);
  assert.match(src, /enterNeedsButton/);
  assert.match(src, /aria-current=\{step === d\.n \? 'step' : undefined\}/);
  assert.match(src, /role="status" tabindex="-1" bind:this=\{resultEl\}/);
  assert.match(script, /resultEl\?\.focus\(\{ preventScroll: true \}\)/);
  assert.match(script, /keepEl\?\.focus\(\{ preventScroll: true \}\)/);
  assert.match(script, /dialog\?\.focusStep\(\)/);
  assert.match(src, /onclick=\{\(\) => dialog\?\.requestLeave\(\)\}>\{T\.close\}/);
  const foot = src.slice(src.indexOf('{#snippet footer()}'));
  assert.ok(foot.indexOf('{T.back}') < foot.indexOf('{T.close}') && foot.indexOf('{T.close}') < foot.indexOf('{primary.label}'));
  assert.match(src, /\n  flat\n/);
});

test('removing the saved sign-in asks first and says so when the check fails', () => {
  assert.match(script, /await blackboxApi\.mongoClearCredential\(\);[\s\S]*?confirming = false;[\s\S]*?await blackboxApi\.mongoCheck\(\)/);
  assert.match(script, /fail\(T\.removedNoCheck\)/);
  assert.match(script, /async function askRemove\(\) \{ confirming = true;/);
});

test('the popup words pass the copy checks', () => {
  const strip = (s) => s.replace(/`[^`]*`/g, '');
  const literals = [...(script.match(/const X = \{[\s\S]*?\n  \};/) || [''])[0].matchAll(/'([^'\n]*)'/g)].map((m) => m[1]).filter((s) => s.includes(' '));
  assert.ok(literals.length >= 3);
  const found = lintCopy(literals.map((s, i) => ({ id: 'mongox.local' + i, text: strip(s) })), []);
  assert.deepEqual(found.filter((x) => x.rule === 'causal' || x.rule === 'wording'), []);
  assert.ok(!/JSON|\bACL\b|\bRESP\b|endpoint|\bAPI\b|\bHTTP\b|status code/.test(literals.join(' ')));
});

test('W7: only the server reason mongo-role-too-wide sets the accept state', () => {
  assert.equal(mongo.MONGO_ROLE_TOO_WIDE, 'mongo-role-too-wide');
  assert.equal(mongo.mongoAsksAccept('mongo-role-too-wide'), true);
  assert.equal(mongo.mongoAsksAccept('wide'), false);
  assert.match(script, /if \(e instanceof BlackboxError && mongoAsksAccept\(e\.refusal\.reason\)\) wideAsked = true;/);
  assert.ok(!/reason === 'wide'/.test(script));
});

test('W7: the address hint and placeholder name the host:port form the recorder accepts', () => {
  const { MONGOC_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoCopy.ts');
  assert.equal(MONGOC_TEXT.addressPlaceholder, 'localhost:27017');
  assert.equal(MONGOC_TEXT.addressHint, 'Host and port, such as localhost:27017.');
  assert.match(src, /hint=\{MONGOC_TEXT\.addressHint\}/);
  assert.equal(mongo.mongoBodyOk(MONGOC_TEXT.addressPlaceholder, 'u', 'p'), true);
  const found = lintCopy([{ id: 'mongoc.addressHint', text: MONGOC_TEXT.addressHint }], []);
  assert.deepEqual(found.filter((x) => x.rule === 'causal' || x.rule === 'wording'), []);
  const h = html(pc('credential-needed'));
  assert.match(h, /placeholder="localhost:27017"/);
  assert.ok(text(h).includes(MONGOC_TEXT.addressHint));
  assert.ok(!/mongodb:\/\//.test(text(h)));
});

test('W7: the manage pill follows the section kind', () => {
  assert.match(src, /<span class="pill" class:ok=\{section\.kind === 'recording'\} class:warn=\{section\.needsAction\}>/);
  assert.match(src, /section\.kind !== 'recording' \? section\.line : section\.hasCredential \? T\.hasPassword : T\.noPassword/);
  const ok = html(pc('ok', { mongoHasCredential: false }));
  assert.ok(text(ok).includes(T.noPassword));
  assert.ok(!/class="pill[^"]*warn/.test(ok));
});

test('W7: the database count comes from the save answer, not from a status field the server never sends', () => {
  assert.ok(!/mongoDatabases|dbCount/.test(src));
  assert.match(script, /\.then\(\(a\) => \{ databases = a\.databases; \}\)/);
  const api = read('src/lib/blackbox.ts');
  assert.match(api, /call<MongoCredentialAnswer>\('POST', '\/this-pc\/mongo\/credential'/);
  assert.match(api, /interface MongoCredentialAnswer \{ ok: boolean; databases\?: number;/);
});

test('W7: Replace sign-in is off while a call runs', () => {
  assert.match(src, /<button type="button" class="secondary-button" data-mongox-replace disabled=\{busy !== ''\} onclick=\{replaceLogin\}>/);
});
