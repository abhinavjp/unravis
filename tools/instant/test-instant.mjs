// Self-test of the Instant index, declaration graph, test selection and impact matrix on a tiny fixture module.
// Needs the Go toolchain (it builds tools/instant/goidx); no network.   node tools/instant/test-instant.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { indexTree, indexAt } from './lib/index.mjs';
import { buildGraph, diffIndex, importClosure } from './lib/graph.mjs';
import { buildMatrix, checkMatrix, routeRegex, urlLiterals, urlVerbs, verbOk, explain } from './matrix/matrix.mjs';

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'instant-test-'));
const home = path.join(tmp, 'home');
process.env.INSTANT_HOME = home;
let n = 0;
const ok = (name, fn) => { fn(); n++; console.log(`ok ${name}`); };
const W = (f, s) => { fs.mkdirSync(path.dirname(path.join(tmp, 'fx', f)), { recursive: true }); fs.writeFileSync(path.join(tmp, 'fx', f), s); };
const fx = path.join(tmp, 'fx');
const git = (...a) => execFileSync('git', a, { cwd: fx, encoding: 'utf8', windowsHide: true });
const MOD = 'fx';
const names = { 'fx/a': 'a', 'fx/b': 'b', 'fx/c': 'c', 'fx/web': 'web' };

