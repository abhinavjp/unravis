import { createHash } from 'node:crypto';
import { action, actionKey } from './actions.mjs';

const hex64 = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value);
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const itemName = (value) => typeof value === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(value);
const prototypePath = (value) => typeof value === 'string' &&
  /^docs\/prototypes\/(?:[A-Za-z0-9_-][A-Za-z0-9._-]*\/)*[A-Za-z0-9_-][A-Za-z0-9._-]*\.html$/u.test(value) &&
  !value.split('/').some((part) => part === '.' || part === '..');

// rev is the dispatch/attestation revision; accept commit as its explicit alias.
function candidate(request) {
  const context = request?.context;
  if (request?.status !== 'Working' || !hex64(request.id) || !context || context.gate !== 'owner-approved' ||
      !itemName(context.item)) return null;
  const commit = context.rev ?? context.commit;
  const file = context.path ?? context.prototypePath;
  if (!sha(commit) || !prototypePath(file) ||
      (context.rev !== undefined && context.rev !== commit) ||
      (context.commit !== undefined && context.commit !== commit) ||
      (context.path !== undefined && context.path !== file) ||
      (context.prototypePath !== undefined && context.prototypePath !== file) ||
      (context.build !== undefined && !hex64(context.build)) ||
      (context.sha256 !== undefined && !hex64(context.sha256))) return null;
  return { requestId: request.id, item: context.item, commit, path: file,
    ...(context.build !== undefined ? { build: context.build } : {}),
    ...(context.sha256 !== undefined ? { sha256: context.sha256 } : {}) };
}

function candidates(requests) {
  const byId = new Map();
  for (const request of Array.isArray(requests) ? requests : []) {
    const value = candidate(request);
    if (!value) continue;
    const previous = byId.get(value.requestId);
    if (previous === undefined) byId.set(value.requestId, value);
    else if (previous && JSON.stringify(previous) !== JSON.stringify(value)) byId.set(value.requestId, null);
  }
  return [...byId.values()].filter(Boolean).sort((a, b) => a.requestId < b.requestId ? -1 : a.requestId > b.requestId ? 1 : 0);
}

// Read once at the observation boundary. The planner itself remains pure.
export function readApprovalBuilds(requests, { root, run }) {
  const builds = [];
  const read = (args) => {
    const result = run('git', args, root);
    return result && !result.error && result.status === 0 && typeof result.stdout === 'string' ? result.stdout : null;
  };
  for (const entry of candidates(requests)) {
    try {
      const commit = read(['rev-parse', '--verify', `${entry.commit}^{commit}`])?.trim();
      if (commit !== entry.commit) continue;
      const object = read(['rev-parse', '--verify', `${entry.commit}:${entry.path}`])?.trim();
      if (!sha(object) || object.length !== entry.commit.length) continue;
      const emptyTree = createHash(object.length === 40 ? 'sha1' : 'sha256').update('tree 0\0').digest('hex');
      const mode = read(['diff', '--raw', '--no-abbrev', '--no-renames', emptyTree, entry.commit, '--', entry.path]);
      if (mode !== `:000000 100644 ${'0'.repeat(object.length)} ${object} A\t${entry.path}\n` &&
          mode !== `:000000 100755 ${'0'.repeat(object.length)} ${object} A\t${entry.path}\n`) continue;
      const contents = read(['show', `${entry.commit}:${entry.path}`]);
      if (contents === null) continue;
      const bytes = Buffer.from(contents, 'utf8');
      // The runner decodes UTF-8. Verify the Git blob identity so a truncated or
      // lossy decode cannot ever be mistaken for the original bytes.
      const gitHash = createHash(object.length === 40 ? 'sha1' : 'sha256')
        .update(`blob ${bytes.length}\0`).update(bytes).digest('hex');
      if (gitHash !== object) continue;
      const build = createHash('sha256').update(bytes).digest('hex');
      if ((entry.build !== undefined && entry.build !== build) ||
          (entry.sha256 !== undefined && entry.sha256 !== build)) continue;
      builds.push({ requestId: entry.requestId, commit: entry.commit, path: entry.path, build });
    } catch { /* Unknown Git data cannot produce an approval. */ }
  }
  return builds;
}

export function approvalActions(requests, builds, since) {
  if (!Array.isArray(builds)) return [];
  const actions = [];
  for (const entry of candidates(requests)) {
    const matches = builds.filter((build) => build?.requestId === entry.requestId);
    if (matches.length !== 1) continue;
    const proof = matches[0];
    if (proof.commit !== entry.commit || proof.path !== entry.path || !hex64(proof.build) ||
        (entry.build !== undefined && entry.build !== proof.build) ||
        (entry.sha256 !== undefined && entry.sha256 !== proof.build)) continue;
    actions.push(action({ key: actionKey('approve-prototype', entry.requestId), kind: 'you', item: entry.item,
      why: 'Review and approve the prototype', since,
      requestTemplate: { kind: 'approve-prototype', requestId: entry.requestId,
        commit: entry.commit, path: entry.path, build: proof.build },
      guard: { owner: true }, evidence: [entry.path] }));
  }
  return actions;
}
