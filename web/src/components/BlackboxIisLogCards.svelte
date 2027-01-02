<script lang="ts">
  import { tick } from 'svelte';
  import { chartTime } from '../lib/chartTime';
  import type { SeriesAnswer } from '../lib/blackboxSeries';
  import {
    IIS_FIELD, IIS_FLAG, IIS_MORE, IIS_NOTED, badgeText, defaultPicks, fieldValue, flagRuns, gapReason, iisLogModel, isCountsOnly,
    isUnreadable, isBehind, leftOutCount, showsEmpty, siteFullLabel, leftOutSentence, seriesMax, siteChip, siteNotes, siteStrips, siteSummary, siteVerdict, switchedOff,
    valueAt, windowWords, type IisShape, type IisSite, type IisStrip
  } from '../lib/blackboxIisLog';
  import { IIS_LOG_TEXT as T } from '../lib/copy/blackboxIisLogCopy';
  import IisRoutes from './BlackboxIisRoutes.svelte';

  // The "IIS request logs" group of Open charts (BL-1002, BL-AUD-076), as the approved prototype draws it
  // (web/prototype/blackbox-charts-iislog-PROTOTYPE.html): one card per website, busiest first, three small strips drawn at
  // first (requests, failed requests, response time), everything else one tick away. It reads the same series answer as the
  // rest of the charts view: nothing is read here. A bucket with no reading is a hatched gap, never a zero.
  let { id, answer, host, zone, log = false, picks = $bindable({}), onOpenRecord = null }: {
    id: string; answer: SeriesAnswer; host: string; zone: string; log?: boolean; picks?: Record<string, string[]>; onOpenRecord?: (() => void) | null;
  } = $props();

  const model = $derived(iisLogModel(answer));
  const cover = $derived(answer.groups.find((g) => g.group === 'iisLog'));
  const off = $derived(switchedOff(model, answer.last, cover));
  const t0 = $derived(model.times[0] ?? Date.parse(answer.start));
  const tN = $derived(model.times[model.times.length - 1] ?? Date.parse(answer.end));
  // The bucket of the last reading of the recording in this window: a card whose lines stop before it says "No reading".
  const lastBucket = $derived.by(() => {
    const last = answer.last ? Date.parse(answer.last) : NaN;
    if (!Number.isFinite(last) || !model.bucketMs) return null;
    return t0 + Math.floor((last - t0) / model.bucketMs) * model.bucketMs;
  });
  const firstBucket = $derived.by(() => {
    const first = answer.first ? Date.parse(answer.first) : NaN;
    if (!Number.isFinite(first) || !model.bucketMs) return t0;
    return Math.max(t0, t0 + Math.floor((first - t0) / model.bucketMs) * model.bucketMs);
  });
  const withDate = $derived(chartTime(t0, zone, { time: false }) !== chartTime(tN, zone, { time: false }));
  const when = (ms: number) => chartTime(ms, zone, { seconds: false, zone: false, date: withDate });

  // Ticks per site: picks[id] is the list of ticked fields. A site that has none yet gets the usual lines.
  $effect(() => {
    const missing = model.sites.filter((s) => !Array.isArray(picks[s.id]));
    if (missing.length) picks = { ...picks, ...Object.fromEntries(missing.map((s) => [s.id, [...defaultPicks(s)]])) };
  });
  const pickSet = (id: string): Set<string> => new Set(picks[id] ?? []);
  function setPicks(id: string, keys: Iterable<string>) { picks = { ...picks, [id]: [...new Set(keys)] }; }

  let open = $state<Record<string, boolean>>({});
  let showMore = $state(false);
  let helps = $state<Record<string, boolean>>({});
  let howLog = $state(false);
  let cursor = $state<Record<string, number | null>>({});
  let pinned = $state<Record<string, string | null>>({});
  let copied = $state('');
  let width = $state(0);

  const isOpen = (s: IisSite, i: number) => open[s.id] ?? (i === 0 || model.sites.length <= 1);
  const shown = $derived(showMore || model.sites.length <= 3 ? model.sites : model.sites.slice(0, 3));
  const toggleHelp = (id: string) => { helps = { ...helps, [id]: !helps[id] }; };

  /* ---------------------------------------------------------------- drawing */
  const H = 104, L = 46, R = 10, TOP = 8, BOT = 8;
  const W = $derived(Math.max(240, Math.floor(width || 600)));
  const pw = $derived(W - L - R);
  const ph = H - TOP - BOT;
  const x = (t: number) => L + (tN > t0 ? (t - t0) / (tN - t0) : 0) * pw;
  const COLORS: Record<string, string> = { teal: 'var(--accent)', red: 'var(--bad)', blue: 'var(--series-1)', amber: 'var(--warn)', green: 'var(--tone-ok)', violet: 'var(--series-2)', grey: 'var(--pending)' };
  const colorOf = (k: string) => COLORS[IIS_FIELD[k]?.color ?? 'grey'];
  const niceMax = (m: number) => { if (m <= 0) return 1; const p = Math.pow(10, Math.floor(Math.log10(m))); return [1, 1.5, 2, 3, 4, 5, 6, 8, 10].map((v) => v * p).find((v) => v >= m) ?? m; };
  const present = (s: IisSite): Set<number> => { const out = new Set<number>(); for (const pts of Object.values(s.series)) for (const p of pts) out.add(p[0]); return out; };
  type Plot = { keys: string[]; paths: Array<{ k: string; d: string; dots: Array<[number, number]> }>; bands: Array<[number, number]>; top: string; bot: string; zeros: number;
    peak: { x: number; y: number; label: string; right: boolean } | null; y: (v: number) => number };
  function plotOf(s: IisSite, st: IisStrip): Plot {
    const keys = st.keys.filter((k) => pickSet(s.id).has(k) && s.series[k]);
    let max = 0, minPos = Infinity, zeros = 0;
    for (const k of keys) for (const p of s.series[k]) { const v = p[1]; if (p[3] > max) max = p[3]; if (v > 0 && v < minPos) minPos = v; if (v === 0) zeros++; }
    let y: (v: number) => number, top: number, bot = 0;
    if (log) {
      const l0 = Math.floor(Math.log10(Number.isFinite(minPos) ? minPos : 1)), l1 = Math.max(l0 + 1, Math.ceil(Math.log10(max || 1)));
      y = (v) => TOP + ph * (1 - (Math.log10(v) - l0) / (l1 - l0)); top = Math.pow(10, l1); bot = Math.pow(10, l0);
    } else { const m = niceMax(max); y = (v) => TOP + ph * (1 - Math.min(v, m) / m); top = m; }
    const gapMs = model.bucketMs * 1.5;
    const paths = keys.map((k) => {
      let d = '', prevT: number | null = null; const dots: Array<[number, number]> = []; let run: Array<[number, number]> = [];
      const flush = () => { if (run.length === 1) dots.push(run[0]); run = []; };
      for (const p of s.series[k]) {
        const v = p[1];
        if (log && v <= 0) { flush(); prevT = null; continue; }
        const px = x(p[0]), py = y(v);
        const joined = prevT != null && p[0] - prevT <= gapMs;
        if (!joined) flush();
        d += (joined ? 'L' : 'M') + px.toFixed(1) + ' ' + py.toFixed(1) + ' ';
        run.push([px, py]); prevT = p[0];
      }
      flush();
      return { k, d, dots };
    });
    // Hatched bands: buckets inside the recording where the site has no reading at all.
    const have = present(s), bands: Array<[number, number]> = [];
    const step = model.bucketMs;
    let a: number | null = null;
    for (const t of model.times) {
      const inRec = t >= firstBucket && (lastBucket == null || t <= lastBucket);
      const gap = inRec && !have.has(t);
      if (gap && a == null) a = t;
      if (!gap && a != null) { bands.push([a, t - step]); a = null; }
    }
    if (a != null) bands.push([a, lastBucket ?? tN]);
    const worst = st.id === 'fail' ? ['status5xx', 'status4xx'] : st.id === 'slow' ? ['over30s', 'over5s', 'over1s'] : st.id === 'health' ? ['skipped', 'timed'] : [...keys].reverse();
    let peak: Plot['peak'] = null;
    for (const k of worst) {
      if (!keys.includes(k)) continue;
      const m = seriesMax(s, k);
      if (m && m.val > 0) { const px = x(m.at), py = y(m.val); peak = { x: px, y: py, label: T.peak(when(m.at)), right: px > W - R - 76 }; break; }
    }
    const unitKey = keys[0] ?? 'requests';
    return { keys, paths, bands, top: fieldValue(unitKey, top), bot: log ? fieldValue(unitKey, bot) : '', zeros: log ? zeros : 0, peak, y };
  }
  const hiddenZeros = $derived.by(() => {
    if (!log) return 0;
    let n = 0;
    for (const s of shown) if (isOpen(s, model.sites.indexOf(s)) && !isUnreadable(s)) for (const st of siteStrips(s, pickSet(s.id))) n += plotOf(s, st).zeros;
    return n;
  });

  /* ---------------------------------------------------------------- cursor */
  const nearest = (t: number): number => {
    if (!model.times.length) return t0;
    const i = Math.round((t - t0) / model.bucketMs);
    return model.times[Math.max(0, Math.min(model.times.length - 1, i))];
  };
  function onMove(s: IisSite, e: PointerEvent) {
    if (pinned[s.id]) return;
    const el = e.currentTarget as HTMLElement, r = el.getBoundingClientRect();
    const px = (e.clientX - r.left) * (W / Math.max(1, r.width));
    cursor = { ...cursor, [s.id]: nearest(t0 + ((px - L) / pw) * (tN - t0)) };
  }
  function onLeave(s: IisSite) { if (!pinned[s.id]) cursor = { ...cursor, [s.id]: null }; }
  function onPin(s: IisSite, st: IisStrip, e: MouseEvent) {
    if (pinned[s.id]) { pinned = { ...pinned, [s.id]: null }; return; }
    onMove(s, e as PointerEvent);
    pinned = { ...pinned, [s.id]: st.id };
  }
  function onKey(s: IisSite, e: KeyboardEvent) {
    const cur = cursor[s.id] ?? (lastBucket ?? tN);
    let next: number | null = null;
    if (e.key === 'ArrowLeft') next = cur - model.bucketMs;
    else if (e.key === 'ArrowRight') next = cur + model.bucketMs;
    else if (e.key === 'Home') next = firstBucket;
    else if (e.key === 'End') next = lastBucket ?? tN;
    if (next == null) return;
    e.preventDefault();
    cursor = { ...cursor, [s.id]: Math.max(t0, Math.min(tN, next)) };
  }
  const whyAt = (s: IisSite): string => {
    const t = cursor[s.id];
    if (t == null || present(s).has(t)) return '';
    return gapReason(s, t) ?? (off && model.lastAt != null && t > model.lastAt ? T.switchedOff : '');
  };

  /* ---------------------------------------------------------------- doors */
  async function copy(text: string, which: string) {
    try { await navigator.clipboard.writeText(text); copied = which; } catch { copied = ''; }
  }
  const windowText = $derived(host + ', ' + chartTime(t0, zone, { seconds: false, zone: false, date: false }) + ' to ' + chartTime(lastBucket ?? tN, zone, { seconds: false, zone: false, date: false }));

  async function gotoLeftOut() { await tick(); document.getElementById('bbi-leftout')?.focus(); }

  function shapePath(shape: IisShape, s = 14): string {
    const c = s / 2;
    if (shape === 'diamond') return `M${c} 1 L${s - 1} ${c} L${c} ${s - 1} L1 ${c}Z`;
    if (shape === 'triangle') return `M${c} 1 L${s - 1} ${s - 1} L1 ${s - 1}Z`;
    return '';
  }
