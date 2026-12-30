<script lang="ts">
  // The Blackbox lanes of the Investigation timeline: one line per figure the recorder wrote, on one clock, with the
  // stretches the recorder was not running hatched and its events marked. The lanes are read from the case's own files
  // (GET /series and GET /events). Nothing here names a cause: it shows what was recorded, and "which lane moved first"
  // is a clue, not a finding. The choice of lanes (at most 10) is kept in this browser only.
  import { onDestroy, untrack } from 'svelte';
  import BlackboxLanePicker from './BlackboxLanePicker.svelte';
  import { BBL_TEXT } from '../lib/copy/bbLanesCopy';
  import { chartTime } from '../lib/chartTime';
  import { fetchBbData, caseHasBlackbox, type BbData } from '../lib/tracing/bbLanesApi';
  import {
    MAX_LANES, addLane, defaultLaneIds, eventText, firstToChange, formatLaneValue, gapSpans, laneById, laneName, laneView,
    laneWhat, readLaneChoice, removeLane, scaleLine, type LaneView
  } from '../lib/tracing/bbLanes';

  let { caseId, fromMs, toMs, zone }: { caseId: string; fromMs: number; toMs: number; zone: string } = $props();

  const STORE = 'unravis.bbLanes.v1';
  function load(): string[] {
    try { return readLaneChoice(JSON.parse(localStorage.getItem(STORE) ?? 'null')); } catch { return defaultLaneIds(); }
  }
  function save(ids: string[]): void {
    try { localStorage.setItem(STORE, JSON.stringify(ids)); } catch { /* kept for this visit only */ }
  }

  const SITE_STORE = 'unravis.bbLanes.site';
  function loadSite(): string {
    try { return localStorage.getItem(SITE_STORE) ?? ''; } catch { return ''; }
  }
  let wantedSite = $state(loadSite());
  function setSite(s: string): void {
    wantedSite = s;
    try { localStorage.setItem(SITE_STORE, s); } catch { /* kept for this visit only */ }
  }

  let present = $state<boolean | null>(null);
  let chosen = $state<string[]>(load());
  let data = $state.raw<BbData | null>(null);
  let status = $state<'idle' | 'loading' | 'ready' | 'error'>('idle');
  let width = $state(900);
  let pickerOpen = $state(false);
  let undo = $state<{ text: string; ids: string[] } | null>(null);
  let hover = $state<{ x: number; t: number } | null>(null);
  let controller: AbortController | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let retry = $state(0);

  const COLOUR: Record<string, string> = {
    host: 'var(--series-6)', sql: 'var(--series-2)', iis: 'var(--series-3)', iislog: 'var(--series-1)', redis: 'var(--series-4)',
    mem: 'var(--series-5)', net: 'var(--series-7)', log: 'var(--series-8)'
  };
  const colour = (group: string): string => COLOUR[group] ?? 'var(--series-8)';

  $effect(() => {
    const id = caseId;
    present = null;
    data = null;
    status = 'idle';
    const c = new AbortController();
    caseHasBlackbox(id, c.signal).then((v) => { present = v; }, () => { present = false; });
    return () => c.abort();
  });

  // A new read when the window, the case or the lanes change. A short wait lets a few ticks in the picker become one read.
  $effect(() => {
    const ids = [...chosen];
    const siteNow = wantedSite;
    const from = fromMs, to = toMs, id = caseId, w = Math.max(200, Math.round(width));
    void retry;
    // Nothing to read: a read that was running was cancelled by the clean-up below, so it must not leave the lanes saying "loading".
    if (present !== true || !(to > from)) { if (untrack(() => status) === 'loading') status = 'idle'; return; }
    timer = setTimeout(() => {
      controller?.abort();
      controller = new AbortController();
      const mine = controller;
      status = 'loading';
      fetchBbData(id, ids, from, to, w, mine.signal, siteNow).then(
        (d) => { if (controller === mine) { data = d; status = 'ready'; } },
        () => { if (controller === mine && !mine.signal.aborted) status = 'error'; }
      );
    }, 150);
    // A newer choice, a new window or a new case drops the waiting read and the one in flight.
    return () => {
      if (timer) clearTimeout(timer);
      timer = null;
      controller?.abort();
    };
  });

  onDestroy(() => { if (timer) clearTimeout(timer); controller?.abort(); });

  const gaps = $derived(data ? gapSpans(data.events.filter((e) => e.kind === 'recording-gap'), data.fromMs, data.toMs) : []);
  // One mark per kind and bucket, so a burst of the same entry is one line; the lines are capped so 10 lanes stay light.
  const allMarks = $derived.by(() => {
    const d = data;
    if (!d) return [];
    const seen = new Set<string>();
    const out: { start: number; text: string }[] = [];
    for (const e of d.events) {
      if (e.kind === 'recording-gap' || eventText(e.kind) === '') continue;
      const text = eventText(e.kind, e.attrs);
      const key = text + ':' + Math.floor((e.start - d.fromMs) / Math.max(1, d.bucketMs));
      if (seen.has(key)) continue;
      seen.add(key);
      out.push({ start: e.start, text });
    }
    return out;
  });
  const marks = $derived(allMarks.slice(0, 200));
  const listed = $derived(allMarks.slice(0, 50));
  const views = $derived.by((): LaneView[] => {
    const d = data;
    if (!d) return [];
    const out: LaneView[] = [];
    for (const id of chosen) {
      const def = laneById(id);
      if (!def) continue;
      const times = def.eventKind ? d.events.filter((e) => e.kind === def.eventKind).map((e) => e.start) : [];
      out.push(laneView(def, d.series.get(id), { times, fromMs: d.fromMs, toMs: d.toMs, bucketMs: d.bucketMs, present: d.present }));
    }
    return out;
  });
  const first = $derived(data ? firstToChange(views, data.fromMs, data.toMs).slice(0, 4) : []);

  /** A lane's name; an IIS log lane says which site's folder it shows. */
  const title = (v: LaneView): string => laneName(v.def.id) + (v.def.group === 'iislog' && data?.site ? ' (' + data.site + ')' : '');
  // Every time printed here names its zone (BL-748).
  const fmtTime = (ms: number): string => chartTime(ms, zone || 'UTC', { seconds: false, date: toMs - fromMs > 24 * 3600 * 1000 });
  /** The events of the bucket the pointer is in, for the hover tip. */
  const marksAt = (t: number) => {
    const b = data?.bucketMs ?? 0;
    if (!data || b <= 0) return [];
    const slot = fromMs + Math.floor((t - fromMs) / b) * b;
    return allMarks.filter((m) => m.start >= slot && m.start < slot + b).slice(0, 4);
  };
  const span = $derived(Math.max(1, toMs - fromMs));
  const xOf = (ms: number): number => ((ms - fromMs) / span) * 1000;
  const ticks = $derived([0, 1, 2, 3, 4, 5, 6].map((i) => fromMs + (span * i) / 6));

  function path(v: LaneView, h: number): string {
    const pad = 6;
    let d = '';
    let run = 0;
    // The line breaks only across a recording gap (the hatched stretch) and never joins across it.
    let last = -Infinity;
    for (const p of v.points) {
      const y = h - pad - (p.v / v.top) * (h - 2 * pad);
      // A reading whose bucket starts inside a gap but ends after it is drawn where the gap ends, so it starts the second piece
      // instead of being a lone dash inside the hatched stretch.
      const inGap = gaps.find((g) => g.from < p.t && g.to > p.t);
      const t = inGap ? inGap.to : p.t;
      const joined = run > 0 && !gaps.some((g) => g.from < t && g.to > last);
      if (!joined && run === 1) d += 'l2 0';
      d += (joined ? 'L' : 'M') + xOf(t).toFixed(1) + ' ' + y.toFixed(1);
      run = joined ? run + 1 : 1;
      last = t;
    }
    // A lone reading is drawn as a short stroke, so it can be seen.
    if (run === 1) d += 'l2 0';
    return d;
  }

  function setChosen(ids: string[], text?: string): void {
    if (text) undo = { text, ids: [...chosen] };
    chosen = ids;
    save(ids);
  }
  const hideLane = (id: string): void => setChosen(removeLane(chosen, id), BBL_TEXT.undid(laneName(id)));
  const toggle = (id: string, on: boolean): void => setChosen(on ? addLane(chosen, id) : removeLane(chosen, id));
  const reset = (): void => setChosen(defaultLaneIds(), BBL_TEXT.reset);
  function undoLast(): void {
    if (!undo) return;
    chosen = undo.ids;
    save(chosen);
    undo = null;
  }

  function move(e: PointerEvent): void {
    const plot = (e.currentTarget as HTMLElement).querySelector('.plot') ?? (e.currentTarget as HTMLElement);
    const box = plot.getBoundingClientRect();
    const f = Math.min(1, Math.max(0, (e.clientX - box.left) / Math.max(1, box.width)));
    hover = { x: f * 100, t: fromMs + f * span };
  }
  // The reading of the bucket the pointer is in. Inside a gap, or in a bucket with no reading, there is none.
  function nearest(v: LaneView, t: number): number | null {
    const b = data?.bucketMs ?? 0;
    if (b <= 0 || inGap(t)) return null;
    const slot = fromMs + Math.floor((t - fromMs) / b) * b;
    return v.points.find((p) => p.t === slot)?.v ?? null;
  }
  const inGap = (t: number): boolean => gaps.some((g) => t >= g.from && t < g.to);
