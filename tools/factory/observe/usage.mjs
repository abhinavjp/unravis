import { fetchUsage } from '../sweep/hub-jobs.mjs';
import { guard, observed, unknown } from './lib.mjs';

export async function readUsage({ reader = fetchUsage, budget, timeoutMs } = {}) {
  return guard(async () => {
    const usage = await reader();
    const valid = (value) => typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 100;
    const pct5h = valid(usage?.fiveHourPct) ? usage.fiveHourPct : null;
    const pct7d = valid(usage?.sevenDayPct) ? usage.sevenDayPct : null;
    if (pct5h === null && pct7d === null) return unknown('usage unreadable');
    return observed({ pct5h, pct7d, label: 'proxy' }, 'hub usage');
  }, { budget, timeoutMs });
}
