<script lang="ts">
  import { untrack } from 'svelte';
  import { blackboxApi, refusalText } from '../lib/blackbox';
  import { IIS_ROUTES_LIMIT, IIS_ROUTE_SORTS, otherRequests, routeMs, routeName, routesWindow, type IisRouteSort, type IisRoutesAnswer } from '../lib/blackboxIisRoutes';
  import { IIS_ROUTES_TEXT as T } from '../lib/copy/blackboxIisRoutesCopy';

  // BL-800: a fold under the IIS request logs cards. Nothing is read until it is opened.
  let { id, start, end }: { id: string; start: string; end: string } = $props();

  let open = $state(false);
  let sort = $state<IisRouteSort>('slow');
  let answer = $state<IisRoutesAnswer | null>(null);
  let problem = $state('');
  let reading = $state(false);
  let tries = $state(0);

  const span = $derived(routesWindow(start, end));

  $effect(() => {
    if (!open) return;
    const ask = { start: span.start, end: span.end, sort, limit: IIS_ROUTES_LIMIT };
    const entry = id;
    void tries;
    const call = new AbortController();
    untrack(() => { reading = true; problem = ''; });
    blackboxApi.iisRoutes(entry, ask, call.signal).then(
      (a) => { if (!call.signal.aborted) { answer = a; reading = false; } },
      (e) => { if (!call.signal.aborted) { answer = null; reading = false; problem = refusalText(e, {}); } }
    );
    return () => call.abort();
  });
</script>

<details class="routes" data-testid="bb-iisroutes" bind:open>
  <summary>{T.title}</summary>
  <p class="note">{T.lead}</p>
  <div class="sorts" role="group" aria-label={T.sortLabel}>
    {#each IIS_ROUTE_SORTS as by (by)}<button type="button" data-testid="bb-iisroutes-sort" data-sort={by} aria-pressed={sort === by} onclick={() => { sort = by; }}>{T.sort[by]}</button>{/each}
  </div>
  {#if span.cut}<p class="note">{T.lastDay}</p>{/if}
  {#if reading}<p class="note" role="status">{T.reading}</p>
  {:else if problem}<p class="note bad" role="alert">{T.failed} {problem}</p>
    <div><button type="button" class="secondary-button" data-testid="bb-iisroutes-retry" onclick={() => { tries += 1; }}>{T.retry}</button></div>
  {:else if answer && !answer.recorded}<p class="note" data-testid="bb-iisroutes-off">{T.off} <code>{T.command}</code></p>
  {:else if answer}
    {#if answer.partial}<p class="note">{T.partial}</p>{/if}
    {#if answer.routes.length === 0}<p class="note">{T.none}</p>
    {:else}
      <div class="scroll">
        <table>
          <thead><tr><th scope="col">{T.colRoute}</th><th scope="col">{T.colSite}</th><th scope="col">{T.colRequests}</th><th scope="col">{T.colFailed}</th><th scope="col">{T.colClient}</th><th scope="col">{T.colOver}</th><th scope="col">{T.colP95}</th><th scope="col">{T.colMax}</th></tr></thead>
          <tbody>
            {#each answer.routes as r (r.site + ' ' + routeName(r))}
              <tr><th scope="row"><code>{routeName(r)}</code></th><td>{r.siteName || r.site}</td><td>{r.requests.toLocaleString('en-US')}</td><td class:bad={r.status5xx > 0}>{r.status5xx}</td><td>{r.status4xx}</td><td>{r.over1s ?? T.notKnown}</td><td>{routeMs(r.p95Ms)}</td><td>{routeMs(r.maxMs)}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if answer.totalRoutes > answer.routes.length}<p class="note">{T.more(answer.routes.length, answer.totalRoutes)}</p>{/if}
    {/if}
    {#if otherRequests(answer) > 0}<p class="note">{T.other(otherRequests(answer))}</p>{/if}
  {/if}
</details>

<style>
  .routes { border-top: 1px solid var(--line); padding-top: var(--space-2); display: grid; gap: var(--space-2); min-width: 0; }
  summary { cursor: pointer; font-size: 13px; color: var(--text-2); min-height: 32px; display: flex; align-items: center; }
  .note { margin: var(--space-2) 0 0; font-size: 12px; color: var(--text-2); }
  .bad { color: var(--bad); }
  .sorts { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-2); }
  .sorts button { min-height: 32px; padding: 2px 12px; font: inherit; font-size: 13px; color: var(--text); border: 1px solid var(--control-line); border-radius: 999px; background: transparent; cursor: pointer; }
  .sorts button[aria-pressed='true'] { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); font-weight: 600; }
  .scroll { overflow-x: auto; margin-top: var(--space-2); }
  table { border-collapse: collapse; width: 100%; font-size: 12px; font-variant-numeric: tabular-nums; }
  th, td { padding: 4px 8px; border-bottom: 1px solid var(--line); text-align: right; white-space: nowrap; }
  th:first-child, td:nth-child(2), thead th:nth-child(2) { text-align: left; }
  thead th { color: var(--text-2); font-weight: 600; }
  tbody th { font-weight: 400; }
</style>
