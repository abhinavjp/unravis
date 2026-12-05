// Reads the "What to record" catalog (every check, counter and switch, with its plain words) from GET /api/blackbox/items.
// A page that cannot get it shows the sentence in `error`: a picker with no catalog would be a picker with nothing to pick.

import { blackboxApi, BlackboxError } from './blackbox';
import { AREAS, type Catalog } from './blackboxChecks';

export type ItemsResult = { ok: true; catalog: Catalog } | { ok: false; error: string };

const UNREADABLE = 'Unravis could not read the list of things the recorder can record. Reload the page, and update Unravis if it keeps happening.';

/** True when the answer has all four areas, each with starting points and items. */
export function isCatalog(value: unknown): value is Catalog {
  const areas = (value as { areas?: Record<string, unknown> } | null)?.areas;
  if (!areas || typeof areas !== 'object') return false;
  return AREAS.every((area) => {
    const a = areas[area] as { startingPoints?: unknown; groups?: unknown; items?: unknown } | undefined;
    return !!a && Array.isArray(a.startingPoints) && a.startingPoints.length > 0 && Array.isArray(a.groups) && Array.isArray(a.items);
  });
}

export async function loadItems(signal?: AbortSignal): Promise<ItemsResult> {
  try {
    const answer = await blackboxApi.items(signal);
    return isCatalog(answer) ? { ok: true, catalog: answer } : { ok: false, error: UNREADABLE };
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    return { ok: false, error: error instanceof BlackboxError ? error.message : UNREADABLE };
  }
}

let cached: Catalog | null = null;

/** The catalog, read once per page: it does not change while the page is open. A failed read is not kept, so the next screen tries again. */
export async function loadItemsOnce(signal?: AbortSignal): Promise<ItemsResult> {
  if (cached) return { ok: true, catalog: cached };
  const result = await loadItems(signal);
  if (result.ok) cached = result.catalog;
  return result;
}
