<script lang="ts">
  import { tick } from 'svelte';
  import StampField from '../lib/components/StampField.svelte';
  import type { BlackboxItem } from '../lib/blackbox';
  import {
    CAUSE_COUNT, LONG_WINDOW_MS, causeDetails, causeFact, causeGroups, causeLead, causeSql, causeTiming, causeTitle, causeUnrecorded, causeWhy, type CauseSuspect
  } from '../lib/blackboxCause';
  import type { CauseRun } from '../lib/blackboxCauseRun.svelte';
  import { CAUSE_AREA, CAUSE_DOOR, CAUSE_NEXT, CAUSE_OUT, CAUSE_PLAIN, CAUSE_TEXT as T } from '../lib/copy/blackboxCauseCopy';
  import { chartTime } from '../lib/chartTime';
  import { timeZone } from '../lib/timeZone.svelte';

  // "Find the cause" (BL-1178, docs/prototypes/blackbox-investigate, layout A): the third tab beside Counters and Busiest programs.
  // The person picks a slow time; the answer is the engine's (POST /api/blackbox/{id}/suspects), in the engine's order. Every recorded
  // name is printed as text: nothing here is HTML or a link, and no SQL statement text is in the answer (a query is its fingerprint).
  let {
    run, item, range, zoneName, markedId = '', lastReadingMs = null, onOpenRecord = null, onStatus = null,
    onMark, onPrograms, onEvents, onDoor, onLast24, onLastReading
  }: {
    run: CauseRun; item: BlackboxItem; range: { startMs: number; endMs: number }; zoneName: string;
    /** The finding whose readings are marked on its chart now. */
    markedId?: string;
    /** When the last reading was written, for a recorder that was stopped. */
    lastReadingMs?: number | null;
    /** Opens What to record; null where the app does not offer it (another server). */
    onOpenRecord?: (() => void) | null;
    /** Goes back to Blackbox status, where Start recording is; null where Charts is not opened from it. */
    onStatus?: (() => void) | null;
    onMark: (s: CauseSuspect) => void; onPrograms: () => void; onEvents: () => void;
    onDoor: (id: string, kind: 'logs' | 'details', from: HTMLElement) => void; onLast24: () => void; onLastReading: () => void;
  } = $props();

  let root = $state<HTMLDivElement>();
  const day = (ms: number) => chartTime(ms, timeZone.zone, { seconds: false, zone: false }).replace(chartTime(ms, timeZone.zone, { seconds: false, zone: false, date: false }), '').trim();
  // A range that covers two days shows the day with every time.
  const dated = $derived(day(range.startMs) !== day(range.endMs));
  const box = (ms: number) => chartTime(ms, timeZone.zone, { seconds: false, zone: false, date: dated || day(ms) !== day(range.endMs) });

  const a = $derived(run.shown);
  const groups = $derived(a ? causeGroups(a) : null);
  const lead = $derived(a ? causeLead(a) : null);
  const total = $derived(a ? a.suspects.length : CAUSE_COUNT);
  const unrecorded = $derived(a ? causeUnrecorded(a) : false);
  // When nothing at all was recorded then, the line about SQL Server would point at the wrong thing.
  const sql = $derived(a && !unrecorded ? causeSql(a) : '');
  // The recorder's own state word, as the answer gives it.
  const stopped = $derived(a?.state === 'stopped');
  const whole = $derived(!!run.win && Math.abs(run.win.startMs - range.startMs) < 60_000 && Math.abs(run.win.endMs - range.endMs) < 60_000);
  const lastInside = $derived(lastReadingMs !== null && !!run.win && lastReadingMs >= run.win.startMs && lastReadingMs <= run.win.endMs);

  const plain = (s: CauseSuspect) => (Object.hasOwn(CAUSE_PLAIN, s.id) ? CAUSE_PLAIN[s.id] : s.title);
  const area = (s: CauseSuspect) => (Object.hasOwn(CAUSE_AREA, s.id) ? CAUSE_AREA[s.id] : s.title);
  const door = (s: CauseSuspect) => (Object.hasOwn(CAUSE_DOOR, s.id) ? CAUSE_DOOR[s.id] : null);
  const nextText = (s: CauseSuspect) => (Object.hasOwn(CAUSE_NEXT, s.id) ? CAUSE_NEXT[s.id] : null);
  const doorLabel = (kind: 'logs' | 'details') => (kind === 'logs' ? T.whereLogs : T.openServerDetails);

  // After a check, a stop or a cleared answer the heading takes the focus, so the result is read out and the keyboard is on it.
  let seen = '';
  $effect(() => {
    const now = run.status + '|' + (run.win ? run.win.startMs + '-' + run.win.endMs : '');
    if (now === seen) return;
    const first = seen === '';
    seen = now;
    if (first || run.status === 'loading') return;
    void tick().then(() => root?.querySelector<HTMLElement>('#cause-h')?.focus({ preventScroll: true }));
  });

  function submit(e: Event) { e.preventDefault(); run.submit(range); }
  function toggle(id: string) { run.open = { ...run.open, [id]: !run.open[id] }; }
