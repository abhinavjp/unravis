const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The Connect Redis popup, read at source level like the SQL one: its words, and what it never does with a password.
const { REDISX_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisConnectCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8').split('\r\n').join('\n'); // a Windows checkout has CRLF
const whole = read('src/components/BlackboxRedisConnect.svelte');
const src = whole.replace(/<style>[\s\S]*<\/style>/, '');
const script = ((src.match(/<script[^>]*>([\s\S]*?)<\/script>/) || [])[1] || '').replace(/^\s*\/\/.*$/gm, '').replace(/\s\/\/ .*$/gm, '');

test('the words pass the copy checks once the code-styled parts are taken out', () => {
  const texts = [];
  const strip = (s) => s.replace(/`[^`]*`/g, '');
  const walk = (o, id) => {
    for (const [k, v] of Object.entries(o)) {
      if (typeof v === 'string') texts.push({ id: id + '.' + k, text: strip(v) });
      else if (typeof v === 'function') texts.push({ id: id + '.' + k, text: strip(String(v('Sample', 'Sample'))) });
      else if (Array.isArray(v)) v.forEach((s, i) => texts.push({ id: id + '.' + k + i, text: strip(s) }));
    }
  };
  walk(REDISX_TEXT, 'redisx');
  assert.ok(texts.length > 60);
  assert.deepEqual(lintCopy(texts, []).filter((x) => x.rule === 'causal' || x.rule === 'wording'), []);
});

test('code words appear only inside backticks', () => {
  const outside = JSON.stringify(REDISX_TEXT, (k, v) => (typeof v === 'string' ? v.replace(/`[^`]*`/g, '') : v)) + Object.values(REDISX_TEXT).filter((v) => typeof v === 'function').map((fn) => fn('Sample', 'Sample')).join(' ');
  assert.ok(!/redis-cli|requirepass|\bACL\b|\bJSON\b|\bRESP\b|endpoint|\bAPI\b|\bHTTP\b|status code/i.test(outside));
  assert.match(REDISX_TEXT.tool, /`redis-cli`/);
  assert.match(REDISX_TEXT.passwordHintOld, /`requirepass`/);
});