try {
  W('go.mod', 'module fx\n\ngo 1.22\n');
  W('a/a.go', `package a

// Greet says hello.
func Greet(n string) string { return "hello " + n }

func Unused() int { return 1 }

type Box struct{ V int }

func (b Box) Get() int { return b.V }
`);
  W('a/a_test.go', `package a

import "testing"

func TestGreet(t *testing.T) { if Greet("x") == "" { t.Fatal() } }
func TestUnused(t *testing.T) { _ = Unused() }
`);
  W('b/b.go', `package b

import "fx/a"

func Hello() string { return a.Greet("b") }

func Other() int { return 2 }

func Value(x interface{ Get() int }) int { return x.Get() }
`);
  W('b/b_test.go', `package b

import (
	"testing"
	"fx/a"
)

func TestHello(t *testing.T) { if Hello() == "" { t.Fatal() } }
func TestOther(t *testing.T) { if Other() != 2 { t.Fatal() } }
func TestViaMethodName(t *testing.T) { if Value(a.Box{V: 1}) != 1 { t.Fatal() } }
`);
  W('c/c.go', `package c

import "net/http"

type handler struct{}

func (h *handler) list(w http.ResponseWriter, r *http.Request)  {}
func (h *handler) show(w http.ResponseWriter, r *http.Request)  {}
func (h *handler) other(w http.ResponseWriter, r *http.Request) {}

type route struct {
	pattern string
	methods map[string]func(*handler, http.ResponseWriter, *http.Request)
}

var routes = []route{
	{pattern: "/api/things", methods: map[string]func(*handler, http.ResponseWriter, *http.Request){
		http.MethodGet: func(h *handler, w http.ResponseWriter, r *http.Request) { h.list(w, r) },
	}},
	{pattern: "/api/things/{id}", methods: map[string]func(*handler, http.ResponseWriter, *http.Request){
		http.MethodGet: func(h *handler, w http.ResponseWriter, r *http.Request) { h.show(w, r) },
	}},
}

func reg(mux *http.ServeMux, h *handler) { mux.HandleFunc("GET /api/other", h.other) }
`);
  W('c/c_test.go', `package c

import "testing"

func TestRoutesExist(t *testing.T) { if len(routes) == 0 { t.Fatal() } }
func TestOtherRoute(t *testing.T) { _ = "GET /api/other" }
`);
  git('init', '-q');
  git('config', 'user.email', 't@t'); git('config', 'user.name', 't'); git('config', 'core.autocrlf', 'false');
  git('add', '-A'); git('commit', '-qm', 'base');
  const baseRev = git('rev-parse', 'HEAD').trim();

  const index = () => indexTree({ cwd: fx, dir: home, names }).files;
  const select = (headFiles, edit) => {
    const before = index();
    edit();
    const after = index();
    const changed = [...new Set(after.flatMap((f) => { const b = before.find((x) => x.path === f.path); return !b || JSON.stringify(b) !== JSON.stringify(f) ? [f.path] : []; }).concat(before.filter((b) => !after.find((f) => f.path === b.path)).map((b) => b.path)))];
    const diff = diffIndex(before.filter((f) => changed.includes(f.path)), after.filter((f) => changed.includes(f.path)));
    const gh = buildGraph(after, MOD);
    return { diff, gh, closure: [...importClosure(gh, [...diff.pkgLevel.keys()])].sort() };
  };
  const restore = () => { git('checkout', '-q', '--', '.'); git('clean', '-fdq'); };

  ok('index: files, declarations, tests and references are found', () => {
    const idx = index();
    const a = idx.find((f) => f.path === 'a/a.go');
    assert.deepEqual(a.decls.map((d) => d.key).sort(), ['Box', 'Box.Get', 'Greet', 'Unused']);
    const hello = idx.find((f) => f.path === 'b/b.go').decls.find((d) => d.key === 'Hello');
    assert.deepEqual(hello.q, ['fx/a.Greet']);
    const t = idx.find((f) => f.path === 'b/b_test.go').decls.filter((d) => d.test).map((d) => d.name).sort();
    assert.deepEqual(t, ['TestHello', 'TestOther', 'TestViaMethodName']);
  });

  ok('a body edit is one changed declaration and nothing structural', () => {
    const { diff } = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('"hello " + n', '"hi " + n')));
    restore();
    assert.deepEqual(diff.seeds.map((s) => s.key), ['Greet']);
    assert.equal(diff.pkgLevel.size, 0);
  });

  ok('a comment-only edit changes nothing', () => {
    const { diff } = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('// Greet says hello.', '// Greet says hello, politely.')));
    restore();
    assert.equal(diff.seeds.length, 0);
    assert.equal(diff.pkgLevel.size, 0);
  });

  ok('a method body edit is a changed declaration (callers refer to the name)', () => {
    const { diff } = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('return b.V }', 'return b.V + 0 }')));
    restore();
    assert.deepEqual(diff.seeds.map((s) => s.key), ['Box.Get']);
  });

  ok('an added method is structural: the package and everything that imports it', () => {
    const { diff, closure } = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8') + '\nfunc (b Box) Extra() int { return 3 }\n'));
    restore();
    assert.ok([...diff.pkgLevel.keys()].includes('a'));
    assert.deepEqual(closure, ['a', 'b']);
  });

  ok('init() and import changes are structural', () => {
    const r1 = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8') + '\nfunc init() { println("x") }\n'));
    restore();
    assert.ok(r1.diff.pkgLevel.has('a'));
    const r2 = select(null, () => W('b/b.go', fs.readFileSync(path.join(fx, 'b/b.go'), 'utf8').replace('import "fx/a"', 'import (\n\t"fmt"\n\t"fx/a"\n)\n\nvar _ = fmt.Sprint')));
    restore();
    assert.ok(r2.diff.pkgLevel.has('b'));
  });

  ok('review: duplicate init functions and load-time order are not collapsed', () => {
    W('a/two.go', 'package a\n\nvar log []string\n\nfunc init() { log = append(log, "1") }\n\nfunc init() { log = append(log, "2") }\n');
    git('add', '-A'); git('commit', '-qm', 'two inits');
    const r1 = select(null, () => W('a/two.go', fs.readFileSync(path.join(fx, 'a/two.go'), 'utf8').replace('"1"', '"one"')));
    assert.ok(r1.diff.pkgLevel.has('a'), 'editing the FIRST init must widen');
    git('checkout', '-q', '--', '.');
    const r2 = select(null, () => W('a/two.go', 'package a\n\nvar log []string\n\nfunc init() { log = append(log, "2") }\n\nfunc init() { log = append(log, "1") }\n'));
    assert.ok(r2.diff.pkgLevel.has('a'), 'swapping two inits changes behaviour');
    git('checkout', '-q', '--', '.'); git('reset', '-q', '--hard', baseRev);
  });

  ok('review: receiver kind, non-function declarations, syntax errors, file-name constraints and directives widen', () => {
    const rp = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('func (b Box) Get', 'func (b *Box) Get')));
    restore();
    assert.ok(rp.diff.pkgLevel.has('a'), 'value to pointer receiver moves the method set');
    const rt = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('type Box struct{ V int }', 'type Box struct{ V int; W int }')));
    restore();
    assert.ok(rt.diff.pkgLevel.has('a'), 'a type edit cannot be mapped by coverage');
    const rs = select(null, () => W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8') + '\nfunc Broken( {\n'));
    restore();
    assert.ok(rs.diff.pkgLevel.has('a') && rs.diff.uncertain.length, 'a syntax error is unparseable, never a smaller file');
    W('a/plat.go', 'package a\n\nfunc plat() int { return 1 }\n');
    git('add', '-A'); git('commit', '-qm', 'plat');
    const rn = select(null, () => { git('mv', 'a/plat.go', 'a/plat_windows.go'); });
    assert.ok(rn.diff.pkgLevel.has('a'), 'renaming to _windows.go changes which builds see the file');
    git('reset', '-q', '--hard', baseRev); git('clean', '-fdq');
    W('a/emb.go', 'package a\n\nimport _ "embed"\n\n//go:embed one.txt\nvar one string\n\nvar two string\n');
    git('add', '-A'); git('commit', '-qm', 'embed');
    const re = select(null, () => W('a/emb.go', 'package a\n\nimport _ "embed"\n\nvar one string\n\n//go:embed one.txt\nvar two string\n'));
    assert.ok(re.diff.pkgLevel.has('a'), 'moving go:embed to another var changes what is embedded where');
    git('reset', '-q', '--hard', baseRev); git('clean', '-fdq');
  });

  ok('review: an implicit const repetition follows the const it repeats', () => {
    W('a/k.go', 'package a\n\nconst (\n\tA string = "x"\n\tB\n)\n');
    git('add', '-A'); git('commit', '-qm', 'k');
    const r = select(null, () => W('a/k.go', 'package a\n\nconst (\n\tA string = "y"\n\tB\n)\n'));
    assert.deepEqual(r.diff.seeds.map((x) => x.key).sort(), ['A', 'B']);
    git('reset', '-q', '--hard', baseRev); git('clean', '-fdq');
  });

  ok('review: a renamed package clause refreshes the alias names of unchanged importers', () => {
    index(); // fills the cache with names from the fixture
    const before = indexTree({ cwd: fx, dir: home }).files.find((f) => f.path === 'b/b.go');
    assert.equal(before.imports.a, 'fx/a');
    W('a/a.go', fs.readFileSync(path.join(fx, 'a/a.go'), 'utf8').replace('package a', 'package aa'));
    W('a/a_test.go', fs.readFileSync(path.join(fx, 'a/a_test.go'), 'utf8').replace('package a', 'package aa'));
    W('b/b.go', fs.readFileSync(path.join(fx, 'b/b.go'), 'utf8').replace('import "fx/a"', 'import "fx/a"\n\nvar _ = aa.Greet').replace('a.Greet("b")', 'aa.Greet("b")'));
    const after = indexTree({ cwd: fx, dir: home }).files.find((f) => f.path === 'b/b.go');
    assert.equal(after.imports.aa, 'fx/a', 'the importer resolves the new package name');
    restore();
    indexTree({ cwd: fx, dir: home });
  });

  ok('review: route evidence needs the verb (a GET does not test a DELETE); verb-aware urls', () => {
    const v = urlVerbs("await request.post('/api/x'); await fetch('/api/y', { method: 'DELETE' }); get('/api/z'); const u = `/api/w`;");
    assert.deepEqual([...v.get('/api/x')], ['POST']);
    assert.deepEqual([...v.get('/api/y')], ['DELETE']);
    assert.equal(v.get('/api/w').size, 0);
    assert.equal(verbOk('GET', v.get('/api/w')), true);
    assert.equal(verbOk('DELETE', v.get('/api/w')), false);
    assert.equal(verbOk('POST', v.get('/api/x')), true);
    assert.equal(verbOk('DELETE', v.get('/api/x')), false);
  });

  ok('an unrelated added function is a plain seed; a predeclared name is structural', () => {
    const r1 = select(null, () => W('b/b.go', fs.readFileSync(path.join(fx, 'b/b.go'), 'utf8') + '\nfunc Brand() int { return 9 }\n'));
    restore();
    assert.equal(r1.diff.pkgLevel.size, 0);
    assert.deepEqual(r1.diff.seeds.map((s) => s.key), ['Brand']);
    const r2 = select(null, () => W('b/b.go', fs.readFileSync(path.join(fx, 'b/b.go'), 'utf8') + '\nfunc len() int { return 9 }\n'));
    restore();
    assert.ok(r2.diff.pkgLevel.has('b'));
  });

  ok('a shadowed import alias is recorded both as a package and as a method reference', () => {
    W('b/shadow.go', 'package b\n\nimport "fx/a"\n\nfunc Shadow() int { a := a.Box{V: 1}; return a.Get() }\n');
    const f = index().find((x) => x.path === 'b/shadow.go');
    const d = f.decls.find((x) => x.key === 'Shadow');
    assert.ok(d.q.includes('fx/a.Box'));
    assert.ok(d.s.includes('Get'));
    restore();
  });

  ok('indexAt reads a file as it was at a revision', () => {
    const rec = indexAt(baseRev, ['a/a.go'], { cwd: fx, dir: home });
    assert.equal(rec.length, 1);
    assert.ok(rec[0].decls.some((d) => d.key === 'Greet'));
  });

  ok('route helpers match concrete and templated urls', () => {
    assert.ok(routeRegex('GET /api/things/{id}').test('/api/things/42'));
    assert.ok(!routeRegex('GET /api/things/{id}').test('/api/things'));
    assert.deepEqual([...urlLiterals("fetch(`/api/things/${id}?x=1`); '/api/other'")].sort(), ['/api/other', '/api/things/x']);
  });

  const inputs = (over = {}) => ({
    root: fx, index: index(), modulePath: MOD,
    risk: { rules: [{ id: 'k', tag: 'security', policy: 'critical', dirs: ['a'] }], cryptoImportsMakeSensitive: [] },
    entry: { routes: { 'GET /api/things': { ui: 'Home > Things' }, 'GET /api/things/{id}': { ui: 'Home > Things > One' }, 'GET /api/other': {}, 'GET /api/ghost': {} }, mcpTools: { demo_tool: { cli: 'demo' } }, cliCommands: {}, collectors: {} },
    map: { e2e: { specs: { 'things.spec.ts': ['things'] } }, uiaudit: { areas: { things: ['s1', 's2'] } }, reads: [] },
    specs: { 'things.spec.ts': "test('a', async () => { await get('/api/things/7') })\ntest('b', async () => {})" },
    webSources: { 'web/src/List.svelte': "fetch('/api/things')" },
    ...over,
  });

  ok('matrix: code, dependencies, features, journeys, risks and tests are linked', () => {
    const m = buildMatrix(inputs());
    const a = m.packages.find((p) => p.dir === 'a');
    assert.deepEqual(a.rdeps, ['b']);
    assert.equal(a.risks[0].policy, 'critical');
    assert.deepEqual(a.tests, ['TestGreet', 'TestUnused']);
    const route = m.features.find((f) => f.key === 'GET /api/things/{id}');
    assert.equal(route.registered, true);
    assert.deepEqual(route.dirs, ['c']);
    assert.ok(route.handlers.includes('c:show'));
    assert.deepEqual(route.journeys, ['things.spec.ts']);
    assert.deepEqual(m.web[0].routes, ['GET /api/things']);
    const other = m.features.find((f) => f.key === 'GET /api/other');
    assert.equal(other.registered, true);
    assert.deepEqual(other.goTests, ['c:TestOtherRoute']);
    const j = m.journeys.find((x) => x.id === 'things.spec.ts');
    assert.equal(j.tests, 2);
    const why = explain(m, ['c/c.go', 'web/src/List.svelte']);
    assert.deepEqual(why[0].features.sort(), ['GET /api/other', 'GET /api/things', 'GET /api/things/{id}']);
    assert.deepEqual(why[1].webRoutes, ['GET /api/things']);
  });

  ok('matrix: output is byte-stable', () => {
    const strip = ({ _graph, ...r }) => JSON.stringify(r);
    assert.equal(strip(buildMatrix(inputs())), strip(buildMatrix(inputs())));
  });

  ok('check: wrong mappings and missing coverage are reported, healthy data is quiet', () => {
    const m = buildMatrix(inputs());
    const res = checkMatrix(m, { map: inputs().map, risk: inputs().risk, root: fx });
    assert.deepEqual(res.hard, []);
    assert.ok(res.gaps.includes('route-unregistered:GET /api/ghost'));
    assert.ok(res.gaps.includes('route-untested:GET /api/things'), res.gaps.join()); // only the web calls it
    assert.ok(!res.gaps.includes('route-untested:GET /api/other'));
    const badRisk = { rules: [{ id: 'gone', tag: 'security', policy: 'critical', dirs: ['nope'] }], cryptoImportsMakeSensitive: [] };
    const bad = checkMatrix(buildMatrix(inputs({ risk: badRisk })), { map: inputs().map, risk: badRisk, root: fx });
    assert.ok(bad.hard.some((h) => /not a package|none of its dirs/.test(h)));
    const badMap = { ...inputs().map, e2e: { specs: { 'missing.spec.ts': ['x'] } } };
    const bm = checkMatrix(buildMatrix(inputs({ map: badMap })), { map: badMap, risk: inputs().risk, root: fx });
    assert.ok(bm.hard.some((h) => /missing\.spec\.ts/.test(h)));
  });

  ok('check: a security-critical package without tests fails hard', () => {
    W('d/d.go', 'package d\n\nfunc F() {}\n');
    const risk = { rules: [{ id: 'k', tag: 'security', policy: 'critical', dirs: ['d'] }], cryptoImportsMakeSensitive: [] };
    const i = inputs({ risk, index: index() });
    const res = checkMatrix(buildMatrix(i), { map: i.map, risk, root: fx });
    assert.ok(res.hard.some((h) => /d is security-critical and has no tests/.test(h)), res.hard.join());
  });

  console.log(`${n} checks passed`);
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