</script>

{#snippet form()}
  <form class="cause-form" data-cause-form novalidate onsubmit={submit}>
    <div role="group" aria-label={T.from} data-cause-from><span>{T.from}</span><StampField bind:value={run.from} label={T.from} invalid={!!run.error} describedby={run.error ? 'cause-err' : undefined} /></div>
    <div role="group" aria-label={T.to} data-cause-to><span>{T.to}</span><StampField bind:value={run.to} label={T.to} invalid={!!run.error} describedby={run.error ? 'cause-err' : undefined} /></div>
    <button type="submit" class={a ? 'secondary-button' : 'primary-button'} data-cause-check>{a ? T.checkAgain : T.check}</button>
    {#if run.error}
      <p class="cause-err" id="cause-err" role="alert">{T.errors[run.error]}</p>
      {#if run.error === 'order'}<button type="button" class="secondary-button" data-cause-swap onclick={() => run.swap(range)}>{T.swap}</button>{/if}
    {/if}
    <p class="cause-note cause-zone">{zoneName}</p>
  </form>
{/snippet}

{#snippet card(s: CauseSuspect)}
  {@const on = markedId === s.id}
  {@const fact = causeFact(s)}
  {@const next = nextText(s)}
  {@const d = door(s)}
  {@const open = !!run.open[s.id]}
  <li class="cause-s" class:on data-cause-finding={s.id}>
    <div class="cause-t"><strong>{plain(s)}</strong></div>
    <p class="cause-n">{#if fact.text}<span class="cause-num" title={fact.hint || undefined}>{fact.text}</span>{#if s.firstSeen !== null}{', '}{/if}{/if}{#if s.firstSeen !== null}{T.fromTime(box(s.firstSeen))}{/if}</p>
    {#if next !== null || d}
      <p><strong class="cause-nx">{T.next}</strong>
        {#if !next && d}<button type="button" class="cause-link" data-cause-door={s.id} onclick={(e) => onDoor(s.id, d, e.currentTarget)}>{doorLabel(d)}</button>
        {:else if s.id === 'hostCpu'}<button type="button" class="cause-link" data-cause-programs onclick={onPrograms}>{T.openPrograms}</button>
        {:else}{next}{/if}
      </p>
    {/if}
    <div class="cause-acts">
      <button type="button" class="secondary-button" data-cause-chart={s.id} aria-pressed={on} aria-label={T.actionFor(on ? T.clearMarks : T.chart, plain(s))} onclick={() => onMark(s)}>
        <svg class="cause-ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M1 1v14h14M4 11l3-4 3 2 4-6" fill="none" stroke="currentColor" stroke-width="1.6" /></svg>{on ? T.clearMarks : T.chart}
      </button>
      <button type="button" class="quiet-button" data-cause-details={s.id} aria-expanded={open} aria-label={T.actionFor(open ? T.hideDetails : T.details, plain(s))} onclick={() => toggle(s.id)}>{open ? T.hideDetails : T.details}</button>
      {#if next && d}<button type="button" class="cause-link cause-logs" data-cause-door={s.id} onclick={(e) => onDoor(s.id, d, e.currentTarget)}>{doorLabel(d)}</button>{/if}
    </div>
    {#if open}
      {@const x = causeDetails(s)}
      {@const timing = causeTiming(s)}
      <div class="cause-more" data-cause-more={s.id}>
        {#if x.more}<p>{x.more}</p>{/if}
        {#if x.queryCode}<p class="cause-muted">{T.queryCode} <code>{x.queryCode}</code></p>{/if}
        {#if s.id === 'appPool'}<p><button type="button" class="secondary-button" data-cause-events onclick={onEvents}>{T.seeEvents}</button></p>{/if}
        {#if x.bars.length}
          <ul class="cause-bars">
            {#each x.bars as b, i (i)}<li><time>{box(b.t)}</time><span class="cause-b"><i style:width={Math.max(0, Math.min(100, b.v / x.top * 100)).toFixed(0) + '%'}></i></span><span class="cause-v">{Math.round(b.v)} {x.unit}</span></li>{/each}
          </ul>
        {/if}
        {#if x.lines.length}
          <ul class="cause-read">{#each x.lines as l, i (i)}<li><time>{box(l.t)}</time><span>{l.say}</span></li>{/each}</ul>
        {/if}
        {#if x.cut}<p class="cause-muted">{T.cutReadings(x.cut.shown, x.cut.total)}</p>{/if}
        {#if timing}<p class="cause-muted">{timing}</p>{/if}
      </div>
    {/if}
  </li>
{/snippet}

<div class="cause" data-bbc-cause data-cause-status={run.error ? 'error' : run.status} bind:this={root}>
  {#if run.status === 'first'}
    <div class="cause-start">
      <h3 id="cause-h" tabindex="-1">{T.firstTitle}</h3>
      {#if run.lost}<p class="cause-flag" role="status" data-cause-cleared>{T.cleared(box(run.lost.startMs), box(run.lost.endMs))}</p>{/if}
      <p class="cause-note"><span class="cause-mouse">{T.firstDrag}</span><span class="cause-touch">{T.firstTouch}</span></p>
      {@render form()}
      <p class="cause-note">{T.thenChecks(CAUSE_COUNT)}</p>
    </div>
  {:else}
    {@render form()}
    {#if run.error}
      <!-- A wrong time in the boxes: no answer for another time is shown. -->
    {:else if run.status === 'loading'}
      <p class="cause-note" role="status" data-cause-loading>{T.checking(CAUSE_COUNT)}</p>
      <button type="button" class="secondary-button cause-stop" data-cause-stop onclick={() => run.stop()}>{T.stop}</button>
    {:else if run.status === 'failed'}
      <div class="inline-error cause-failed" role="alert" data-cause-failed>
        <span id="cause-h" tabindex="-1">{T.failed}</span>
        {#if run.failText && run.failText !== T.failed}<span class="cause-fail-why">{run.failText}</span>{/if}
        <button type="button" class="primary-button" data-cause-retry onclick={() => run.retry()}>{T.retry}</button>
      </div>
      <p class="cause-note">{T.failedHint}</p>
    {:else if run.status === 'toolong'}
      <div class="cause-flag" role="alert" data-cause-toolong>
        <span id="cause-h" tabindex="-1">{T.tooLong}</span>
        <button type="button" class="primary-button" data-cause-last24 onclick={onLast24}>{T.last24}</button>
      </div>
    {:else if a && groups && lead && run.win}
      {@const n = groups.named.length}
      <div class="cause-head">
        <h3 id="cause-h" tabindex="-1" data-cause-title>{causeTitle(a)}{#if !n}<span class="cause-when">{T.span(box(a.startMs), box(a.endMs))}</span>{/if}
          <button type="button" class="cause-why" data-cause-compare aria-expanded={run.compareOpen} aria-label={T.compareLabel} title={T.compareLabel} onclick={() => { run.compareOpen = !run.compareOpen; }}>?</button>
        </h3>
        {#if n}<p class="cause-note">{T.notProof}</p>{/if}
        {#if run.compareOpen && Number.isFinite(a.compareStartMs) && Number.isFinite(a.compareEndMs)}<p class="cause-note" data-cause-compared>{T.compared(box(a.compareStartMs), box(a.compareEndMs))}</p>{/if}
        {#if a.endMs - a.startMs > LONG_WINDOW_MS}<p class="cause-tip">{T.pickSlowPart}</p>{/if}
        {#if n >= 2}<p class="cause-lead" data-cause-lead>{lead.linked ? T.startWith(lead.lead.length) : T.earliestFirst}</p>{/if}
      </div>

      {#if sql === 'off'}
        <div class="cause-flag" role="status" data-cause-note="sql-off"><span>{T.sqlOff}</span>{#if onOpenRecord}<button type="button" class="secondary-button" data-cause-record onclick={onOpenRecord}>{T.whatToRecord}</button>{/if}</div>
      {:else if sql === 'locked'}
        <div class="cause-flag" role="status" data-cause-note="sql-locked"><span>{T.sqlLocked}</span></div>
      {/if}
      {#if a.unread}
        <div class="cause-flag" role="status" data-cause-note="partial"><span>{T.partial}</span><button type="button" class="secondary-button" data-cause-retry onclick={() => run.retry()}>{T.retry}</button></div>
      {/if}
      {#if stopped}
        <div class="cause-flag" role="status" data-cause-note="stopped">
          <span>{T.stopped(lastReadingMs !== null ? box(lastReadingMs) : '')}</span>
          {#if lastReadingMs !== null && !lastInside}<button type="button" class="primary-button" data-cause-golast onclick={onLastReading}>{T.goLast}</button>{/if}
          {#if item.thisPc}
            <span>{T.startAgain}</span>
            {#if onStatus}<button type="button" class="secondary-button" data-cause-status-open onclick={onStatus}>{T.openStatus}</button>{/if}
          {:else}
            <span>{T.startAgainRemote}</span>
          {/if}
        </div>
      {/if}
      {#if !n && !unrecorded}
        <div class="cause-flag good" role="status" data-cause-note="quiet">
          <span>{T.readInFull(groups.ruled.length, total, groups.cannot.length)}</span>
          {#if stopped}<!-- a stopped recorder has no longer range to offer -->
          {:else if whole}<span>{T.longerRange}</span>
          {:else}<button type="button" class="secondary-button" data-cause-whole onclick={() => run.whole(range)}>{T.wholeRange}</button>{/if}
        </div>
      {/if}

      {#if n}
        <ul class="cause-list" data-cause-list="lead">{#each lead.lead as s (s.id)}{@render card(s)}{/each}</ul>
        {#if run.more && lead.rest.length}
          <p class="cause-lead">{T.alsoStoodOut}</p>
          <ul class="cause-list" data-cause-list="rest">{#each lead.rest as s (s.id)}{@render card(s)}{/each}</ul>
        {/if}
        {#if lead.rest.length}<button type="button" class="secondary-button" data-cause-more-toggle aria-expanded={run.more} onclick={() => { run.more = !run.more; }}>{run.more ? T.showFewer : T.showMore(lead.rest.length)}</button>{/if}
      {/if}

      {#if groups.cannot.length}
        <details class="cause-fold" data-cause-fold="cannot">
          <summary>{T.cannotTell(groups.cannot.length)}</summary>
          <ul>
            {#if unrecorded}
              <li><span class="cause-un" aria-hidden="true">–</span><div>{T.allChecks(groups.cannot.length)}: <span class="cause-muted">{T.notRunning}</span></div></li>
            {:else}
              {#each groups.cannot as s (s.id)}<li data-cause-check-id={s.id} data-cause-reason={s.reason}><span class="cause-un" aria-hidden="true">–</span><div title={s.why}>{area(s)}: <span class="cause-muted">{causeWhy(s)}</span></div></li>{/each}
            {/if}
          </ul>
        </details>
      {/if}
      {#if groups.ruled.length}
        <details class="cause-fold" data-cause-fold="ruled">
          <summary>{T.ruledOut(groups.ruled.length)}</summary>
          <ul>{#each groups.ruled as s (s.id)}<li data-cause-check-id={s.id}><span class="cause-ok" aria-hidden="true">✓</span><div title={s.why}>{area(s)}: <span class="cause-muted">{Object.hasOwn(CAUSE_OUT, s.id) ? CAUSE_OUT[s.id] : s.why}</span></div></li>{/each}</ul>
        </details>
      {/if}
    {/if}
  {/if}
</div>

<style>
  .cause { display: flex; flex-direction: column; gap: var(--space-3); min-width: 0; }
  .cause h3 { margin: 0; }
  .cause p { margin: 0; }
  .cause ul { margin: 0; padding: 0; list-style: none; }
  .cause [tabindex='-1']:focus { outline: none; }
  .cause-note { color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .cause-muted { color: var(--text-2); }
  .cause-form { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: end; }
  .cause-form > div { display: grid; gap: 2px; font-size: 12px; color: var(--text-2); }
  .cause-form .cause-zone { width: 100%; }
  /* The zone is named once, under the boxes, as the app names it; the box's own fixed tag is not repeated beside each time. */
  .cause-form :global(.stamp .tz) { display: none; }
  .cause-err { width: 100%; color: var(--bad); font-size: 13px; }
  .cause-start { display: grid; gap: var(--space-3); justify-items: start; }
  .cause-start h3 { font-size: 16px; }
  .cause-head { display: grid; gap: 2px; }
  .cause-head h3 { font-size: 17px; line-height: 1.3; }
  .cause-when { margin-left: 6px; color: var(--text-2); font-size: 13px; font-weight: 400; }
  .cause-why { width: 20px; height: 20px; margin-left: 4px; padding: 0; vertical-align: 2px; color: var(--text-2); background: transparent; border: 1px solid var(--control-line); border-radius: 50%; font-size: 12px; line-height: 1; cursor: pointer; }
  .cause-lead { color: var(--text); font-size: 13px; }
  .cause-tip { color: var(--text-2); font-size: 12.5px; }
  .cause-list { display: grid; gap: var(--space-2); }
  .cause-s { display: grid; gap: 5px; padding: 9px 11px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .cause-s.on { background: var(--surface-2); border-color: var(--accent); }
  .cause-s strong { font-size: 14px; font-weight: 600; line-height: 1.35; }
  .cause-s p { color: var(--text-2); font-size: 13px; overflow-wrap: anywhere; }
  .cause-t { display: flex; flex-wrap: wrap; gap: 4px 8px; align-items: baseline; }
  .cause-num { color: var(--text); font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .cause-s .cause-nx { color: var(--text); font-size: 13px; }
  .cause-link { padding: 0; color: var(--accent); background: transparent; border: 0; font: inherit; font-size: 13px; text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
  .cause-logs { min-height: 24px; font-size: 12.5px; }
  .cause-acts { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
  .cause-acts .secondary-button { padding: 3px 10px; font-size: 12px; }
  .cause-ico { width: 13px; height: 13px; margin-right: 3px; vertical-align: -2px; }
  .cause-more { display: grid; gap: 6px; padding-top: 6px; border-top: 1px solid var(--line); font-size: 12.5px; }
  .cause-more p { color: var(--text); font-size: 12.5px; }
  .cause-more .cause-muted { color: var(--text-2); font-size: 12px; }
  .cause-more code { overflow-wrap: anywhere; }
  .cause-bars { display: grid; gap: 3px; font-size: 12.5px; }
  .cause-bars li { display: grid; grid-template-columns: max-content 1fr 52px; gap: 8px; align-items: center; }
  .cause-b { height: 8px; overflow: hidden; background: var(--surface-2); border: 1px solid var(--line); border-radius: 3px; }
  .cause-b i { display: block; height: 100%; background: var(--warn); }
  .cause-v { text-align: right; }
  .cause time, .cause-v { font-variant-numeric: tabular-nums; }
  .cause-read { display: grid; gap: 3px; padding-top: 4px; border-top: 1px solid var(--line); font-size: 12.5px; }
  .cause-read li { display: grid; grid-template-columns: max-content 1fr; gap: 6px; overflow-wrap: anywhere; }
  .cause-fold { padding-top: var(--space-2); border-top: 1px solid var(--line); }
  .cause-fold > summary { min-height: 24px; font-size: 13px; font-weight: 600; cursor: pointer; }
  .cause-fold ul { display: grid; gap: var(--space-2); padding: var(--space-2) 0 0; }
  .cause-fold li { display: grid; grid-template-columns: 18px 1fr; gap: 6px; font-size: 13px; }
  .cause-ok { color: var(--tone-ok); font-weight: 700; }
  .cause-un { color: var(--pending); font-weight: 700; }
  .cause-flag { display: flex; flex-wrap: wrap; gap: 6px 10px; align-items: center; padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 4px solid var(--warn); font-size: 13px; }
  .cause-flag.good { border-left-color: var(--tone-ok); }
  .cause-failed { display: flex; flex-wrap: wrap; gap: 6px 10px; align-items: center; margin: 0; }
  .cause-fail-why { color: var(--text-2); overflow-wrap: anywhere; }
  .cause-stop { align-self: flex-start; }
  .cause-touch { display: none; }
  .cause-why:focus-visible, .cause-link:focus-visible, .cause-fold > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  @media (max-width: 639px) {
    .cause-mouse { display: none; }
    .cause-touch { display: inline; }
    .cause :global(.secondary-button), .cause :global(.primary-button), .cause-acts :global(.secondary-button) { min-height: 40px; }
    .cause-link { min-height: 28px; }
  }
</style>
