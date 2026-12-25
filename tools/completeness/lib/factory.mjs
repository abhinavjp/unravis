import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { activeAllowances, BACKLOG, escapeRegExp, groupsOf, mentions, parseBacklog, proofGaps } from './backlog.mjs';

export const REACH = 'tools/ci/check-backlog-reach.mjs';
export const GROUP_CHECK = 'tools/release/check-feature-groups.mjs';
export const ALLOW = 'tools/release/partial-groups.txt';
export const ENTRYPOINTS = 'docs/ui/entrypoints.json';
export const FACTORY_DOCS = ['docs/ui/BACKLOG-ONLY.md', 'docs/ui/BACKEND-ONLY.md'];
const STUB = 'factory: stub, module not landed';

// Local STUBS. Keep the exported factory interfaces at this boundary until the modules land.
export function checkBacklogReach(text, { baselineIds, fileExists }) {
  const errors = [];
  for (const item of parseBacklog(text)) {
    if (!item.ticked || baselineIds.has(item.id)) continue;
    if (item.backend) errors.push({ id: item.id, rule: 'R2', message: 'ticked backend-only item' });
    const missing = proofGaps(item, fileExists);
    if (missing.length) errors.push({ id: item.id, rule: 'R1', message: missing.join(', ') });
  }
  return { ok: !errors.length, errors, notes: [] };
}

export function checkFeatureGroups({ backlog, allow, today, readFile = (file) => readFileSync(file, 'utf8') }) {
  const allowances = activeAllowances(readFile(allow) ?? '', today);
  const errors = [];
  for (const [group, items] of groupsOf(parseBacklog(readFile(backlog) ?? ''))) {
    const mergedItems = items.filter((item) => item.fields.Merged);
    const merged = mergedItems.length;
    // Backend merged but off by default (every merged part carries Flag: off-by-default): nobody can reach it, so the group is not half-shipped.
    const hidden = merged > 0 && mergedItems.every((item) => /^off-by-default\s+\S/.test(item.fields.Flag ?? ''));
    if (merged && merged < items.length && !hidden && !allowances.has(group)) {
      errors.push({ group, message: group + ' is partly merged' });
    }
  }
  return { ok: !errors.length, errors, notes: [] };
}

async function load(repository, path, name, stub) {
  if (!repository.has(path)) return { check: stub, source: STUB, real: false };
  const single = repository.moduleFile?.(path);
  const root = single ? dirname(single) : repository.diskRoot();
  const module = await import(pathToFileURL(single ?? join(root, path)).href);
  if (typeof module[name] !== 'function') throw new Error(path + ' must export ' + name);
  return { check: module[name], source: 'factory: module ' + path, real: true, root, module };
}

function issues(result) {
  if (Array.isArray(result)) return result;
  const errors = result?.errors ?? result?.problems ?? result?.violations ?? result?.findings;
  if (Array.isArray(errors) && (errors.length || result.ok !== false)) return errors;
  if (result?.ok === true) return [];
  throw new Error('Factory check returned an unsupported result without errors');
}

function normalize(errors, subjects, fallbackRule, fallbackSubject, root) {
  const paths = root ? [root, root.replaceAll('\\', '/')].map(escapeRegExp) : [];
  const prefix = paths.length ? new RegExp('(?:' + paths.join('|') + ')[/\\\\]', 'gi') : undefined;
  return errors.map((error) => {
    let message = String(typeof error === 'string' ? error : error?.message ?? error?.problem ?? error?.note ?? error?.reason ?? JSON.stringify(error))
      .replace(/[\r\n]+/g, ' ');
    if (prefix) message = message.replace(prefix, '');
    const supplied = error?.group ?? error?.itemId ?? error?.id ?? error?.subject;
    const subject = subjects.includes(supplied) ? supplied
      : subjects.find((value) => mentions(String(supplied ?? ''), value) || mentions(message, value)) ?? fallbackSubject;
    const backend = fallbackRule === 'R1' && (error?.rule === 'R2' || /backend[- ]only/i.test(message));
    const rule = backend ? 'R2' : fallbackRule;
    return { subject, rule, message };
  });
}

export async function prepareFactory(repository, { items, scope, release, today, fragments }) {
  const backlog = repository.read(BACKLOG) ?? '';
  const allow = repository.read(ALLOW) ?? '';
  const map = repository.read(ENTRYPOINTS);
  const reach = await load(repository, REACH, 'checkBacklogReach', checkBacklogReach);
  const group = release
    ? await load(repository, GROUP_CHECK, 'checkFeatureGroups', checkFeatureGroups)
    : { source: repository.read(GROUP_CHECK) === undefined ? STUB : 'factory: module ' + GROUP_CHECK };
  const baselineIds = new Set(items.filter((item) => !scope(item)).map((item) => item.id));
  const reachIssues = normalize(issues(await reach.check(backlog, {
    baselineIds, fileExists: (file) => repository.has(file),
  })), items.map((item) => item.id), 'R1', 'backlog-reach', reach.root);

  let groupIssues = [];
  if (release) {
    let options = { backlog: BACKLOG, allow: ALLOW, today, whatsnew: fragments, ref: repository.ref, readFile: repository.read };
    if (group.real && typeof group.module.parseAllowances === 'function' && typeof group.module.codeHasFlagFactory === 'function') {
      // The landed module (tools/release/check-feature-groups.mjs) is a pure check over text, with a git-grep flag lookup in the snapshot.
      const { parseAllowances, codeHasFlagFactory } = group.module;
      options = {
        backlogText: backlog, allowances: parseAllowances(allow), today,
        whatsNewText: fragments.map((file) => repository.read(file) ?? '').join('\n'),
        codeHasFlag: codeHasFlagFactory(repository.diskRoot()),
      };
    } else if (group.real) {
      // A module with the earlier path-based contract.
      const root = repository.diskRoot();
      options = {
        backlog: join(root, BACKLOG), allow: join(root, ALLOW),
        whatsnew: fragments.map((file) => join(root, file)), ref: repository.ref, today,
      };
    }
    groupIssues = normalize(issues(await group.check(options)), [...groupsOf(items).keys()], 'R6', 'feature-groups', group.root);
  }

  return {
    reachIssues, groupIssues, allow,
    entrypoints: map === undefined ? undefined : JSON.parse(map),
    sources: {
      reach: reach.source, group: group.source,
      entrypoints: map === undefined ? STUB : 'factory: module ' + ENTRYPOINTS,
      allowances: repository.has(ALLOW) ? 'factory: module ' + ALLOW : STUB,
    },
    docs: FACTORY_DOCS.filter((file) => repository.has(file)),
  };
}
