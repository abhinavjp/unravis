<script lang="ts">
  import { tick } from 'svelte';
  import type { BlackboxItem } from '../lib/blackbox';
  import {
    CAUSE_COUNT, LONG_WINDOW_MS, causeBox, causeClock, causeCrashFiles, causeDetails, causeFact, causeGroups, causeLead, causeSaid, causeShortened, causeSql, causeTiming, causeTitle, causeUnrecorded, causeWhy, rangeDated, takesFocus,
    type CauseSuspect
  } from '../lib/blackboxCause';
  import type { CauseRun } from '../lib/blackboxCauseRun.svelte';
  import { CAUSE_AREA, CAUSE_DOOR, CAUSE_NEXT, CAUSE_OUT, CAUSE_PLAIN, CAUSE_TEXT as T } from '../lib/copy/blackboxCauseCopy';
  import { timeZone } from '../lib/timeZone.svelte';

  // "Find the cause" (BL-1178, docs/prototypes/blackbox-investigate, layout A): the third tab beside Counters and Busiest programs.
  // The person picks a slow time; the answer is the engine's (POST /api/blackbox/{id}/suspects), in the engine's order. Every recorded
  // name is printed as text: nothing here is HTML or a link, and no SQL statement text is in the answer (a query is its fingerprint).
  let {
    run, item, range, zoneName, markedId = '', lastReadingMs = null, firstReadingMs = null, chosenStartMs = NaN, dumps = [], sourcePlain = () => '', onOpenRecord = null, onStatus = null,
    onMark, onPrograms, onEvents, onDoor, onLast24, onLastReading
  }: {
    run: CauseRun; item: BlackboxItem; range: { startMs: number; endMs: number }; zoneName: string;
    /** The finding whose readings are marked on its chart now. */
    markedId?: string;
    /** When the last reading was written, for a recorder that was stopped. */
    lastReadingMs?: number | null;
    /** When the first reading was written, and where the time range the person chose starts: a check shortened to the first reading says so. */
    firstReadingMs?: number | null;
    chosenStartMs?: number;
    /** The crash files of the charts' own answer, for a crash finding's file name. */
    dumps?: Array<{ name: string; mtime: string; target?: string }>;
    /** The everyday word of a Windows event source, from the server's own table in the charts' answer; '' when it has none. */
    sourcePlain?: (name: string) => string;
    /** Opens What to record; null where the app does not offer it (another server). */
    onOpenRecord?: (() => void) | null;
    /** Goes back to Blackbox status, where Start recording is; null where Charts is not opened from it. */
    onStatus?: (() => void) | null;
    onMark: (s: CauseSuspect) => void; onPrograms: () => void; onEvents: () => void;
    onDoor: (id: string, kind: 'logs' | 'details', from: HTMLElement) => void; onLast24: () => void; onLastReading: () => void;
  } = $props();

  let root = $state<HTMLDivElement>();
  // A range that covers two days shows the day in the boxes and with every time.
  const dated = $derived(rangeDated(range, timeZone.zone));
  const box = (ms: number) => causeBox(ms, timeZone.zone, range);
  const hm = (ms: number) => causeClock(ms, timeZone.zone);

  const a = $derived(run.shown);
  const groups = $derived(a ? causeGroups(a) : null);
  const lead = $derived(a ? causeLead(a) : null);
  const total = $derived(a ? a.suspects.length : CAUSE_COUNT);
  const unrecorded = $derived(a ? causeUnrecorded(a, lastReadingMs) : false);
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

  // After a check, a stop or a cleared answer the heading takes the focus, so the result is read out and the keyboard is on it. A
  // check answers later: the focus is taken only when it is still on the control of this panel the check was started from, never from
  // a control the person moved to meanwhile, a box they are typing in, or a control outside the panel (takesFocus). A panel that is
  // opened while a check reads (back from another tab) did not see where it was started, so only a focus that is nowhere is taken.
  // An answer that does not take the focus is said in the quiet line below (`said`), so a screen reader still hears that it came.
  let seen = '';
  let wasReading = false;
  let from: Element | null = null;
  let said = $state('');
  $effect(() => {
    const now = run.status + '|' + (run.win ? run.win.startMs + '-' + run.win.endMs : '');
    if (now === seen) return;
    const first = seen === '';
    seen = now;
    if (run.status === 'loading') { wasReading = true; from = first ? null : document.activeElement; said = ''; return; }
    if (first) return;
    const reading = wasReading, started = from;
    wasReading = false;
    from = null;
    said = '';
    void tick().then(() => {
      const took = focusHeading(reading, started);
      // The same result may have been replaced meanwhile: only the answer that is on the page now is said.
      if (!took && reading && run.shown && run.status === 'answer') said = causeSaid(run.shown, lastReadingMs, box);
    });
  });
  function focusHeading(wasReading: boolean, from: Element | null): boolean {
    const at = document.activeElement;
    const body = !at || at === document.body || !at.isConnected;
    const inPanel = !!at && !!root?.contains(at);
    const heading = root?.querySelector<HTMLElement>('#inv-h');
    if (!heading || !takesFocus({ body, inPanel, same: wasReading ? at === from : true, edited: run.edited })) return false;
    heading.focus({ preventScroll: true });
    return document.activeElement === heading;
  }

  function submit(e: Event) { e.preventDefault(); run.submit(range); }
  function toggle(id: string) { run.open = { ...run.open, [id]: !run.open[id] }; }
