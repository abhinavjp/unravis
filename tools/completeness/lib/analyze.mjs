import { activeAllowances, BACKLOG, groupsOf, linesOf, mentions, NOTES, parseBacklog, proofGaps, validPath } from './backlog.mjs';
import { mentionsCapability, missingEntries, namesCapability, registrations } from './capabilities.mjs';
import { specEvidence, wrongPlatform } from './specs.mjs';

export const compare = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
export const emptyAnalysis = { findings: [], questions: [], items: [] };

export function changedLine(changed, file, from, to = from) {
  const ranges = changed.get(file);
  return ranges === null || (ranges?.some(([first, last]) => from <= last && first <= to) ?? false);
}

export function itemContext({ read, changed, mode, files = [] }) {
  const items = parseBacklog(read(BACKLOG) ?? '');
  const scope = (item) => mode === 'release' || changedLine(changed, BACKLOG, item.number);
  // A Go item can be proved by another test file of the same package, so a change to any of them is a change to its proof.
  const folder = (file) => file.slice(0, file.lastIndexOf('/') + 1);
  const goFolders = new Set([...changed.keys()].filter((file) => file.endsWith('_test.go')).map(folder));
  const touches = (test) => changed.has(test) || (test?.endsWith('_test.go') && goFolders.has(folder(test)));
  const specScope = (item) => !item.nonShipped && (scope(item) || touches(item.fields.Test));
  const specs = new Map(items.filter((item) => !item.nonShipped && (item.ticked || item.fields.Test))
    .map((item) => {
      const plan = specEvidence(item, read, files);
      // Said on the pull request: until 23 Dec such an item stopped the release slot, five times for SWP-1213-5 (BL-1312).
      const problem = plan.problem ?? wrongPlatform(plan, read);
      return [item.id, problem ? { ...plan, problem } : plan];
    }));
  return { items, scope, specScope, specs };
}

function featureOf(item) {
  return item.fields.Group || item.id;
}

function entryFeature(entry, items) {
  const item = items.find((candidate) => namesCapability(candidate.body, entry));
  if (item) return featureOf(item);
  if (entry.kind === 'route') return 'API ' + entry.name.split('/')[2];
  if (entry.kind === 'MCP tool') return 'MCP ' + entry.name.split('_')[0];
  if (entry.kind === 'CLI verb') return 'CLI ' + entry.name.split(' ')[0];
  if (entry.kind === 'collector') return 'Blackbox collectors';
  return 'Code mode';
}

function notesText(data) {
  return [data.headline, ...(data.highlights ?? []).map((h) => h.text), ...(data.changes ?? [])]
    .filter((text) => typeof text === 'string').join('\n');
}

function touchesEntry(changed, entry) {
  const { file, line, endLine, extra, kindLines, methodLine } = entry;
  return changedLine(changed, file, line, endLine)
    || (methodLine !== undefined && changedLine(changed, file, methodLine))
    || (extra && changedLine(changed, extra.file, extra.line))
    || (kindLines && changedLine(changed, file, ...kindLines));
}

function evidence({ items, specs, read, factory, added, prBody }) {
  const itemProof = new Map();
  const backendOnly = new Map();
  const bodyLines = linesOf(prBody);
  for (const item of items) {
    if (item.nonShipped) continue; // guard, docs and prototype items are not shipped product: no Path or Test needed
    const missing = proofGaps(item, (file) => read(file) !== undefined);
    if (specs.get(item.id)?.problem && !missing.includes('named test')) missing.push('named test evidence for ' + item.id);
    if (missing.length) itemProof.set(item.id, 'Missing ' + missing.join(', ') + '.');
    if (item.backend) {
      backendOnly.set(item.id, 'Backend-only item is ticked.');
    } else if (!item.fields.Path && added.some((entry) => namesCapability(item.body, entry)
      || bodyLines.some((line) => mentions(line, item.id) && namesCapability(line, entry)))) {
      backendOnly.set(item.id, 'Item names a registration and has no Path.');
    }
  }
  for (const { rule, subject, message } of factory.reachIssues) {
    const known = rule === 'R1' ? itemProof : backendOnly;
    if (!known.has(subject)) known.set(subject, message);
  }
  return { itemProof, backendOnly };
}

