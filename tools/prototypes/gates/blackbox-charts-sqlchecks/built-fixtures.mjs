// The cards of the prototype's five toolbar states, shaped as internal/blackbox/sqlcheckcards.go sends them.
const H = 60, DAY = 24 * H;
const IDS = ['cpu', 'backups', 'checks', 'jobs', 'queryStore'];
const all = (state, tone, more = {}) => IDS.map((id) => ({ id, state, tone, ...more }));
const cpu = (start, over) => ({ readings: 60, avgPct: 22.2, maxPct: 30, maxAt: new Date(start + 41 * 60_000).toISOString(), otherAvgPct: 9.6, idleMinPct: 56, highSec: 0, headSec: 0, tailSec: 0,
  first: new Date(start).toISOString(), last: new Date(start + 59 * 60_000).toISOString(), ...over });
const backup = (db, fullMin, diffMin, logMin, logLate = false) => ({ db, fullMin, diffMin, logMin, needsLog: true, logLate });
const plan = (db, id, query, longestMs, averageMs, runs, plansOfQuery, slower = false) => ({ db, plan: id, query, longestMs, averageMs, runs, plansOfQuery, slower });

/** The cards of one state. start is the first moment of the drawn hour. */
export function cardsOf(state, start) {
  if (state === 'off') return all('notTicked', 'idle');
  if (state === 'empty') return all('noReading', 'idle');
  if (state === 'rights') return all('noPermission', 'warn', { fix: '-- Run in SSMS as an admin. The Blackbox never runs this for you.' });
  const bad = state === 'problems';
  const read = (id, tone, figures) => ({ id, state: 'reading', tone, readAt: new Date(start + 59 * 60_000).toISOString(), [id]: figures });
  return bad ? [
    read('cpu', 'warn', cpu(start, { maxPct: 78, highSec: 1020 })),
    read('backups', 'bad', { databases: 5, noFull: 1, logLate: 1, withoutRecentBackup: 2, oldestFullMin: 3 * DAY, oldestLogMin: 26 * H,
      rows: [backup(7, undefined, undefined, 12), backup(9, DAY, 6 * H, 26 * H, true), backup(5, 9 * H, 3 * H, 8), backup(6, 9 * H, 3 * H, 8), backup(8, 3 * DAY, undefined, 11)] }),
    read('checks', 'bad', { pagesRead: true, damagedPages: 2, repairedPages: 0, newestDamageMin: 190, checksRead: true, neverChecked: 1, late: 2, oldestHours: 21 * 24,
      rows: [{ db: 9, never: true, late: true }, { db: 8, never: false, ageHours: 21 * 24, late: true }, { db: 5, never: false, ageHours: 48, late: false }, { db: 6, never: false, ageHours: 48, late: false }] }),
    read('jobs', 'warn', { failedLastDay: 3, running: 1, longestRunningSec: 7800, rows: [{ job: '7d2904ad', failedLastDay: 2 }, { job: '19aa03fe', failedLastDay: 1 }, { job: 'cb6f0406', failedLastDay: 0, runningSec: 7800 }] }),
    read('queryStore', 'warn', { databases: 2, unread: 0, slowerQueries: 1, query: '0xB65B73F7BEFB0384', queryPlans: 2, ratio: 8.4, severalPlans: true, longestMs: 4200,
      rows: [plan(5, 214, '0xB65B73F7BEFB0384', 4200, 1900, 312, 2, true), plan(5, 188, '0xB65B73F7BEFB0384', 500, 200, 40, 2), plan(6, 31, '0x0F2A91C3D4E5B677', 1100, 400, 1204, 1), plan(5, 90, '0x77C1AA02B9D3E410', 900, 100, 5880, 1)] })
  ] : [
    read('cpu', 'good', cpu(start)),
    read('backups', 'good', { databases: 5, noFull: 0, logLate: 0, withoutRecentBackup: 0, oldestFullMin: 9 * H, oldestLogMin: 12, rows: [backup(5, 9 * H, 3 * H, 12)] }),
    read('checks', 'good', { pagesRead: true, damagedPages: 0, repairedPages: 0, checksRead: true, neverChecked: 0, late: 0, oldestHours: 48, rows: [{ db: 5, never: false, ageHours: 48, late: false }] }),
    read('jobs', 'good', { failedLastDay: 0, running: 0, rows: [] }),
    read('queryStore', 'good', { databases: 1, unread: 0, slowerQueries: 0, severalPlans: false, longestMs: 900, rows: [plan(5, 90, '0x77C1AA02B9D3E410', 900, 100, 5880, 1)] })
  ];
}

/** The drawing of the prototype: the same 60 numbers, spread over the whole hour as it spreads them. */
export function pointsOf(state, start) {
  if (!['problems', 'fine'].includes(state)) return [];
  return Array.from({ length: 60 }, (_, i) => {
    const sql = Math.round(22 + 8 * Math.sin(i / 5) + (state === 'problems' && i > 34 && i < 52 ? 48 : 0)), other = Math.round(9 + 4 * Math.cos(i / 7));
    return { t: start + Math.round((i * 3_600_000) / 59), sql, other, idle: Math.max(0, 100 - sql - other) };
  });
}

/** The hour the prototype draws: 13:00 to 14:00. */
const HOUR = { start: Date.parse('2026-12-24T13:00:00Z'), end: Date.parse('2026-12-24T14:00:00Z') };

export const host = { self: 'web-a', other: 'web-b' };

/** The demo build answers everything; only the cards of the series answer and the hour they cover are the prototype's. */
export async function configureBuilt(page, fixture) {
  await page.route('**/api/blackbox/*/series', async (route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const body = await response.json();
    const { start, end } = HOUR;
    Object.assign(body, { start: new Date(start).toISOString(), end: new Date(end).toISOString() });
    body.sql = { files: 1, samples: 1, ...(body.sql ?? {}), checks: cardsOf(fixture.state, start), cpuPoints: pointsOf(fixture.state, start) };
    return route.fulfill({ response, json: body });
  });
}
