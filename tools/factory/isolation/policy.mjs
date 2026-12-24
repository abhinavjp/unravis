// What the unattended worker may change (BL-1238). Everything not named here is refused, so a new folder or file kind starts closed.
// Two security reviews on 24 Dec 2026 shaped it. The first failed a list of refused folders: it let through the web app, the desktop shell,
// the installer, go.mod and a brand new package. The second failed a wider list of allowed ones: unravis.exe runs as SYSTEM on servers and
// Lite is often started as administrator, and both load the packages that were on it.
//
// Merging a factory pull request means its code runs as the owner, in the app and in the tests. Two rules make that less risky: the folders
// below reach only the desktop app, and goProblem() keeps their code to a short list of imports. goProblem() is a filter, not a sandbox:
// Go code with a data race can break memory safety without any of the refused imports (third review, N1), and a package variable can still
// run code when the app starts, as the regular expressions there already do. The review of the exact commit before the merge is the boundary.

/**
 * Exact folders under internal/, not the ones below them. Each reads one kind of log or export. Of the programs in cmd/, only the desktop
 * app links them, never unravis, Lite, or one that installs, updates, builds, tests or releases Unravis
 * (internal/cicli/factory_packages_test.go checks that).
 */
export const ALLOWED_PACKAGES = ['importer/accesslog', 'importer/appinsights', 'importer/applog', 'importer/dotnetcounters', 'importer/linuxperf',
  'importer/log4net', 'importer/mel', 'importer/nlog', 'importer/redis', 'importer/schedule', 'importer/serilog', 'importer/winevents'];

const GO_FILE = /^internal\/((?:[a-z0-9_]+\/)*[a-z0-9_]+)\/[a-z0-9_]+\.go$/u; // exact case: Windows would open Internal/X as the same file
const FRAGMENT = /^docs\/whatsnew\/fragments\/[a-z0-9-]+\.json$/u;

/**
 * Pure. The first path the worker may not change, or null. `packages`: every folder that holds a .go file at the base commit
 * ("internal/importer/nlog"), so a package that is not on develop yet is refused.
 */
export function outsidePolicy(files, packages) {
  return files.find((file) => {
    if (FRAGMENT.test(file)) return false;
    const folder = GO_FILE.exec(file)?.[1];
    return !folder || !ALLOWED_PACKAGES.includes(folder) || !packages.has(`internal/${folder}`);
  }) ?? null;
}

/** The Go package folders in `git ls-tree -r --name-only -z <base> -- internal`. */
export const packagesIn = (listing) => new Set(listing.split('\0').filter((f) => f.endsWith('.go')).map((f) => f.slice(0, f.lastIndexOf('/'))));

const MODULE = 'api-audit-explorer/internal/';
const IMPORTS = new Set(['bufio', 'bytes', 'context', 'encoding/csv', 'encoding/json', 'encoding/xml', 'errors', 'fmt', 'io', 'math', 'regexp', 'sort',
  'strconv', 'strings', 'sync', 'time', 'unicode', 'unicode/utf16', 'unicode/utf8', 'golang.org/x/text/encoding/unicode', 'golang.org/x/text/transform',
  ...['clock', 'evidence', 'importer', 'importer/applog', 'importer/iis', 'importer/textio', 'importer/wincsv'].map((p) => MODULE + p)]);
// No os, reflect or net/http: a test runs as the owner after the merge. Tests that use them stay as they are; the worker adds its own file.
const TEST_IMPORTS = new Set(['testing', ...['importer/importertest', 'importer/mongodlog', 'racedetect'].map((p) => MODULE + p)]);

/**
 * Pure. Why the worker may not leave this Go file as it is, or null. Reads the file's head as strictly as the compiler does, so an import
 * cannot hide: after the first declaration Go accepts no more imports, and before it only the plain forms below pass. The whole file is
 * checked, not only what changed.
 */
export function goProblem(file, text) {
  const allowed = (name) => IMPORTS.has(name) || (file.endsWith('_test.go') && TEST_IMPORTS.has(name));
  const one = (line) => /^\s*"([^"\\]+)"\s*(?:\/\/.*)?$/u.exec(line)?.[1];
  let packaged = false, block = false, declared = false;
  for (const line of text.split('\n').map((l) => l.replace(/\r$/u, ''))) {
    if (/^\s*(?:\/\/.*)?$/u.test(line)) continue;
    if (!packaged) { if (!/^package [a-z0-9_]+$/u.test(line)) return 'its head is not plain Go'; packaged = true; continue; }
    if (block && /^\)\s*(?:\/\/.*)?$/u.test(line)) { block = false; continue; }
    if (!block && line === 'import (') { block = true; continue; }
    if (!block && /^(?:func|type|var|const)\b/u.test(line)) { declared = true; break; }
    const name = one(block ? line : line.replace(/^import (?=")/u, ''));
    if (!name || (!block && !line.startsWith('import '))) return 'its head is not plain Go';
    if (!allowed(name)) return `it imports ${name}`;
  }
  if (!packaged || block) return 'its head is not plain Go';
  // Also //go:build: a tag that is never true takes a file out of the build, which is a deletion nobody sees.
  if (/\/\/go:|^\s*\/\/\s*\+build\b/mu.test(text)) return 'it has a compiler directive';
  if (/\p{Cf}/u.test(text)) return 'it has invisible characters, which can show a reviewer something else than what runs';
  if (/(?:^|[;{}:]|\*\/)\s*go\b(?!:)|\bAfterFunc\b|\.Go\b|\.\s+Go\s*\(|\bRunParallel\b/mu.test(text)) return 'it starts work on the side (a go statement or the like)';
  if (declared && /\bfunc(?:\s|\/\*[\s\S]*?\*\/|\/\/[^\n]*\n)*init\b/u.test(text)) return 'it has an init function, which runs as soon as the app starts';
  return null;
}

/** A backlog row the worker could finish: it names an allowed folder, and nothing else that holds code. Either slash counts. */
export function inScope(text = '') {
  const plain = text.replaceAll('\\', '/').replace(/\/[a-z0-9_]+\.go\b/giu, '/'); // a file counts as its folder
  const named = [...plain.matchAll(/\binternal\/([a-z0-9_]+(?:\/[a-z0-9_]+)*)/giu)].map((m) => m[1]);
  return named.length > 0 && named.every((name) => ALLOWED_PACKAGES.includes(name))
    && !/(?:^|[^a-z0-9_])(?:(?:cmd|web|desktop|tools|sql|build|scripts|src-tauri|\.github|\.forge)\/|workflows?\b|installers?\b|signing\b|go\.(?:mod|sum)\b)/iu.test(plain);
}

export const POLICY_TEXT = `You may change only .go files directly in these existing folders: ${ALLOWED_PACKAGES.map((p) => `internal/${p}`).join(', ')}; `
  + 'and docs/whatsnew/fragments/<name>.json. The factory refuses the whole branch if any commit touches anything else, a new package included, if a file is deleted, '
  + `or if a Go file you changed has an init function, a //go: or +build line, a go statement, invisible characters, a renamed import, or an import outside this list: ${[...IMPORTS].join(', ')}; and in tests also ${[...TEST_IMPORTS].join(', ')}. `
  + 'A test file that already imports something else (os, for example) must stay as it is: put your tests in a new file.';
