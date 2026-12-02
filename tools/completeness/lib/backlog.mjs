const ITEM = /^\s*[-*] \[([ xX~])\]\s+(?:\*\*)?([A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-\d+[a-z]?(?:-[0-9A-Za-z]+)*)(?:\*\*)?(?=\s|[:.)]|$)\s*(.*)$/;
const FIELDS = /(?:^|[;\s])(Group|Path|Test|Flag|Merged):\s*([^;]*)/g;

export const BACKLOG = 'docs/BACKLOG.md';
export const NOTES = 'web/public/releases/notes.json';
export const FRAGMENTS = 'docs/whatsnew/fragments/';
export const escapeRegExp = (value) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
export const linesOf = (text) => text.split(/\r?\n/);

export function mentions(text, value, alphabet = 'A-Za-z0-9_-') {
  return Boolean(value && text.includes(value)
    && new RegExp('(?<![' + alphabet + '])' + escapeRegExp(value) + '(?![' + alphabet + '])').test(text));
}

export function parseBacklog(text) {
  let section = 'Unsectioned';
  let fence = '';
  const items = [];
  for (const [index, line] of linesOf(text).entries()) {
    const delimiter = /^\s*(`{3,}|~{3,})/.exec(line)?.[1];
    if (delimiter) {
      if (!fence) fence = delimiter;
      else if (delimiter[0] === fence[0] && delimiter.length >= fence.length) fence = '';
      continue;
    }
    if (fence) continue;
    const heading = /^##\s+(.+?)\s*$/.exec(line);
    if (heading) section = heading[1];
    const item = ITEM.exec(line);
    if (!item) continue;
    const [, mark, id, body] = item;
    const fields = Object.fromEntries([...body.matchAll(FIELDS)].map((match) => [match[1], match[2].trim()]));
    items.push({
      id, body, line, number: index + 1, section, fields,
      ticked: mark.toLowerCase() === 'x',
      backend: /\bbackend only\b/i.test(/^\[([^\]]*)\]/.exec(body)?.[1] ?? ''),
      // The tags the factory reach check treats as not shipped product (tools/ci/check-backlog-reach.mjs): no Path needed.
      nonShipped: (/^\[([^\]]*)\]/.exec(body)?.[1] ?? '').split(',').map((tag) => tag.split(':')[0].trim().toLowerCase())
        .some((tag) => ['prototype', 'docs', 'doc', 'guard'].includes(tag)),
      verified: /(?<![\w-])(?:live-verified|demo-only-verified)(?![\w-])/i.test(
        body.replace(/\b(?:not(?:\s+yet)?|never)\s+\**(?:live-verified|demo-only-verified)\b/gi, '')
      ),
    });
  }
  return items;
}

export function validPath(value = '') {
  return /^home\s*>\s*[^>\s][^>]*(?:>\s*[^>\s][^>]*)*$/i.test(value)
    || /^CLI:\s*\S/.test(value);
}

export function specKind(file = '') {
  if (file.includes('\\') || file.split('/').some((part) => !part || part === '..' || part === '.')) return;
  if (/^tools\/e2e\/specs\/[\w.-]+\.spec\.ts$/.test(file)) return 'e2e';
  if (/^(?:[\w.-]+\/)*[\w.-]+_test\.go$/.test(file)) return 'go';
}

export function proofGaps(item, fileExists) {
  const { Path, Test } = item.fields;
  const missing = [];
  if (!Path) missing.push('entry point', 'click path or CLI command');
  else if (!validPath(Path)) missing.push('click path or CLI command');
  if (!specKind(Test) || !fileExists(Test)) missing.push('named test');
  if (!item.verified) missing.push('verified tag');
  return missing;
}

export function groupsOf(items) {
  const groups = new Map();
  for (const item of items) {
    const group = item.fields.Group;
    if (!group) continue;
    if (!groups.has(group)) groups.set(group, []);
    groups.get(group).push(item);
  }
  return groups;
}

export function activeAllowances(text, today) {
  return new Set(linesOf(text).flatMap((line) => {
    const match = /^\s*([a-z0-9][a-z0-9-]*)\s*\|\s*([^|]+)\s*\|\s*(?:expiry\s+)?(\d{4}-\d{2}-\d{2})\s*$/.exec(line);
    return match && match[2].trim() && isCalendarDate(match[3]) && match[3] >= today ? [match[1]] : [];
  }));
}

export function isCalendarDate(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(value + 'T00:00:00Z');
  return Number.isFinite(+date) && date.toISOString().slice(0, 10) === value;
}
