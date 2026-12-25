// Shared backlog item parser for release-scope, scope-status, and reconcile-untagged.
// Keeps one source of truth for item lines, continuation lines, tags, and fields.
import fs from 'node:fs';

export const ITEM_RE = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;
export const NEXT_FIELD = '(?:Merged|Moved|Dropped|Owner-ack|Owner-Delegation|Blocker|Depends|Group|Path|Test|Flag)';

let ciMod = null;
const ciUrl = new URL('../ci/check-backlog-reach.mjs', import.meta.url);
if (fs.existsSync(ciUrl)) {
  ciMod = await import(ciUrl.href);
}

export function tagsOf(body) {
  if (ciMod?.tagsOf) return ciMod.tagsOf(body);
  const tagBlock = String(body ?? '').match(/^\s*\[([^\]]*)\]/)?.[1] ?? '';
  return tagBlock.split(',').map((t) => t.trim().toLowerCase()).filter(Boolean);
}

export function fieldsOf(body) {
  if (ciMod?.fieldsOf) return ciMod.fieldsOf(body);
  const out = {};
  const re = new RegExp(`(?:^|[\\s;(])(${NEXT_FIELD}):[ \\t]+(.*?)(?=;\\s*${NEXT_FIELD}:|$)`, 'g');
  let m;
  while ((m = re.exec(String(body ?? ''))) !== null) {
    const key = m[1].charAt(0).toUpperCase() + m[1].slice(1);
    out[key] = m[2].trim().replace(/[.\s]+$/, '');
  }
  return out;
}

/** Value of a field that may contain ";" (a Moved reason): up to the next known field or the end of the item. */
export function longField(body, name) {
  const re = new RegExp(`(?:^|[\\s;(])${name}:[ \\t]+(.*?)(?=;\\s*${NEXT_FIELD}:|$)`);
  const m = re.exec(String(body ?? ''));
  return m ? m[1].trim().replace(/[.\s]+$/, '') : '';
}

/** All values of a repeatable field (e.g. multiple Moved: entries) in order. */
export function allLongFields(body, name) {
  const re = new RegExp(`(?:^|[\\s;(])${name}:[ \\t]+(.*?)(?=;\\s*${NEXT_FIELD}:|$)`, 'g');
  const out = [];
  let m;
  while ((m = re.exec(String(body ?? ''))) !== null) {
    out.push(m[1].trim().replace(/[.\s]+$/, ''));
  }
  return out;
}

/**
 * The rc an item is promised to: the first "rc.N" token anywhere in its leading [...] tag block, also after a "label:" inside it
 * ("owner thread: ..., rc.97"). Never from the free text after the block ("what holds rc.97" is not a promise). One rule for the release
 * scope gates and the requirements chain (tools/requirements/lib/sources.mjs), so they cannot disagree on what an rc holds.
 */
export function rcOf(body) {
  const block = /^\s*\[([^\]]*)\]/.exec(String(body ?? ''))?.[1] ?? '';
  const m = /(?:^|[\s,(])rc\.(\d+)(?!\d)/i.exec(block);
  return m ? Number(m[1]) : null;
}

/** Parse raw backlog items, folding indented continuation lines and skipping fenced code blocks. */
export function parseRawBacklogItems(text) {
  const raw = [];
  let fenced = false;
  let cur = null;
  String(text ?? '').split(/\r?\n/).forEach((line, i) => {
    if (/^\s*```/.test(line)) { fenced = !fenced; cur = null; return; }
    if (fenced) return;
    const m = ITEM_RE.exec(line);
    if (m) {
      cur = { id: m[3], mark: m[2].toLowerCase(), line: i + 1, body: m[4] };
      raw.push(cur);
      return;
    }
    if (cur && /^\s+\S/.test(line)) cur.body += ' ' + line.trim();
    else cur = null;
  });
  return raw;
}

/** Parse backlog items into normalized scope/lifecycle records. */
export function parseScopeItems(text) {
  return parseRawBacklogItems(text).map((it) => {
    const tags = tagsOf(it.body);
    const f = fieldsOf(it.body);
    const movedList = allLongFields(it.body, 'Moved');
    const dependsRaw = longField(it.body, 'Depends');
    const depends = dependsRaw ? (dependsRaw.match(/\b[A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+\b/g) ?? []) : [];
    const hasLifecycleField = /\b(?:Merged|Dropped|Moved):/i.test(it.body);
    return {
      id: it.id,
      line: it.line,
      mark: it.mark,
      body: it.body,
      ticked: it.mark === 'x' || it.mark === '~',
      merged: it.mark === 'x' || Boolean(f.Merged),
      dropped: it.mark === '~',
      hasLifecycleField,
      rc: rcOf(it.body),
      must: tags.includes('must'),
      ownerAsk: tags.some((t) => t.startsWith('owner ask')),
      moved: movedList[0] ?? '',
      movedList,
      movedCount: movedList.length,
      dropReason: longField(it.body, 'Dropped'),
      ownerAck: longField(it.body, 'Owner-ack'),
      // the id alone: text written after it on the same line is not part of the delegation
      ownerDelegation: longField(it.body, 'Owner-Delegation').split(/\s+/)[0].replace(/[.;,]+$/, ''),
      blocker: /\bBlocker:\s*true\b/i.test(it.body),
      depends,
    };
  });
}
