// Decides whether the web job of the fast gate (.github/workflows/fast-gate.yml) must run for one pull request into develop.
//   node tools/ci/web-scope.mjs [--base HEAD^1] [--head HEAD]     (from the repo root, after `actions/checkout` fetch-depth 2)
// Prints `web=true|false` (also appended to $GITHUB_OUTPUT when set). fast-scope.mjs uses the same rule (touchesWeb).
// The rule: web/ itself, plus every repo file outside web/ that a web test or web build script reads. The list below is checked
// against the tests by test-web-scope.mjs, which scans web/tests and web/scripts and fails when a test reads a path not matched here.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';

// Paths outside web/ that web/tests/*.cjs or web/scripts read. When a web test starts reading another file, add it here
// (test-web-scope.mjs fails until you do). Keep the entries as narrow as the test's read: a wider entry only costs CI time.
export const WEB_READS = [
  /^internal\/bbsql\/testdata\/this-pc-table\.json$/, // blackbox.status.thispc (the page rule and the server rule agree)
  /^docs\/user\//,                                   // help pages (helpLinks, helpMarkdown, sweep.f2, p2.cases); also read by the web build (BL-031)
  /^\.gitattributes$/,                               // checkDist.test.cjs
  /^cmd\/unravis-(setup|lite|releases)\/ui\//,       // generated builds (check-dist) and the releases dashboard sources (ui-sweep-f4)
  /^internal\/(server|blackbox|calltrace)\//,        // routes.go (guidedKept), blackbox charts, calltrace types
  /^internal\/audit\/(models|thresholds)\.go$/,      // guided.ui (MaxPageSize), thresholds
  /^internal\/casestore\/plan\.go$/,                 // guided.ui (MaxSavedViews, MaxChecklistItems)
  /^internal\/collect\/(collect\.go|testdata\/wording\.golden\.json)$/, // collect.test
  /^internal\/hosts\/testdata\/name-match\.json$/,  // hostMinionAlias.test.cjs
  /^internal\/importer\/reasons\.go$/,               // import.test
  /^internal\/importer\/bbsource\//,                // blackbox.lanes.test.cjs: the lane counter names and event kinds equal what the importer writes
  /^internal\/importer\/redis\/commands\.go$/,       // blackbox.lanes tests: the Redis figure names and units
  /^internal\/bbredis\/parse\.go$/,                  // blackbox.lanes.test.cjs: the Redis figure names
  /^docs\/blackbox\/collection-expectations\.json$/, // blackbox.doctor.collections.test.cjs: the class each collection is doctored under
  /^internal\/tracingview\/testdata\/suspects-golden\.json$/, // timelineE.suspectsParity.test.cjs: the Go and TypeScript suspect rules must give the same verdicts
  /^internal\/bbmongo\/parse\.go$/,                  // blackbox.series.labels.test.cjs: the Mongo figure names
  /^internal\/importer\/sqlserver\/(xe|errorlog)\.go$/, // blackbox.lanes.test.cjs: the SQL event kinds
  /^internal\/resource\/metrics\.go$/,           // resource.mount.test.cjs: the importer list equals the catalogue's sources (BL-495j)
  /^tools\/e2e\//,                                   // guidedKept (archive)
  /^desktop\/src-tauri\/tauri\.conf\.json$/,          // cspGate.test.cjs: the policy the UI must run under (BL-323)
  /^internal\/codemode\/bindings\/testdata\//,       // tools/codemode/check-dts.mjs compiles the committed unravis.d.ts and its sample scripts with the pinned TypeScript (BL-364)
  /^tools\/codemode\//,                                // check-dts.mjs itself (BL-364)
  /^tools\/uiaudit\/csp\//,                            // cspGate.test.cjs: the strict-CSP Playwright harness reads that policy
  /^internal\/blackboxwords\/testdata\/happened_golden\.json$/, // blackbox.happened.words.test.cjs: the screen's words equal the Go package's (BL-1067)
  /^docs\/prototypes\/mongo-version-offer\//,          // mongo.version.offer.test.cjs: the offer's words are the approved prototype's (BL-AUD-061)
  /^internal\/correlate\//,                            // bl1178.find.the.cause.test.cjs (BL-1178)
  /^docs\/blackbox\/collection-matrix\.json$/,          // bl1178.find.the.cause.test.cjs (BL-1178)
];

/** True when this repo-relative path (any separator) can change the result of a web check. */
export function touchesWeb(file) {
  const f = file.replace(/\\/g, '/');
  return f.startsWith('web/') || WEB_READS.some((re) => re.test(f));
}

function main() {
  const a = process.argv.slice(2);
  const opt = (n, d) => { const i = a.indexOf(n); return i < 0 ? d : a[i + 1]; };
  const base = opt('--base', 'HEAD^1'), head = opt('--head', 'HEAD');
  const files = execFileSync('git', ['diff', '--no-renames', '--name-only', base, head], { windowsHide: true, encoding: 'utf8', maxBuffer: 64 << 20 })
    .split('\n').map((s) => s.trim()).filter(Boolean);
  // An empty diff is a doubt: run it.
  const web = files.length === 0 || files.some(touchesWeb);
  console.log(`web=${web}`);
  if (process.env.GITHUB_OUTPUT) fs.appendFileSync(process.env.GITHUB_OUTPUT, `web=${web}\n`);
  if (!web) console.log('No web files changed: skipping the web checks.');
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
