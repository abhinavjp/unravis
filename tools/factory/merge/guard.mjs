// Pure policy only: this does not grant authority to merge. The caller must use
// trusted, complete observations, recheck head and base at the merge API boundary,
// and enforce PAUSE. The caller MUST first call autonomy.verify() and obtain
// effectiveLevel() >= 2; this module also rejects unknown or lower levels.
//
// policy (owner, factory, requiredGates) must come from trusted configuration,
// never the PR. risk is a trusted classification of every changed path, not a
// list supplied by the PR. opus is a dispatcher-verified review whose model is
// independently established from transport metadata, not the result or branch.
// Each observation is { head, complete: true, entries: [...] }.
const excluded = [
  'tools/factory/', '.github/', 'tools/ci/', 'docs/prototypes/fidelity/',
  'tools/prototypes/', 'tools/decisions/', 'docs/factory/', '.forge/', 'docs/ci/',
  'tools/release/', 'tools/remote/', 'tools/salt/', 'tools/security/', 'tools/maint/',
  'web/', '.githooks/', 'releases/', 'cmd/',
];
const excludedBasenames = new Set([
  'package.json', 'package-lock.json', 'go.mod', 'go.sum', 'pnpm-lock.yaml', 'yarn.lock',
  '.golangci.yml', '.golangci.yaml', '.gitignore', '.gitattributes', '.editorconfig', '.npmrc', '.nvmrc',
  '.gitmodules', 'codeowners', 'claude.md', 'agents.md', '.eslintrc', '.eslintignore',
]);
const minimumGates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const changes = new Set(['added', 'modified', 'removed', 'renamed', 'copied', 'changed', 'unchanged']);
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const name = (value) => typeof value === 'string' && /^[a-z0-9]+(?:-[a-z0-9]+)*$/u.test(value);
const login = (value) => typeof value === 'string' && /^[a-z0-9]+(?:-[a-z0-9]+)*(?:\[bot\])?$/iu.test(value);
const object = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const nonempty = (value) => typeof value === 'string' && value.trim().length > 0;
const validPath = (value) => typeof value === 'string' && value.length > 0 &&
  !/[\u0000-\u001f\u007f\\:]/u.test(value) &&
  value.split('/').every((part) => part && part !== '.' && part !== '..' && !/[. ]$/u.test(part));
const denied = (value) => {
  const path = value.toLowerCase();
  const basename = path.split('/').at(-1);
  return path === 'routing.json' || path.startsWith('docs/release') ||
    excluded.some((prefix) => path === prefix.slice(0, -1) || path.startsWith(prefix)) ||
    /(?:^|\/)(?:\.claude|\.githooks|\.husky)(?:\/|$)/u.test(path) ||
    excludedBasenames.has(basename) || basename.startsWith('dockerfile') ||
    /^(?:vite\.config\.|tsconfig.*\.json$|\.eslintrc\.|eslint\.config\.)/u.test(basename) ||
    /\.(?:ps1|psm1|psd1|sh|bash|sql|cmd|bat|vbs)$/u.test(path) ||
    /(?:^|\/)workflows\/.*\.ya?ml$/u.test(path) ||
    /key|secret|token|passw|credential|crypto|signing|cert|auth|keeper/u.test(path) ||
    basename.startsWith('.env') || /\.(?:pem|pfx|p12|key|crt|cer|jks|asc|gpg)$/u.test(basename);
};
const complete = (value, head) => object(value) && value.complete === true && value.head === head && Array.isArray(value.entries);
const utc = (value) => {
  if (typeof value !== 'string') return false;
  const ms = Date.parse(value);
  if (!Number.isFinite(ms)) return false;
  const iso = new Date(ms).toISOString();
  return value === iso || value === iso.replace(/\.000Z$/u, 'Z');
};

