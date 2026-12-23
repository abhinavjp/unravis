export function classify(tail) {
  // A test's name and a passing test say nothing about the cause: "ok 9 - scoped-behind-base-exits-nonzero" is not a stale branch.
  const text = (Array.isArray(tail) ? tail.join('\n') : String(tail ?? ''))
    .replace(/^\s*(?:ok \d+|# Subtest:).*$/gm, '').replace(/^(\s*not ok \d+).*$/gm, '$1');
  const rules = [
    ['flaky', /\bflak(?:y|iness)\b|intermittent(?:ly)?/i],
    ['stale-branch', /\b(?:behind|stale branch|merge or rebase|non-fast-forward)\b/i],
    ['windows-lock', /\b(?:EPERM|EBUSY|sharing violation|being used by another process|desktop-first-instance lock)\b/i],
    ['timeout', /\b(?:timed?\s*out|timeout|deadline exceeded|AbortError|operation was aborted)\b/i],
    ['assertion', /\b(?:assertion|assert(?:\.\w+)?|expected .+ (?:got|actual))\b/i],
    ['lint', /\b(?:lint|gofmt|eslint|golangci-lint)\b/i],
  ];
  return rules.find(([, pattern]) => pattern.test(text))?.[0] ?? 'other';
}
