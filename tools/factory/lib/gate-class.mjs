export function classify(tail) {
  const text = Array.isArray(tail) ? tail.join('\n') : String(tail ?? '');
  const rules = [
    ['flaky', /\bflak(?:y|iness)\b|intermittent(?:ly)?/i],
    ['stale-branch', /\b(?:behind|stale branch|merge or rebase|non-fast-forward)\b/i],
    ['windows-lock', /\b(?:EPERM|EBUSY|sharing violation|being used by another process|desktop-first-instance lock)\b/i],
    ['timeout', /\b(?:timed?\s*out|timeout|deadline exceeded)\b/i],
    ['assertion', /\b(?:assertion|assert(?:\.\w+)?|expected .+ (?:got|actual))\b/i],
    ['lint', /\b(?:lint|gofmt|eslint|golangci-lint)\b/i],
  ];
  return rules.find(([, pattern]) => pattern.test(text))?.[0] ?? 'other';
}