// Inputs: level, PR {head, baseSha, changedFiles, headBranch, draft, mergeable,
// author, headRepo, baseRepo, base}, and observations for
// files ({filename, status, previous_filename?}), labels (names), blockers
// ({id, resolvedAt}), risk ({path, risky}), and gate statuses
// ({context: 'factory/<gate>', state, rev, baseSha}). Every gate and any
// verified Opus review must be bound to the PR's baseSha. If the status
// observation carries a baseSha, it must match too. Renames and copies include
// both paths; risk must classify both. Required gates omit "factory/".
export function evaluateGuard(input = {}, policy = {}) {
  const reasons = [];
  const hold = (reason) => reasons.push(reason);
  try {
    const { pr, files, labels, blockers, risk, statuses, opus, level } = input ?? {};
    const head = pr?.head;
    const baseSha = pr?.baseSha;
    if (typeof level !== 'number' || !Number.isFinite(level) || level < 2) hold('level below 2');
    if (!sha(head)) hold('PR head is unknown or invalid');
    if (!sha(baseSha)) hold('PR base is unknown or invalid');
    if (!login(policy?.owner) || !login(policy?.factory)) hold('Trusted author policy is unknown');
    if (!login(pr?.author) || !login(policy?.owner) || !login(policy?.factory) ||
        ![policy.owner.toLowerCase(), policy.factory.toLowerCase()].includes(pr.author.toLowerCase())) {
      hold('PR author is not the owner or factory');
    }
    if (!nonempty(pr?.headRepo) || !nonempty(pr?.baseRepo) ||
        pr.headRepo.toLowerCase() !== pr.baseRepo.toLowerCase()) hold('PR repository is unknown or a fork');
    if (pr?.base !== 'develop') hold('PR does not target develop');
    if (typeof pr?.headBranch !== 'string' || !pr.headBranch.startsWith('claude/') ||
        !nonempty(pr.headBranch.slice('claude/'.length))) hold('PR head branch is not a claude branch');
    // The unattended worker's branches (BL-1238) look like the owner's own; a person merges those.
    if (/-factory$/iu.test(pr?.headBranch ?? '')) hold('PR head branch is a factory branch, which only a person merges');
    if (pr?.draft !== false) hold('PR is draft or draft state is unknown');
    if (pr?.mergeable !== true) hold('PR is not mergeable or mergeability is unknown');

    const paths = new Set();
    if (!sha(head) || !complete(files, head) || files.entries.length === 0) hold('Changed files are unknown or incomplete at head');
    if (!Number.isSafeInteger(pr?.changedFiles) || pr.changedFiles < 0 ||
        !Array.isArray(files?.entries) || pr.changedFiles !== files.entries.length) hold('Changed file count is unknown or mismatched');
    if (pr?.changedFiles > 300 || (Array.isArray(files?.entries) && files.entries.length > 300)) hold('too many files');
    const filenames = new Set();
    if (Array.isArray(files?.entries)) {
      for (const file of files.entries) {
        if (!object(file) || !changes.has(file.status) || !validPath(file.filename) ||
            (['renamed', 'copied'].includes(file.status) && !validPath(file.previous_filename)) ||
            (file.previous_filename !== undefined && !validPath(file.previous_filename))) {
          hold('Changed file entry is invalid');
        }
        if (validPath(file?.filename)) {
          const filename = file.filename.toLowerCase();
          if (filenames.has(filename)) hold('Duplicate changed file');
          filenames.add(filename);
        }
        for (const path of [file?.filename, file?.previous_filename].filter(validPath)) {
          paths.add(path);
          if (denied(path)) hold(`excluded path: ${path}`);
        }
      }
    }

    if (!sha(head) || !complete(labels, head)) hold('Labels are unknown or incomplete at head');
    else for (const label of labels.entries) {
      if (!nonempty(label)) hold('Label is invalid');
      else if (label.toLowerCase() === 'hold') hold('PR has hold label');
    }

    if (!sha(head) || !complete(blockers, head)) hold('Blockers are unknown or incomplete at head');
    else for (const blocker of blockers.entries) {
      if (!object(blocker) || !nonempty(blocker.id) || !Object.hasOwn(blocker, 'resolvedAt') ||
          (blocker.resolvedAt !== null && !utc(blocker.resolvedAt))) hold('Blocker is invalid or unknown');
      else if (blocker.resolvedAt === null) hold(`Open blocker: ${blocker.id}`);
    }

    let risky = false;
    if (!sha(head) || !complete(risk, head)) hold('Risk classification is unknown or incomplete at head');
    else {
      const classified = new Map();
      for (const entry of risk.entries) {
        if (!object(entry) || !validPath(entry.path) || typeof entry.risky !== 'boolean' || classified.has(entry.path)) {
          hold('Risk classification entry is invalid');
          continue;
        }
        classified.set(entry.path, entry.risky);
        if (entry.risky) risky = true;
      }
      for (const path of paths) if (!classified.has(path)) hold(`Risk classification missing: ${path}`);
      for (const path of classified.keys()) if (!paths.has(path)) hold(`Risk classification has unknown path: ${path}`);
    }
    if (opus !== undefined && (!object(opus) || !sha(baseSha) || opus.baseSha !== baseSha)) {
      hold('Opus review is not at base');
    }
    if (risky && !(object(opus) && opus.verified === true && opus.gate === 'merge-sentinel' &&
        opus.state === 'pass' && opus.rev === head && opus.model === 'claude-opus-5-5' &&
        sha(baseSha) && opus.baseSha === baseSha && opus.modelSource === 'transport' && nonempty(opus.evidence))) {
      hold('Risky changes need a verified Opus review at head');
    }

    const required = policy?.requiredGates;
    if (!Array.isArray(required) || !required.length || !Array.from(required).every(name) ||
        new Set(required).size !== required.length || !minimumGates.every((gate) => required.includes(gate))) {
      hold('Trusted required gate list is unknown or incomplete');
    }
    const found = new Set();
    if (object(statuses) && Object.hasOwn(statuses, 'baseSha') &&
        (!sha(baseSha) || statuses.baseSha !== baseSha)) hold('Gate statuses are not at base');
    if (!sha(head) || !complete(statuses, head) || statuses.entries.length === 0) {
      hold('Gate statuses are unknown or incomplete at head');
    } else for (const status of statuses.entries) {
      if (!object(status) || typeof status.context !== 'string' || !status.context.startsWith('factory/') ||
          !name(status.context.slice(8))) {
        hold('Gate status is invalid');
        continue;
      }
      const gate = status.context.slice(8);
      if (found.has(gate)) hold(`Duplicate gate status: ${gate}`);
      found.add(gate);
      if (status.rev !== head) hold(`Gate ${gate} is not at head`);
      if (!sha(baseSha) || status.baseSha !== baseSha) hold(`Gate ${gate} is not at base`);
      if (status.state !== 'success') hold(`Gate ${gate} is not success`);
    }
    if (Array.isArray(required)) {
      for (const gate of required.filter(name)) if (!found.has(gate)) hold(`Missing required gate: ${gate}`);
    }
  } catch {
    hold('Inputs are malformed or unreadable');
  }
  return { decision: reasons.length ? 'hold' : 'merge', reasons };
}
