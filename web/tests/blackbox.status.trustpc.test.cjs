const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1089 (BBC-06, BBC-12, BBC-14): the skip-certificate tick exists only while the server is this PC; own host names count as this PC.
// Stand-in names only.

const W = loadTypeScript('src/lib/blackboxWhole.ts');
const { connectionDraft, editConnection, chooseConnection, localRedis } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const OWN = ['web-a', 'web-a.corp.example.test', '192.168.4.2'];
const pc = { available: true, scanned: true, installed: true, running: true, settings: { name: 'web-a', targets: [] }, ownNames: OWN };
const read = (...p) => fs.readFileSync(path.resolve(__dirname, '..', ...p), 'utf8');

test('BBC-12 localhost, ".", "(local)", 127.0.0.1 and every name the server lists are this PC; case and spaces do not matter', () => {
  for (const h of ['localhost', 'LOCALHOST', '.', '(local)', '127.0.0.1', ' 127.0.0.1 ', 'web-a', 'WEB-A', 'web-a.corp.example.test', '192.168.4.2']) assert.equal(W.isThisPcHost(h, OWN), true, h);
  for (const h of ['', 'db1', 'web-b', '10.0.0.7', 'web-a.other.example.test', 'localhost.evil.example.test']) assert.equal(W.isThisPcHost(h, OWN), false, h);
  // Without the server's list only the four fixed names count.
  assert.equal(W.isThisPcHost('web-a'), false);
  assert.equal(W.isThisPcHost('localhost'), true);
});

// HOTFIX-TRUST (BL-1208): a tcp: start is not judged this PC any more, and the server's rule (bbsql.ThisPCServer) does not
// call them this PC either, and the page never says yes where the server says no (internal/bbsql/testdata/this-pc-table.json holds both). The server answers for addresses and aliases.
test('BBC-14 a typed SQL server: its own name, with a ,port or \\instance (or lpc: in front), is this PC; another server is not', () => {
  for (const s of ['.', '(local)', 'localhost', 'web-a', 'web-a,1433', 'web-a\\SQLEXPRESS', '.\\SQLEXPRESS', 'lpc:web-a', '(local)\\SQLEXPRESS', 'WEB-A\\X']) assert.equal(W.isThisPcServer(s, OWN), true, s);
  for (const s of ['', 'sql01', 'sql01,1433', 'sql01\\web-a', '192.168.4.9', 'web-a2', 'tcp:web-a,1433']) assert.equal(W.isThisPcServer(s, OWN), false, s);
});