function finding(rule, subject, feature, question, close, factory, note) {
  return { id: rule + ':' + subject, rule, subject, feature, question, close, factory, note };
}

function scopedIssues(issues, items, scope) {
  const byId = new Map(items.map((item) => [item.id, item]));
  return [...issues].flatMap(([subject, note]) => {
    const item = byId.get(subject);
    if (item && (!item.ticked || !scope(item))) return [];
    return [{ subject, note, feature: item ? featureOf(item) : subject }];
  });
}

function tickedProofRule(items, scope, itemProof, source) {
  return scopedIssues(itemProof, items, scope).map(({ subject, feature, note }) =>
    finding('R1', subject, feature,
      subject + ' is ticked. Where is the button? What are the clicks from home? Which test starts at home and reaches it?',
      'Add the Path, a named test that contains the item ID, and a verified tag, or untick the item.', source, note));
}

function backendRule(items, scope, backendOnly, source) {
  return scopedIssues(backendOnly, items, scope).map(({ subject, feature, note }) =>
    finding('R2', subject, feature,
      subject + ' is ticked. What user-facing entry point makes this more than backend-only work?',
      'Untick the item or ship and document the user-facing path for the feature.', source, note));
}

function entryRule(added, items, { read, files, factory }) {
  const gaps = added.length ? missingEntries(added, factory.entrypoints, read, files) : [];
  return gaps.map((entry) =>
    finding('R3', entry.subject, entryFeature(entry, items),
      'Where is the button? ' + entry.subject + ' has no caller in the web app, CLI or MCP.',
      'Add a caller or factory entry, or document the intentional API-only use within two lines of the registration.',
      factory.sources.entrypoints, 'Registered in ' + entry.file + '.'));
}

function namedTestRule(items, specScope, specs, verdicts, source) {
  return items.filter(specScope).flatMap((item) => {
    const verdict = verdicts.get(item.id);
    const problem = specs.get(item.id)?.problem
      ?? (verdict && verdict !== 'passed' ? item.fields.Test + ' ' + verdict : undefined);
    return problem ? [finding('R4', item.id, featureOf(item), 'Which passing test proves ' + item.id + '?',
      'Name an existing spec that contains the item ID and make its targeted run pass.', source, problem)] : [];
  });
}

