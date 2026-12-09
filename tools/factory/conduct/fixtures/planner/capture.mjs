// Keep only planner inputs from the committed observer run, not PR bodies,
// session details, state histories or thread identifiers.
export function capture(snapshot) {
  const git = snapshot.git;
  const github = snapshot.github?.value;
  return {
    generatedAt: snapshot.generatedAt,
    git: {
      snapshots: git.snapshots.map((entry) => ({
        ref: entry.ref,
        ...(entry.branch ? { branch: entry.branch } : {}),
        ...(entry.error ? { error: entry.error } : {}),
        ...(entry.comparison ? { comparison: entry.comparison } : {}),
        items: Object.fromEntries(Object.entries(entry.items).map(([item, observed]) => {
          if (!observed.value) return [item, observed];
          const state = observed.value;
          return [item, { value: {
            item: state.item, stage: state.stage,
            stages: Object.fromEntries(Object.entries(state.stages).map(([name, stage]) => [name, {
              status: stage.status, updatedAt: stage.updatedAt,
              gates: stage.gates.map(({ name: gate, result, evidence, rev, at }) => ({ name: gate, result, evidence, rev, at })),
            }])),
            links: state.links && { ...state.links, thread: state.links.thread ? 'linked' : null },
            blockers: (state.blockers ?? []).map(({ id, resolvedAt }) => ({ id, resolvedAt })),
          } }];
        })),
      })),
      links: git.links,
      divergences: git.divergences,
    },
    github: { value: {
      pulls: github.pulls.map(({ number, state, merged_at, merge_commit_sha, head, html_url }) =>
        ({ number, state, merged_at, merge_commit_sha, head: { ref: head?.ref, sha: head?.sha }, html_url })),
      heads: Object.fromEntries(Object.entries(github.heads).map(([sha, data]) => [sha, {
        checkRuns: Array.isArray(data.checkRuns) ? data.checkRuns.map(({ name, status, conclusion, html_url }) =>
          ({ name, status, conclusion, html_url })) : data.checkRuns,
        statuses: Array.isArray(data.statuses) ? data.statuses.map(({ context, state, target_url }) =>
          ({ context, state, target_url })) : data.statuses,
        requiredChecks: data.requiredChecks?.map(({ name }) => ({ name })),
      }])),
      truncated: github.truncated,
    } },
    usage: snapshot.usage,
  };
}
