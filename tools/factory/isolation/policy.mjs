// What the unattended worker may change (BL-1238). Everything not named here is refused, so a new folder or file kind starts closed.
// The security review of 24 Dec 2026 failed the older rule, a list of refused folders: it let through the web app, the desktop shell,
// the installer, the updater, go.mod, build scripts and a brand new package.
//
// Merging a factory pull request means its code runs as the owner. This list only keeps the worker away from code whose failure is
// worse than a wrong reading or chart; the review of the exact commit before the merge is the boundary.

/**
 * Packages that read, rank or describe measurements inside the app. None is linked into a program that runs elevated, as a service, or that
 * installs, updates, builds, tests or releases Unravis (internal/localci/factory_branch_test.go checks that), and none hides secrets,
 * opens a connection, starts a program or deletes data.
 */
export const ALLOWED_PACKAGES = ['bbhistory', 'bbrank', 'bbrows', 'blackboxwords', 'calltrace', 'correlate', 'glossary', 'investigate', 'logread',
  'resource', 'timeline', 'timewin'];

const GO_FILE = /^internal\/((?:[a-z0-9_]+\/)*[a-z0-9_]+)\/[a-z0-9_]+\.go$/u; // exact case: Windows would open Internal/X as the same file
const FRAGMENT = /^docs\/whatsnew\/fragments\/[a-z0-9-]+\.json$/u;

/**
 * Pure. The first path the worker may not change, or null. `packages`: every folder that holds a .go file at the base commit
 * ("internal/timeline"), so a package that is not on develop yet is refused.
 */
export function outsidePolicy(files, packages) {
  return files.find((file) => {
    if (FRAGMENT.test(file)) return false;
    const folder = GO_FILE.exec(file)?.[1];
    return !folder || !ALLOWED_PACKAGES.includes(folder.split('/')[0]) || !packages.has(`internal/${folder}`);
  }) ?? null;
}

/** The Go package folders in `git ls-tree -r --name-only -z <base> -- internal`. */
export const packagesIn = (listing) => new Set(listing.split('\0').filter((f) => f.endsWith('.go')).map((f) => f.slice(0, f.lastIndexOf('/'))));

/** A backlog row the worker could finish: it names an allowed package and no other package or source folder. */
export function inScope(text = '') {
  const named = [...text.matchAll(/\binternal\/([a-z0-9_]+)/gu)].map((m) => m[1]);
  return named.length > 0 && named.every((name) => ALLOWED_PACKAGES.includes(name)) && !/\b(?:cmd|web|desktop|tools|sql|build)\//u.test(text);
}

export const POLICY_TEXT = `You may change only .go files in these existing packages: ${ALLOWED_PACKAGES.map((p) => `internal/${p}`).join(', ')}; `
  + 'and docs/whatsnew/fragments/<name>.json. The factory refuses the whole branch if any commit touches anything else, a new package included.';
