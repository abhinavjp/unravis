<script lang="ts">
  import { chartTime } from '../lib/chartTime';
  import type { SeriesAnswer } from '../lib/blackboxSeries';
  import { cpuPieces, sqlCardView } from '../lib/blackboxSqlChecks';
  import { SQL_CHECKS_TEXT as T } from '../lib/copy/blackboxSqlChecksCopy';

  // The five SQL Server cards of Open charts (BL-1330), as the approved prototype draws them
  // (web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html). They read the same series answer as the rest of the charts view: the server
  // sends each card's latest reading in the range and what it means, or why there is none. Nothing is read here and no script is run here.
  let { answer, zone, onOpenRecord = null }: { answer: SeriesAnswer; zone: string; onOpenRecord?: (() => void) | null } = $props();

  const points = $derived(answer.sql?.cpuPoints ?? []);
  const bucketMs = $derived(answer.bucketSeconds * 1000);
  const from = $derived(Date.parse(answer.start)), to = $derived(Date.parse(answer.end));
  const withDate = $derived(chartTime(from, zone, { time: false }) !== chartTime(to, zone, { time: false }));
  const when = (ms: number) => chartTime(ms, zone, { seconds: false, zone: false, date: withDate });
  const cards = $derived((answer.sql?.checks ?? []).map((c) => sqlCardView(c, when, answer.sql?.locked, to - from)));

  let help = $state<Record<string, boolean>>({});
  let fix = $state<Record<string, boolean>>({});
  let copied = $state('');
  let width = $state(0);
  async function copy(id: string, text: string) {
    try { await navigator.clipboard.writeText(text); copied = id; } catch {
      copied = '';
      // No clipboard here: select the script so it can be copied by hand.
      const pre = document.querySelector('section[data-card="' + id + '"] pre.fix');
      if (pre) getSelection()?.selectAllChildren(pre);
    }
  }

  const H = 170;
  // The prototype draws a little narrower than the box and lets the drawing scale up to it: 6 px on a wide card, 30 px on a phone's.
  const W = $derived(Math.max(260, (width || 720) - (width && width < 454 ? 30 : 6)));
  const x = (t: number) => 34 + ((t - from) / Math.max(1, to - from)) * (W - 40);
  const y = (v: number) => 8 + ((100 - v) * (H - 30)) / 100;
  const LINES = [
    { field: 'idle', color: 'var(--idle-line)', name: T.legendIdle }, { field: 'other', color: 'var(--warn)', name: T.legendOther }, { field: 'sql', color: 'var(--accent)', name: T.legendSql }
  ] as const;
  const plot = $derived(LINES.map((l) => ({ ...l, pieces: cpuPieces(points, l.field, bucketMs) })).filter((l) => l.pieces.length));
</script>

