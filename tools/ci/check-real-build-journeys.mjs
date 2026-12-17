// REACH-8: every journey in docs/prototypes/REAL-BUILD-JOURNEYS.md has its own Playwright spec, and no spec names a journey that is not there.
// Run: node tools/ci/check-real-build-journeys.mjs   (from the repo root; exit 1 and one line per problem when something is wrong)
//
// The specs live in tools/e2e/journeys, one file per journey: reach-journey-<NN>.spec.ts (NN is the journey number with two digits). They run
// against an installed build with `pwsh tools/e2e/run-e2e.ps1 -Journeys -Exe <path to the installed unravis.exe>`; they are not part of the
// nightly suite in tools/e2e/specs. What is checked, per spec:
//   - every test title starts "REACH-8: journey <N>" with the spec's own number;
//   - a skipped test (test.skip / test.fixme, with a title or with a reason) names a backlog id after that prefix, and the id is an item in
//     docs/BACKLOG.md: a journey that cannot be reached today is skipped with the id of the work that would reach it;
//   - every backlog id that the journey's State cell names appears in the spec, and a NOT REACHED journey has a skipped test that names the
//     first of them.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ID = /\b[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-\d+[a-z]?\b/g;
const SPEC_NAME = /^reach-journey-(\d{2})\.spec\.ts$/;
const PREFIX = /^REACH-8: journey (\d+)\b/;

/** The backlog-style ids in a text, first seen first, each once. "rc.78" and lower-case words are not ids. */
export function idsIn(text) {
  return [...new Set(String(text).match(ID) ?? [])];
}

