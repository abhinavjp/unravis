// Shared observer envelopes, deadlines and bounded read-only runners.
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);
const DEFAULT_TIMEOUT_MS = 15000;
const DEFAULT_MAX_BYTES = 1024 * 1024;

export const observed = (value, source) => ({ value, observedAt: new Date().toISOString(), source });
export const unknown = (reason) => ({ unknown: true, reason, since: new Date().toISOString() });

export class Budget {
  constructor(ms = 60000, now = Date.now) {
    this.now = now;
    this.deadline = now() + ms;
  }

  remaining() { return Math.max(0, this.deadline - this.now()); }
}

// The timer also bounds injected readers that do not support cancellation.
export async function guard(fn, { budget, timeoutMs = DEFAULT_TIMEOUT_MS } = {}) {
  if (budget && budget.remaining() <= 0) return unknown('budget');
  const budgetLimited = Boolean(budget) && budget.remaining() <= timeoutMs;
  const limit = Math.min(timeoutMs, budget?.remaining() ?? Infinity);
  let timer;
  try {
    return await Promise.race([
      Promise.resolve().then(fn),
      new Promise((resolve) => { timer = setTimeout(() => resolve(unknown(budgetLimited ? 'budget' : 'timeout')), limit); }),
    ]);
  } catch (error) {
    return unknown(error?.reason ?? (error?.name === 'AbortError' || error?.name === 'TimeoutError' || error?.code === 'ETIMEDOUT' ? 'timeout' : 'error'));
  } finally {
    clearTimeout(timer);
  }
}

// Inject exec and fetch in tests. Commands use argument arrays, never a shell.
export function createRunner({ exec = execFileAsync, fetch: fetchFn = globalThis.fetch, timeoutMs = DEFAULT_TIMEOUT_MS, maxBytes = DEFAULT_MAX_BYTES, budget } = {}) {
  async function command(name, args = [], options = {}) {
    return guard(async () => {
      try {
        const result = await exec(name, args, { ...options, timeout: timeoutMs, maxBuffer: maxBytes, encoding: 'utf8' });
        const output = result.stdout ?? '';
        if (Buffer.byteLength(output) > maxBytes || Buffer.byteLength(result.stderr ?? '') > maxBytes) return unknown('output-cap');
        return observed(output, name);
      } catch (error) {
        if (error?.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER') return unknown('output-cap');
        if (error?.killed || error?.code === 'ETIMEDOUT') return unknown('timeout');
        return unknown('command');
      }
    }, { budget, timeoutMs });
  }

  async function fetchRead(url, options = {}) {
    return guard(async () => {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), Math.min(timeoutMs, budget?.remaining() ?? Infinity));
      try {
        const response = await fetchFn(url, { ...options, signal: options.signal ? AbortSignal.any([options.signal, controller.signal]) : controller.signal });
        if (!response.ok) return unknown(`http ${response.status}`);
        const chunks = [];
        let size = 0;
        if (response.body) {
          for await (const chunk of response.body) {
            size += chunk.byteLength;
            if (size > maxBytes) return unknown('output-cap');
            chunks.push(chunk);
          }
        }
        return observed(Buffer.concat(chunks).toString('utf8'), 'fetch');
      } finally {
        clearTimeout(timer);
      }
    }, { budget, timeoutMs });
  }

  return { git: (args, options) => command('git', args, options), gh: (args, options) => command('gh', args, options), fetch: fetchRead };
}
