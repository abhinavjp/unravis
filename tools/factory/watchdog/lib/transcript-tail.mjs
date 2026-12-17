import fs from 'node:fs';

export const TAIL_BYTES = 64 * 1024;
const ignored = new Set([
  'data-flow-records', 'cost-state', 'last-prompt', 'file-history-snapshot',
  'tools-used', 'derived-from', 'attachment', 'queue-operation',
]);

export function readTail(file, limit = TAIL_BYTES) {
  const fd = fs.openSync(file, 'r');
  try {
    const size = fs.fstatSync(fd).size;
    const start = Math.max(0, size - limit - 1);
    const buffer = Buffer.alloc(size - start);
    const bytesRead = fs.readSync(fd, buffer, 0, buffer.length, start);
    const slice = buffer.subarray(0, bytesRead);
    // Clipped only when the read began after byte 0: a file of exactly limit + 1 bytes is read whole.
    const clipped = start > 0;
    const firstNewline = clipped ? slice.indexOf(10) : -1;
    return { bytesRead, text: clipped && firstNewline < 0 ? '' : slice.subarray(firstNewline + 1).toString('utf8') };
  } finally {
    fs.closeSync(fd);
  }
}

export function readTranscript(file, mtime) {
  const { bytesRead, text } = readTail(file);
  const lines = text.trimEnd().split('\n');
  for (let index = lines.length - 1; index >= 0; index--) {
    let record;
    try { record = JSON.parse(lines[index]); } catch { continue; }
    const { type, subtype, apiError, quotaLimits, error, retryAttempt, maxRetries, message, timestamp } = record ?? {};
    if (typeof type !== 'string' || ignored.has(type) || type.startsWith('api-request')) continue;
    const at = Date.parse(timestamp) || mtime;
    if (type === 'assistant' && apiError === 'usage_limit_reached' &&
        quotaLimits?.status === 'rejected' && Number.isFinite(quotaLimits.resetsAt) &&
        Number.isFinite(new Date(quotaLimits.resetsAt * 1000).valueOf())) {
      return { bytesRead, marker: { kind: 'usage-limit', at, resetsAt: quotaLimits.resetsAt } };
    }
    if (type === 'system' && subtype === 'api_error' && error?.isNetworkDown === true &&
        Number.isFinite(retryAttempt) && Number.isFinite(maxRetries) && retryAttempt >= maxRetries) {
      return { bytesRead, marker: { kind: 'network-retries-exhausted', at, retryAttempt, maxRetries } };
    }
    const content = message?.content;
    if (type === 'assistant' && message?.model === '<synthetic>' &&
        (typeof content === 'string' ? content.includes('Connection lost mid-response') :
          Array.isArray(content) && content.some((block) => block?.type === 'text' &&
            typeof block.text === 'string' && block.text.includes('Connection lost mid-response')))) {
      return { bytesRead, marker: { kind: 'synthetic-connection-lost', at } };
    }
    break;
  }
  return { bytesRead, marker: null };
}
