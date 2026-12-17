// BL-806 evidence-only documentation verifier. No network or product execution.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '../..');
const pin = '94c281ae29c042330ccf71246090bc4267caae7c';
const researchPath = 'docs/research/blackbox-sql-vs-brent-ozar.md';
const matrixPath = 'docs/blackbox/COVERAGE-MATRIX.md';
const read = p => fs.readFileSync(path.join(root, p), 'utf8').replace(/\r\n/g, '\n');
// Lines in a file: a final newline ends the last line, it does not start an extra one (155 for a 154-line file was accepted before).
const lineCount = text => text.split('\n').length - (text.endsWith('\n') ? 1 : 0);
const numbered = text => text.split('\n').filter(l => /^\| \d+ \|/.test(l));
function validate(research, matrix) {
  const errors = [];
  const check = (ok, message) => { if (!ok) errors.push(message); };
  const rows = numbered(research);
  const ids = rows.map(l => Number(l.split('|')[1].trim()));
  check(rows.length === 100 && new Set(ids).size === 100 && ids.every((id, i) => id === i + 1), '100 unique ordered numbered rows required');
  const tally = { YES: 0, PARTLY: 0, MISSING: 0 };
  for (const row of rows) {
    const id = row.split('|')[1].trim();
    const score = /\| (YES|PARTLY|MISSING):/.exec(row)?.[1];
    check(Boolean(score), `row ${id}: explicit collection score required`);
    if (score) tally[score]++;
    check(row.includes(`/blob/${pin}/`) && /#L\d+(?:-L\d+)?\)/.test(row), `row ${id}: exact pinned primary source required`);
    check(/`internal\/[\w/.-]+\.go:\d+(?:-\d+)?`/.test(row), `row ${id}: current code or inspected absence reference required`);
  }
  for (const [score, count] of Object.entries(tally)) check(research.includes(`Numbered collection ${score}: **${count}**`), `${score} recomputed total ${count} missing or mismatched`);
  const groups = research.split('## 8.')[1]?.split('## Count')[0] ?? '';
  const groupRows = groups.split('\n').filter(l => /^\| G[1-8] \|/.test(l));
  check(groupRows.length === 8 && new Set(groupRows.map(l => l.split('|')[1])).size === 8, 'eight separate uniquely identified groups required');
  const gt = { YES: 0, PARTLY: 0, MISSING: 0, NA: 0 };
  for (const row of groupRows) {
    const score = /\| (YES|PARTLY|MISSING|NA):/.exec(row)?.[1];
    check(Boolean(score) && row.includes(`/blob/${pin}/`) && row.includes('internal/'), 'group score/source/code required');
    if (score) gt[score]++;
  }
  check(research.includes(`Grouped collection: **${gt.PARTLY} PARTLY, ${gt.MISSING} MISSING, ${gt.NA} NA**`), 'separate recomputed group totals missing or mismatched');
  check(research.includes('Live proof: **NLV for every numbered row and group**'), 'explicit universal NLV boundary required');
  check(research.includes('Equivalent diagnostic alert: **not established for any row**'), 'collection must not imply an equivalent alert');
  check(!/\b(?:live-verified|live proven|live-proof complete)\b/i.test(research), 'unspecified positive live claim');
  check(!/\d+(?:\.\d+)?\s*%\s*(?:coverage|covered)|(?:complete|exhaustive) coverage/i.test(research + matrix.split('## 2.')[0]), 'no bundled percentage or exhaustiveness claim');
  check(!/catalogue.*does not exist|No Brent Ozar catalogue|Nothing reads either back yet/.test(matrix.split('## 2.')[0]), 'stale missing-catalogue/readback assertion');
  const sqlRows = matrix.split('## 1.')[1]?.split('## 2.')[0].split('\n').filter(l => /^\| [^|-]/.test(l)).slice(1) ?? [];
  const mt = { recorded: 0, partly: 0, missing: 0 };
  for (const row of sqlRows) {
    const score = row.split('|')[2]?.trim().split(' ')[0];
    if (score in mt) mt[score]++;
  }
  check(sqlRows.length === 21 && matrix.includes(`SQL Server (21 areas): recorded ${mt.recorded}, partly ${mt.partly}, missing ${mt.missing}`), 'SQL area heading does not match its 21 rows');
  const old = execFileSync('git', ['show', '409cebb58:' + matrixPath], { cwd: root, encoding: 'utf8' }).replace(/\r\n/g, '\n');
  check(matrix.split('## 2.')[1] === old.split('## 2.')[1], 'matrix sections 2 onward must remain byte-for-byte unchanged');
  for (const m of research.matchAll(/`(internal\/[\w/.-]+\.go):(\d+)(?:-(\d+))?`/g)) {
    const file = path.join(root, m[1]);
    check(fs.existsSync(file), `referenced code file absent: ${m[1]}`);
    if (fs.existsSync(file)) check(Number(m[3] ?? m[2]) <= lineCount(fs.readFileSync(file, 'utf8')), `code line out of range: ${m[0]}`);
  }
  for (const m of research.matchAll(/https:\/\/github\.com\/BrentOzarULTD\/SQL-Server-First-Responder-Kit\/blob\/([^/]+)\/([^\s)]+?)(?:#L(\d+)(?:-L(\d+))?)?(?=[)\s])/g)) {
    check(m[1] === pin, 'unpinned First Responder Kit URL');
    const cache = path.join(here, 'primary-' + path.basename(m[2]));
    check(fs.existsSync(cache), `primary cache absent: ${m[2]}`);
    if (fs.existsSync(cache) && m[3]) check(Number(m[4] ?? m[3]) <= lineCount(fs.readFileSync(cache, 'utf8')), `primary line out of range: ${m[0]}`);
  }
  return { errors: [...new Set(errors)], numbered: tally, grouped: gt, areas: mt };
}
const research = read(researchPath), matrix = read(matrixPath);
const result = validate(research, matrix);
console.log(JSON.stringify({ result: result.errors.length ? 'FAIL' : 'PASS', ...result }, null, 2));
if (!result.errors.length) {
  const mutants = [
    [research.replace('| 2 |', '| 1 |'), matrix, 'duplicate row'],
    [research.replace('Numbered collection YES: **', 'Numbered collection YES: **999'), matrix, 'mismatched total'],
    [research.replace(pin, 'main'), matrix, 'unpinned source'],
    [research + '\nLive proven.\n', matrix, 'live claim'],
    [research.replace('| G8 |', '| G7 |'), matrix, 'duplicate group'],
    [research, matrix.replace('## 2.', '## 2. ALTERED'), 'out-of-scope matrix edit'],
    [research.replace('filestats.go:114-149', 'filestats.go:123-155'), matrix, 'code line past the end of the file'],
  ];
  for (const [r, m, name] of mutants) {
    if (!validate(r, m).errors.length) throw new Error(`verifier missed mutant: ${name}`);
    console.log(`PASS rejection: ${name}`);
  }
  for (const file of fs.readdirSync(here).filter(f => f.startsWith('primary-')).sort()) {
    console.log(`PRIMARY SHA256 ${file} ${createHash('sha256').update(fs.readFileSync(path.join(here, file))).digest('hex')}`);
  }
}
process.exitCode = result.errors.length ? 1 : 0;