/** The ids of the items of docs/BACKLOG.md ("- [ ] **ID** ..."). */
export function backlogIdsOf(text) {
  const ids = new Set();
  for (const m of String(text).matchAll(/^\s*- \[[ xX~]\] \*\*([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+)\*\*/gm)) ids.add(m[1]);
  return ids;
}

/** The journey number of a spec file name, or null when the name is not reach-journey-<NN>.spec.ts. */
export function specNumber(file) {
  const m = SPEC_NAME.exec(file);
  return m ? Number(m[1]) : null;
}

/** The rows of the table under "## Journeys": number, State cell and the ids it names, and whether it is NOT REACHED. */
export function parseJourneys(md) {
  const out = [];
  let inSection = false;
  for (const line of String(md).split(/\r?\n/)) {
    if (/^##\s/.test(line)) { inSection = /^##\s+Journeys\s*$/.test(line); continue; }
    if (!inSection) continue;
    const m = /^\|\s*(\d+)\s*\|(.*)\|\s*$/.exec(line);
    if (!m) continue;
    const cells = m[2].split('|').map((c) => c.trim());
    const state = cells[cells.length - 1];
    const n = Number(m[1]);
    if (out.some((j) => j.n === n)) throw new Error('journey ' + n + ' is listed twice in the Journeys table');
    out.push({ n, state, ids: idsIn(state), notReached: /^NOT REACHED\b/i.test(state) });
  }
  if (!out.length) throw new Error('no journeys found: the file has no table rows under "## Journeys"');
  return out;
}

/** Reads one string literal at text[i] (a quote), or null. Template literals with ${} are read as written. */
function literalAt(text, i) {
  const q = text[i];
  if (q !== "'" && q !== '"' && q !== '`') return null;
  let s = '';
  for (let k = i + 1; k < text.length; k++) {
    const c = text[k];
    if (c === '\\') { s += text[k + 1] ?? ''; k++; continue; }
    if (c === q) return s;
    if (c === '\n' && q !== '`') return null;
    s += c;
  }
  return null;
}

/** Comments out of the way: whole-line // comments and block comments (enough for the specs this reads). */
function stripComments(text) {
  return String(text).replace(/\/\*[\s\S]*?\*\//g, ' ').replace(/^\s*\/\/.*$/gm, '');
}

/**
 * The tests a spec declares: test('title', ...), test.skip('title', ...), test.fixme('title', ...), and the in-body test.skip(cond, 'reason').
 * Each is { title, skipped, reason }: title is null for the in-body form, reason is the text a skip carries (its title, or its reason string).
 */
export function testsIn(text) {
  const src = stripComments(text);
  const out = [];
  for (const m of src.matchAll(/\btest(?:\.(skip|fixme|fail|only))?\s*\(/g)) {
    const kind = m[1] ?? '';
    let i = m.index + m[0].length;
    while (/\s/.test(src[i] ?? '')) i++;
    const title = literalAt(src, i);
    const skipped = kind === 'skip' || kind === 'fixme';
    if (title !== null) { out.push({ title, skipped, reason: skipped ? title : null }); continue; }
    if (!skipped) continue;
    // test.skip(cond, 'reason') or test.skip(): the reason is the last string argument of the call (the condition may hold strings too).
    let depth = 1;
    let reason = null;
    for (let k = i; k < src.length && depth > 0; k++) {
      const c = src[k];
      if (c === '(') depth++;
      else if (c === ')') depth--;
      else if (c === "'" || c === '"' || c === '`') {
        const s = literalAt(src, k);
        if (s === null) break;
        if (depth === 1) reason = s;
        // Skip past the literal; an escaped character is two source characters for one read.
        let k2 = k + 1;
        while (k2 < src.length && src[k2] !== c) k2 += src[k2] === '\\' ? 2 : 1;
        k = k2;
      }
    }
    out.push({ title: null, skipped: true, reason });
  }
  return out;
}

/**
 * The problems, as { code, where, message }. journeysMd is the text of REAL-BUILD-JOURNEYS.md, specs the files of tools/e2e/journeys
 * ({ file: base name, text }), backlogIds the ids of docs/BACKLOG.md.
 */
export function checkJourneySpecs({ journeysMd, specs, backlogIds }) {
  const journeys = parseJourneys(journeysMd);
  const byN = new Map(journeys.map((j) => [j.n, j]));
  const problems = [];
  const add = (code, where, message) => {
    if (!problems.some((p) => p.code === code && p.where === where)) problems.push({ code, where, message });
  };
  const seen = new Set();
  const covered = new Set();
  for (const spec of specs) {
    if (!spec.file.endsWith('.spec.ts')) continue;
    const n = specNumber(spec.file);
    if (n === null) { add('bad-name', spec.file, 'a journey spec is named reach-journey-<NN>.spec.ts (two digits)'); continue; }
    if (seen.has(spec.file)) { add('duplicate-spec', spec.file, 'listed twice'); continue; }
    seen.add(spec.file);
    const journey = byN.get(n);
    if (!journey) { add('unknown-journey', spec.file, 'journey ' + n + ' is not in docs/prototypes/REAL-BUILD-JOURNEYS.md'); continue; }
    covered.add(n);
    const tests = testsIn(spec.text);
    if (!tests.some((t) => t.title !== null)) { add('no-test', spec.file, 'the spec declares no test'); continue; }
    for (const t of tests) {
      if (t.title !== null) {
        const m = PREFIX.exec(t.title);
        if (!m) add('bad-title', spec.file, 'a title must start "REACH-8: journey ' + n + '": ' + JSON.stringify(t.title));
        else if (Number(m[1]) !== n) add('wrong-journey', spec.file, 'a title names journey ' + m[1] + ' in the spec of journey ' + n + ': ' + JSON.stringify(t.title));
      }
      if (t.skipped) {
        const ids = idsIn((t.reason ?? '').replace(PREFIX, ''));
        if (!ids.length) add('skip-without-id', spec.file, 'a skipped test names no backlog id: ' + JSON.stringify(t.reason ?? t.title ?? ''));
        for (const id of ids) if (!backlogIds.has(id)) add('unknown-id', spec.file, id + ' is not an item in docs/BACKLOG.md');
      }
    }
    const stateIds = journey.ids.filter((id) => backlogIds.has(id));
    const missing = stateIds.filter((id) => !spec.text.includes(id));
    if (missing.length) add('state-id-missing', spec.file, 'the State of journey ' + n + ' names ' + missing.join(', ') + ', which the spec does not');
    if (journey.notReached && stateIds.length) {
      const first = stateIds[0];
      if (!tests.some((t) => t.skipped && idsIn((t.reason ?? '').replace(PREFIX, '')).includes(first))) {
        add('not-reached-not-skipped', spec.file, 'journey ' + n + ' is NOT REACHED: a skipped test must name ' + first);
      }
    }
  }
  for (const j of journeys) if (!covered.has(j.n)) add('missing-spec', 'journey ' + j.n, 'no spec tools/e2e/journeys/reach-journey-' + String(j.n).padStart(2, '0') + '.spec.ts');
  // Missing specs first, so the list reads in journey order.
  return [...problems.filter((p) => p.code === 'missing-spec'), ...problems.filter((p) => p.code !== 'missing-spec')];
}

function main() {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
  const read = (rel) => fs.readFileSync(path.join(root, rel), 'utf8');
  const dir = path.join(root, 'tools', 'e2e', 'journeys');
  const files = fs.existsSync(dir) ? fs.readdirSync(dir).filter((f) => f.endsWith('.spec.ts')).sort() : [];
  const specs = files.map((file) => ({ file, text: fs.readFileSync(path.join(dir, file), 'utf8') }));
  const journeysMd = read('docs/prototypes/REAL-BUILD-JOURNEYS.md');
  const problems = checkJourneySpecs({ journeysMd, specs, backlogIds: backlogIdsOf(read('docs/BACKLOG.md')) });
  if (problems.length) {
    for (const p of problems) console.log(p.code + ' ' + p.where + ': ' + p.message);
    console.log('real-build journeys: ' + problems.length + ' problem(s). Each journey of docs/prototypes/REAL-BUILD-JOURNEYS.md needs tools/e2e/journeys/reach-journey-<NN>.spec.ts.');
    process.exitCode = 1;
    return;
  }
  console.log('real-build journeys: ' + parseJourneys(journeysMd).length + ' journeys, ' + specs.length + ' specs, ok');
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) main();
