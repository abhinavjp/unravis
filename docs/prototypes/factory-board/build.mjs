// Builds ONE standalone HTML file from ./src plus the captured real snapshot in ./capture/snapshot.json.
// Usage: node build.mjs [--no-shots]   ->  factory-board-prototype.html
//   Stage 1: assemble the app (core). Its SHA-256 is the build hash. The build record is a separate script block, so
//            "file with the record removed" always hashes to the recorded hash (see verify-hash.mjs).
//   Stage 2: photograph the screens with headless Chromium (capture/shots.json, committed). --no-shots reuses that file.
//   Stage 3: write the final file with the build record (hash, commit, screenshots, test results).
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { plan, SCREENS, STATES, VIEWPORTS } from './shotplan.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, '..', '..', '..');
const rd = (f) => fs.readFileSync(path.join(here, f), 'utf8');
const rj = (f) => JSON.parse(fs.readFileSync(f, 'utf8'));
const noShots = process.argv.includes('--no-shots');
const git = (...a) => { try { return execFileSync('git', a, { cwd: repo, encoding: 'utf8' }).trim(); } catch { return ''; } };
const slash = (p) => p.replace(/\\/g, '/');
const safe = (o) => JSON.stringify(o).replace(/</g, '\\u003c');

// ---------- repo facts read at build time (read only) ----------
const REPO = { readAt: new Date().toISOString() };
const forge = path.join(repo, '.forge');
const items = fs.existsSync(forge) ? fs.readdirSync(forge).filter((d) => fs.existsSync(path.join(forge, d, 'state.json'))) : [];
REPO.gateEvidence = {}; REPO.fileExists = {};
for (const it of items) {
  const s = rj(path.join(forge, it, 'state.json'));
  for (const v of Object.values(s.stages)) for (const g of v.gates) {
    REPO.gateEvidence[`${s.item}|${g.name}|${g.at}`] = g.evidence ?? [];
    for (const ref of g.evidence ?? []) if (!/^(prepush|completeness):/.test(ref)) REPO.fileExists[ref] = fs.existsSync(path.join(repo, ref));
  }
  if (s.item === 'factory-complete') REPO.factoryComplete = s;
}
// decision rounds: the answered round files of every item
REPO.rounds = [];
for (const it of items) {
  const dd = path.join(forge, it, 'decisions');
  if (!fs.existsSync(dd)) continue;
  for (const f of fs.readdirSync(dd).filter((x) => /\.answers\.json$/.test(x))) {
    const ans = rj(path.join(dd, f)), rf = path.join(dd, f.replace('.answers', '.round'));
    const round = fs.existsSync(rf) ? rj(rf) : { questions: [] };
    REPO.rounds.push({
      id: ans.roundId, item: ans.item, title: round.title ?? `Round ${ans.roundId}`, status: 'answered', answeredAt: ans.submittedAt, file: slash(path.relative(repo, path.join(dd, f))), minutes: round.minutes ?? null, kind: 'round', sample: false,
      questions: ans.answers.map((a) => { const q = round.questions.find((x) => x.id === a.questionId); const pickId = a.selected?.[0]; const c = q?.choices?.find((x) => x.id === pickId); return { id: a.ids?.[0] ?? a.questionId, title: q?.title ?? a.questionId, chosen: c ? { id: c.id, label: c.label, recommended: !!c.recommended } : { id: pickId ?? null, label: a.custom || (a.out && Object.values(a.out)[0]) || 'no answer', recommended: false }, note: a.note && !/^nachi .*recommended on all/.test(a.note) ? a.note : (a.note ? a.note : '') }; }),
    });
  }
}
// ledger lanes: counts only, from the repo ledger and the local automatic ledger
const lanes = {}; let ledgerRows = 0; const ledgerFiles = [];
const capAt = Date.parse(rj(path.join(here, 'capture/snapshot.json')).capturedAt);
for (const f of [path.join(repo, 'docs/factory/ledger.jsonl'), path.join(process.env.LOCALAPPDATA ?? '', 'Unravis', 'factory', 'ledger-auto.jsonl')]) {
  if (!fs.existsSync(f)) continue;
  let c = 0;
  for (const l of fs.readFileSync(f, 'utf8').split('\n')) {
    if (!l.trim()) continue; const e = JSON.parse(l); if (Date.parse(e.at) > capAt) continue; c++; ledgerRows++;
    const k = e.lane ?? `${e.harness ?? 'unknown'}: ${e.model ?? 'unknown'}`;
    const o = (lanes[k] ??= { lane: k, n: 0, accepted: 0, reworked: 0, abandoned: 0, rejected: 0, unreviewed: 0 });
    o.n++; o[e.outcome] = (o[e.outcome] ?? 0) + 1; if (e.outcome === 'pending') o.unreviewed++;
  }
  ledgerFiles.push(`${path.basename(f)} ${c} rows`);
}
REPO.ledgerLanes = Object.values(lanes).sort((a, b) => b.n - a.n);
REPO.ledgerRead = `${ledgerFiles.join(', ')}; rows up to the capture time, read ${new Date().toISOString().slice(0, 10)}`;