test('BBC-12 the saved Redis picker no longer greys out a host that is this PC’s own name; a replaced regex is a function', () => {
  assert.equal(typeof localRedis, 'function');
  assert.equal(localRedis('web-a', OWN), true);
  assert.equal(localRedis('localhost'), true);
  assert.equal(localRedis('127.0.0.1'), true);
  assert.equal(localRedis('::1'), true, 'the IPv6 loopback was this PC before and stays so');
  assert.equal(localRedis('web-a'), false, 'an own name needs the server’s list');
  assert.equal(localRedis('redis.example.test', OWN), false);
  assert.ok(!/localRedis = \//.test(read('src', 'lib', 'blackboxStatusConnection.ts')), 'the regex is gone');
});

test('BBC-06 the tick starts off, is switched off again when the server is not this PC, and stays when it still is', () => {
  const d = connectionDraft(pc, 'sql');
  assert.equal(d.trust, false);
  const here = editConnection('sql', editConnection('sql', d, 'server', 'web-a,1433', OWN), 'trust', true, OWN);
  assert.equal(here.trust, true);
  assert.equal(editConnection('sql', here, 'server', '.', OWN).trust, true, 'still this PC');
  assert.equal(editConnection('sql', here, 'server', 'web-a\\SQLEXPRESS', OWN).trust, true);
  const away = editConnection('sql', here, 'server', 'sql01', OWN);
  assert.equal(away.trust, false);
  // Back to this PC does not bring it back on: it is the person's choice each time.
  assert.equal(editConnection('sql', away, 'server', 'web-a', OWN).trust, false);
  // With no list from the server only the four fixed names are this PC.
  assert.equal(editConnection('sql', here, 'server', 'web-a').trust, false);
  // Another form is not touched.
  assert.equal(editConnection('mongo', { ...d, trust: true }, 'address', 'mongodb://elsewhere:27017', OWN).trust, true);
});

test('BBC-06 a saved connection that trusts the certificate comes up off when its server is not this PC', () => {
  const d = connectionDraft(pc, 'sql');
  const row = (server) => ({ id: 's2', name: 'Billing', values: { server, auth: 'sql', user: 'u', trust: true, savedPassword: true } });
  assert.equal(chooseConnection('sql', d, row('192.168.9.9,1655'), OWN).trust, false);
  assert.equal(chooseConnection('sql', d, row('web-a'), OWN).trust, true);
  assert.equal(chooseConnection('sql', d, undefined, OWN).trust, false);
});

// HOTFIX-TRUST (BL-1208): the prototype draws the box for every server, which let a person tick it for another computer and then be told to tick it (the tick never
// leaves the page for another computer). The box is now drawn for this PC (or no server yet) and a note stands in its place for any other server.
test('BBC-06 the box is in the "More settings" fold, drawn for this PC only (a note for another computer), never on by default, and says the audit log', () => {
  const sql = read('src', 'components', 'BlackboxStatusSqlSetup.svelte');
  assert.match(sql, /\{#if trustShown\}\s*<Field id="f-trust" label=\{T\.trust\} type="checkbox" value=\{draft\.trust\}/, 'the box is drawn only while the server is this PC (or none is typed yet)');
  assert.match(sql, /id="f-trust-note"[^>]*>\{T\.trustRemote\}/, 'a note stands in its place for another computer');
  assert.equal(connectionDraft(pc, 'sql').trust, false);
  assert.ok(sql.indexOf('id="f-more"') < sql.indexOf('id="f-trust"') && sql.indexOf('id="f-trust"') < sql.indexOf('id="f-db"'));
  assert.ok(!/<Field id="f-trust"[^>]*disabled/.test(sql), 'never shown disabled');
  const proto = read('prototype', 'blackbox-status-charts-PROTOTYPE.html');
  assert.equal(FORM.trust, 'Trust server certificate (this PC only)');
  assert.ok(proto.includes("'Trust server certificate (this PC only)'"));
  assert.ok(proto.includes(FORM.trustHint));
  assert.match(FORM.trustHint, /audit log/);
  // Prototype (insecure warning, p.enc-warn): the sentence is exactly the note; the audit entry stays in the backend.
  const enc = read('src', 'components', 'BlackboxStatusEncryption.svelte');
  assert.match(enc, /<span>\{T\.insecureNote\}<\/span>/, 'the "insecure" Encryption warning is the prototype sentence only');
  assert.ok(!/insecureAudit/.test(enc));
  assert.ok(proto.includes(FORM.insecureNote));
});

test('BBC-06 another server never sends the tick, whatever the draft holds', () => {
  const src = read('src', 'lib', 'blackboxStatusConnection.ts');
  assert.match(src, /trustOf = \(f: ConnectionDraft, ownNames: readonly string\[\]\): boolean => f\.trust && sqlOnThisPc\(f, ownNames\)/);
  assert.match(src, /trustServerCertificate: trustOf\(f, ownNames\)/);
});

test('BBC-12 the this-PC list is a field of ThisPc, filled by the server', () => {
  assert.match(read('src', 'lib', 'blackbox.ts'), /ownNames\?: string\[\];/);
  assert.match(read('src', 'lib', 'blackbox.ts'), /auditRecorded\?: boolean/);
});
