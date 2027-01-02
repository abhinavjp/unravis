// Every sentence of the "Routes" fold of the IIS request logs group (BL-800).
export const IIS_ROUTES_TEXT = {
  title: 'Which pages and calls were slow',
  lead: 'Requests grouped by method and path pattern. Numbers and ids in a path show as {id}; no address or query is kept.',
  sortLabel: 'Order by',
  sort: { slow: 'Slowest', errors: 'Most failures', requests: 'Most requests' },
  reading: 'Reading the routes',
  failed: 'The routes could not be read.',
  retry: 'Try again',
  off: 'Routes were not recorded in this period. Recording them is off until you switch it on. On the recorded server, run as administrator:',
  command: 'unravis-blackbox config set web.iisroutes on',
  none: 'No listed route had a request in this period.',
  lastDay: 'Routes cover the last 24 hours of the period on the charts.',
  partial: 'Part of the period could not be read, so these counts are lower than what was recorded.',
  colRoute: 'Route', colSite: 'Website', colRequests: 'Requests', colFailed: 'Server errors (5xx)', colClient: 'Refused (4xx)',
  colOver: 'Over 1 s', colP95: '95 in 100 within', colMax: 'Longest',
  notKnown: 'not known',
  other: (n: number) => n === 1 ? '1 request matched no listed route.' : n + ' requests matched no listed route.',
  more: (shown: number, total: number) => `Showing ${shown} of ${total} routes.`
};
