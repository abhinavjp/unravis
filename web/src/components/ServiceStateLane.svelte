<script lang="ts">
  import { tick } from 'svelte';
  import type { SeriesAnswer } from '../lib/blackboxSeries';
  import {
    LEGEND_EXTRA, STATE_MEANS, STATE_WORDS, SV_DOORS, SV_TEXT as T, axisTicks, changeCell, changeDetails, changeList, clock, codeMeaning, counts, fullName,
    headParts, legendKeys, marks, nowState, notes, orderRows, pieces, restartWords, rowDetails, rowName, serviceLabel, servicesModel, stateAt, statusLine, duration,
    zoomFor, markWidth, SV_NARROW, type Mark, type ServiceChangeEntry, type SvcContext, type SvcRow
  } from '../lib/blackboxServices';

  // The "Windows services" lane of the Blackbox charts (BL-1008 P-11), as the approved prototype draws it
  // (web/prototype/blackbox-charts-services-PROTOTYPE.html; contract docs/prototypes/contracts/blackbox-charts-services.md): one card with
  // the counts, the status line, one bar per watched service with its state written in it, the marks above the bars, the notes, the legend
  // and the list of changes, then the command line fold. It reads the same series answer as the rest of the charts (the services lines,
  // serviceChanges, serviceNotes); nothing is read or changed here.
  let {
    answer, zone, zoneName, range, onlyChanged = false, onShowAll, onToggleOnly = null, loading = false, error = '', reason = '', tries = 0, onRetry, onZoom, onEvents, onStatus = null
  }: {
    answer: SeriesAnswer | null; zone: string; zoneName: string; range: string; onlyChanged?: boolean; onShowAll: () => void;
    /** On a phone "Only changed services" sits in the lane's body, as the prototype draws it; wider, it is in the pop-up's tool row. */
    onToggleOnly?: (() => void) | null;
    /** `error` says the reading failed; `reason` is a specific reason for it (laneReason), written in the error card under its heading,
     * or '' for a refusal with no reason, which the card shows as the approved drawing does. The pop-up's error line is not shown in
     * What happened, so the card is the one error with the one Try again. */
    loading?: boolean; error?: string; reason?: string; tries?: number; onRetry: () => void;
    onZoom: (w: { startMs: number; endMs: number }) => void; onEvents: (t: number) => void; onStatus?: (() => void) | null;
  } = $props();
  // The zone comes in named with its offset ("London time (GMT+0)"), the one way every caption names it;
  // the lane shows the name without the offset and keeps the offset on the axis label's hover, as the prototype does.
  const zoneShort = $derived(zoneName.replace(/ \(GMT[^)]*\)$/, ''));

  let laneW = $state(0);
  let narrow = $state(false);
  $effect(() => {
    const q = window.matchMedia(SV_NARROW);
    const set = () => { narrow = q.matches; };
    set();
    q.addEventListener('change', set);
    return () => q.removeEventListener('change', set);
  });
  const LAB_W = 232, GAP = 12;
  const startMs = $derived(answer ? Date.parse(answer.start) : 0), endMs = $derived(answer ? Date.parse(answer.end) : 0);
  // The changes of every answer read for this Blackbox are kept (by record id), so a zoomed range still knows the stop that began
  // before it, as the wider range showed it. The series route lists only the changes inside the range it was asked for.
  const known = new Map<string, ServiceChangeEntry>();
  const merged = $derived.by(() => {
    if (!answer) return null;
    for (const ch of answer.serviceChanges ?? []) known.set(ch.recordId ?? ch.service + '@' + ch.t, ch);
    while (known.size > 2000) known.delete(known.keys().next().value!);
    return known.size ? { ...answer, serviceChanges: [...known.values()] } : answer;
  });
  const model = $derived(merged ? servicesModel(merged, startMs, endMs) : null);
  const barPx = $derived(Math.max(240, narrow ? laneW : laneW - LAB_W - GAP));
  const ctx = $derived<SvcContext>({ zone, zoneShort, startMs, endMs, range, barPx, markPx: markWidth(laneW, narrow), narrow, cut: model?.truncated === true });
  const all = $derived(model?.rows ?? []);
  const rows = $derived(model ? orderRows(ctx, all, onlyChanged) : []);
  const status = $derived(model?.kind === 'ok' ? statusLine(ctx, model) : null);
  const count = $derived(counts(ctx, all));
  const lineNotes = $derived(model && status ? notes(ctx, model, status.gapSaid) : []);
  const legend = $derived(legendKeys(ctx, rows));
  const changes = $derived(changeList(ctx, all));
  const markOf = $derived(new Map(rows.map((v) => [v.name, marks(ctx, v)])));
  const ticks = $derived(axisTicks(ctx));
  const c = (t: number, secs = true) => clock(t, zone, secs);

  let help = $state(false);
  let sel = $state<string | null>(null);
  let howto = $state(false);
  let copied = $state('');
  let kbd = $state(false);
  let chgOpen = $state(false);
  let cmdOpen = $state(false);
  let hover = $state('');
  let card = $state<HTMLElement>();
  let tipEl = $state<HTMLElement>();
  // A new answer (a new range, a zoom) closes what was open on the old one.
  $effect(() => { void answer; sel = null; });

  const selKind = $derived(sel ? sel[0] : '');
  const owns = (v: SvcRow) => (selKind === 'r' && sel!.slice(2) === v.name) || (selKind === 'm' && sel!.slice(2, sel!.lastIndexOf('#')) === v.name);
  const selMark = $derived.by((): { v: SvcRow; m: Mark } | null => {
    if (selKind !== 'm') return null;
    const id = sel!.slice(2), name = id.slice(0, id.lastIndexOf('#'));
    const v = rows.find((x) => x.name === name), m = v ? markOf.get(v.name)?.find((x) => x.id === id) : undefined;
    return v && m ? { v, m } : null;
  });
  const selRow = $derived(selKind === 'r' ? rows.find((x) => x.name === sel!.slice(2)) ?? null : null);

  // Focus follows a key like the prototype's data-fk: "row:<name>", "mark:<id>", "legend:<key>", "code:<x>", "help:toggle".
  async function focusKey(key: string, scroll = false) {
    await tick();
    const el = [...(card?.parentElement?.querySelectorAll<HTMLElement>('[data-fk]') ?? [])].find((x) => x.dataset.fk === key && !x.closest('.tip'));
    el?.focus({ preventScroll: !scroll });
  }
  async function open(kind: 'm' | 'r' | 'l' | 'c', arg: string, viaKeys: boolean) {
    const key = kind + ':' + arg;
    sel = sel === key ? null : key;
    help = false;
    await tick();
    placeTip(true);
    if (sel && viaKeys && kind === 'm') tipEl?.focus({ preventScroll: true });
  }
  const FK: Record<string, string> = { m: 'mark:', r: 'row:', l: 'legend:', c: 'code:' };
  function closeTip() { const was = sel; sel = null; if (was) void focusKey(FK[was[0]] + was.slice(2)); }

  // The details box sits under what opened it, inside the card, and is scrolled into view.
  function placeTip(scroll: boolean) {
    const tip = tipEl;
    if (!tip || !sel || !card) return;
    const want = FK[sel[0]] + sel.slice(2);
    const a = [...card.querySelectorAll<HTMLElement>('[data-fk]')].find((x) => x.dataset.fk === want && !x.closest('.tip') && !x.classList.contains('unread-b'))
      ?? [...card.querySelectorAll<HTMLElement>('[data-fk]')].find((x) => x.dataset.fk === want && !x.closest('.tip'));
    if (!a) return;
    const cr = card.getBoundingClientRect(), ar = a.getBoundingClientRect(), w = tip.offsetWidth, pad = 8;
    let left = sel[0] === 'r' ? ar.left - cr.left : ar.left + ar.width / 2 - cr.left - w / 2;
    left = Math.max(pad, Math.min(card.clientWidth - w - pad, left));
    const li = a.closest('li.sv'), under = li ? li.getBoundingClientRect().bottom : ar.bottom;
    tip.style.left = left + 'px';
    tip.style.top = (under - cr.top - card.clientTop + 6) + 'px';
    if (scroll) tip.scrollIntoView({ block: 'nearest' });
  }
  $effect(() => { void barPx; void rows; void sel; void tick().then(() => placeTip(false)); });

  // A piece too narrow for its word hides it; a stop, a pause or "not installed" then gets its word under the bar.
  let measure: CanvasRenderingContext2D | null = null;
  const textPx = (text: string, size: number) => {
    if (!measure) measure = document.createElement('canvas').getContext('2d');
    if (!measure) return text.length * size * 0.6;
    const fam = card ? getComputedStyle(card).fontFamily : 'sans-serif';
    measure.font = '600 ' + size + 'px ' + fam;
    return measure.measureText(text).width;
  };
  const view = $derived(rows.map((v) => {
    const ps = pieces(ctx, v).map((p) => ({ ...p, nw: p.short || textPx(p.word, 12) + 6 + 10 > (p.width / 100) * barPx }));
    const outs: Array<{ left: number; text: string }> = [];
    let right = -1e9;
    for (const p of ps) {
      if (!p.nw || !['1', '7', '0'].includes(p.key)) continue;
      const w = textPx(p.word, 11);
      let left = Math.min((p.left / 100) * barPx, barPx - 3);
      if (left < right + 4) continue;
      if (left + w > barPx) left = Math.max(0, barPx - w);
      outs.push({ left, text: p.word });
      right = left + w;
    }
    return { v, ps, outs, ms: markOf.get(v.name) ?? [] };
  }));

  function onKey(e: KeyboardEvent) {
    const t = e.target as HTMLElement;
    const mk = t.closest?.('.mk, .sv-lab');
    if (!mk || !['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(e.key)) return;
    const horiz = e.key === 'ArrowLeft' || e.key === 'ArrowRight', d = e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 1;
    let n: HTMLElement | null = null;
    if (horiz) { const list = [...(card?.querySelectorAll<HTMLElement>('.bar .mk') ?? [])]; n = list[list.indexOf(mk as HTMLElement) + d] ?? null; }
    else { const lis = [...(card?.querySelectorAll<HTMLElement>('li.sv') ?? [])], li = lis[lis.indexOf(mk.closest('li.sv') as HTMLElement) + d]; n = li?.querySelector<HTMLElement>('.sv-lab') ?? null; }
    if (n) { n.focus(); e.preventDefault(); }
  }
  // Esc closes the topmost layer first: the help box, then the details. The charts' own Esc (close the pop-up) waits while one is open,
  // and nothing behind the pop-up sees this Esc.
  function onWindowKey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || (!help && !sel)) return;
    e.preventDefault();
    e.stopPropagation();
    if (help) { help = false; void focusKey('help:toggle'); return; }
    closeTip();
  }
  function onWindowClick(e: MouseEvent) {
    const t = e.target as HTMLElement | null;
    if (!t || !card) return;
    if (help && !t.closest('.hp') && !t.closest('[data-fk="help:toggle"]')) { help = false; return; }
    if (sel && !t.closest('.tip') && !t.closest('[data-svc-act]') && card.contains(t)) sel = null;
  }
  function onFocusIn(e: FocusEvent) {
    const t = e.target as HTMLElement;
    try { if (t.matches(':focus-visible') && t.closest('.lane')) kbd = true; } catch { /* an older browser */ }
  }
  function onMove(e: PointerEvent, v: SvcRow) {
    const bar = e.currentTarget as HTMLElement, r = bar.getBoundingClientRect();
    const rel = Math.max(0, Math.min(1, (e.clientX - r.left) / Math.max(1, r.width)));
    const t = startMs + rel * (endMs - startMs);
    const sg = (e.target as HTMLElement).closest<HTMLElement>('.seg[data-short]');
    if (sg) { const a = +sg.dataset.a!, b = +sg.dataset.b!; hover = c(a) + ' to ' + c(b) + ' — ' + serviceLabel(v.name) + ': ' + sg.textContent + ', ' + duration(b - a) + ' ' + T.drawnWider; return; }
    const s = v.unread === 'all' ? 'could not be read' : stateAt(v, t) === null ? 'no reading' : STATE_WORDS[stateAt(v, t)!];
    hover = c(t, false) + ' — ' + serviceLabel(v.name) + ': ' + s;
  }
  async function copy(i: number) {
    const done = async (ok: boolean) => {
      copied = (ok ? '' : 'x') + i;
      if (!ok) { await tick(); const code = card?.parentElement?.querySelectorAll('.cmd .door code')[i]; if (code) getSelection()?.selectAllChildren(code); }
    };
    try { await navigator.clipboard.writeText(SV_DOORS[i][1]); await done(true); } catch { await done(false); }
  }
  function zoom(m: Mark) { sel = null; onZoom(zoomFor(ctx, m.cluster)); }

  // Screen readers: one region that stays in the page; only a sentence that is new is written to it.
  const sayNow = $derived.by((): string[] => {
    if (loading && !answer) return [T.loading];
    if (error) return [T.errorHead + ' ' + T.errorText(tries)];
    if (!model) return [];
    if (model.kind === 'empty') return [T.emptyHead + ' ' + T.emptyText];
    if (model.kind === 'not-recorded') return [T.notRecordedHead + ' ' + T.notRecordedText];
    return [status ? status.head + ' ' + status.text : '', onlyChanged ? (rows.length ? T.showing(rows.length, all.length) : T.noneChanged(range)) : '', copied.startsWith('x') ? T.notCopied : ''].filter(Boolean);
  });
  let said: string[] | null = null;
  let live = $state('');
  $effect(() => {
    const now = sayNow;
    if (said) { const fresh = now.filter((t) => !said!.includes(t)); if (fresh.length) live = fresh.join(' '); else if (said.some((t) => !now.includes(t))) live = ''; }
    said = now;
  });

  const TURN = 'M9.5 6A3.5 3.5 0 1 1 6 2.5h2';
  const tipHead = (name: string) => headParts(name);
