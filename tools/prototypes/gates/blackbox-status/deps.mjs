// Which screens a changed repo file can affect. Soundness first: only files this table places are narrowed, everything not
// recognised is 'all' (a full recapture). 'none' is limited to files that cannot reach the built app or the gate.
const none = { screens: 'none' };
const all = { screens: 'all' };

// Component and library names for one screen family. Library files are matched by name tokens, so `blackboxRedis.ts` is Redis
// but `profiles.ts` is not Files.
const families = [
  { component: 'Redis', tokens: [['redis']], screens: ['redis'] },
  { component: 'Mongo', tokens: [['mongo']], screens: ['mongodb'] },
  { component: 'Sql', tokens: [['sql']], screens: ['sql-server'] },
  { component: 'Recorder', tokens: [['recorder']], screens: ['recorder'] },
  { component: 'DiskSpace', tokens: [['disk']], screens: ['disk-space'] },
  { component: 'Files', tokens: [['files']], screens: ['files'] },
  { component: 'TimeZone', tokens: [['time', 'zone'], ['timezone']], screens: ['time-zone'] },
  { component: 'Gaps', tokens: [['gaps']], screens: ['gaps'] },
  { component: 'List', tokens: [], screens: ['list-row'] },
  { component: 'Overview', tokens: [], screens: ['overview'] },
  { component: 'Case', tokens: [], screens: ['case'] }
];

const words = (name) => name.replace(/\.[^.]*$/, '').replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase().split(/[^a-z0-9]+/).filter(Boolean);
const hasRun = (list, run) => list.some((_, at) => run.every((word, offset) => list[at + offset] === word));

// A card's own change also changes how the overview and the list row summarise it, so those screens are always recaptured with it.
const summaries = ['overview', 'list-row'];
function addScreens(screens, family) {
  for (const screen of family.screens) screens.add(screen);
  if (family.tokens.length) for (const screen of summaries) screens.add(screen);
}

export function classify(file) {
  const path = file.replaceAll('\\', '/').replace(/^\.\//, '');
  const base = path.slice(path.lastIndexOf('/') + 1);
  if (path.startsWith('docs/') || /\.md$/i.test(base) || /_test\.go$/.test(base) || path.startsWith('web/tests/')) return none;
  // Gate code is covered by the gate code hash, so any edit there is a full run; the entry file is in that hash too.
  // Only tools that cannot reach a built screen are 'none'. tools/e2e/support holds the stubs and the launcher the built app runs against, so it is not one of them.
  if (path.startsWith('tools/e2e/support/')) return all;
  if (path.startsWith('tools/')) return /^tools\/(ci|e2e|instant|factory|decisions|whatsnew|salt|completeness|maint|remote|codemode)\//.test(path) || /^tools\/prototypes\/(test-|testdata\/|attest\.mjs$|treehash\.mjs$)/.test(path) ? none : all;
  const screens = new Set();
  const component = /^web\/src\/components\/Blackbox(?:Status)?([A-Za-z]+)/.exec(path);
  if (component) {
    for (const family of families) if (component[1].startsWith(family.component)) addScreens(screens, family);
  } else if (path.startsWith('web/src/lib/') && path.split('/').length === 4) {
    const list = words(base);
    for (const family of families) if (family.tokens.some((run) => hasRun(list, run))) addScreens(screens, family);
  }
  // Anything else, including the rest of web/src, web/dist, internal, cmd, go.mod, package files, css and tokens, is 'all'.
  return screens.size ? { screens: [...screens] } : all;
}