function notesRule({ items, entries, itemProof, backendOnly, read, fragments, mode, factory, today }) {
  const groups = groupsOf(items);
  const allowances = activeAllowances(factory.allow, today);
  const findings = [];

  function groupIncomplete(group) {
    return !allowances.has(group) && groups.get(group).some((item) =>
      !item.fields.Merged && (backendOnly.has(item.id) || !validPath(item.fields.Path)
        || !/^off-by-default\s+\S/.test(item.fields.Flag ?? '')));
  }

  function noteGap(file, itemOrGroup, feature, reason) {
    findings.push(finding('R5', file + '#' + itemOrGroup, feature,
      'What completed user-facing feature supports ' + itemOrGroup + ' in ' + file + '?',
      'Remove the reference or document the verified user-facing feature and complete its group.',
      factory.sources.reach + ' | ' + factory.sources.allowances, reason));
  }

  function linkedItems(text) {
    const namedEntries = entries.filter((entry) =>
      (entry.kind === 'route' || entry.kind === 'MCP tool') && mentionsCapability(text, entry));
    return items.filter((item) => {
      if (mentions(text, item.id) || namedEntries.some((entry) => mentionsCapability(item.body, entry))) return true;
      const routes = [...item.body.matchAll(/\/api\/[\w/{},.-]*[\w/}]/g)].map((match) => match[0]);
      // "MCP: no, <reason>" and "MCP: later: BL-9" are parity answers (the PR template words), not tool names.
      const tools = [...item.body.matchAll(/\bMCP:\s*([\w-]+)/g)].map((match) => match[1]).filter((name) => name !== 'no' && name !== 'later');
      return routes.some((name) => mentionsCapability(text, { name, kind: 'route' }))
        || tools.some((name) => mentions(text, name));
    });
  }

  for (const file of fragments) {
    const text = notesText(JSON.parse(read(file)));
    const related = linkedItems(text);
    const namedGroups = new Set([...groups.keys()].filter((group) => mentions(text, group)));
    for (const item of related) {
      if (backendOnly.has(item.id) || itemProof.has(item.id)) {
        noteGap(file, item.id, featureOf(item), backendOnly.has(item.id) ? 'Backend-only item.' : 'Missing R1 proof.');
      }
      if (item.fields.Group) namedGroups.add(item.fields.Group);
    }
    for (const group of namedGroups) {
      if (groupIncomplete(group)) noteGap(file, group, group, 'Feature group has unmerged work.');
      if (!groups.get(group).some((item) => !backendOnly.has(item.id) && !itemProof.has(item.id))) {
        noteGap(file, group, group, 'Feature group has no item with user-facing proof.');
      }
    }
  }

  if (mode === 'release') {
    const notes = read(NOTES);
    const newest = notes === undefined ? undefined : JSON.parse(notes).releases?.[0];
    if (newest) {
      for (const item of linkedItems(notesText(newest))) {
        if (backendOnly.has(item.id)) noteGap(NOTES, item.id, featureOf(item), 'Newest release entry mentions a backend-only item.');
      }
    }
  }
  return findings;
}

function releaseGroupRule(factory) {
  return factory.groupIssues.map(({ subject, message }) =>
    finding('R6', subject, subject, 'What will complete the ' + subject + ' feature group before release?',
      'Merge the remaining items or add a current partial-group allowance.', factory.sources.group, message));
}

function mergeFindings(findings, baseline) {
  const grouped = new Map();
  for (const { note, ...entry } of findings) {
    if (!grouped.has(entry.id)) grouped.set(entry.id, { ...entry, notes: new Set() });
    grouped.get(entry.id).notes.add(note);
  }
  return [...grouped.values()].sort((a, b) => compare(a.id, b.id)).map(({ notes, ...entry }) => ({
    ...entry, baselined: Object.hasOwn(baseline, entry.id), note: [...notes].sort(compare).join(' '),
  }));
}

/** Evaluate one snapshot and its optional diff. All reads and rule/runner results are supplied by the caller. */
export function analyze(input) {
  const { read, files, changed, mode, factory, baseline = {}, verdicts = new Map(), prBody = '' } = input;
  const { items, scope, specScope, specs } = itemContext(input);
  const entries = registrations(read, files);
  const oldEntries = mode === 'release' ? [] : registrations(input.previousRead, input.previousFiles);
  const known = new Set(oldEntries.map((entry) => entry.subject));
  const added = mode === 'release' ? entries : entries.filter((entry) =>
    !known.has(entry.subject) && touchesEntry(changed, entry));
  const { itemProof, backendOnly } = evidence({ items, specs, read, factory, added, prBody });
  const findings = mergeFindings([
    ...tickedProofRule(items, scope, itemProof, factory.sources.reach),
    ...backendRule(items, scope, backendOnly, factory.sources.reach),
    ...entryRule(added, items, input),
    ...namedTestRule(items, specScope, specs, verdicts, factory.sources.reach),
    ...notesRule({ ...input, items, entries, itemProof, backendOnly }),
    ...(mode === 'release' ? releaseGroupRule(factory) : []),
  ], baseline);
  return { findings, questions: findings.filter((finding) => !finding.baselined), items };
}
