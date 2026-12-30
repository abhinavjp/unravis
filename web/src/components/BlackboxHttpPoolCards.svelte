<script lang="ts">
  import { tick } from 'svelte';
  import { chartTime } from '../lib/chartTime';
  import type { SeriesAnswer, SeriesPoint } from '../lib/blackboxSeries';
  import {
    FIRST_POOLS, HTTP_FIELDS, HTTP_MACHINE, MAX_POOLS, POOL_COLORS, POOL_DASHES, ageCaptionHolds, ageGapNote, stripUnit, firstPools, flatZero, httpPoolsModel, lineStats,
    machineState, noIis, noReading, num, poolStatus, queueingPools, sharesQueue, sitesWords, unitWords, valueAt, type PoolField
  } from '../lib/blackboxHttpPools';
  import { HTTP_POOL_TEXT as T } from '../lib/copy/blackboxHttpPoolsCopy';
  import { BBC_TEXT as CT } from '../lib/copy/blackboxChartsCopy';

  // The "Waiting requests per pool" cards of Open charts (BL-1003, BL-AUD-077), as the approved prototype draws them
  // (web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html): the busiest five pools on four small strips, a status line in
  // plain words, a chooser past five pools, and a second card for the three machine-wide lines (BL-1003 D-1 A). It reads the
  // same series answer as the rest of the charts view: nothing is read here. A bucket with no reading is a gap, never a zero.
  let { answer, zone, log = false, range }: { answer: SeriesAnswer; zone: string; log?: boolean; range: string } = $props();

  const model = $derived(httpPoolsModel(answer));
  const t0 = $derived(model.times[0] ?? Date.parse(answer.start));
  const tN = $derived(model.times[model.times.length - 1] ?? Date.parse(answer.end));
  const lastBucket = $derived.by(() => {
    const last = answer.last ? Date.parse(answer.last) : NaN;
    if (!Number.isFinite(last) || !model.bucketMs) return null;
    return t0 + Math.floor((last - t0) / model.bucketMs) * model.bucketMs;
  });
  const withDate = $derived(chartTime(t0, zone, { time: false }) !== chartTime(tN, zone, { time: false }));
  const when = (ms: number) => chartTime(ms, zone, { seconds: false, zone: false, date: withDate });

  let sel = $state<string[] | null>(null);
  let mark = $state<string | null>(null);
  let thin = $state(false);
  let only = $state(false);
  let onlyAnswer = $state('');
  let help = $state(false);
  let expanded = $state<Record<string, boolean>>({});
  let copied = $state('');
  let width = $state(0);
  let hover = $state<Record<string, string>>({});
  let chooser = $state<HTMLDialogElement | null>(null);
  let chooserPick = $state<string[]>([]);
  let chooserFrom: HTMLElement | null = null;

  const chosen = $derived(sel ?? firstPools(model));
  const drawn = $derived(model.pools.filter((p) => chosen.includes(p.name)));
  const many = $derived(model.pools.length > FIRST_POOLS);
  const status = $derived(poolStatus(model, when, range, lastBucket));

  function toggleOnly() {
    only = !only;
    if (!only) { sel = null; onlyAnswer = ''; thin = false; mark = null; return; }
    const q = queueingPools(model, range);
    sel = q.names; onlyAnswer = q.answer; thin = false; mark = null;
  }
  function showAll() { only = false; onlyAnswer = ''; sel = null; thin = false; mark = null; }
  async function openChooser(e: MouseEvent) {
    chooserFrom = e.currentTarget as HTMLElement;
    chooserPick = [...chosen];
    await tick();
    chooser?.showModal();
  }
  function closeChooser(apply: boolean) {
    if (apply) { sel = [...chooserPick]; thin = false; only = false; onlyAnswer = ''; }
    chooser?.close();
    chooserFrom?.focus();
  }
  function togglePick(name: string) {
    chooserPick = chooserPick.includes(name) ? chooserPick.filter((n) => n !== name) : chooserPick.length >= MAX_POOLS ? chooserPick : [...chooserPick, name];
  }
  async function copy(text: string, which: string) {
    try { await navigator.clipboard.writeText(text); copied = which; } catch { copied = ''; }
  }

  /* ---------------------------------------------------------------- drawing */
  type DrawLine = { name: string; pts: SeriesPoint[]; color: string; dash: string; thin: boolean; dim: boolean };
  const L = 40, R = 12, TOP = 8, H = 90;
  const W = $derived(Math.max(280, Math.min(920, width || 720)));
  const pw = $derived(W - L - R);
  const x = (t: number) => L + (tN > t0 ? ((t - t0) / (tN - t0)) * pw : 0);
  const niceMax = (v: number) => [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000].find((s) => s >= v) ?? Math.ceil(v);
  function scale(lines: DrawLine[]) {
    const hi = niceMax(Math.max(1, ...lines.flatMap((l) => l.pts.map((p) => p[1]))));
    if (log) {
      const top = Math.max(1, Math.log10(hi));
      return { hi, y: (v: number) => TOP + H - (Math.log10(Math.max(1, v)) / top) * H, ticks: [1, 10, 100, 1000].filter((t) => t <= hi) };
    }
    return { hi, y: (v: number) => TOP + H - (v / hi) * H, ticks: [0, hi / 2, hi] };
  }
  function path(pts: SeriesPoint[], y: (v: number) => number): string {
    let d = '', prev: number | null = null;
    for (const p of pts) {
      if (log && p[1] <= 0) { prev = null; continue; }
      const gap = prev === null || p[0] - prev > model.bucketMs;
      d += (gap ? 'M' : 'L') + x(p[0]).toFixed(1) + ',' + y(p[1]).toFixed(1) + ' ';
      prev = p[0];
    }
    return d;
  }
  const hiddenZeros = (lines: DrawLine[]) => (log ? lines.reduce((n, l) => n + l.pts.filter((p) => p[1] <= 0).length, 0) : 0);
  function poolLines(f: string): DrawLine[] {
    const out: DrawLine[] = [];
    if (thin) for (const p of model.pools) if (!chosen.includes(p.name)) out.push({ name: p.name, pts: p.series[f] ?? [], color: 'var(--text-2)', dash: '', thin: true, dim: false });
    drawn.forEach((p, i) => out.push({ name: p.name, pts: p.series[f] ?? [], color: POOL_COLORS[i % POOL_COLORS.length], dash: POOL_DASHES[i % POOL_DASHES.length], thin: false, dim: mark !== null && mark !== p.name }));
    return out;
  }
  const machineLines = (f: string): DrawLine[] => [{ name: T.thisServer, pts: model.machine[f] ?? [], color: POOL_COLORS[0], dash: '', thin: false, dim: false }];
  function onMove(e: PointerEvent, id: string, lines: DrawLine[]) {
    const box = (e.currentTarget as SVGElement).getBoundingClientRect();
    const px = ((e.clientX - box.left) / Math.max(1, box.width)) * W;
    if (!model.times.length || px < L) return;
    const i = Math.min(model.times.length - 1, Math.max(0, Math.round(((px - L) / pw) * (model.times.length - 1))));
    const t = model.times[i];
    const parts = lines.filter((l) => !l.thin).map((l) => { const v = valueAt(l.pts, t); return l.name + ' ' + (v === null ? '-' : num(v)); });
    hover = { ...hover, [id]: when(t) + ': ' + parts.join(', ') };
  }
  const fmt = (v: number | null) => (v === null ? '-' : num(v));
