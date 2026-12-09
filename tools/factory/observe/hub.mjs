// Read hub jobs without claiming completeness when paging is unverified.
import { hubGet } from '../sweep/hub-jobs.mjs';
import { guard, observed, unknown } from './lib.mjs';

const PAGE_SIZE = 60;
const HARD_CAP = 1000;

function projectJob(job, readAt) {
  const created = Number.isFinite(job.created) ? job.created : null;
  return {
    id: job.id,
    status: job.status,
    created,
    started: Number.isFinite(job.started) ? job.started : null,
    finished: Number.isFinite(job.finished) ? job.finished : null,
    lane: typeof job.lane === 'string' ? job.lane : null,
    owner: typeof job.owner === 'string' ? job.owner : null,
    ...(typeof job.title === 'string' ? { title: job.title } : {}),
    error_class: typeof job.error_class === 'string' ? job.error_class : null,
    ageMs: created === null ? null : Math.max(0, readAt - created * 1000),
  };
}

export async function readHubJobs(hub, { get = hubGet, paging = 'offset', cap = HARD_CAP, timeoutMs = 15000, budget, now = Date.now } = {}) {
  return guard(async () => {
    if (!Number.isInteger(cap) || cap < 1 || !['none', 'offset'].includes(paging)) return unknown('invalid options');
    const limit = Math.min(cap, HARD_CAP);
    const remainingBudget = budget?.remaining() ?? Infinity;
    const deadline = now() + Math.min(timeoutMs, remainingBudget);
    const deadlineReason = remainingBudget <= timeoutMs ? 'budget' : 'timeout';
    const source = hub?.name ?? 'hub';
    const jobs = [];
    const seen = new Set();
    let duplicates = 0;
    let offset = 0;
    let total;
    while (offset < limit) {
      if (now() >= deadline) return unknown(deadlineReason);
      const size = Math.min(PAGE_SIZE, limit - offset);
      const route = `/api/jobs?limit=${size}${paging === 'offset' ? `&offset=${offset}` : ''}`;
      const response = await get(hub, route, { deadline });
      const readAt = now();
      if (readAt >= deadline) return unknown(deadlineReason);
      if (!response?.ok) return unknown(response?.reason ?? 'hub error');
      const page = Array.isArray(response.data) ? response.data : response.data?.items;
      const pageTotal = response.data?.total;
      if (!Array.isArray(page) || page.length > size || (pageTotal !== undefined && (!Number.isSafeInteger(pageTotal) || pageTotal < 0))) return unknown('malformed page');
      if (pageTotal !== undefined) total = pageTotal;
      for (const job of page) {
        if (!job || typeof job !== 'object' || Array.isArray(job) || typeof job.status !== 'string'
          || (typeof job.id !== 'string' && !Number.isFinite(job.id))) return unknown('malformed page');
        const id = String(job.id);
        if (seen.has(id)) {
          duplicates++;
          continue;
        }
        seen.add(id);
        jobs.push(projectJob(job, readAt));
      }
      // With no total on the first page, keep the one-page cap for legacy hubs.
      if (offset === 0 && total === undefined) break;
      if (jobs.length >= total || page.length < size) return observed({ jobs, duplicates, truncated: false }, source);
      if (paging === 'none') break;
      offset += page.length;
    }
    return observed({ jobs, duplicates, truncated: true }, source);
  }, { budget, timeoutMs });
}