</script>

{#snippet icon(kind: 'good' | 'warn' | 'bad' | 'idle' | 'chev')}
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    {#if kind === 'good'}<circle cx="12" cy="12" r="9" /><path d="m8 12.5 3 3 5-6" />
    {:else if kind === 'warn'}<path d="M12 3 2.5 20h19z" /><path d="M12 10v4.5M12 17.5v.1" />
    {:else if kind === 'bad'}<circle cx="12" cy="12" r="9" /><path d="M12 7.5v5M12 16v.1" />
    {:else if kind === 'idle'}<circle cx="12" cy="12" r="9" /><path d="M8.5 12h7" />
    {:else}<path d="m9 6 6 6-6 6" />{/if}
  </svg>
{/snippet}
{#snippet shape(sh: IisShape)}
  <svg viewBox="0 0 14 14" width="14" height="14" aria-hidden="true">
    {#if sh === 'ring'}<circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" stroke-width="2" />
    {:else if sh === 'square'}<rect x="2" y="2" width="10" height="10" fill="none" stroke="currentColor" stroke-width="2" />
    {:else if sh === 'cross'}<path d="M3 3 11 11M11 3 3 11" stroke="currentColor" stroke-width="2" />
    {:else}<path d={shapePath(sh)} fill="currentColor" />{/if}
  </svg>
{/snippet}
{#snippet swatch(k: string)}
  <svg class="sw" viewBox="0 0 22 8" aria-hidden="true"><line x1="1" x2="21" y1="4" y2="4" style:stroke={colorOf(k)} stroke-dasharray={IIS_FIELD[k]?.dash || undefined} /></svg>
{/snippet}
{#snippet helpBtn(id: string, label: string)}
  <button type="button" class="hp" data-iis-help={id} aria-expanded={!!helps[id]} aria-label={T.helpLabel(label)} title={T.helpLabel(label)} onclick={() => toggleHelp(id)}>?</button>
{/snippet}

<section class="bbi" aria-labelledby="bbi-title" data-testid="bb-iislog" bind:clientWidth={width}>
  {#if showsEmpty(model)}
    <div class="bbi-empty" data-testid="bb-iislog-empty">
      <h4 id="bbi-title">{T.emptyTitle}</h4>
      <p class="bbi-note">{T.emptyHint}</p>
      {#if onOpenRecord}<button type="button" class="secondary-button" data-testid="bb-iislog-open-record" onclick={() => onOpenRecord?.()}>{T.openRecord}</button>{/if}
    </div>
  {:else}
    <div class="bbi-h">
      <h3 id="bbi-title">{T.group}</h3>
      <div class="bbi-badge">
        <span class="chip" data-testid="bb-iislog-badge">{badgeText(model)}</span>
        {#if leftOutCount(model.leftOut) > 0}<a href="#bbi-leftout" class="bbi-miss" data-testid="bb-iislog-missing" onclick={(e) => { e.preventDefault(); void gotoLeftOut(); }}>{T.whichMissing}</a>{/if}
      </div>
      {@render helpBtn('group', T.group)}
    </div>
    {#if helps.group}<p class="help-p" role="note">{T.helpGroup}</p>{/if}
    <p class="bbi-note">{windowWords(model, answer.intervalSeconds || answer.bucketSeconds)}</p>

    <div class="bbi-cards">
      {#each shown as s, i (s.id)}
        {@const o = isOpen(s, i)}
        {@const ch = siteChip(s, lastBucket)}
        {@const unread = isUnreadable(s)}
        {@const noTimes = isCountsOnly(s)}
        {@const ps = pickSet(s.id)}
        <article class="card" class:bad={unread} class:warn={!unread && (noTimes || isBehind(s))} data-site={s.id}>
          <header class="card-h">
            <h4 title={siteFullLabel(s)}>
              <button type="button" class="card-t" data-testid="bb-iislog-card" data-site={s.id} aria-expanded={o} aria-controls={'bbi-b-' + s.id} onclick={() => { open = { ...open, [s.id]: !o }; }}>
                {@render icon('chev')}<span class="nm">{s.title}</span> <span class="sid">({s.id})</span>
              </button>
            </h4>
            <span class="chip {ch.tone}">{@render icon(ch.tone)}{ch.text}</span>
            {#if ch.spike != null}<span class="chip warn">{@render icon('warn')}{T.spikeAt(when(ch.spike))}</span>{/if}
            {#if s.cut}<span class="chip">{T.fewerLines}</span>{/if}
            {#if !o}<span class="sum">{siteSummary(s)}</span>{/if}
          </header>
          <div class="card-b" id={'bbi-b-' + s.id} hidden={!o}>
            {#if o}
              {#if unread}
                <div class="reason bad">{@render icon('bad')}<div class="ra"><span>{IIS_FLAG.flagUnreadable.text}</span>
                  <details class="fold"><summary>{T.whatToCheck}</summary><ol><li>{T.check1}</li><li>{T.check2}</li><li>{T.checkFolder}</li><li>{T.check3}</li></ol></details></div></div>
              {:else}
                <p class="verdict">{siteVerdict(s, when)}</p>
                {@const strips = siteStrips(s, ps)}
                {#if !strips.length}
                  <div class="reason">{@render icon('idle')}<div class="ra"><span>{T.noneTicked}</span>
                    <button type="button" class="secondary-button" data-testid="bb-iislog-usual" onclick={() => setPicks(s.id, defaultPicks(s))}>{T.showUsual}</button></div></div>
                {/if}
                {#each strips as st, j (st.id)}
                  {#if st.id === 'time' && noTimes && !st.keys.some((k) => s.series[k])}
                    <section class="strip"><div class="strip-h"><h5>{st.title}</h5></div>
                      <div class="reason warn">{@render icon('warn')}<span>{IIS_FLAG[(s.flags.flagNoTimeTaken?.length ?? 0) > 0 ? 'flagNoTimeTaken' : 'flagLayoutUnverified'].text}</span></div></section>
                  {:else}
                    {@const pl = plotOf(s, st)}
                    {@const hk = s.id + '.' + st.id}
                    {@const helpText = st.id === 'fail' || st.id === 'code' ? T.help5xx : st.id === 'time' ? T.helpTime : ''}
                    {@const cur = cursor[s.id]}
                    <section class="strip" data-strip={st.id}>
                      <div class="strip-h"><h5>{st.title}</h5>{#if helpText}{@render helpBtn(hk, st.title)}{/if}
                        <span class="pin-note">{pinned[s.id] === st.id ? T.pinned : ''}</span></div>
                      {#if helpText && helps[hk]}<p class="help-p" role="note">{helpText}</p>{/if}
                      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
                      <div class="plot" tabindex="0" role="group" data-testid="bb-iislog-plot" data-site={s.id} data-strip={st.id} aria-label={T.plotLabel(st.title, s.title)}
                        onpointermove={(e) => onMove(s, e)} onpointerleave={() => onLeave(s)} onclick={(e) => onPin(s, st, e)} onkeydown={(e) => onKey(s, e)}>
                        <svg viewBox={'0 0 ' + W + ' ' + H} width={W} height={H} aria-hidden="true">
                          {#each pl.bands as [a, b] (a)}
                            {@const xa = Math.max(L, x(a) - pw / Math.max(2, model.times.length) / 2)}
                            {@const xb = Math.min(W - R, x(b) + pw / Math.max(2, model.times.length) / 2)}
                            <rect class="gapband" x={xa} y={TOP} width={Math.max(6, xb - xa)} height={ph} />
                          {/each}
                          <line class="ax" x1={L} x2={W - R} y1={TOP + ph} y2={TOP + ph} /><line class="ax" x1={L} x2={L} y1={TOP} y2={TOP + ph} />
                          <text x={L - 6} y={TOP + 8} text-anchor="end">{pl.top}</text>
                          {#if pl.bot}<text x={L - 6} y={TOP + ph} text-anchor="end">{pl.bot}</text>{/if}
                          {#each pl.paths as p (p.k)}
                            <path class="ln" d={p.d} style:stroke={colorOf(p.k)} stroke-dasharray={IIS_FIELD[p.k].dash || undefined} />
                            {#each p.dots as [cx, cy], di (di)}<circle cx={cx} cy={cy} r="2.5" style:fill={colorOf(p.k)} />{/each}
                          {/each}
                          {#if pl.peak}
                            <line class="flag-ln" x1={pl.peak.x} x2={pl.peak.x} y1={pl.peak.y} y2={TOP + ph} />
                            <path class="flag-mk" d={`M${pl.peak.x} ${pl.peak.y} L${pl.peak.x} ${pl.peak.y - 11} L${pl.peak.x + 7} ${pl.peak.y - 8} L${pl.peak.x} ${pl.peak.y - 5} Z`} />
                            <text class="flag-txt" x={pl.peak.right ? pl.peak.x - 6 : pl.peak.x + 10} y={Math.max(TOP + 10, pl.peak.y - 3)} text-anchor={pl.peak.right ? 'end' : 'start'}>{pl.peak.label}</text>
                          {/if}
                          {#if cur != null}<line class="cur" x1={x(cur)} x2={x(cur)} y1={TOP} y2={TOP + ph} />{/if}
                        </svg>
                        {#if j === strips.length - 1}<div class="xaxis"><span>{when(t0)}</span><span>{when(tN)}</span></div>{/if}
                        {#if cur != null}
                          <div class="tip" style:left={x(cur) > W * 0.65 ? 'auto' : ((x(cur) / W) * 100 + 2).toFixed(1) + '%'} style:right={x(cur) > W * 0.65 ? (100 - (x(cur) / W) * 100 + 2).toFixed(1) + '%' : 'auto'}>
                            <b>{when(cur)}</b>
                            {#each pl.keys as k (k)}{@const v = valueAt(s, k, cur)}<div>{IIS_FIELD[k].short}: {v == null ? T.noReading : fieldValue(k, v)}</div>{/each}
                          </div>
                        {/if}
                      </div>
                      <ul class="lg">
                        {#each pl.keys as k (k)}
                          {@const mx = seriesMax(s, k)}
                          <li>{@render swatch(k)}<span>{IIS_FIELD[k].short}</span> <b title={mx ? T.peakAt(when(mx.at)) : undefined}>{mx ? fieldValue(k, mx.val) : T.noReading}</b></li>
                        {/each}
                      </ul>
                    </section>
                  {/if}
                {/each}
                {@const laneRows = IIS_NOTED.filter((k) => (s.flags[k]?.length ?? 0) > 0)}
                {#if laneRows.length}
                  <div class="lane" aria-hidden="true">
                    <svg viewBox={'0 0 ' + pw + ' ' + laneRows.length * 18} width={pw} height={laneRows.length * 18}>
                      {#each laneRows as k, r (k)}
                        {#each flagRuns(s.flags[k], model.bucketMs) as [a, b] (a)}
                          {#if a === b}<g transform={`translate(${(x(a) - L - 7).toFixed(1)} ${r * 18 + 2})`} style:color="var(--warn)">{@render shape(IIS_FLAG[k].shape)}</g>
                          {:else}<rect x={x(a) - L} y={r * 18 + 6} width={Math.max(2, x(b) - x(a))} height="6" style:fill="var(--warn)" opacity=".8" />{/if}
                        {/each}
                      {/each}
                    </svg>
                  </div>
                {/if}
                {@const notes = siteNotes(s, model.bucketMs, when)}
                {#if notes.length}
                  <div class="notes">
                    <h5>{T.noted} {@render helpBtn(s.id + '.flags', T.noted)}</h5>
                    {#if helps[s.id + '.flags']}<p class="help-p" role="note">{T.helpFlags}</p>{/if}
                    <ul>{#each notes as n, ni (ni)}<li style:color="var(--warn)">{@render shape(n.flag.shape)}<span style:color="var(--text)"><b>{n.head}</b> {n.text}</span></li>{/each}</ul>
                  </div>
                {/if}
                <div class="why" role="status">{whyAt(s)}</div>
                {@const groups = IIS_MORE.filter((g) => g.keys.some((k) => s.series[k]))}
                {#if groups.length}
                  <details class="more"><summary>{T.moreLines}</summary>
                    <div class="tg">
                      {#each groups as g (g.id)}
                        {@const ks = g.keys.filter((k) => s.series[k])}
                        {@const on = ks.every((k) => ps.has(k))}
                        <button type="button" data-testid="bb-iislog-more" data-more={g.id} aria-pressed={on}
                          onclick={() => setPicks(s.id, on ? [...ps].filter((k) => !ks.includes(k)) : [...ps, ...ks])}>{g.label}</button>
                      {/each}
                    </div>
                  </details>
                {/if}
              {/if}
            {/if}
          </div>
        </article>
      {/each}
    </div>
    {#if model.sites.length > shown.length}
      <div><button type="button" class="secondary-button" data-testid="bb-iislog-more-sites" onclick={() => { showMore = true; }}>{T.showMore(model.sites.length - shown.length)}</button></div>
    {/if}
    {#if log}<p class="bbi-note">{T.helpScale} {hiddenZeros ? T.zeroNote(hiddenZeros) : ''}</p>{/if}
    {#if off}
      <div class="reason warn" data-testid="bb-iislog-off">{@render icon('warn')}<div class="ra"><span>{T.switchedOff}</span>
        {#if onOpenRecord}<button type="button" class="secondary-button" data-testid="bb-iislog-off-record" onclick={() => onOpenRecord?.()}>{T.openRecord}</button>{/if}</div></div>
    {/if}
    {@const lo = leftOutSentence(model.leftOut)}
    {#if lo}
      <div class="leftout" id="bbi-leftout" tabindex="-1" data-testid="bb-iislog-leftout">{@render icon('idle')}<span>{lo}</span>
        <button type="button" class="secondary-button" data-testid="bb-iislog-howlog" aria-expanded={howLog} onclick={() => { howLog = !howLog; }}>{T.howToLog}</button>
        {@render helpBtn('w3c', T.missingSites)}</div>
      {#if howLog}<div class="help-p" role="note"><ol><li>{T.howLog1}</li><li>{T.howLog2}</li><li>{T.howLog3}</li></ol></div>{/if}
      {#if helps.w3c}<p class="help-p" role="note">{T.helpW3c}</p>{/if}
    {/if}
    {#if model.truncated}
      <div class="capnote" data-testid="bb-iislog-cap"><strong>{T.capTitle}</strong><span>{T.capHint}</span>{@render helpBtn('cap', T.moreLinesHelp)}</div>
      {#if helps.cap}<p class="help-p" role="note">{T.helpCap}</p>{/if}
    {/if}
  {/if}
  <IisRoutes {id} start={answer.start} end={answer.end} />
  <details class="doors" data-testid="bb-iislog-doors"><summary>{T.doors}</summary>
    <p class="bbi-note"><b>{T.needs}</b> {T.needsText}</p>
    <p class="bbi-note"><b>{T.returns}</b> {T.returnsText}</p>
    <p class="bbi-note"><b>{T.window}</b> {windowText}.</p>
    <ul>
      <li><b>CLI</b> <code>{T.cli}</code> <button type="button" class="quiet-button" data-copy="cli" onclick={() => copy(T.cli, 'cli')}>{copied === 'cli' ? T.copied : T.copy}</button></li>
      <li><b>MCP</b> <code>{T.mcp}</code> with group <code>iisLog</code> <button type="button" class="quiet-button" data-copy="mcp" onclick={() => copy(T.mcp, 'mcp')}>{copied === 'mcp' ? T.copied : T.copy}</button></li>
      <li><b>Code mode</b> <code>{T.code}</code> <button type="button" class="quiet-button" data-copy="code" onclick={() => copy(T.code, 'code')}>{copied === 'code' ? T.copied : T.copy}</button></li>
    </ul>
    {#if model.sites[0]}<p class="bbi-note">{T.oneSite(model.sites[0].title, model.sites[0].id)}</p>{/if}
  </details>
</section>

<style>
  .bbi { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); margin-top: var(--space-4); padding-top: var(--space-3); border-top: 1px solid var(--line); }
  .bbi-h { display: flex; flex-wrap: wrap; align-items: flex-start; gap: var(--space-2) var(--space-3); }
  .bbi-h h3 { margin: 0; font-size: 16px; }
  .bbi-badge { display: grid; gap: 2px; justify-items: start; }
  .bbi-miss { font-size: 12px; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
  .bbi-note { margin: 0; font-size: 12px; color: var(--text-2); }
  .bbi-empty { display: grid; gap: var(--space-2); justify-items: start; padding: var(--space-4); border: 1px dashed var(--line); border-radius: var(--radius-sm); }
  .bbi-empty h4 { margin: 0; font-size: 15px; }
  .chip { display: inline-flex; align-items: center; gap: 6px; padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; background: var(--surface-2); color: var(--text-2); white-space: nowrap; }
  .chip.good { color: var(--tone-ok); } .chip.warn { color: var(--warn); } .chip.bad { color: var(--bad); }
  .chip :global(svg) { width: 12px; height: 12px; flex: none; }
  .hp { flex: none; width: 24px; height: 24px; padding: 0; border: 1px solid var(--control-line); border-radius: 50%; background: transparent; font-size: 12px; font-weight: 600; color: var(--text-2); line-height: 1; cursor: pointer; }
  .help-p { margin: 0; font-size: 12px; line-height: 1.5; color: var(--text); background: var(--surface-2); border-left: 4px solid var(--control-line); padding: var(--space-2) var(--space-3); border-radius: var(--radius-sm); max-width: 72ch; }
  .bbi-cards { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-3); }
  .card { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); min-width: 0; }
  .card.bad { border-color: var(--bad); box-shadow: inset 4px 0 0 var(--bad); }
  .card.warn { border-color: var(--warn); box-shadow: inset 4px 0 0 var(--warn); }
  .card-h { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); padding: var(--space-2) var(--space-3); }
  .card-h h4 { font-size: 14px; margin: 0; min-width: 0; flex: 1 1 160px; }
  .card-t { display: flex; align-items: center; gap: var(--space-2); width: 100%; min-height: 36px; padding: 0; border: 0; background: transparent; color: var(--text); font: inherit; text-align: left; font-weight: 600; cursor: pointer; }
  .card-t .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .card-t .sid { flex: none; color: var(--text-2); font-weight: 400; }
  .card-t :global(svg) { width: 14px; height: 14px; flex: none; color: var(--text-2); }
  .card-t[aria-expanded='true'] :global(svg) { transform: rotate(90deg); }
  .sum { font-size: 12px; color: var(--text-2); }
  .card-b { padding: 0 var(--space-3) var(--space-3); display: grid; gap: var(--space-3); min-width: 0; }
  .card-b[hidden] { display: none; }
  .verdict { margin: 0; font-size: 13px; color: var(--text); font-weight: 500; }
  .strip { display: grid; gap: 4px; min-width: 0; }
  .strip-h { display: flex; align-items: center; gap: var(--space-2); min-height: 24px; }
  .strip-h h5 { margin: 0; font-size: 13px; font-weight: 600; }
  .pin-note { margin-left: auto; font-size: 12px; color: var(--accent); font-weight: 600; }
  .plot { position: relative; border-radius: var(--radius-sm); cursor: crosshair; touch-action: pan-y; }
  .plot:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .plot svg { display: block; width: 100%; height: auto; }
  .plot text { fill: var(--text-2); font-size: 11px; }
  .plot .ax { stroke: var(--line); stroke-width: 1; }
  .plot .ln { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
  .plot .cur { stroke: var(--text-2); stroke-width: 1; }
  .plot .flag-ln { stroke: var(--warn); stroke-width: 1; stroke-dasharray: 3 2; }
  .plot .flag-mk { fill: var(--warn); }
  .plot .flag-txt { fill: var(--warn); font-size: 11px; font-weight: 600; }
  .plot .gapband { fill: var(--pending); opacity: .18; }
  .tip { position: absolute; top: 6px; z-index: 5; pointer-events: none; background: var(--surface-2); border: 1px solid var(--control-line); border-radius: var(--radius-sm); padding: 4px 8px; font-size: 11px; line-height: 1.35; color: var(--text); white-space: nowrap; }
  .tip b { display: block; font-weight: 600; }
  .xaxis { display: flex; justify-content: space-between; margin: -2px 10px 0 46px; font-size: 11px; color: var(--text-2); }
  .lg { display: flex; flex-wrap: wrap; gap: 2px var(--space-4); margin: 0; padding: 0; list-style: none; font-size: 12px; color: var(--text-2); }
  .lg li { display: inline-flex; align-items: center; gap: 6px; }
  .lg b { color: var(--text); font-weight: 600; font-variant-numeric: tabular-nums; }
  .sw { flex: none; width: 22px; height: 8px; }
  .sw line { stroke-width: 2; stroke-linecap: round; }
  .lane { margin-left: 46px; margin-right: 10px; }
  .lane svg { display: block; width: 100%; height: auto; }
  .why { font-size: 12px; color: var(--text); background: var(--surface-2); border-left: 4px solid var(--pending); padding: 4px var(--space-3); border-radius: var(--radius-sm); }
  .why:empty { display: none; }
  .notes { display: grid; gap: var(--space-2); }
  .notes h5 { margin: 0; font-size: 12px; text-transform: uppercase; letter-spacing: .08em; color: var(--text-2); font-weight: 600; display: flex; align-items: center; gap: var(--space-2); }
  .notes ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 4px; }
  .notes li { display: flex; gap: var(--space-2); align-items: flex-start; font-size: 13px; line-height: 1.4; }
  .notes li :global(svg) { flex: none; margin-top: 3px; }
  .more { border-top: 1px solid var(--line); padding-top: var(--space-2); }
  .more summary, .doors > summary, .fold > summary { cursor: pointer; font-size: 13px; color: var(--text-2); min-height: 32px; display: flex; align-items: center; }
  .tg { display: flex; flex-wrap: wrap; gap: var(--space-2); padding-top: var(--space-2); }
  .tg button { min-height: 32px; padding: 2px 12px; font: inherit; font-size: 13px; color: var(--text); border: 1px solid var(--control-line); border-radius: 999px; background: transparent; cursor: pointer; }
  .tg button[aria-pressed='true'] { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); font-weight: 600; }
  .reason { display: flex; gap: var(--space-3); align-items: flex-start; padding: var(--space-3); background: var(--surface-2); border-radius: var(--radius-sm); border-left: 4px solid var(--pending); font-size: 13px; }
  .reason > :global(svg) { width: 20px; height: 20px; flex: none; }
  .reason .ra { display: grid; gap: var(--space-2); justify-items: start; }
  .reason.bad { border-left-color: var(--bad); } .reason.bad > :global(svg) { color: var(--bad); }
  .reason.warn { border-left-color: var(--warn); } .reason.warn > :global(svg) { color: var(--warn); }
  .fold { font-size: 13px; color: var(--text-2); }
  .fold ol { margin: 4px 0 0; padding-left: 20px; }
  .leftout { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); padding: var(--space-3); background: var(--surface-2); border-radius: var(--radius-sm); border-left: 4px solid var(--pending); font-size: 13px; }
  .leftout > :global(svg) { width: 18px; height: 18px; flex: none; color: var(--text-2); }
  .leftout:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .help-p ol { margin: 0; padding-left: 20px; }
  .capnote { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); padding: var(--space-3); border: 1px solid var(--warn); border-radius: var(--radius-sm); font-size: 13px; }
  .doors { border-top: 1px solid var(--line); padding-top: var(--space-2); display: grid; gap: 4px; }
  .doors ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 4px; font-size: 13px; }
  .doors code { font-size: 12px; }
  @media (max-width: 520px) { .card-h h4 { flex-basis: 100%; } }
</style>
