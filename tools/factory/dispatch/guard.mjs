// Capacity decisions only. This guard is not an authorisation check.
// The dispatcher (TSK-10.4) owns signature, PAUSE, ladder and consume checks.
const checkIntervalMs = 10 * 60 * 1000;
export const MAX_USAGE_AGE_MS = 10 * 60 * 1000;
const dayMs = 24 * 60 * 60 * 1000;
const parallelCap = 3;
const dailyCap = 2;
const minimumReservePct = 10;
const usageWindows = ['pct5h', 'pct7d'];

const validPercent = (value) => Number.isFinite(value) && value >= 0 && value <= 100;
const nonempty = (value) => typeof value === 'string' && Boolean(value.trim());
const normaliseItem = (item) => item.trim().toLowerCase().replace(/\s+/gu, ' ');
const gateClass = (request) => request?.context?.gate ?? request?.context?.class ?? request?.kind;
const validRequest = (request) => nonempty(request?.actionKey) && nonempty(request.context?.item) && nonempty(gateClass(request));
const refuse = (reason) => ({ decision: 'refuse', reason, recheckAt: null });
const withFloor = (value, floor) => Number.isFinite(value) ? Math.max(value, floor) : value;

function usageTimestamp(value) {
  const time = typeof value === 'string' ? Date.parse(value) : NaN;
  if (!Number.isFinite(time)) return NaN;
  // Date.parse also accepts ambiguous formats and rolls invalid dates forward.
  const iso = new Date(time).toISOString();
  return value === iso || value === iso.replace(/\.000Z$/u, 'Z') ? time : NaN;
}

function matchesGateClass(job, request, targetClass) {
  const { gate, class: legacyClass } = job.context;
  // Count each plausible historical class. A kind-only record can also belong
  // to any specific class requested under that same kind.
  return gateClass(job) === targetClass || legacyClass === targetClass || job.kind === targetClass ||
    ((gate ?? legacyClass) == null && job.kind === request.kind);
}

// Supply the usage observer envelope, active request records (including submissions
// awaiting reconciliation), and a request log with startedAt on each actual start.
// now, startedAt, usageResetAt values and recheckAt are UTC epoch milliseconds.
// usage.observedAt is the observer's UTC ISO timestamp. A recheck asks for fresh observations.
export function evaluateGuard({
  request, usage, running, starts, now, usageResetAt, config,
}) {
  if (!validRequest(request)) return refuse('Request is missing its action key, item or gate class');
  const { reservePct: configuredReserve = minimumReservePct, cooldownMs: configuredCooldown = checkIntervalMs } = config ?? {};
  const reservePct = withFloor(configuredReserve, minimumReservePct);
  const cooldownMs = withFloor(configuredCooldown, checkIntervalMs);
  if (!Number.isSafeInteger(now) || !validPercent(reservePct) || !Number.isSafeInteger(cooldownMs)) {
    return refuse('Invalid guard clock or configuration');
  }
  const wait = (reason, recheckAt = now + checkIntervalMs) => ({ decision: 'wait', reason, recheckAt });

  const proxy = usage?.value;
  if (usage?.unknown || proxy?.label !== 'proxy') return wait('Usage proxy is unknown');
  const observedAt = usageTimestamp(usage.observedAt);
  if (!Number.isFinite(observedAt) || observedAt > now || now - observedAt > MAX_USAGE_AGE_MS) return wait('usage stale');
  const limited = usageWindows.filter((window) => validPercent(proxy[window]) && proxy[window] >= 100 - reservePct);
  if (limited.length > 0) {
    const resets = limited.map((window) => usageResetAt?.[window])
      .filter((time) => Number.isSafeInteger(time) && time > now);
    const recheckAt = resets.length > 0 ? Math.max(...resets) : undefined;
    return wait('Usage proxy has reached the reserve', recheckAt);
  }
  // A window the source could only give as an old or unverifiable reading does not hold anything.
  const unverified = Array.isArray(proxy.unverified) ? proxy.unverified : [];
  if (!usageWindows.every((window) => validPercent(proxy[window]) || unverified.includes(window))) return wait('Usage proxy is unknown');

  if (!Array.isArray(running) || running.some((job) => !nonempty(job?.context?.item))) {
    return wait('Running jobs are unknown');
  }
  if (running.length >= parallelCap) return wait('Parallel job cap reached');
  const item = normaliseItem(request.context.item);
  if (running.some((job) => normaliseItem(job.context.item) === item)) return wait('A job is already running for this item');

  if (!Array.isArray(starts)) return wait('Job start history is unknown');
  const targetClass = gateClass(request);
  const recentStarts = [];
  let lastStart = -Infinity;
  for (const [index, job] of starts.entries()) {
    if (!validRequest(job) || !Number.isSafeInteger(job.startedAt) || job.startedAt > now) {
      return wait(`Job start history is unknown at index ${index}`);
    }
    if (now - job.startedAt < dayMs && normaliseItem(job.context.item) === item && matchesGateClass(job, request, targetClass)) {
      recentStarts.push(job.startedAt);
    }
    if (job.actionKey === request.actionKey) lastStart = Math.max(lastStart, job.startedAt);
  }

  const cooldownEnds = lastStart + cooldownMs;
  if (recentStarts.length >= dailyCap) {
    // Enough records must expire to bring the count below the cap.
    recentStarts.sort((a, b) => b - a);
    const capEnds = recentStarts[dailyCap - 1] + dayMs;
    return wait('Daily cap reached for this item and gate class', Math.max(capEnds, cooldownEnds));
  }
  if (now < cooldownEnds) return wait('Action key is on cooldown', cooldownEnds);
  return { decision: 'start', reason: 'Usage proxy and dispatch limits allow this request', recheckAt: null };
}