</script>

{#snippet form()}
  <form class="inv-form" class:dated data-cause-form novalidate onsubmit={submit}>
    <label>{T.from}<input name="from" autocomplete="off" data-cause-from bind:value={run.from} aria-invalid={run.error ? 'true' : undefined} aria-describedby={run.error ? 'inv-err' : undefined} /></label>
    <label>{T.to}<input name="to" autocomplete="off" data-cause-to bind:value={run.to} aria-invalid={run.error ? 'true' : undefined} aria-describedby={run.error ? 'inv-err' : undefined} /></label>
    <button type="submit" class={run.win && !run.error ? 'secondary-button' : 'primary-button'} data-cause-check>{a ? T.checkAgain : T.check}</button>
    {#if run.error}
      <p class="inv-err" id="inv-err" role="alert">{T.errors[run.error]}</p>
      {#if run.error === 'order'}<button type="button" class="secondary-button" data-cause-swap onclick={() => run.swap(range)}>{T.swap}</button>{/if}
    {/if}
    <p class="bbc-note" data-cause-zone>{zoneName}</p>
  </form>
{/snippet}

{#snippet doorway(s: CauseSuspect, d: 'logs' | 'details')}
  <button type="button" class="link inv-logs" data-cause-door={s.id} onclick={(e) => onDoor(s.id, d, e.currentTarget)}>{doorLabel(d)}</button>
{/snippet}

{#snippet card(s: CauseSuspect)}
  {@const on = markedId === s.id}
  {@const fact = causeFact(s)}
  {@const next = nextText(s)}
  {@const d = door(s)}
  {@const open = !!run.open[s.id]}
  <li class="inv-s" class:on data-cause-finding={s.id}>
    <div class="inv-t"><strong>{plain(s)}</strong></div>
    <p class="inv-n">{#if fact.text}<span class="inv-num" title={fact.hint || undefined}>{fact.text}</span>{#if s.firstSeen !== null}{', '}{/if}{/if}{#if s.firstSeen !== null}{T.fromTime(box(s.firstSeen))}{/if}</p>
    {#if next !== null || d}
      <p><strong class="nx">{T.next}</strong>
        {#if !next && d}{@render doorway(s, d)}
        {:else if s.id === 'hostCpu'}<button type="button" class="link" data-cause-programs onclick={onPrograms}>{T.openPrograms}</button>
        {:else}{next}{/if}
      </p>
    {/if}
    <div class="inv-acts">
      <button type="button" class="secondary-button" data-cause-chart={s.id} aria-pressed={on} aria-label={T.actionFor(on ? T.clearMarks : T.chart, plain(s))} onclick={() => onMark(s)}>
        <svg class="ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M1 1v14h14M4 11l3-4 3 2 4-6" fill="none" stroke="currentColor" stroke-width="1.6" /></svg> {on ? T.clearMarks : T.chart}
      </button>
      <button type="button" class="quiet-button" data-cause-details={s.id} aria-expanded={open} aria-label={T.actionFor(open ? T.hideDetails : T.details, plain(s))} onclick={() => toggle(s.id)}>{open ? T.hideDetails : T.details}</button>
      {#if next && d}{@render doorway(s, d)}{/if}
    </div>
    {#if open}
      {@const x = causeDetails(s, sourcePlain)}
      {@const timing = causeTiming(s)}
      {@const files = causeCrashFiles(s, dumps)}
      <div class="inv-more" data-cause-more={s.id}>
        {#if x.more}<p>{x.more}</p>{/if}
        {#if x.queryCode}<p class="muted">{T.queryCode} <code>{x.queryCode}</code></p>{/if}
        {#if s.id === 'appPool'}<p><button type="button" class="secondary-button" data-cause-events onclick={onEvents}>{T.seeEvents}</button></p>{/if}
        {#if x.bars.length}
          <ul class="bars">
            {#each x.bars as b, i (i)}<li><time>{hm(b.t)}</time><span class="b"><i style:width={Math.max(0, Math.min(100, b.v / x.top * 100)).toFixed(0) + '%'}></i></span><span class="num" title={T.exact(b.v, x.unit)}>{Math.round(b.v)} {x.unit}</span></li>{/each}
          </ul>
        {/if}
        {#if x.lines.length}
          <ul class="inv-read">{#each x.lines as l, i (i)}<li><time>{hm(l.t)}</time><span>{l.say}</span></li>{/each}</ul>
        {/if}
        {#if files.names.length}<p class="inv-file" data-cause-file>{T.crashFile(files.names, files.more)}</p>{/if}
        {#if x.cut}<p class="muted">{T.cutReadings(x.cut.shown, x.cut.total)}</p>{/if}
        {#if timing}<p class="muted">{timing}</p>{/if}
      </div>
    {/if}
  </li>
{/snippet}

<div class="cause" data-bbc-cause data-cause-status={run.error ? 'error' : run.status} bind:this={root}>
  {#if run.status === 'first'}
    <div class="inv-start">
      <h3 id="inv-h" tabindex="-1">{T.firstTitle}</h3>
      {#if run.lost}<p class="inv-note" role="status" data-cause-cleared>{T.cleared(box(run.lost.startMs), box(run.lost.endMs))}</p>{/if}
      <p class="bbc-note"><span class="mouse">{T.firstDrag}</span><span class="touch">{T.firstTouch}</span></p>
      {@render form()}
      <p class="bbc-note">{T.thenChecks(CAUSE_COUNT)}</p>
    </div>
  {:else}
    {@render form()}
    {#if run.error}
      <!-- A wrong time in the boxes: no answer for another time is shown. -->
    {:else if run.status === 'loading'}
      <p class="bbc-note" role="status" data-cause-loading>{T.checking(CAUSE_COUNT)}</p>
      <button type="button" class="secondary-button inv-stop" data-cause-stop onclick={() => run.stop()}>{T.stop}</button>
    {:else if run.status === 'failed'}
      <div class="inline-error" role="alert" data-cause-failed>
        <span id="inv-h" tabindex="-1">{T.failed}</span>
        <button type="button" class="primary-button" data-cause-retry onclick={() => run.retry()}>{T.retry}</button>
      </div>
      <p class="bbc-note">{T.failedHint}</p>
    {:else if run.status === 'toolong'}
      <div class="inv-note" role="alert" data-cause-toolong>
        <span id="inv-h" tabindex="-1">{T.tooLong}</span>
        <button type="button" class="primary-button" data-cause-last24 onclick={onLast24}>{T.last24}</button>
      </div>
    {:else if a && groups && lead && run.win}
      {@const n = groups.named.length}
      <div class="inv-head">
        <h3 id="inv-h" tabindex="-1" data-cause-title>{causeTitle(a, lastReadingMs) + ' '}{#if !n || run.late}<span class="when" data-cause-when>{T.span(box(a.startMs), box(a.endMs))}</span>{' '}{/if}<button type="button" class="why" data-cause-compare aria-expanded={run.compareOpen} aria-label={T.compareLabel} onclick={() => { run.compareOpen = !run.compareOpen; }}>?</button>
</h3>
        {#if n}<p class="bbc-note">{T.notProof}</p>{/if}
        {#if run.compareOpen && Number.isFinite(a.compareStartMs) && Number.isFinite(a.compareEndMs)}<p class="bbc-note" data-cause-compared>{T.compared(box(a.compareStartMs), box(a.compareEndMs))}</p>{/if}
        {#if causeShortened(a.startMs, chosenStartMs, firstReadingMs) && firstReadingMs !== null}<p class="bbc-note" data-cause-coverage>{T.coverage(box(firstReadingMs), box(a.startMs), box(a.endMs))}</p>{/if}
        {#if a.endMs - a.startMs > LONG_WINDOW_MS}<p class="inv-tip">{T.pickSlowPart}</p>{/if}
        {#if n >= 2 && !sql && !a.unread}<p class="inv-lead" data-cause-lead>{lead.linked ? T.startWith(lead.lead.length) : T.earliestFirst}</p>{/if}
      </div>

      {#if sql === 'off'}
        <div class="inv-note" role="status" data-cause-note="sql-off"><span>{T.sqlOff}</span>{#if onOpenRecord}<button type="button" class="secondary-button" data-cause-record onclick={onOpenRecord}>{T.whatToRecord}</button>{/if}</div>
      {:else if sql === 'locked'}
        <div class="inv-note" role="status" data-cause-note="sql-locked"><span>{T.sqlLocked}</span></div>
      {/if}
      {#if a.unread}
        <div class="inv-note" role="status" data-cause-note="partial"><span>{T.partial}</span><button type="button" class="secondary-button" data-cause-retry onclick={() => run.retry()}>{T.retry}</button></div>
      {/if}
      {#if stopped}
        <div class="inv-note" role="status" data-cause-note="stopped">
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
        <div class="inv-note good" role="status" data-cause-note="quiet">
          <span>{T.readInFull(groups.ruled.length, total, groups.cannot.length)}</span>
          {#if stopped}<!-- a stopped recorder has no longer range to offer -->
          {:else if whole}<span>{T.longerRange}</span>
          {:else}<button type="button" class="secondary-button" data-cause-whole onclick={() => run.whole(range)}>{T.wholeRange}</button>{/if}
        </div>
      {/if}

      {#if n}
        <ul class="inv-list" data-cause-list="lead">{#each lead.lead as s (s.id)}{@render card(s)}{/each}</ul>
        {#if run.more && lead.rest.length}
          <p class="inv-lead">{T.alsoStoodOut}</p>
          <ul class="inv-list" data-cause-list="rest">{#each lead.rest as s (s.id)}{@render card(s)}{/each}</ul>
        {/if}
        {#if lead.rest.length}<button type="button" class="secondary-button" data-cause-more-toggle aria-expanded={run.more} onclick={() => { run.more = !run.more; }}>{run.more ? T.showFewer : T.showMore(lead.rest.length)}</button>{/if}
      {/if}

      {#if groups.cannot.length}
        <details class="inv-fold" data-cause-fold="cannot">
          <summary>{T.cannotTell(groups.cannot.length)}</summary>
          <ul>
            {#if unrecorded}
              <li><span class="i-un" aria-hidden="true">–</span><div>{T.allChecks(groups.cannot.length)}: <span class="muted">{T.notRunning}</span></div></li>
            {:else}
              {#each groups.cannot as s (s.id)}<li data-cause-check-id={s.id} data-cause-reason={s.reason}><span class="i-un" aria-hidden="true">–</span><div title={s.why}>{area(s)}: <span class="muted">{causeWhy(s, sql === 'off', !!a.unread)}</span></div></li>{/each}
            {/if}
          </ul>
        </details>
      {/if}
      {#if groups.ruled.length}
        <details class="inv-fold" data-cause-fold="ruled">
          <summary>{T.ruledOut(groups.ruled.length)}</summary>
          <ul>{#each groups.ruled as s (s.id)}<li data-cause-check-id={s.id}><span class="i-ok" aria-hidden="true">✓</span><div title={s.why}>{area(s)}: <span class="muted">{Object.hasOwn(CAUSE_OUT, s.id) ? CAUSE_OUT[s.id] : s.why}</span></div></li>{/each}</ul>
        </details>
      {/if}
    {/if}
  {/if}
</div>
<!-- Said to a screen reader when a result came and the focus stayed where it was. It is not drawn. -->
<p class="visually-hidden" role="status" aria-live="polite" data-cause-said>{said}</p>

<style>
  /* The look is the approved prototype's (docs/prototypes/blackbox-investigate, layout A), class for class, so the fidelity gate
     compares each part. Its corners are 4 px. The parts are spaced as the side column spaces them in the prototype. */
  .cause { display: flex; flex-direction: column; gap: var(--space-3); min-width: 0; --radius-sm: 4px; }
  .cause h3, .cause p, .cause ul { margin: 0; }
  :where(.cause) ul { padding: 0; }
  .cause h3 { font-weight: 700; letter-spacing: normal; }
  .cause ul { list-style: none; }
  .cause [tabindex='-1']:focus { outline: none; }
  .cause :global(.primary-button), .cause :global(.secondary-button), .cause :global(.quiet-button) { transition: none; }
  .bbc-note { color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .muted { color: var(--text-2); }
  .inv-form { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: end; }
  .inv-form label { display: grid; gap: 2px; font-size: 12px; color: var(--text-2); }
  .inv-form input { width: 76px; padding: 5px 8px; font-size: 13px; color: var(--text); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-variant-numeric: tabular-nums; }
  .inv-form.dated input { width: 112px; }
  .inv-form input[aria-invalid='true'] { border-color: var(--bad); }
  .inv-form .bbc-note { width: 100%; }
  .inv-err { width: 100%; color: var(--bad); font-size: 13px; }
  .inv-start { display: grid; gap: var(--space-3); justify-items: start; }
  .inv-start h3 { font-size: 16px; }
  .inv-head { display: grid; gap: 2px; }
  .inv-head h3 { font-size: 17px; line-height: 1.3; }
  .when { margin-left: 6px; color: var(--text-2); font-size: 13px; font-weight: 400; }
  .why { width: 20px; height: 20px; margin-left: 4px; padding: 0; vertical-align: 2px; color: var(--text-2); background: transparent; border: 1px solid var(--control-line); border-radius: 50%; font-size: 12px; line-height: 1; }
  .inv-lead { color: var(--text); font-size: 13px; }
  .inv-tip { color: var(--text-2); font-size: 12.5px; }
  .inv-list { display: grid; gap: var(--space-2); }
  .inv-s { display: grid; gap: 5px; padding: 9px 11px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .inv-s.on { background: var(--surface-2); border-color: var(--accent); }
  .inv-s strong { font-size: 14px; font-weight: 600; line-height: 1.35; }
  .inv-s p { color: var(--text-2); font-size: 13px; }
  .inv-t { display: flex; flex-wrap: wrap; gap: 4px 8px; align-items: baseline; justify-content: flex-start; }
  .inv-num { color: var(--text); font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .nx { color: var(--text); font-size: 13px; }
  .link { padding: 0; color: var(--accent); background: transparent; border: 0; font-size: 13px; text-decoration: underline; text-underline-offset: 2px; }
  .inv-logs { min-height: 24px; font-size: 12.5px; }
  .inv-acts { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
  .inv-acts .secondary-button { padding: 3px 10px; font-size: 12px; }
  .ico { width: 13px; height: 13px; margin-right: 3px; vertical-align: -2px; }
  .inv-more { display: grid; gap: 6px; padding-top: 6px; border-top: 1px solid var(--line); font-size: 12.5px; }
  .inv-s .inv-more p { color: var(--text); }
  .inv-s .inv-more .muted { color: var(--text-2); font-size: 12px; }
  .inv-more code, .inv-file { overflow-wrap: anywhere; }
  .inv-more .secondary-button { padding: 6px 12px; font-size: 13px; }
  .bars { display: grid; gap: 3px; font-size: 12.5px; }
  .bars li { display: grid; grid-template-columns: 44px 1fr 52px; gap: 8px; align-items: center; }
  .b { height: 8px; overflow: hidden; background: var(--surface-2); border: 1px solid var(--line); border-radius: 3px; }
  .b i { display: block; height: 100%; background: var(--warn); }
  .num { text-align: right; }
  .cause time, .num { font-variant-numeric: tabular-nums; }
  .inv-read { display: grid; gap: 3px; padding-top: 4px; border-top: 1px solid var(--line); font-size: 12.5px; }
  .inv-read li { display: grid; grid-template-columns: 44px 1fr; gap: 6px; }
  .inv-fold { padding-top: var(--space-2); border-top: 1px solid var(--line); }
  /* The fold's marker is the browser's own triangle here, as approved; the app's usual chevron is taken off. */
  .inv-fold > summary { display: list-item; min-height: 24px; font-size: 13px; font-weight: 600; cursor: pointer; list-style: disclosure-closed inside; }
  .inv-fold[open] > summary { list-style-type: disclosure-open; }
  .inv-fold > summary::before { content: none; }
  .inv-fold ul { display: grid; gap: var(--space-2); padding: var(--space-2) 0 0; }
  .inv-fold li { display: grid; grid-template-columns: 18px 1fr; gap: 6px; font-size: 13px; }
  .i-ok { color: var(--tone-ok); font-weight: 700; }
  .i-un { color: var(--pending); font-weight: 700; }
  .inv-note { display: flex; flex-wrap: wrap; gap: 6px 10px; align-items: center; padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 4px solid var(--warn); font-size: 13px; }
  .inv-note.good { border-left-color: var(--tone-ok); }
  .inline-error { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 0; overflow-wrap: normal; }
  .inv-stop { width: auto; justify-self: start; align-self: flex-start; }
  .touch { display: none; }
  .why:focus-visible, .link:focus-visible, .inv-fold > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  @media (max-width: 639px) {
    .mouse { display: none; }
    .touch { display: inline; }
    .cause .secondary-button, .cause .primary-button, .inv-acts .secondary-button, .inv-form input { min-height: 40px; }
    /* The quiet buttons (Details) keep their own height here, as approved; the app's phone rule would make them 44 px. */
    .cause .quiet-button { min-height: 0; }
    .link { min-height: 28px; }
  }
</style>
