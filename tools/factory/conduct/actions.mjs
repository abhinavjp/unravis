import { createHash } from 'node:crypto';

// JSON tuples avoid collisions between components containing punctuation.
export const actionKey = (...parts) => JSON.stringify(parts);

export function action({ key, kind, item, why, since, command, requestTemplate, guard, evidence = [] }) {
  return {
    id: createHash('sha256').update(key).digest('hex'),
    key, kind, item, why, since,
    ...(command ? { command } : { requestTemplate }),
    guard, evidence: [...evidence],
  };
}
