import { createRunner, observed, unknown } from './lib.mjs';

const validRef = (ref) => typeof ref === 'string' && ref.length > 0 && !ref.startsWith('-');
const branchName = (branch) => typeof branch === 'string' && branch.length > 0 && !branch.startsWith('-')
  && !branch.startsWith('refs/pull/') && !/^[0-9a-f]{40,64}$/iu.test(branch);

export async function readGit({ heads = [], develop = 'origin/develop', runner = createRunner() } = {}) {
  const refs = [{ ref: develop }, ...heads.map((head) => typeof head === 'string' ? { ref: head, branch: head } : head)];
  const snapshots = [];
  const links = [];
  const divergences = [];

  async function snapshotRef(head, collectLinks = false) {
    const snapshot = { ...head, items: {} };
    if (!validRef(head.ref)) {
      snapshot.error = unknown('invalid ref');
      return snapshot;
    }
    const listing = await runner.git(['ls-tree', '-r', '-z', '--name-only', '--end-of-options', head.ref, '--', '.forge']);
    if (listing.unknown) {
      snapshot.error = listing;
      return snapshot;
    }
    const paths = listing.value.split('\0').filter((path) => /^\.forge\/[^/]+\/state\.json$/u.test(path));
    for (const path of paths) {
      const item = path.split('/')[1];
      const result = await runner.git(['show', '--end-of-options', `${head.ref}:${path}`]);
      if (result.unknown) {
        snapshot.items[item] = result;
        continue;
      }
      try {
        const state = JSON.parse(result.value);
        if (!state || typeof state !== 'object' || Array.isArray(state) || state.item !== item || state.schema !== 1 || typeof state.stage !== 'string') throw new Error('invalid state');
        snapshot.items[item] = { ...observed(state, `${head.ref}:${path}`), content: result.value };
        const branch = state.links?.branch;
        if (collectLinks && branchName(branch)) links.push({ branch, item, ref: head.ref });
      } catch {
        snapshot.items[item] = unknown('malformed-state');
      }
    }
    return snapshot;
  }

  for (const head of refs) snapshots.push(await snapshotRef(head, true));
  const base = snapshots[0];
  for (const snapshot of snapshots.slice(1)) {
    if (snapshot.error) continue;
    let ancestor;
    let error;
    if (base.error) error = 'develop unreadable';
    else {
      const mergeBase = await runner.git(['merge-base', '--end-of-options', base.ref, snapshot.ref]);
      if (mergeBase.unknown || !validRef(mergeBase.value.trim())) error = 'merge-base unreadable';
      else {
        ancestor = await snapshotRef({ ref: mergeBase.value.trim() });
        if (ancestor.error) error = 'merge-base unreadable';
      }
    }
    if (error) snapshot.comparison = unknown(error);
    let branch = snapshot.branch;
    if (branchName(branch) && branch === snapshot.ref) {
      const resolved = await runner.git(['rev-parse', '--symbolic-full-name', '--verify', '--end-of-options', snapshot.ref]);
      if (resolved.unknown || !/^refs\/(heads|remotes)\//u.test(resolved.value.trim())) branch = undefined;
    }
    for (const [item, entry] of Object.entries(snapshot.items)) {
      if (entry.unknown) continue;
      const original = base.items[item];
      const common = ancestor?.items[item];
      if (error || original?.unknown || common?.unknown) {
        snapshot.items[item] = unknown(error ?? 'comparison unreadable');
        continue;
      }
      const changed = !common || common.content !== entry.content;
      if (changed && branchName(branch) && entry.value.links?.branch !== branch) {
        links.push({ branch, item, ref: snapshot.ref });
      }
      if (changed && original && original.content !== entry.content) {
        divergences.push({ item, develop: base.ref, head: snapshot.ref });
      }
    }
  }
  return { snapshots, links, divergences };
}