<div class="sqc" data-testid="bb-sqlchecks">
  {#each cards as c (c.id)}
    <section class="card" aria-labelledby={'sqc-t-' + c.id} data-testid="bb-sqlcheck" data-card={c.id} data-tone={c.tone}>
      <div class="card-head"><h3 id={'sqc-t-' + c.id}>{c.title}</h3>
        <button type="button" class="help" data-testid="bb-sqlcheck-help" data-card={c.id} aria-expanded={!!help[c.id]} aria-label={T.helpLabel(c.title)} onclick={() => { help = { ...help, [c.id]: !help[c.id] }; }}>?</button></div>
      {#if help[c.id]}<p class="note">{c.help}</p>{/if}
      <div class="status {c.tone}">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="9" />
          {#if c.tone === 'good'}<path d="M8 12l3 3 5-6" />{:else if c.tone === 'idle'}<path d="M8 12h8" />{:else}<path d="M12 7v6M12 16v1" />{/if}</svg>
        <div><h4>{c.head}</h4>{#if c.text}<p>{c.text}</p>{/if}</div>
      </div>
      {#if c.action === 'record' && onOpenRecord}
        <div class="row-btns"><button type="button" class="btn" data-testid="bb-sqlcheck-record" onclick={() => onOpenRecord?.()}>{T.offButton}</button></div>
      {:else if c.action === 'fix' && c.fix}
        <div class="row-btns"><button type="button" class="btn" data-testid="bb-sqlcheck-fix" data-card={c.id} aria-expanded={!!fix[c.id]} onclick={() => { fix = { ...fix, [c.id]: !fix[c.id] }; }}>{fix[c.id] ? T.rightsHide : T.rightsButton}</button>
          {#if fix[c.id]}<button type="button" class="btn" data-testid="bb-sqlcheck-copy" data-card={c.id} onclick={() => copy(c.id, c.fix ?? '')}>{copied === c.id ? T.copied : T.copy}</button>{/if}</div>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        {#if fix[c.id]}<pre class="fix" tabindex="0" aria-label={T.fixLabel}>{c.fix}</pre>{/if}
      {/if}
      {#if c.plot}
        <div class="svgw" bind:clientWidth={width}>
          <svg viewBox={'0 0 ' + W + ' ' + H} width="100%" role="img" aria-label={T.plot} data-testid="bb-sqlcheck-plot">
            {#each [0, 50, 100] as v (v)}<line class="gl" x1="34" x2={W} y1={y(v)} y2={y(v)} /><text x="0" y={y(v) + 4}>{v}%</text>{/each}
            {#each plot as l (l.field)}
              {#each l.pieces as p, i (i)}
                {#if p.length > 1}<polyline class="ln" style:stroke={l.color} points={p.map(([t, v]) => x(t).toFixed(1) + ',' + y(v).toFixed(1)).join(' ')} />
                {:else}<circle cx={x(p[0][0])} cy={y(p[0][1])} r="2" style:fill={l.color} />{/if}
              {/each}
            {/each}
            <text x="34" y={H - 4}>{when(from)}</text><text x={W - 3} y={H - 4} text-anchor="end">{when(to)}</text>
          </svg>
        </div>
        <div class="key">{#each [...plot].reverse() as l (l.field)}<span><i style:background={l.color}></i>{l.name}</span>{/each}</div>
      {/if}
      {#if c.figures.length}
        <div class="kv">{#each c.figures as f (f.label)}<div class={f.tone ?? ''}><b>{f.value}</b><span>{f.label}</span></div>{/each}</div>
      {/if}
      {#if c.rows.length}
        <div class="scroll"><table class="tb">
          <thead><tr>{#each c.columns as h (h)}<th scope="col">{h}</th>{/each}</tr></thead>
          <tbody>{#each c.rows as r, i (i)}<tr>{#each r as cell, j (j)}<td class={cell.tone ?? ''}>{cell.text}{#if cell.small}<small>{cell.small}</small>{/if}</td>{/each}</tr>{/each}</tbody>
        </table></div>
      {/if}
      {#each c.notes as n (n)}<p class="note">{n}</p>{/each}
    </section>
  {/each}
</div>

<style>
  .sqc { display: grid; gap: var(--space-5); margin-top: var(--space-5); max-width: 938px; container-type: inline-size; }
  .card { display: grid; gap: var(--space-3); padding: var(--space-4); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--bg); min-width: 0; color: var(--text); font-size: 14px; line-height: 1.5; }
  .card-head { display: flex; align-items: center; gap: var(--space-2); }
  .card-head h3 { margin: 0; font-size: 18px; line-height: 1.25; }
  .card h3, .card h4 { letter-spacing: normal; }
  .help { width: 28px; height: 28px; min-width: 28px; min-height: 28px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; color: var(--text); font: inherit; font-size: 13px; font-weight: 600; line-height: 1; padding: 0; cursor: pointer; }
  .status { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); border: 1px solid var(--line); border-left-width: 6px; border-radius: var(--radius-sm); background: var(--surface-2); }
  .status svg { flex: none; width: 28px; height: 28px; }
  .status.good { border-left-color: var(--tone-ok); } .status.good svg { color: var(--tone-ok); }
  .status.warn { border-left-color: var(--warn); } .status.warn svg { color: var(--warn); }
  .status.bad { border-left-color: var(--bad); } .status.bad svg { color: var(--bad); }
  .status.idle { border-left-color: var(--pending); } .status.idle svg { color: var(--text-2); }
  .status h4 { margin: 0; font-size: 16px; line-height: 1.3; }
  .status p { margin: 0; font-size: 13px; color: var(--text-2); overflow-wrap: anywhere; }
  .note { margin: 0; font-size: 13px; color: var(--text); padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 4px solid var(--control-line); border-radius: var(--radius-sm); }
  .row-btns { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; color: var(--text); font: inherit; cursor: pointer; }
  .btn:hover { border-color: var(--accent); }
  .btn:focus-visible, .help:focus-visible, .fix:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .fix { margin: 0; max-height: 280px; overflow: auto; padding: var(--space-3); background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; }
  .svgw { width: 100%; min-width: 0; }
  .svgw svg { display: block; }
  .gl { stroke: var(--line); stroke-width: 1; }
  .svgw text { fill: var(--text-2); font-size: 11px; }
  .ln { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
  .key { display: flex; flex-wrap: wrap; gap: var(--space-4); font-size: 12px; color: var(--text-2); }
  .key i { display: inline-block; width: 14px; height: 3px; margin-right: 6px; vertical-align: middle; }
  .kv { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: var(--space-3); }
  .kv div { padding: var(--space-2) var(--space-3); background: var(--surface-2); border-radius: var(--radius-sm); }
  .kv b { display: block; font-size: 20px; line-height: 1.3; font-variant-numeric: tabular-nums; }
  .kv span { font-size: 12px; color: var(--text-2); }
  .kv .bad b { color: var(--bad); } .kv .warn b { color: var(--warn); }
  .scroll { overflow-x: auto; }
  .tb { width: 100%; border-collapse: collapse; font-size: 13px; }
  .tb th, .tb td { padding: 6px 8px; border-bottom: 1px solid var(--line); text-align: right; white-space: nowrap; font-family: var(--font); max-width: none; vertical-align: middle; }
  .tb th:first-child, .tb td:first-child { text-align: left; }
  .tb th { color: var(--text-2); font-weight: 600; font-size: 12px; background: none; box-shadow: none; letter-spacing: normal; text-transform: none; }
  .tb td.bad { color: var(--bad); font-weight: 600; } .tb td.warn { color: var(--warn); font-weight: 600; }
  .tb small { display: block; margin: 0; max-width: none; font-family: var(--mono); font-size: 11px; color: var(--text-2); }
  /* On a phone the prototype's cards are 2 px wider on each side than this window's other charts. */
  @media (max-width: 639px) { .sqc { margin-inline: -2px; margin-top: var(--space-4); gap: var(--space-4); } }
  @container (max-width: 480px) {
    .card { padding: var(--space-3); }
    .btn { min-height: 44px; }
    .tb th, .tb td { padding: 6px 3px; font-size: 11px; white-space: normal; }
    .tb small { font-size: 9px; }
  }
</style>