// ---------- assemble the core ----------
const snap = safe(rj(path.join(here, 'capture/snapshot.json')));
const evid = safe(rj(path.join(repo, 'docs/factory/vision/evidence.json')));
let html = rd('src/index.html');
const font = (f) => 'data:font/woff2;base64,' + fs.readFileSync(path.join(here, 'src', f)).toString('base64');
const fonts = rd('src/fonts.css').replace(/url\((font-[^)]+\.woff2)\)/g, (_, f) => `url(${font(f)})`);
const js = ['core.js', 'views.js', 'approve.js', 'app.js'].map((f) => rd('src/' + f)).join('\n');
html = html.replace('<link rel="stylesheet" href="fonts.css">', () => `<style>\n${fonts}\n</style>`);
html = html.replace('<link rel="stylesheet" href="board.css">', () => `<style>\n${rd('src/board.css')}\n</style>`);
html = html.replace('<script src="app.js"></script>', () => `<script>window.__SNAPSHOT__=${snap};window.__EVIDENCE__=${evid};window.__REPO__=${safe(REPO)};</script>\n<!--BUILD-META-->\n<script>\n(() => {\n${js}\n})();\n</script>`);
html = html.replace('<title>Factory control centre</title>', '<title>Factory control centre PROTOTYPE (real data, frozen copy)</title>');
const core = html.split(String.fromCharCode(13, 10)).join('\n'); // LF only, so the hash survives a git checkout on any platform
const hash = crypto.createHash('sha256').update(core).digest('hex');

// ---------- build record ----------
const outFile = path.join(here, 'factory-board-prototype.html');
const lines = (f) => { try { return fs.readFileSync(path.join(repo, f), 'utf8').split('\n').length - 1; } catch { return null; } };
const lastCommit = (f) => git('log', '-1', '--format=%H', '--', f);
const doc = (name, p) => ({ name, path: p, commit: lastCommit(p), lines: lines(p) });
const verdictOf = (p) => {
  const t = fs.readFileSync(path.join(repo, p), 'utf8').split('\n');
  const hi = t.findIndex((l) => /^#+\s*verdict\s*$/i.test(l.trim()));
  const afterHead = hi >= 0 ? t.slice(hi + 1).find((l) => l.trim()) : null;
  const v = afterHead ?? t.find((l) => !/^\s*\|/.test(l) && /^\W*(#+\s*)?verdict\b/i.test(l) && l.trim().length > 12);
  const first = t.find((l) => l.trim()) ?? '', rev = t.find((l) => /^reviewer:/i.test(l));
  return (v ?? [first, rev].filter(Boolean).join('. ')).replace(/^#+\s*/, '').replace(/\*\*/g, '').replace(/claude-[a-z0-9.-]+/gi, '(model id left out)').slice(0, 170);
};
const reviews = [];
const addRev = (dir, re, group) => { const d = path.join(repo, dir); if (!fs.existsSync(d)) return; for (const f of fs.readdirSync(d).filter((x) => re.test(x)).sort()) { const p = `${dir}/${f}`; reviews.push({ group, path: p, title: f, verdict: verdictOf(p), commit: lastCommit(p) }); } };
addRev('docs/factory/vision/reviews', /\.md$/, 'evaluator');
addRev('docs/prototypes/reviews', /^factory-board-(r1|r2|v2-r1|v3-r1|v3-r2|v4-r1|v4-r2|v5-r1|v5-r2)\.md$/, 'goldfish');
addRev('docs/prototypes/reviews', /^factory-board-(design-gate|v3-evaluator-fixes|v4-design-gate)\.md$/, 'design');
const dirtyList = git('status', '--porcelain', '--', 'docs/prototypes/factory-board', 'docs/prototypes/reviews').split('\n').filter((l) => l && !/factory-board-prototype\.html|capture\/shots\.json|capture\/checks\.json/.test(l));
const matrix = { screens: SCREENS.map(({ key, label }) => ({ key, label })), states: STATES.map(({ key, label }) => ({ key, label })), viewports: VIEWPORTS.map((v) => v[0]), planned: Object.fromEntries(plan().map((p) => [p.key, true])) };
const checksFile = path.join(here, 'capture/checks.json');
const meta = {
  hash, builtAt: new Date().toISOString(), commit: git('rev-parse', 'HEAD'), branch: git('rev-parse', '--abbrev-ref', 'HEAD'), dirty: dirtyList.length > 0,
  fileName: 'factory-board-prototype.html', rel: 'docs/prototypes/factory-board/factory-board-prototype.html', abs: outFile.replace(/\//g, '\\'),
  docs: [doc('Factory spec', 'docs/factory/vision/SPEC.md'), doc('Gap analysis', 'docs/factory/vision/GAP-ANALYSIS.md'), doc('Roadmap', 'docs/factory/vision/ROADMAP.md'), doc('Prototype iteration brief', 'docs/factory/vision/PROTOTYPE-ITERATION-BRIEF.md')],
  reviews, reviewStatus: fs.existsSync(path.join(here, 'capture/review-status.json')) ? rj(path.join(here, 'capture/review-status.json')) : null, matrix, checks: fs.existsSync(checksFile) ? rj(checksFile) : null, shots: null,
};
const inject = (m) => core.replace('<!--BUILD-META-->', () => `<script id="build-meta">window.__BUILD__=${safe(m)};</script>`);

// ---------- screenshots ----------
const sidecar = path.join(here, 'capture/shots.json');
if (!noShots) {
  const tmp = path.join(os.tmpdir(), 'factory-board-shotrun.html');
  fs.writeFileSync(tmp, inject(meta));
  const { takeShots } = await import('./shots.mjs');
  console.log('taking screenshots (about a minute)');
  const shots = await takeShots(tmp);
  fs.writeFileSync(sidecar, JSON.stringify(shots));
  fs.rmSync(tmp, { force: true });
}
if (fs.existsSync(sidecar)) meta.shots = rj(sidecar);
else console.log('note: capture/shots.json is missing, so the page shows "not generated yet"; run node build.mjs without --no-shots');
const final = inject(meta);
fs.writeFileSync(outFile, final);
console.log('wrote', final.length, 'bytes, build hash', hash.slice(0, 16), meta.dirty ? '(uncommitted source changes)' : '');
