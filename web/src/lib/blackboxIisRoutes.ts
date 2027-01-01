// BL-800: the recorded IIS routes of one window, as POST /api/blackbox/{id}/iis-routes answers them. No DOM and no reading here.

export type IisRouteSort = 'slow' | 'errors' | 'requests';
export const IIS_ROUTE_SORTS: readonly IisRouteSort[] = ['slow', 'errors', 'requests'];
export const IIS_ROUTES_LIMIT = 20;
/** The longest window one ranking reads (blackbox.IISRoutesWindow). */
const LONGEST_MS = 24 * 60 * 60 * 1000;

export interface IisRouteRow {
  site: string; siteName?: string; method?: string; route?: string; other?: boolean;
  requests: number; status4xx: number; status5xx: number; timed: number; over1s?: number; p95Ms?: number; maxMs?: number;
}
export interface IisRoutesAnswer { recorded: boolean; partial: boolean; routes: IisRouteRow[]; other: IisRouteRow[]; totalRoutes: number }

/** The window to ask for: the one on the charts, cut to its newest 24 hours. */
export function routesWindow(start: string, end: string): { start: string; end: string; cut: boolean } {
  const s = Date.parse(start), e = Date.parse(end);
  if (e - s <= LONGEST_MS) return { start, end, cut: false };
  return { start: new Date(e - LONGEST_MS).toISOString(), end, cut: true };
}

/** A duration that was not recorded is unknown, never 0. */
export function routeMs(ms: number | undefined): string {
  if (ms === undefined) return 'not known';
  return ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(ms < 10_000 ? 1 : 0) + ' s';
}

export const routeName = (r: IisRouteRow): string => (r.method ? r.method + ' ' : '') + (r.route ?? '');
export const otherRequests = (a: IisRoutesAnswer): number => a.other.reduce((n, r) => n + r.requests, 0);
