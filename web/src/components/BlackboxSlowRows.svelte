<script lang="ts">
  import { untrack } from 'svelte';
  import { blackboxApi, refusalText } from '../lib/blackbox';
  import { chartTime } from '../lib/chartTime';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { ROWS_TEXT as T } from '../lib/copy/blackboxRowsCopy';
  import { ROWS_MAX_MS, msWords, readRows, type RowState, type RowsView } from '../lib/blackboxRows';

  // Slow Redis commands, Redis latency spikes and MongoDB operations of the chosen range (BL-1120). Read only when asked: the server
  // holds every reading of the range to build them. All recorded words are written as plain text.
  let { item, win, zone, onMark }: { item: string; win: { startMs: number; endMs: number }; zone: string; onMark: (times: number[]) => void } = $props();

  let view = $state.raw<RowsView | null>(null);
  let busy = $state(false);
  let problem = $state('');
  let marked = $state('');
  let abort: AbortController | null = null;
  const tooLong = $derived(win.endMs - win.startMs > ROWS_MAX_MS);

  // A new range (or Blackbox) drops the lists and marks of the old one.
  $effect(() => {
    void item; void win.startMs; void win.endMs;
    untrack(() => { abort?.abort(); abort = null; view = null; busy = false; problem = ''; marked = ''; onMark([]); });
    return () => { abort?.abort(); onMark([]); };
  });

  async function load() {
    const mine = (abort = new AbortController());
    busy = true; problem = '';
    try {
      const raw = await blackboxApi.series(item, { start: new Date(win.startMs).toISOString(), end: new Date(win.endMs).toISOString(), points: 1, rows: true }, mine.signal);
      if (mine !== abort) return;
      view = readRows(raw);
      if (!view) problem = T.noLists;
    } catch (e) {
      if (mine !== abort) return;
      problem = refusalText(e, BB_REFUSAL) || T.failed;
    }
    busy = false;
  }

  const when = (ms: number) => chartTime(ms, zone, { zone: false, date: win.endMs - win.startMs > 20 * 3_600_000 });
  function mark(id: string, times: number[]) {
    marked = marked === id ? '' : id;
    onMark(marked ? times : []);
  }
  const whyEmpty = (state: RowState, none: string, notRead: string, notRecorded: string) =>
    state === 'notRead' ? notRead : state === 'notRecorded' ? notRecorded : none;
</script>

{#snippet block(id: string, title: string, cols: readonly string[], empty: string, total: number, rows: Array<{ t: number; cells: string[] }>)}
  <section class="rb" data-testid={'bb-rows-' + id} aria-label={title}>
    <h4>{title}</h4>
    {#if !rows.length}<p class="note">{empty}</p>
    {:else}
      {#if total > rows.length}<p class="note">{T.cut(rows.length, total)}</p>{/if}
      <div class="row-btns"><button type="button" class="secondary-button" data-testid={'bb-rows-mark-' + id} aria-pressed={marked === id} onclick={() => mark(id, rows.map((r) => r.t))}>{marked === id ? T.unmark : T.mark}</button></div>
      {#if marked === id}<p class="note" role="status">{T.marked(rows.length)}</p>{/if}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="scroll" tabindex="0" role="group" aria-label={title}><table>
        <thead><tr>{#each cols as c (c)}<th scope="col">{c}</th>{/each}</tr></thead>
        <tbody>{#each rows as r, i (i)}<tr><td><time datetime={new Date(r.t).toISOString()}>{when(r.t)}</time></td>{#each r.cells as c, j (j)}<td>{c}</td>{/each}</tr>{/each}</tbody>
      </table></div>
    {/if}
  </section>
{/snippet}

<section class="bbr" data-testid="bb-rows" aria-labelledby="bbr-title">
  <h3 id="bbr-title">{T.title}</h3>
  <p class="note">{T.hint}</p>
  {#if tooLong}<p class="note" data-testid="bb-rows-toolong">{T.tooLong}</p>
  {:else if !view && !problem}
    <div class="row-btns"><button type="button" class="secondary-button" data-testid="bb-rows-load" disabled={busy} onclick={load}>{T.load}</button></div>
    {#if busy}<p class="note" role="status">{T.reading}</p>{/if}
  {/if}
  {#if problem}<div class="inline-error" role="alert">{problem} <button type="button" class="secondary-button" data-testid="bb-rows-retry" onclick={load}>{T.again}</button></div>{/if}
  {#if view && !tooLong}
    {#if view.incomplete}<p class="note">{T.incomplete}</p>{/if}
    {#if view.truncated}<p class="note">{T.cutSome}</p>{/if}
    {@render block('slow', T.slow.title, T.slow.cols, whyEmpty(view.redisState, T.slow.none, T.redisNotRead, T.redisNotRecorded), view.total.slow,
      view.slow.map((r) => ({ t: r.t, cells: [r.command, msWords(r.durationMs)] })))}
    {@render block('latency', T.latency.title, T.latency.cols, whyEmpty(view.spikeState, T.latency.none, T.redisNotRead, T.redisNotRecorded), view.total.spikes,
      view.spikes.map((r) => ({ t: r.t, cells: [r.event, msWords(r.lastMs), msWords(r.maxMs)] })))}
    {@render block('mongo', T.mongo.title, T.mongo.cols, whyEmpty(view.mongoState, T.mongo.none, T.mongoNotRead, T.mongoNotRecorded), view.total.mongo,
      view.mongo.map((r) => ({ t: r.t, cells: [r.op, r.plan || '-', r.secs + ' s', r.waiting ? 'Yes' : 'No', String(r.yields)] })))}
  {/if}
</section>

<style>
  .bbr { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); margin-top: var(--space-4); padding-top: var(--space-3); border-top: 1px solid var(--line); }
  h3 { margin: 0; font-size: 16px; }
  h4 { margin: 0; font-size: 14px; }
  .rb { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-2); min-width: 0; }
  .note { margin: 0; font-size: 12px; color: var(--text-2); max-width: 72ch; }
  .scroll { overflow: auto; max-height: 320px; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th, td { padding: 5px 8px; text-align: left; border-bottom: 1px solid var(--line); white-space: nowrap; }
</style>