</script>

{#if present}
  <section class="card bbl" aria-labelledby="bbl-h" data-testid="bbl">
    <header class="top">
      <h3 id="bbl-h">{BBL_TEXT.heading}</h3>
      {#if status !== 'error'}<span class="hint">{BBL_TEXT.summary(chosen.length, MAX_LANES)}</span>{/if}
      <span class="push">
        <button type="button" class="secondary-button" data-bbl-reset onclick={reset} title={BBL_TEXT.reset}>{BBL_TEXT.reset}</button>
        <button type="button" class="primary-button" onclick={() => { pickerOpen = true; }} data-testid="bbl-choose">{BBL_TEXT.choose}</button>
      </span>
    </header>
    <p class="hint">{BBL_TEXT.intro}</p>
    {#if undo}
      <p class="undo" role="status">{undo.text} <button type="button" class="link" data-bbl-undo onclick={undoLast}>{BBL_TEXT.undo}</button></p>
    {/if}

    <div class="bblchart" bind:clientWidth={width}>
      <div class="ticks" aria-hidden="true">{#each ticks as t, i (i)}<span style:left="{(i / 6) * 100}%" class:end={i === 6}>{fmtTime(t)}</span>{/each}{#each marks as m, i (i)}<i class="tickmark" style:left="{xOf(m.start) / 10}%">&#9650;</i>{/each}</div>
      {#if status === 'loading' && !data}
        <p class="hint" role="status">{BBL_TEXT.loading}</p>
      {:else if status === 'error'}
        <p class="problem" role="alert">{BBL_TEXT.failed} <button type="button" class="link" data-bbl-retry onclick={() => { retry += 1; }}>{BBL_TEXT.retry}</button></p>
      {:else if views.length === 0}
        <p class="hint">{BBL_TEXT.empty}</p>
      {:else}
        {#if data?.partial}<p class="hint" role="status">{BBL_TEXT.partial}</p>{/if}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="lanes" onpointermove={move} onpointerleave={() => { hover = null; }}>
          {#each views as v (v.def.id)}
            <div class="lane">
              <div class="name">
                <b title={title(v)}>{title(v)}</b>
                <small><span class="dot" style:background={colour(v.def.group)}></span>{laneWhat(v.def.id)}</small>
                <small>{scaleLine(v)}</small>
                {#if data?.pools.get(v.def.id)}<small data-bbl-pool>{BBL_TEXT.poolNote(data.pools.get(v.def.id) ?? '')}</small>{/if}
              </div>
              <div class="plot">
                {#each gaps as g, i (i)}<div class="gap" style:left="{xOf(g.from) / 10}%" style:width="{(xOf(g.to) - xOf(g.from)) / 10}%" aria-hidden="true"></div>{/each}
                <svg viewBox="0 0 1000 54" preserveAspectRatio="none" role="img" aria-label="{title(v)} over time">
                  {#if v.points.length > 0}<path d={path(v, 54)} fill="none" stroke={colour(v.def.group)} stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round" />{/if}
                  {#each marks as m, i (i)}<line x1={xOf(m.start)} x2={xOf(m.start)} y1="0" y2="54" class="mark" vector-effect="non-scaling-stroke" />{/each}
                </svg>
                <button type="button" class="rm" data-bbl-hide aria-label={BBL_TEXT.hide(laneName(v.def.id))} title={BBL_TEXT.hideTitle} onclick={() => hideLane(v.def.id)}>&times;</button>
              </div>
            </div>
          {/each}
          {#if hover}
            <div class="cross" style:left="calc(var(--lw) + (100% - var(--lw)) * {hover.x / 100})" aria-hidden="true"></div>
            <div class="tip" style:left="calc(var(--lw) + (100% - var(--lw)) * {hover.x / 100})" class:flip={hover.x > 60} aria-hidden="true">
              <b>{fmtTime(hover.t)}</b>{#if inGap(hover.t)}<span class="muted">{BBL_TEXT.gapKey}</span>{/if}
              <table><tbody>{#each views as v (v.def.id)}<tr><th scope="row">{laneName(v.def.id)}{data?.pools.get(v.def.id) ? ' (' + data.pools.get(v.def.id) + ')' : ''}:{' '}</th><td>{formatLaneValue(v.def.unit, nearest(v, hover.t))}</td></tr>{/each}</tbody></table>
              {#each marksAt(hover.t) as m, i (i)}<span><span class="tri">&#9650;</span> {fmtTime(m.start)} {m.text}</span>{/each}
            </div>
          {/if}
        </div>
        <div class="key">
          <span><i class="gapkey"></i>{BBL_TEXT.gapKey}</span>
          <span><i class="evkey"></i>{BBL_TEXT.eventKey}</span>
          <span>{BBL_TEXT.scaleKey}</span>
        </div>
        <div class="first">
          <h4>{BBL_TEXT.firstHeading}</h4>
          <p class="hint">{BBL_TEXT.firstHelp}</p>
          {#if first.length > 0}
            <ol>{#each first as f (f.id)}<li><b>{laneName(f.id)}</b> at {fmtTime(f.t)}</li>{/each}</ol>
          {:else}<p class="hint">{BBL_TEXT.firstNone}</p>{/if}
        </div>
        <div class="events">
          <h4>{BBL_TEXT.eventsHeading}</h4>
          {#if marks.length === 0}<p class="hint">{BBL_TEXT.eventsNone}</p>
          {:else}<ol>{#each listed as m, i (i)}<li><span class="tri" aria-hidden="true">&#9650;</span> <time>{fmtTime(m.start)}</time> {m.text}</li>{/each}</ol>{#if allMarks.length > listed.length}<p class="hint">{BBL_TEXT.more(allMarks.length - listed.length)}</p>{/if}{/if}
        </div>
      {/if}
    </div>
  </section>
  <BlackboxLanePicker open={pickerOpen} {chosen} {colour} sites={data?.sites ?? []} site={data?.site ?? ''} onSite={setSite} onToggle={toggle} onClose={() => { pickerOpen = false; }} />
{/if}

<style>
  .bbl { display: grid; gap: var(--space-3); padding: var(--space-4); min-width: 0; }
  .top { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; }
  h3, h4 { margin: 0; }
  .push { margin-left: auto; display: flex; gap: var(--space-2); flex-wrap: wrap; }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
  .problem { margin: 0; color: var(--bad); }
  .undo { margin: 0; font-size: var(--fs-3); }
  .link { background: none; border: 0; padding: 0; color: var(--accent); text-decoration: underline; cursor: pointer; font: inherit; }
  .bblchart { --lw: 180px; display: grid; gap: var(--space-2); min-width: 0; position: relative; }
  .ticks { position: relative; height: 18px; margin-left: var(--lw); font-size: var(--fs-2); color: var(--text-2); }
  .ticks span { position: absolute; top: 0; transform: translateX(-50%); }
  .ticks span:first-child { transform: none; }
  .ticks span.end { transform: translateX(-100%); }
  .tickmark { position: absolute; bottom: -5px; transform: translateX(-50%); color: var(--bad); font-style: normal; font-size: 9px; line-height: 1; pointer-events: none; }
  .tip table { border-collapse: collapse; }
  .tip th { text-align: left; font-weight: normal; padding: 0 var(--space-3) 0 0; }
  .tip td { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .lanes { position: relative; border-top: 1px solid var(--line); }
  .lane { display: grid; grid-template-columns: var(--lw) 1fr; border-bottom: 1px solid var(--line); min-height: 62px; }
  .name { padding: var(--space-1) var(--space-2) var(--space-1) 0; display: grid; align-content: center; gap: 1px; min-width: 0; }
  .name b { overflow-wrap: anywhere; }
  .name small { color: var(--text-2); font-size: var(--fs-2); overflow-wrap: anywhere; }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-right: 6px; }
  .plot { position: relative; min-width: 0; }
  svg { position: relative; z-index: 1; display: block; width: 100%; height: 100%; min-height: 54px; }
  .gap { position: absolute; top: 0; bottom: 0; background: repeating-linear-gradient(135deg, var(--line) 0 2px, transparent 2px 7px); opacity: 0.8; pointer-events: none; }
  .mark { stroke: var(--bad); stroke-opacity: 0.45; stroke-width: 1; }
  .rm { position: absolute; z-index: 2; top: 4px; right: 4px; width: 28px; height: 28px; min-height: 0; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text-2); cursor: pointer; }
  .cross { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--text-2); opacity: 0.6; pointer-events: none; }
  .tip { position: absolute; top: 4px; z-index: 2; display: grid; gap: 2px; padding: var(--space-2); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); font-size: var(--fs-2); pointer-events: none; max-width: 280px; transform: translateX(8px); }
  .tip.flip { transform: translateX(calc(-100% - 8px)); }
  .muted { color: var(--text-2); }
  .key { display: grid; gap: var(--space-1); color: var(--text-2); font-size: var(--fs-2); }
  .key i { display: inline-block; width: 12px; height: 10px; margin-right: 6px; vertical-align: middle; }
  .gapkey { background: repeating-linear-gradient(135deg, var(--line) 0 2px, transparent 2px 5px); opacity: 0.9; }
  .evkey { width: 2px !important; background: var(--bad); }
  .first ol, .events ol { margin: var(--space-1) 0 0; padding-left: var(--space-4); }
  .tri { color: var(--bad); font-size: var(--fs-2); }
  time { font-variant-numeric: tabular-nums; color: var(--text-2); margin-right: var(--space-2); }
  @media (max-width: 700px) { .bblchart { --lw: 120px; } .ticks span:nth-child(even) { display: none; } }
</style>