</script>

{#snippet strip(id: string, f: PoolField, lines: DrawLine[], unit: string | undefined, caption: boolean, gap: string | null)}
  {@const real = lines.filter((l) => !l.thin)}
  {@const zero = flatZero(real.map((l) => l.pts))}
  {@const none = noReading(real.map((l) => l.pts))}
  {#if zero && !expanded[id]}
    <section class="strip cz" aria-labelledby={'hpc-h-' + id}>
      <div class="cz-row"><h4 id={'hpc-h-' + id}>{f.title}</h4><span class="cz-msg">{f.zeroMsg}</span>
        <button type="button" class="linkish" data-testid="bb-httpq-expand" data-strip={id} aria-expanded="false" onclick={() => { expanded = { ...expanded, [id]: true }; }}>{T.showChart}</button></div>
    </section>
  {:else}
    {@const sc = scale(lines)}
    <section class="strip" aria-labelledby={'hpc-h-' + id}>
      <div class="st-head"><h4 id={'hpc-h-' + id}>{f.title}</h4><span class="unit">{unitWords(unit)}</span>
        {#if zero}<button type="button" class="linkish" data-testid="bb-httpq-expand" data-strip={id} aria-expanded="true" onclick={() => { expanded = { ...expanded, [id]: false }; }}>{T.hideChart}</button>{/if}</div>
      {#if f.sub}<p class="sub">{f.sub}</p>{/if}
      {#if none && caption}
        <p class="empty-cap" data-testid="bb-httpq-empty-cap">{T.capEmpty}</p>
      {:else}
        <div class="hover-read" aria-live="polite">{hover[id] ?? ''}</div>
        <svg width="100%" viewBox={'0 0 ' + W + ' ' + (TOP + H + 4)} role="img" aria-label={T.plotLabel(f.title, real.map((l) => l.name).join(', '))}
          data-testid="bb-httpq-plot" data-strip={id} onpointermove={(e) => onMove(e, id, lines)} onpointerleave={() => { hover = { ...hover, [id]: '' }; }}>
          {#each sc.ticks as t (t)}
            <line class="gl" x1={L} x2={W - R} y1={sc.y(t)} y2={sc.y(t)} />
            <text class="ax" x={L - 6} y={sc.y(t) + 4} text-anchor="end">{num(t)}</text>
          {/each}
          {#each lines as l (l.name + (l.thin ? ':thin' : ''))}
            <path class:thin={l.thin} class="ln" d={path(l.pts, sc.y)} stroke={l.color} stroke-dasharray={l.dash} stroke-width={l.thin ? 1 : mark === l.name ? 3.5 : 2} opacity={l.dim ? 0.3 : 1} fill="none" />
          {/each}
        </svg>
        {#if hiddenZeros(real)}<p class="note">{T.logHidden(hiddenZeros(real))}</p>{/if}
        {#if gap}<p class="perf">{gap}</p>{/if}
      {/if}
      {#if !(none && caption)}
        <details class="num" data-testid="bb-httpq-numbers" data-strip={id}><summary>{T.numbers}</summary>
          <p class="counter-name">{T.counterName}{f.counter}</p>
          <table>
            <thead><tr><th scope="col">{T.colLine}</th><th scope="col">{T.colLast}</th><th scope="col">{T.colAvg}</th><th scope="col">{T.colLow}</th><th scope="col">{T.colHigh}</th><th scope="col">{T.colHighAt}</th></tr></thead>
            <tbody>
              {#each real as l (l.name)}
                {@const s = lineStats(l.pts, lastBucket)}
                <tr><td>{l.name}</td><td>{fmt(s.last)}</td><td>{fmt(s.avg)}</td><td>{fmt(s.low)}</td><td>{fmt(s.high)}</td><td>{s.highAt === null ? '-' : when(s.highAt)}</td></tr>
              {/each}
            </tbody>
          </table>
        </details>
      {/if}
    </section>
  {/if}
{/snippet}

<div class="hpc" data-testid="bb-httpq" bind:clientWidth={width}>
  {#if noIis(answer, model)}
    <section class="card"><div class="status idle" role="status" data-testid="bb-httpq-noiis"><div><h4>{T.noIisTitle}</h4><p>{T.noIisText}</p></div></div></section>
  {:else if model.unreadable}
    <section class="card" aria-labelledby="hpc-c1t"><div class="card-head"><h3 id="hpc-c1t">{T.poolsTitle}</h3></div><p class="cap">{T.intro}</p>
      <div class="status warn" role="status" data-testid="bb-httpq-unread"><div><h4>{T.notReadPools}</h4><p>{T.notReadText}</p></div></div></section>
  {:else if model.present}
    <div class="tools">
      <button type="button" class="secondary-button" data-testid="bb-httpq-only" aria-pressed={only} onclick={toggleOnly}>{T.quick(only)}</button>
    </div>
    {#if model.pools.length}
      <section class="card" aria-labelledby="hpc-c1t">
        <div class="card-head"><h3 id="hpc-c1t">{T.poolsTitle}</h3>
          <button type="button" class="hp-btn" data-testid="bb-httpq-help" aria-expanded={help} aria-label={T.helpLabel} title={T.helpLabel} onclick={() => { help = !help; }}>?</button></div>
        {#if help}
          <div class="hp" role="group" aria-label={T.helpTitle}><h4>{T.helpTitle}</h4>{#each T.help as p (p)}<p>{p}</p>{/each}
            <button type="button" class="secondary-button" data-testid="bb-httpq-help-close" onclick={() => { help = false; }}>{T.gotIt}</button></div>
        {/if}
        <p class="cap">{T.intro}</p>
        {#if onlyAnswer}<div class="answer" role="status" data-testid="bb-httpq-answer"><span>{onlyAnswer}</span>
          <button type="button" class="secondary-button" data-testid="bb-httpq-showall" onclick={showAll}>{T.showAll}</button></div>{/if}
        <div class="status {status.tone}" role="status" data-testid="bb-httpq-status" data-tone={status.tone}><div><h4>{status.head}</h4>{#each status.lines as p (p)}<p>{p}</p>{/each}</div></div>
        <!-- The answer carried fewer lines than were recorded: a pool or a line may be missing from these strips (the charts' own words). -->
        {#if answer.truncated}<p class="cap" data-testid="bb-httpq-cut">{CT.truncated}</p>{/if}
        <div class="legend">
          {#each drawn as p, i (p.name)}
            {@const sz = p.series.currentQueueSize ?? []}
            {@const tail = sz[sz.length - 1]}
            {@const now = tail && (lastBucket === null || tail[0] >= lastBucket) ? tail[1] : null}
            <button type="button" class="pl" data-testid="bb-httpq-mark" data-pool={p.name} aria-pressed={mark === p.name} title={sharesQueue(p) ? T.multiNote : undefined}
              onclick={() => { mark = mark === p.name ? null : p.name; }}>
              <svg viewBox="0 0 44 12" aria-hidden="true"><path d="M2 6 H42" stroke={POOL_COLORS[i % POOL_COLORS.length]} stroke-width="3" stroke-dasharray={POOL_DASHES[i % POOL_DASHES.length]} fill="none" stroke-linecap="round" /></svg>
              <span class="nm">{p.name}{#if sitesWords(p)} <span class="sites">{sitesWords(p)}</span>{/if}</span>
              <span class="nums">{now === null ? T.noReadingNow : T.now(num(now))}{p.peak > (now ?? 0) ? T.peak(num(p.peak)) : ''}</span>
            </button>
          {/each}
        </div>
        {#if many}
          <div class="lg-tools">
            <button type="button" class="secondary-button" data-testid="bb-httpq-choose" onclick={openChooser}>{T.choose(drawn.length, model.pools.length)}</button>
            <button type="button" class="secondary-button" data-testid="bb-httpq-thin" aria-pressed={thin} onclick={() => { thin = !thin; }}>{T.thin}</button>
          </div>
        {/if}
        {#each HTTP_FIELDS as f, idx (f.f)}
          {@render strip('p' + idx, f, poolLines(f.f), stripUnit(model, f.f), f.f === 'maxQueueItemAge' && ageCaptionHolds(model, chosen), f.f === 'maxQueueItemAge' ? ageGapNote(model, chosen) : null)}
        {/each}
      </section>
    {/if}
    {#if Object.keys(model.machine).length}
      <section class="card" aria-labelledby="hpc-c2t" data-testid="bb-httpq-machine">
        <div class="card-head"><h3 id="hpc-c2t">{T.machineTitle}</h3></div>
        <p class="cap">{T.machineCap}</p>
        <p class="note" data-testid="bb-httpq-integrated">{T.machineNote}</p>
        {#if machineState(model) === 'zero'}
          <div class="status good" role="status"><div><h4>{T.machineZero}</h4><p class="sub">{T.machineZeroSub}</p></div></div>
        {:else if machineState(model) === 'unread'}
          <div class="status warn" role="status"><div><h4>{T.machineUnread}</h4></div></div>
        {:else}
          <div class="status warn" role="status"><div><h4>{T.machineSome}</h4></div></div>
        {/if}
        {#each HTTP_MACHINE as f, idx (f.f)}
          {#if model.machine[f.f]}{@render strip('m' + idx, f, machineLines(f.f), model.machineUnits[f.f], false, null)}{/if}
        {/each}
      </section>
    {/if}
    <details class="cmd" data-testid="bb-httpq-doors"><summary>{T.cmd}</summary>
      {#each [[T.cmdCli, T.cli, 'cli'], [T.cmdMcp, T.mcp, 'mcp'], [T.cmdCode, T.code, 'code']] as d (d[2])}
        <div class="door"><b>{d[0]}</b> <code>{d[1]}</code>
          <button type="button" class="quiet-button" data-httpq-copy={d[2]} onclick={() => copy(d[1], d[2])}>{copied === d[2] ? T.copied : T.copy}</button></div>
      {/each}
      <p class="cap">{T.cmdNote}</p>
    </details>
  {/if}

  <dialog class="chooser" bind:this={chooser} aria-labelledby="hpc-cht" onclose={() => chooserFrom?.focus()}>
    <div class="dlg-head"><h2 id="hpc-cht">{T.chooseTitle}</h2>
      <button type="button" class="quiet-button" data-testid="bb-httpq-chooser-close" aria-label={T.close} onclick={() => closeChooser(false)}>&times;</button></div>
    <p class="cap">{T.chooseSum(MAX_POOLS)}</p>
    <div class="pk" role="group" aria-label={T.chooseTitle}>
      {#each model.pools as p (p.name)}
        <label><input type="checkbox" data-testid="bb-httpq-pick" data-pool={p.name} checked={chooserPick.includes(p.name)}
          disabled={!chooserPick.includes(p.name) && chooserPick.length >= MAX_POOLS} onchange={() => togglePick(p.name)} /> {p.name}{#if sitesWords(p)} <span class="sites">{sitesWords(p)}</span>{/if}</label>
      {/each}
    </div>
    <div class="dlg-foot">
      <button type="button" class="secondary-button" data-testid="bb-httpq-busiest5" onclick={() => { chooserPick = firstPools(model); }}>{T.busiest5}</button>
      <button type="button" class="primary-button" data-testid="bb-httpq-chooser-done" onclick={() => closeChooser(true)}>{T.done}</button>
    </div>
  </dialog>
</div>

<style>
  .hpc { display: grid; gap: var(--space-3); margin-top: var(--space-3); }
  .card { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: var(--space-3); background: var(--surface); display: grid; gap: var(--space-2); }
  .card-head { display: flex; align-items: center; gap: var(--space-2); }
  .card-head h3 { margin: 0; font-size: 15px; }
  .cap, .sub, .note, .perf, .counter-name { margin: 0; font-size: 12.5px; color: var(--text-2); }
  .status { border-left: 3px solid var(--line); padding: 4px var(--space-2); }
  .status h4 { margin: 0; font-size: 13.5px; }
  .status p { margin: 2px 0 0; font-size: 12.5px; }
  .status.bad { border-color: var(--bad); }
  .status.warn { border-color: var(--warn); }
  .status.good { border-color: var(--tone-ok); }
  .status.idle { border-color: var(--pending); }
  .legend { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .pl { display: inline-flex; align-items: center; gap: 6px; font: inherit; font-size: 12.5px; background: var(--surface); color: var(--text); border: 1px solid var(--line); border-radius: var(--radius-sm); padding: 3px 8px; cursor: pointer; }
  .pl[aria-pressed='true'] { border-color: var(--accent); }
  .pl svg { width: 30px; height: 10px; }
  .sites, .nums { color: var(--text-2); }
  .lg-tools, .tools, .answer, .dlg-foot, .dlg-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .strip { display: grid; gap: 4px; }
  .st-head, .cz-row { display: flex; align-items: baseline; gap: var(--space-2); }
  .strip h4 { margin: 0; font-size: 13px; }
  .unit, .cz-msg { font-size: 12px; color: var(--text-2); }
  .linkish { font: inherit; font-size: 12px; background: none; border: 0; padding: 0; color: var(--accent); text-decoration: underline; cursor: pointer; }
  .hover-read { min-height: 1.2em; font-size: 12px; color: var(--text-2); }
  .gl { stroke: var(--line); stroke-width: 1; }
  .ax { fill: var(--text-2); font-size: 10px; }
  .ln.thin { opacity: 0.5; }
  .empty-cap { margin: 0; font-size: 12.5px; color: var(--text-2); font-style: italic; }
  .num table { border-collapse: collapse; font-size: 12px; }
  .num th, .num td { text-align: left; padding: 2px 8px 2px 0; }
  .hp { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: var(--space-2); background: var(--surface-2); }
  .hp h4 { margin: 0 0 4px; }
  .hp p { margin: 2px 0; font-size: 12.5px; }
  .hp-btn { font: inherit; width: 22px; height: 22px; border-radius: 50%; border: 1px solid var(--line); background: var(--surface); color: var(--text); cursor: pointer; }
  .door { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: 12.5px; }
  .chooser { max-width: 520px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); }
  .chooser h2 { margin: 0; font-size: 15px; flex: 1; }
  .pk { display: grid; gap: 4px; max-height: 50vh; overflow: auto; font-size: 13px; margin: var(--space-2) 0; }
  .hp-btn:focus-visible, .pl:focus-visible, .linkish:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
</style>