test('the popup never shows HTML, logs, or stores anything', () => {
  assert.ok(!/\{@html/.test(src));
  assert.ok(!/console\./.test(src));
  assert.ok(!/localStorage|sessionStorage/.test(src));
  assert.ok(!/location\.|history\./.test(src), 'nothing goes into the address bar');
});

test('there is one password field, made by the one helper', () => {
  const typedAsPassword = src.match(/type=(?:\{[^}]*password[^}]*\}|"password")|type:\s*['"]password['"]/g) || [];
  assert.deepEqual(typedAsPassword, ["type={reveal ? 'text' : 'password'}"]);
  assert.equal((src.match(/'password'/g) || []).length, 1);
  assert.match(src, /\{#snippet pwField\(/);
  assert.match(src, /autocomplete="off" spellcheck=\{false\}/);
  assert.equal((src.match(/@render pwField\(/g) || []).length, 2);
});

test('it uses the three real calls and no other way to the recorder', () => {
  assert.match(src, /blackboxApi\.redisCredential\(/);
  assert.match(src, /blackboxApi\.redisCheck\(/);
  assert.match(src, /blackboxApi\.redisClearCredential\(/);
  assert.ok(!/fetch\(/.test(src));
});

test('a typed password is cleared after the call that sends it, even when it fails', () => {
  assert.match(src, /try \{ await blackboxApi\.redisCredential\(redisCredentialBody\(name, value\)\); \}\s*finally \{ user = ''; password = ''; newPassword = ''; \}/);
  assert.match(src, /sendPassword\(READ_ONLY_USER, newPassword\)/);
  assert.ok(!/\.trim\(\)/.test(src), 'the password is never trimmed');
});

test('a password is never put in an attribute other than the field\'s own value', () => {
  assert.ok(!/(aria-[a-z]+|title|data-[a-z-]+)=\{[^}]*\b(password|newPassword|value|typed)\b[^}]*\}/.test(src));
  assert.ok(!/(aria-[a-z]+|title|data-[a-z-]+)="[^"]*\{[^}]*\b(password|newPassword|value|typed)\b[^}]*\}/.test(src));
  assert.ok(!/setAttribute\(/.test(src));
});

test('a late answer and a second press do nothing', () => {
  assert.ok((script.match(/t !== token/g) || []).length >= 6);
  assert.match(script, /async function check\(\) \{\s*if \(busy/);
  assert.match(script, /async function testScript\(\) \{\s*if \(busy\) return;/);
  assert.match(script, /async function removeSaved\(\) \{\s*if \(busy\) return;/);
});

test('the popup is the shared dialog, always leaves at once, and is not mounted anywhere', () => {
  assert.match(src, /import WizardDialog from '\.\/blackboxWizard\/WizardDialog\.svelte'/);
  assert.match(src, /finished=\{true\}/);
  assert.match(src, /aria-current=\{step === d\.n \? 'step' : undefined\}/);
  assert.match(src, /<label for=/);
  for (const f of fs.readdirSync(path.join(__dirname, '..', 'src', 'components'))) {
    if (f === 'BlackboxRedisConnect.svelte' || f === 'BlackboxPanel.svelte' || !f.endsWith('.svelte')) continue;
    assert.ok(!read('src/components/' + f).includes('BlackboxRedisConnect'), f);
  }
});

test('the script block holds no sentence of five words or more', () => {
  const literals = [...script.matchAll(/'([^'\\\n]*)'|"([^"\\\n]*)"/g)].map((m) => m[1] ?? m[2]);
  const long = literals.filter((s) => s.trim().split(/\s+/).filter(Boolean).length >= 5);
  assert.deepEqual(long, []);
});

test('the intro, the old-Redis words and the buttons are the prototype\'s', () => {
  assert.equal(REDISX_TEXT.introLocal, 'Use a read-only user. Unravis only reads. The password you type here is sent to the recorder on this PC, sealed, and not shown again.');
  assert.match(REDISX_TEXT.old, /^This Redis is older than version 6/);
  assert.deepEqual([REDISX_TEXT.check, REDISX_TEXT.next, REDISX_TEXT.makeUser, REDISX_TEXT.testAgain, REDISX_TEXT.ranIt, REDISX_TEXT.done], ['Check', 'Next', 'Make the read-only user', 'Test again', 'I ran the script. Test it', 'Done']);
  assert.ok(!/timeline as a Redis lane|Redis lane/.test(JSON.stringify(REDISX_TEXT)), 'the timeline lane is not built yet');
});

test('the script on screen always keeps the placeholder; Copy builds a hashed text at click time', () => {
  assert.ok(!/scriptWithPassword\(/.test(script));
  assert.match(script, /const scriptForCopy = async \(\) => aclPart\(await scriptWithPasswordHash\(section\.script, newPassword\)\)/);
  assert.match(script, /const acl = \$derived\(aclPart\(section\.script\)\)/);
  assert.match(src, /value=\{acl\}/);
  assert.match(src, /await copy\(await scriptForCopy\(\)/);
  assert.ok(!/copy\(typed/.test(src));
});

test('the Show password button has one fixed label and aria-pressed', () => {
  assert.equal(REDISX_TEXT.showPassword, 'Show password');
  assert.ok(!('hidePassword' in REDISX_TEXT) && !('showPasswordAria' in REDISX_TEXT));
  assert.match(src, /aria-pressed=\{reveal\}/);
  assert.ok(!/aria-label=\{reveal/.test(src));
  assert.match(src, /\{T\.showPassword\}<\/button>/);
});

test('removing the saved password clears the confirm first and says so when the check fails', () => {
  assert.match(script, /await blackboxApi\.redisClearCredential\(\);[\s\S]*?confirming = false;[\s\S]*?await blackboxApi\.redisCheck\(\)/);
  assert.match(script, /fail\(T\.removedNoCheck\)/);
  assert.match(REDISX_TEXT.removedNoCheck, /removed/);
});

test('the panel closes the Redis popup when its mount condition goes false or the view changes', () => {
  const panel = read('src/components/BlackboxPanel.svelte');
  assert.match(panel, /\$effect\(\(\) => \{ if \(!\(editItem\?\.thisPc && thisPc\.installed\)\) redisOpen = false; \}\);/);
  assert.match(panel, /view = next;[\s\S]*?redisOpen = false;/);
});

test('the connect popup has a Start the tutorial button that closes it and starts the full tour', () => {
  const fs = require('node:fs');
  const path = require('node:path');
  const dlg = fs.readFileSync(path.join(__dirname, '../src/components/BlackboxRedisConnect.svelte'), 'utf8');
  const panel = fs.readFileSync(path.join(__dirname, '../src/components/BlackboxPanel.svelte'), 'utf8');
  assert.match(dlg, /\{TT\.start\}/);
  assert.match(dlg, /title=\{TT\.startHint\}/);
  assert.match(dlg, /onclick=\{onTutorial\}/);
  assert.match(panel, /onTutorial=\{\(\) => \{ redisOpen = false; startFullTour\(redisOpener/);
});

test('P18 item 2: the foot is Back as a text link, Close as a bordered button, one primary on the right', () => {
  const foot = src.slice(src.indexOf('{#snippet footer()}'));
  assert.match(foot, /class="quiet-button"[^\n]*\{T\.back\}/);
  assert.match(foot, /class="secondary-button" onclick=\{\(\) => dialog\?\.requestLeave\(\)\}>\{T\.close\}/);
  assert.ok(foot.indexOf('{T.back}') < foot.indexOf('{T.close}') && foot.indexOf('{T.close}') < foot.indexOf('{primary.label}'));
  assert.match(src, /\n  flat\n/, 'the popup opts into the flat shell (no corner x, steps inside the head)');
  assert.match(whole, /\.primary-button \{ margin-left: auto; \}/);
});

test('P18 item 4: a primary that is off is the faded primary; Check stays on in the old-Redis state', () => {
  assert.match(whole, /\.primary-button:disabled \{ opacity: \.55;[^}]*background: var\(--accent\)/);
  assert.match(src, /disabled=\{busy !== ''\} onclick=\{\(\) => void check\(\)\}>\{checkWord\}/);
  assert.match(script, /if \(password !== '' && !mayCheck\(section, accepted, false\)\) \{ fail\(T\.acceptSend\); return; \}/);
  assert.match(src, /<input type="checkbox" bind:checked=\{accepted\}/);
});

test('P21 item 2: the bad result has its own border and colour tokens, padded and bold', () => {
  assert.match(whole, /\.result \{[^}]*padding: [^;]+;[^}]*font-weight: 600/);
  assert.match(whole, /\.result\.bad \{[^}]*color: var\(--bad\)[^}]*border: 1px solid var\(--bad\)/);
  assert.ok(!/\.result \{[^}]*--bad/.test(whole), 'the normal result does not use the error token');
});

test('P21 item 3: the script box shows the whole script and the copy button has room', () => {
  assert.ok(src.includes("rows={Math.max(3, Math.min(10, acl.split('\\n').length + 1))}"));
  assert.match(whole, /\.script textarea \{[^}]*margin-bottom/);
});

test('P21 item 4: the old-Redis tick clears the foot', () => {
  assert.match(whole, /\.check \{[^}]*margin-bottom: var\(--space-5\)/);
});

test('P21 item 5: the new password hint matches the script box', () => {
  assert.match(REDISX_TEXT.newPasswordHint, /Copy script puts your password in for you as a one-way hash/);
  assert.match(REDISX_TEXT.newPasswordHint, /never sits on the clipboard in clear/);
  assert.ok(!/goes into the script/.test(REDISX_TEXT.newPasswordHint));
});

test('P18 item 7: the undo text is only in the Undo later disclosure; the script box holds the ACL lines', () => {
  const { aclPart, undoPart } = loadTypeScript('src/lib/blackboxRedisFlow.ts');
  const text = 'ACL SETUSER unravis-bb on >x\nACL SAVE\nTo take the user away again:\nACL DELUSER unravis-bb';
  assert.equal(aclPart(text), 'ACL SETUSER unravis-bb on >x\nACL SAVE');
  assert.ok(undoPart(text).startsWith('To take the user away again:'));
  assert.ok(!aclPart(text).includes('DELUSER'));
  assert.equal(aclPart('ACL SAVE'), 'ACL SAVE');
  assert.match(src, /<details class="undo">\s*<summary>\{T\.undoSummary\}<\/summary>/);
  assert.match(src, /value=\{undo\}/);
  assert.ok(!/class="more"/.test(src), 'the global triangle is kept: the disclosure is not class "more"');
});

test('P21 item 2b: a refused, down, denied or not-trusted check result is marked bad', () => {
  const src = require('node:fs').readFileSync(require('node:path').join(__dirname, '../src/components/BlackboxRedisConnect.svelte'), 'utf8');
  assert.match(src, /bad = sec\.kind === 'refused' \|\| sec\.kind === 'down' \|\| sec\.kind === 'denied' \|\| sec\.kind === 'not-trusted'/);
});