</script>

<svelte:window onkeydowncapture={onWindowKey} onclick={onWindowClick} />

{#snippet turn()}<svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d={TURN} /><path d="M7 .8 8.6 2.5 7 4.2" /></svg>{/snippet}
{#snippet icon(tone: string)}
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    {#if tone === 'good'}<circle cx="12" cy="12" r="9" /><path d="m8 12.5 3 3 5-6" />
    {:else if tone === 'warn'}<path d="M12 3 2.5 20h19z" /><path d="M12 10v4.5M12 17.5v.1" />
    {:else if tone === 'bad'}<circle cx="12" cy="12" r="9" /><path d="M12 7.5v5M12 16v.1" />
    {:else}<circle cx="12" cy="12" r="9" /><path d="M8.5 12h7" />{/if}
  </svg>
{/snippet}
{#snippet codeQ(x: number)}<button type="button" class="help sm" data-fk={'code:' + x} data-svc-act data-testid="bb-services-code" aria-expanded={sel === 'c:' + x} aria-label={T.codeQ(x)} onclick={(e) => open('c', String(x), e.detail === 0)}>?</button>{/snippet}
{#snippet eventsBtn(t: number)}<button type="button" class="btn" data-fk={'events:' + t} data-testid="bb-services-events" onclick={() => onEvents(t)}>{T.events(c(t, false))}</button>{/snippet}
{#snippet statusBtn()}{#if onStatus}<button type="button" class="btn" data-fk="status:" data-testid="bb-services-status" onclick={() => onStatus?.()}>{T.status}</button>{/if}{/snippet}
{#snippet closeX()}<button type="button" class="x" data-fk="tip-close:" data-testid="bb-services-tip-close" aria-label={T.closeDetails} onclick={closeTip}>&times;</button>{/snippet}
{#snippet tip()}
  <div class="tip" role="group" aria-label={T.details} tabindex="-1" data-svc-layer bind:this={tipEl}>
    {#if selMark}
      {@const h = tipHead(selMark.v.name)}
      {@const items = selMark.m.cluster.items}
      <div class="tip-h"><b>{h.plain}{#if h.windows}{' '}<span class="sn">{h.windows}</span>{/if}{#if items.length > 1}{' · ' + items.length + ' changes'}{/if}</b>{@render closeX()}</div>
      {#if items.length === 1}
        {@const d = changeDetails(ctx, items[0])}
        <p><b>{d.word}</b>.</p><p>{d.seen}</p>
        {#if d.sub}<p class="sub">{d.sub}</p>{/if}
        {#if d.code}<p>{d.code}</p><div class="row-btns">{@render eventsBtn(items[0].t)}</div>{/if}
      {:else}
        {@const r = restartWords(items)}
        {@const z = zoomFor(ctx, selMark.m.cluster)}
        <p>{c(items[0].t)} to {c(items[items.length - 1].t)} {zoneShort}.{#if r}{' ' + r + '.'}{/if}</p>
        <table class="mini"><tbody>{#each items as x (x.t + ':' + x.s)}<tr><td class="t">{c(x.t)}</td><td>{changeDetails(ctx, x).word}{#if x.exit !== undefined}, stop code {x.exit}{/if}</td></tr>{/each}</tbody></table>
        <div class="row-btns"><button type="button" class="btn" data-fk={'zoom:' + selMark.m.id} data-testid="bb-services-zoom" onclick={() => zoom(selMark!.m)}>{T.zoom(c(z.startMs, false), c(z.endMs, false))}</button></div>
      {/if}
    {:else if selRow}
      {@const h = tipHead(selRow.name)}
      {@const d = rowDetails(ctx, selRow)}
      <div class="tip-h"><b>{h.plain}{#if h.windows}{' '}<span class="sn">{h.windows}</span>{/if}</b>{@render closeX()}</div>
      {#if nowState(selRow) === 'unread'}
        <p>{d.lines[0]}</p><p class="sub">{d.sub}</p>{#if onStatus}<div class="row-btns">{@render statusBtn()}</div>{/if}
      {:else}
        <p>Now: <b>{d.now}</b>. {d.lines[0]}</p>
        {#each d.lines.slice(1) as l (l)}<p>{l}</p>{/each}
        {#if d.sub}<p class="sub">{d.sub}</p>{#if onStatus}<div class="row-btns">{@render statusBtn()}</div>{/if}{/if}
      {/if}
    {:else if selKind === 'c'}
      {@const x = +sel!.slice(2)}
      <div class="tip-h"><b>{T.codeHead(x)}</b>{@render closeX()}</div>
      <p>{codeMeaning(x)}</p><p class="sub">{T.codeSub}</p>
    {:else if selKind === 'l'}
      {@const k = sel!.slice(2)}
      <div class="tip-h"><b>{LEGEND_EXTRA[k] ? LEGEND_EXTRA[k][0] : STATE_WORDS[+k]}</b>{@render closeX()}</div>
      <p>{LEGEND_EXTRA[k] ? LEGEND_EXTRA[k][1] : STATE_MEANS[+k]}</p>
    {/if}
  </div>
{/snippet}

<div class="svc" data-testid="bb-services" class:n={narrow} class:kb={kbd}>
  {#if narrow && onToggleOnly && !loading && !error && model?.kind === 'ok'}<div class="tools"><button type="button" class="btn" data-testid="bb-services-only" aria-pressed={onlyChanged} onclick={onToggleOnly}>{T.onlyChanged}</button></div>{/if}
  {#if kbd && model?.kind === 'ok'}<p class="kbd" role="note">{T.keyboard}</p>{/if}
  {#if loading && !answer}
    <section class="card" aria-label="Loading" data-testid="bb-services-loading"><p class="cap">{T.loading}</p><div class="skels"><div class="skel" style:width="60%"></div><div class="skel" style:width="100%" style:height="30px"></div><div class="skel" style:width="100%" style:height="30px"></div><div class="skel" style:width="80%"></div></div></section>
  {:else if error}
    <section class="card" data-testid="bb-services-error">
      <div class="status bad" role="alert">{@render icon('bad')}<div><h3 class="h4">{T.errorHead}</h3>{#if reason}<p class="why" data-testid="bb-services-error-reason">{reason}</p>{/if}<p>{T.errorText(tries)}</p></div></div>
      <div class="row-btns"><button type="button" class="btn primary" data-fk="retry:" data-testid="bb-services-retry" onclick={onRetry}>{T.retry}</button>{#if tries}{@render statusBtn()}{/if}</div>
    </section>
  {:else if model?.kind === 'empty'}
    <section class="card" aria-labelledby="bbsv-t" data-testid="bb-services-empty">
      <div class="card-head"><h3 id="bbsv-t">{T.title}</h3></div>
      <div class="status idle">{@render icon('idle')}<div><h4>{T.emptyHead}</h4><p>{T.emptyText}</p></div></div>
      <div class="row-btns"><button type="button" class="btn" data-fk="howto:" data-testid="bb-services-howto" aria-expanded={howto} onclick={() => { howto = !howto; }}>{T.howTo}</button></div>
      {#if howto}<div class="howto"><p>{T.howToText}</p><p><code>{T.addCommand}</code></p><p class="pill">{T.howToMax}</p></div>{/if}
    </section>
  {:else if model?.kind === 'not-recorded'}
    <section class="card" aria-labelledby="bbsv-t" data-testid="bb-services-notrecorded">
      <div class="card-head"><h3 id="bbsv-t">{T.title}</h3></div>
      <div class="status idle">{@render icon('idle')}<div><h4>{T.notRecordedHead}</h4><p>{T.notRecordedText}</p></div></div>
      {#if onStatus}<div class="row-btns">{@render statusBtn()}</div>{/if}
    </section>
  {:else if model && status}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section class="card" aria-labelledby="bbsv-t" bind:this={card} onkeydown={onKey} onfocusin={onFocusIn} data-svc-open={help || sel ? '' : undefined}>
      <div class="card-head"><h3 id="bbsv-t">{T.title}</h3><button type="button" class="help" data-fk="help:toggle" data-testid="bb-services-help" aria-expanded={help} aria-label={T.helpLabel} onclick={() => { help = !help; if (help) { sel = null; void focusKey('help:close'); } }}>?</button></div>
      {#if help}
        <div class="hp" role="group" aria-label={T.helpLabel} data-svc-layer>
          <h4>{T.helpTitle}</h4><p>{T.help1}</p><p>{T.help2}</p><p>{T.help3}</p>
          <details><summary data-testid="bb-services-help-more">{T.helpMore}</summary><p>{T.helpMore1}</p><p>{T.helpMore2}</p><p>{T.helpMore3}</p><p>{T.helpMore4}</p><p><code>{T.addCommand}</code></p></details>
          <button type="button" class="btn" data-fk="help:close" data-testid="bb-services-help-close" onclick={() => { help = false; void focusKey('help:toggle'); }}>{T.gotIt}</button>
        </div>
      {/if}
      <p class="cap counts" aria-label={T.countsSay(count.watched, count.changed, count.stopped, ctx.cut)}><span class="chip">{T.watched(count.watched)}</span><span class="chip" class:warn={count.changed}>{T.changed(count.changed, ctx.cut)}</span><span class="chip" class:bad={count.stopped}>{T.stoppedNow(count.stopped)}</span></p>
      <div class="status {status.tone}" data-testid="bb-services-status-line">{@render icon(status.tone)}<div><h4>{status.head}</h4>{#if status.text || status.code !== undefined}<p>{status.text}{#if status.code !== undefined}{@render codeQ(status.code)}{/if}</p>{/if}
        {#if status.act}<div class="acts">{#if status.act.kind === 'events'}{@render eventsBtn(status.act.t)}{:else}{@render statusBtn()}{/if}</div>{/if}</div></div>
      {#if selKind === 'c'}{@render tip()}{/if}
      {#if onlyChanged}<div class="answer" data-testid="bb-services-answer"><span>{rows.length ? T.showing(rows.length, all.length) : T.noneChanged(range)}</span><button type="button" class="btn" data-fk="show-all:" data-testid="bb-services-show-all" onclick={onShowAll}>{T.showAll}</button></div>{/if}
      <div class="lane">
        <div class="axis" aria-hidden="true"><span class="utc" title={zoneName}>{zoneShort}</span><div class="ticks">{#each ticks as k, i (i)}<span style:left={k.left.toFixed(2) + '%'}>{k.text}</span>{/each}</div></div>
        <ul class="lane" aria-label={T.laneLabel} bind:clientWidth={laneW}>
          {#each view as r (r.v.name)}
            {@const v = r.v}
            {@const nm = serviceLabel(v.name)}
            <li class="sv" data-svc={v.name}>
              <button type="button" class="sv-lab" data-fk={'row:' + v.name} data-svc-act data-testid="bb-services-row" aria-pressed={sel === 'r:' + v.name} title={fullName(v.name)} onclick={(e) => open('r', v.name, e.detail === 0)}><span class="nm">{rowName(v.name, narrow)}</span>{#if v.unread === 'part'}<span class="chip warn">{@render icon('warn')}{T.unreadPart}</span>{/if}</button>
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div class="bar" class:has-out={r.outs.length} data-bar={v.name} role="group" aria-label={T.barLabel(nm, range)} onpointermove={(e) => onMove(e, v)} onpointerleave={() => { hover = ''; }}>
                {#if v.unread === 'all'}
                  <button type="button" class="seg unread-b" data-s="unread" data-fk={'row:' + v.name} data-svc-act aria-label={T.unreadAllLabel(nm)} onclick={(e) => open('r', v.name, e.detail === 0)}><span>{T.unreadAll}</span></button>
                {:else}
                  {#each r.ps as p (p.a)}
                    <div class="seg" class:nw={p.nw} data-s={p.key} data-short={p.short ? '' : undefined} title={p.tip} style:left={'min(' + p.left.toFixed(3) + '%, calc(100% - 3px))'} style:width={'max(3px, ' + p.width.toFixed(3) + '%)'} data-a={p.a} data-b={p.b}><span>{p.word}</span></div>
                  {/each}
                  {#each r.ms as m (m.id)}
                    <button type="button" class="mk {m.kind}" data-fk={'mark:' + m.id} data-svc-act data-testid="bb-services-mark" style:left={m.left.toFixed(3) + '%'} aria-expanded={sel === 'm:' + m.id} aria-label={m.label} onclick={(e) => open('m', m.id, e.detail === 0)}><span class="g">{#if m.count > 1}{m.count}{:else if m.kind === 'rs'}{@render turn()}{/if}</span></button>
                  {/each}
                  {#each r.outs as o (o.left)}<span class="out-lab" aria-hidden="true" style:left={o.left + 'px'}>{o.text}</span>{/each}
                {/if}
              </div>
              {#if owns(v)}{@render tip()}{/if}
            </li>
          {/each}
        </ul>
        <div class="hover-read" aria-hidden="true">{hover}</div>
      </div>
      {#if lineNotes.length}<div class="notes">{#each lineNotes as n (n.text)}<p class="note" class:warn={n.warn}>{n.text}</p>{/each}</div>{/if}
      <div class="legend" role="group" aria-label={T.legendLabel}>
        {#each legend as k (k)}
          <button type="button" class="lg" data-fk={'legend:' + k} data-svc-act data-testid="bb-services-legend" aria-pressed={sel === 'l:' + k} onclick={(e) => open('l', k, e.detail === 0)}>
            {#if k === 'change'}<span class="mkw"><span class="mk ch"><span class="g"></span></span></span>change
            {:else if k === 'restart'}<span class="mkw"><span class="mk rs"><span class="g">{@render turn()}</span></span></span>restart
            {:else if k === 'group'}<span class="mkw"><span class="mk grp"><span class="g">2</span></span></span>grouped
            {:else}<span class="seg sw" data-s={k}></span>{LEGEND_EXTRA[k] ? LEGEND_EXTRA[k][0] : STATE_WORDS[+k]}{/if}
          </button>
        {/each}
      </div>
      {#if selKind === 'l'}{@render tip()}{/if}
      {#if changes.length}
        <details class="chg" bind:open={chgOpen}><summary data-testid="bb-services-changes">{T.changesSummary(changes.length, ctx.cut)}</summary>
          <table><thead><tr><th scope="col">{T.colTime(zoneShort.replace(/ time$/, ''))}</th><th scope="col">{T.colService}</th><th scope="col">{T.colChange}</th><th scope="col">{T.colRestart}</th><th scope="col">{T.colCode}</th></tr></thead>
            <tbody>{#each changes as x (x.v.name + ':' + x.c.t)}<tr><td class="t">{c(x.c.t)}</td><td>{serviceLabel(x.v.name)}</td><td>{changeCell(x.c)}</td><td data-h={T.colRestart}>{x.c.restart ? T.yes : T.no}</td><td data-h={T.colCode}>{x.c.exit === undefined ? T.none : x.c.exit}</td></tr>{/each}</tbody>
          </table>
        </details>
      {/if}
    </section>
    <details class="cmd" bind:open={cmdOpen}><summary data-testid="bb-services-cmd">{T.cmdSummary}</summary>
      {#each SV_DOORS as d, i (d[1])}<div class="door"><b>{d[0]}</b><code>{d[1]}</code><button type="button" class="btn" data-fk={'copy:' + i} data-testid="bb-services-copy" onclick={() => copy(i)}>{copied === String(i) ? T.copied : copied === 'x' + i ? T.notCopied : T.copy}</button></div>{/each}
      <p>{T.cmdNote}</p>
    </details>
  {/if}
</div>
<div class="sr" role="status" aria-live="polite">{live}</div>

<style>
  /* The prototype's card is 998 px wide (its 1040 px charts panel less its padding); the lane keeps that width in the wider pop-up. */
  .svc { --lab-w: 232px; max-width: 998px; display: grid; gap: var(--space-5); align-content: start; min-width: 0; color: var(--text); font-size: 14px; line-height: 1.5; }
  /* On a phone the prototype's card stands 22 px in from the screen's edges; the pop-up's own body is 6 px wider on each side. */
  .svc.n { --lab-w: 1fr; gap: var(--space-4); padding-inline: 6px; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  h3, h4, p, ul { margin: 0; }
  ul { padding: 0; list-style: none; }
  summary::before { content: none !important; }
  .btn { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; justify-content: center; gap: 6px; color: var(--text); font: inherit; }
  .btn:hover { border-color: var(--accent); }
  .btn.primary { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); font-weight: 600; }
  .btn[aria-pressed='true'] { border-color: var(--accent); background: var(--surface-2); font-weight: 600; }
  /* The prototype's tool row at 390 px, in the body: only "Only changed services" is the lane's; the range stays in the pop-up's row. */
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); padding: var(--space-3); border-bottom: 1px solid var(--line); }
  .status .why { color: var(--text); }
  .chip { display: inline-flex; align-items: center; gap: 6px; min-height: 0; padding: 1px 10px; border: 0; border-radius: 999px; font-size: 12px; font-weight: 600; background: var(--surface-2); color: var(--text-2); white-space: nowrap; transition: none; }
  .chip.warn { color: var(--warn); }
  .chip.bad { color: var(--bad); }
  .counts { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .chip svg { width: 12px; height: 12px; flex: none; }
  .x { min-width: 40px; min-height: 40px; border: 0; background: transparent; font-size: 24px; line-height: 1; color: var(--text-2); }
  .kbd { font-size: 13px; color: var(--text); padding: var(--space-2) var(--space-3); border: 1px dashed var(--control-line); border-radius: var(--radius-sm); }
  .kb button:focus, .kb summary:focus { outline: 3px solid var(--focus); outline-offset: 2px; }
  /* The app's own summary focus ring is rounded; the prototype's is square, as every other ring on this card. */
  summary:focus-visible, .kb summary:focus { border-radius: 0; }
  .card { display: grid; gap: var(--space-3); padding: var(--space-4); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--bg); position: relative; min-width: 0; }
  .n .card { padding: var(--space-3); }
  .card-head { display: flex; align-items: center; gap: var(--space-2); }
  .card-head h3 { font-size: 18px; line-height: 1.25; letter-spacing: normal; }
  .help { width: 28px; height: 28px; min-width: 28px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; font: inherit; font-size: 13px; font-weight: 600; line-height: 1; padding: 0; }
  .hp { position: absolute; z-index: 5; top: 48px; left: var(--space-4); right: var(--space-4); max-width: 560px; padding: var(--space-4); display: grid; gap: var(--space-2); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-shadow: var(--shadow-tip); font-size: 13px; }
  .n .hp { left: var(--space-3); right: var(--space-3); }
  .hp h4 { font-size: 14px; letter-spacing: normal; }
  .hp code, .howto code { font-family: var(--mono); font-size: 12px; overflow-wrap: anywhere; background: var(--surface-2); padding: 2px 6px; border-radius: var(--radius-sm); }
  .hp details summary { cursor: pointer; text-decoration: underline; text-underline-offset: 3px; width: max-content; min-height: 28px; display: flex; align-items: center; }
  .hp details p { margin-top: var(--space-2); }
  .cap { font-size: 14px; color: var(--text); }
  .status { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); border: 1px solid var(--line); border-left-width: 3px; border-radius: var(--radius-sm); background: var(--surface-2); }
  .status svg { flex: none; width: 28px; height: 28px; }
  .status.good { border-left-color: var(--tone-ok); } .status.good svg { color: var(--tone-ok); }
  .status.warn { border-left-color: var(--warn); } .status.warn svg { color: var(--warn); }
  .status.bad { border-left-color: var(--bad); } .status.bad svg { color: var(--bad); }
  .status.idle { border-left-color: var(--pending); } .status.idle svg { color: var(--text-2); }
  .status h4, .status .h4 { font-size: 16px; line-height: 1.3; letter-spacing: normal; margin: 0; font-weight: 700; }
  .status p { font-size: 13px; color: var(--text-2); }
  .status > div { flex: 1; min-width: 0; }
  .status .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: var(--space-2); }
  .status .acts .btn { min-height: 32px; font-size: 13px; }
  .help.sm { width: 24px; height: 24px; min-width: 24px; font-size: 12px; vertical-align: middle; margin-left: 4px; }
  .note { font-size: 13px; color: var(--text); padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 3px solid var(--control-line); border-radius: var(--radius-sm); }
  .note.warn { border-left-color: var(--warn); }
  .notes { display: grid; gap: var(--space-2); }
  .skel { height: 14px; border-radius: 2px; background: var(--surface-2); }
  .skels { display: grid; gap: var(--space-3); }
  .row-btns { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .howto { display: grid; gap: var(--space-2); font-size: 13px; }
  .pill { font-size: 12px; font-weight: 500; color: var(--text-2); }
  .answer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2); font-size: 13px; color: var(--text); padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 3px solid var(--accent); border-radius: var(--radius-sm); }
  .n .btn, .n .status .acts .btn { min-height: 44px; }

  .lane { display: grid; gap: 6px; min-width: 0; }
  ul.lane { gap: 2px; }
  .sv { display: grid; grid-template-columns: var(--lab-w) minmax(0, 1fr); align-items: end; gap: var(--space-3); min-width: 0; }
  .sv-lab { min-height: 24px; align-content: center; display: grid; justify-items: start; gap: 0; min-width: 0; padding: 0 6px; border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; text-align: left; color: var(--text); line-height: 1.15; font: inherit; line-height: 1.15; }
  .sv-lab:hover { border-color: var(--control-line); }
  .sv-lab[aria-pressed='true'] { border-color: var(--accent); background: var(--surface-2); }
  .sv-lab .nm { font-weight: 600; font-size: 13px; max-width: 100%; overflow-wrap: anywhere; }
  .sv-lab .chip { margin-top: 2px; font-size: 11px; padding: 0 8px; }
  .bar { --gut: 14px; position: relative; height: 32px; min-width: 0; }
  .seg { position: absolute; top: var(--gut); bottom: 0; display: flex; align-items: center; padding: 0; overflow: hidden; white-space: nowrap; font-size: 12px; line-height: 16px; font-weight: 600; color: var(--text); border: 1px solid transparent; border-radius: 1px; }
  .seg.nw > span { visibility: hidden; }
  .seg[data-s='4'] { background: color-mix(in srgb, var(--tone-ok) 30%, transparent); border-color: color-mix(in srgb, var(--tone-ok) 70%, transparent); }
  .seg[data-s='1'] { background: color-mix(in srgb, var(--bad) 42%, transparent); border-color: var(--bad); }
  .seg[data-s='7'] { background: repeating-linear-gradient(90deg, color-mix(in srgb, var(--warn) 48%, transparent) 0 5px, color-mix(in srgb, var(--warn) 14%, transparent) 5px 9px); border-color: var(--warn); }
  .seg[data-s='2'], .seg[data-s='5'] { background: repeating-linear-gradient(45deg, color-mix(in srgb, var(--state-rising) 50%, transparent) 0 4px, color-mix(in srgb, var(--state-rising) 12%, transparent) 4px 8px); border-color: var(--state-rising); }
  .seg[data-s='3'], .seg[data-s='6'] { background: repeating-linear-gradient(-45deg, color-mix(in srgb, var(--state-falling) 50%, transparent) 0 4px, color-mix(in srgb, var(--state-falling) 12%, transparent) 4px 8px); border-color: var(--state-falling); }
  .seg[data-s='0'] { background: transparent; border: 1px dotted var(--pending); color: var(--text-2); font-weight: 400; }
  .seg[data-s='gap'] { background: repeating-linear-gradient(45deg, transparent 0 6px, color-mix(in srgb, var(--idle-line) 55%, transparent) 6px 7px); color: var(--text-2); font-weight: 400; }
  .seg[data-s='unread'] { left: 0; right: 0; background: repeating-linear-gradient(45deg, transparent 0 6px, color-mix(in srgb, var(--warn) 40%, transparent) 6px 7px), repeating-linear-gradient(-45deg, transparent 0 6px, color-mix(in srgb, var(--warn) 40%, transparent) 6px 7px); border: 1px dashed var(--warn); color: var(--text); font-weight: 400; }
  .seg.unread-b { cursor: pointer; font: inherit; font-size: 12px; text-align: left; color: var(--text); }
  .seg span { margin: 0 3px; padding: 0 3px; border-radius: 2px; background: color-mix(in srgb, var(--bg) 55%, transparent); }
  .seg[data-s='gap'] span, .seg[data-s='unread'] span { background: var(--bg); }
  .seg[data-short] { z-index: 1; }
  .seg[data-short] > span { visibility: hidden; }
  .seg[data-short][data-s='1'] { z-index: 2; }
  .mk { position: absolute; top: 0; width: 24px; height: 24px; margin-left: -12px; padding: 0; border: 0; background: transparent; z-index: 3; color: var(--text); }
  .mk:focus-visible, .kb .mk:focus { outline: none; }
  .mk:focus-visible .g, .kb .mk:focus .g { outline: 2px solid var(--focus); outline-offset: 0; }
  .mk .g { position: absolute; left: 12px; top: 0; transform: translateX(-50%); display: flex; align-items: center; justify-content: center; color: var(--text); }
  .mk::after { content: ''; position: absolute; left: 11px; width: 2px; bottom: calc(24px - var(--gut, 14px)); background: var(--text); }
  .mk.ch .g { top: 1px; width: 8px; height: 8px; border: 2px solid var(--text); background: var(--bg); transform: translateX(-50%) rotate(45deg); }
  .mk.ch::after { top: 10px; }
  .mk.ch[aria-expanded='true'] .g { background: var(--text); }
  .mk.rs .g { width: 12px; height: 12px; color: var(--accent); border-radius: 50%; }
  .mk.rs .g :global(svg) { width: 12px; height: 12px; }
  .mk.rs::after { top: 11px; background: var(--accent); }
  .mk.rs[aria-expanded='true'] .g { background: var(--accent); color: var(--accent-ink); }
  .mk.rs[aria-expanded='true'] .g :global(svg) { width: 10px; height: 10px; }
  .mk.grp .g { min-width: 16px; height: 12px; padding: 0 3px; border-radius: 6px; background: var(--text); color: var(--bg); font-size: 11px; font-weight: 700; line-height: 12px; }
  .mk.grp.rs .g { background: var(--accent); color: var(--accent-ink); }
  .mk.grp::after { top: 12px; }
  .mk.grp[aria-expanded='true'] .g { background: var(--bg); color: var(--text); box-shadow: inset 0 0 0 1.5px var(--text); }
  .mk.grp.rs[aria-expanded='true'] .g { color: var(--accent); box-shadow: inset 0 0 0 1.5px var(--accent); }
  .axis { position: sticky; top: calc(-1 * var(--space-5)); z-index: 4; display: grid; grid-template-columns: var(--lab-w) minmax(0, 1fr); gap: var(--space-3); padding: var(--space-1) 0; border-bottom: 1px solid var(--line); background: var(--bg); font-size: 11px; color: var(--text-2); }
  .n .axis { top: calc(-1 * var(--space-3)); grid-template-columns: minmax(0, 1fr); gap: 0; }
  .axis .ticks { position: relative; height: 18px; }
  .axis .ticks span { position: absolute; transform: translateX(-50%); white-space: nowrap; }
  .axis .ticks span:first-child { transform: none; }
  .axis .ticks span:last-child { transform: translateX(-100%); }
  .axis .utc { align-self: center; }
  .hover-read { min-height: 18px; font-size: 12px; color: var(--text-2); font-family: var(--mono); }
  .tip { position: absolute; z-index: 6; width: min(440px, calc(100% - 2 * var(--space-4))); display: grid; gap: var(--space-1); padding: var(--space-3) var(--space-4); border: 1px solid var(--control-line); background: var(--surface-2); border-radius: var(--radius-sm); box-shadow: var(--shadow-tip); font-size: 13px; }
  .tip .row-btns { margin-top: var(--space-1); }
  .tip-h { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); }
  .tip-h b { font-size: 14px; }
  .tip-h .sn { font-family: var(--mono); font-size: 12px; font-weight: 400; color: var(--text-2); }
  .tip .x { min-width: 32px; min-height: 32px; font-size: 20px; }
  .tip p { color: var(--text); }
  .tip .sub { color: var(--text-2); font-size: 12px; }
  .out-lab { position: absolute; top: 100%; margin-top: 1px; font-size: 11px; font-weight: 600; color: var(--text); white-space: nowrap; pointer-events: none; }
  .bar.has-out { margin-bottom: 14px; }
  .legend { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-2); }
  .lg { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; padding: 2px 8px; border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; font: inherit; font-size: 12px; color: var(--text); }
  .lg:hover { border-color: var(--control-line); }
  .lg[aria-pressed='true'] { border-color: var(--accent); background: var(--surface-2); }
  .lg .sw { position: relative; display: inline-block; width: 22px; height: 14px; top: 0; bottom: auto; padding: 0; }
  .lg .mkw { position: relative; display: inline-block; width: 18px; height: 18px; }
  .lg .mkw .mk { --gut: 18px; top: 0; left: 9px; height: 18px; width: 18px; margin-left: -9px; pointer-events: none; }
  .lg .mkw .mk .g { left: 9px; }
  .lg .mkw .mk::after { left: 8px; bottom: 0; }
  table, th, td { font-family: var(--font); }
  .tip .mini { width: auto; justify-self: start; border-collapse: collapse; font-size: 12px; white-space: normal; }
  .tip .mini td { padding: 1px 12px 1px 0; vertical-align: top; border: 0; background: none; color: var(--text); }
  .tip .mini td.t { font-family: var(--mono); white-space: nowrap; color: var(--text-2); }
  .chg summary, .cmd > summary { cursor: pointer; }
  .chg summary { font-size: 13px; color: var(--text-2); min-height: 32px; display: flex; align-items: center; width: max-content; text-decoration: underline; text-underline-offset: 3px; }
  .chg table { width: 100%; border-collapse: collapse; font-size: 12px; margin-top: var(--space-1); white-space: normal; }
  .chg th, .chg td { padding: 4px 6px; text-align: left; border-bottom: 1px solid var(--line); overflow-wrap: break-word; vertical-align: top; background: none; box-shadow: none; color: var(--text); font-variant-numeric: normal; }
  .chg th { color: var(--text-2); font-weight: 600; font-size: 12px; }
  .chg td.t { white-space: nowrap; font-family: var(--mono); }
  .n .chg thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .n .chg table, .n .chg tbody { display: block; }
  .n .chg tr { display: flex; flex-wrap: wrap; column-gap: var(--space-3); padding: 4px 0; border-bottom: 1px solid var(--line); }
  .n .chg td { display: block; min-width: 0; max-width: 100%; padding: 0; border: 0; }
  .n .chg td:nth-child(2), .n .chg td:nth-child(3) { flex-basis: 100%; }
  .n .chg td[data-h]::before { content: attr(data-h) ': '; color: var(--text-2); }
  .cmd { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--bg); padding: 0 var(--space-4); }
  .cmd > summary { min-height: 44px; display: flex; align-items: center; font-weight: 600; }
  .cmd .door { display: grid; grid-template-columns: 130px minmax(0, 1fr) auto; align-items: center; gap: var(--space-3); padding: var(--space-2) 0; border-top: 1px solid var(--line); }
  .n .cmd .door { grid-template-columns: minmax(0, 1fr); }
  .cmd code { font-family: var(--mono); font-size: 12px; overflow-wrap: anywhere; background: var(--surface-2); padding: 4px 8px; border-radius: var(--radius-sm); }
  .cmd .door b { font-size: 13px; }
  .cmd p { font-size: 13px; padding: var(--space-2) 0 var(--space-3); color: var(--text-2); }
  .n .sv { grid-template-columns: minmax(0, 1fr); gap: 2px; }
  .n .sv-lab { grid-auto-flow: column; justify-content: start; gap: var(--space-2); align-items: baseline; }
</style>
