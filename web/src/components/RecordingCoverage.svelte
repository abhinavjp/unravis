<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api';
  import { app } from '../lib/appState.svelte';
  import { loadCode } from '../lib/livenessCore';
  import type { BlackboxItem } from '../lib/blackbox';
  import WindowPicker from '../lib/components/WindowPicker.svelte';
  import { COVERAGE_TEXT as T } from '../lib/copy/coverageScreenCopy';
  import {
    CoverageError, ROW_TYPES, caseHeadline, caseWindows, checkedNote, dayBefore, headline, sqlRowNote, typeReason, lastDay, nowChip, quickRanges, readCoverage, retentionLine, sameRange, sqlCommandHelps,
    stamp, windowChip, windowProblem, type CoverageAnswer, type Stretch
  } from '../lib/coverageScreen';
  import { parseStamp, type Range } from '../lib/tracing/pickerModel';

  // What one Blackbox recorded, kind by kind (BL-1005). The window is this screen's own: a case only gives its starting windows.
  let { item, onClose, onOpenCase }: { item: BlackboxItem; onClose: () => void; onOpenCase?: (caseId: string) => void } = $props();

  let dialog = $state<HTMLDialogElement>();
  let incStart = $state('');
  let incEnd = $state('');
  let refStart = $state('');
  let refEnd = $state('');
  let fromCase = $state<{ id: string; title: string; incident: Range; reference: Range | null } | null>(null);
  let caseWithout = $state(false);
  let answer = $state.raw<CoverageAnswer | null>(null);
  let busy = $state(true);
  let failed = $state<{ text: string; reason: string } | null>(null);
  let problem = $state('');
  let maxDays = $state(30);
  let showHelp = $state(false);
  let copied = $state(false);
  let gaps = $state<{ title: string; list: Stretch[]; more: number } | null>(null);
  let note = $state('');
  let sqlOpen = $state(false);
  let referenceHelp = $state(false);
  // Not the start windows of a case and not the last 24 hours: the person chose them.
  let chosen = $state(false);
  let run = 0;
  let shown = '';

  const incident = $derived<Range>({ start: incStart, end: incEnd });
  const reference = $derived<Range | null>(refStart && refEnd ? { start: refStart, end: refEnd } : null);
  const row = $derived(answer?.items[0] ?? null);
  const now = $derived(answer?.now ?? new Date().toISOString());
  const head = $derived(row ? (fromCase ? caseHeadline(row, now) : headline(row, now)) : null);
  const changed = $derived(!!fromCase && !(sameRange(incident, fromCase.incident) && sameRange(reference, fromCase.reference)));
  const source = $derived(fromCase ? (fromCase.title ? T.fromCase(fromCase.title) : T.fromOpenCase)
    : chosen ? T.chosen : row?.copy ? T.copyDay : caseWithout ? T.noCaseWindows : T.noCase);
  // A saved copy ends at its pull, so its "last 24 hours" and quick ranges count back from there.
  const latest = () => (row?.copy ? Date.parse(row.copy.pulledThrough) : Date.now());
  const quick = () => quickRanges(latest(), maxDays);

  function setWindows(next: { incident: Range; reference: Range | null }) {
    incStart = next.incident.start;
    incEnd = next.incident.end;
    refStart = next.reference?.start ?? '';
    refEnd = next.reference?.end ?? '';
    void load();
  }

  function pick() {
    chosen = true;
    void load();
  }

  /** Refresh reads the same windows again and then says what that read found. */
  async function refresh() {
    await load();
    if (row && !failed) note = checkedNote(row);
  }

  async function load() {
    note = '';
    const comparison = refStart && refEnd ? { start: refStart, end: refEnd } : null;
    // A table read for other windows is never left under the new ones, and an older read still on its way is dropped.
    const asked = [incStart, incEnd, refStart, refEnd].join('|');
    if (asked !== shown) { answer = null; gaps = null; failed = null; }
    shown = asked;
    const mine = ++run;
    problem = windowProblem({ start: incStart, end: incEnd }, comparison, maxDays);
    if (problem) { busy = false; return; }
    busy = true;
    failed = null;
    gaps = null;
    try {
      const got = await readCoverage(item.id, { start: incStart, end: incEnd }, comparison);
      if (mine !== run) return;
      const pulled = Date.parse(got.items[0]?.copy?.pulledThrough ?? '');
      if (!chosen && !fromCase && parseStamp(incEnd) > pulled) { setWindows({ incident: lastDay(pulled), reference: null }); return; }
      answer = got;
      maxDays = got.items[0]?.windows?.maxWindowDays ?? maxDays;
    } catch (error) {
      if (mine !== run) return;
      const known = error instanceof CoverageError ? error : new CoverageError(T.readError, 'unreadable');
      if (known.reason === 'bad_window') problem = known.message;
      else failed = { text: known.message, reason: known.reason };
    } finally {
      if (mine === run) busy = false;
    }
  }

  async function start() {
    const caseId = app.activeCaseId;
    if (caseId) {
      let windows = caseWindows(app.savedWindows);
      if (!windows) windows = await api.caseWorkspace(caseId).then((w) => caseWindows((w as { windows?: unknown } | null)?.windows), () => null);
      if (windows) {
        const title = await loadCode(() => import('../lib/cases')).then(({ getCaseView }) => getCaseView(caseId)).then((v) => v.title ?? '', () => '');
        fromCase = { id: caseId, title, ...windows };
      } else caseWithout = true;
    }
    setWindows(fromCase ?? { incident: lastDay(Date.now()), reference: null });
  }

  function addReference() {
    const before = dayBefore({ start: incStart, end: incEnd });
    refStart = before.start;
    refEnd = before.end;
    pick();
  }

  function removeReference() {
    refStart = '';
    refEnd = '';
    pick();
  }

  function last24() {
    chosen = false;
    setWindows({ incident: lastDay(latest()), reference: null });
    note = T.last24Set;
  }

  async function copyCommand() {
    try { await navigator.clipboard.writeText(T.cmd); copied = true; } catch { copied = false; }
  }

  async function showGaps(windowName: string, kindName: string, list: Stretch[], more: number) {
    gaps = { title: kindName + ': ' + T.gapsIn(list.length + more, windowName), list, more };
    await tick();
    dialog?.querySelector<HTMLElement>('.cov-gaps')?.scrollIntoView({ block: 'nearest' });
  }

  onMount(() => { dialog?.showModal(); void start(); });
</script>

<!-- Esc closes this pop-up only; an open time picker inside it takes its own Esc first. -->
<svelte:window onkeydowncapture={(e) => { if (e.key !== 'Escape' || !dialog?.open || (e.target instanceof Element && e.target.closest('.pkwrap'))) return; e.preventDefault(); e.stopPropagation(); dialog.close(); }} />

<dialog bind:this={dialog} class="cov" aria-labelledby="cov-title" onclose={onClose}>
  <header class="cov-head">
    <div class="cov-title"><h2 id="cov-title">{T.title}</h2><p>{T.host(item.name)}</p></div>
    <button type="button" class="secondary-button" disabled={busy} onclick={() => void refresh()}>{T.refresh}</button>
    <button type="button" class="secondary-button cov-q" aria-label={T.help} aria-expanded={showHelp} aria-controls="cov-help" onclick={() => (showHelp = !showHelp)}>?</button>
  </header>
  <div class="cov-body">
    <div aria-live="polite">
      {#if failed}
        <section class="cov-headline {failed.reason === 'busy' ? 'warn' : 'bad'}"><span aria-hidden="true">×</span><div><p>{failed.text}</p><button type="button" class="primary-button" onclick={() => void load()}>{T.retry}</button></div></section>
      {:else if busy && !answer}
        <section class="cov-headline idle"><span aria-hidden="true">◷</span><p>{T.loading}</p></section>
      {:else if head}
        <section class="cov-headline {head.tone}"><span aria-hidden="true">{head.mark}</span><div><p>{head.text}</p>{#if head.hint}<p class="cov-hint">{head.hint}</p>{/if}{#if head.retry}<button type="button" class="primary-button" disabled={busy} onclick={() => void load()}>{T.retry}</button>{/if}</div></section>
      {/if}
    </div>

    <p class="cov-hint" role="status" data-checked-note hidden={!note}>{note}</p>

    {#if row && sqlCommandHelps(row)}
      <div class="cov-box">
        <p>{T.cmdPrompt(item.name)}</p>
        <p class="cov-row"><code>{T.cmd}</code><button type="button" class="secondary-button" onclick={() => void copyCommand()}>{T.copy}</button><span role="status">{copied ? T.copied : ''}</span></p>
        <p class="cov-hint">{T.cmdAfter}</p>
      </div>
    {/if}

    {#if showHelp}<div class="cov-box cov-hint" id="cov-help">{#each T.helpLines as line (line)}<p>{line}</p>{/each}</div>{/if}

    {#if incStart}
      <section class="cov-windows" aria-label={T.window}>
        <p class="cov-row"><strong>{T.window}</strong>{#if answer}<span class="cov-hint">{T.asOf(stamp(now, now))}</span>{/if}</p>
        <p class="cov-row"><span>{source}</span>{#if fromCase && onOpenCase}<button type="button" class="quiet-button" onclick={() => fromCase && onOpenCase?.(fromCase.id)}>{T.openCase}</button>{/if}</p>
        <div class="cov-box">
          <div class="cov-row"><strong>{T.incident}</strong>
            <WindowPicker label={T.incident} bind:start={incStart} bind:end={incEnd} quickRanges={quick} disabled={busy} onchange={pick} />
          </div>
          <div class="cov-row">
            {#if refStart}
              <strong>{T.reference}</strong>
              <WindowPicker label={T.reference} bind:start={refStart} bind:end={refEnd} quickRanges={quick} disabled={busy} onchange={pick} />
              <button type="button" class="quiet-button" disabled={busy} aria-label={T.removeReference} onclick={removeReference}>{T.remove}</button>
            {:else}
              <span><strong>{T.reference}</strong> <span class="cov-hint">{T.noReference}</span></span>
              <button type="button" class="secondary-button" disabled={busy} onclick={addReference}>{T.addReference}</button>
            {/if}
          </div>
          {#if problem}<p class="cov-problem" role="alert">{problem}</p>{/if}
          {#if row?.windows?.comparisonMissing && refStart}<p class="cov-warn">{row.windows.comparisonMissing}</p>{/if}
          <div class="cov-row">
            {#if !fromCase}<button type="button" class="secondary-button" disabled={busy} onclick={last24}>{T.last24}</button>{/if}
            {#if changed}<button type="button" class="secondary-button" disabled={busy} onclick={() => fromCase && setWindows(fromCase)}>{T.reset}</button><span class="cov-hint">{T.changed}</span>{/if}
          </div>
          <p class="cov-hint">{row?.copy ? T.whenPulledHint : T.rightNowHint}</p>
        </div>
      </section>
    {/if}

    {#if row}
      {@const investigation = row.windows?.investigation}
      {@const comparison = row.windows?.comparison}
      {@const columns = comparison ? [{ name: T.incident, result: investigation }, { name: T.reference, result: comparison }] : [{ name: T.incident, result: investigation }]}
      <div class="cov-table" aria-busy={busy}>
        <table aria-label={T.tableLabel}>
          <thead><tr><th scope="col">{T.data}</th><th scope="col">{row.copy ? T.whenPulled : T.rightNow}</th>{#each columns as column, i (column.name)}<th scope="col">{column.name}{#if i === 1}<button type="button" class="quiet-button cov-thq" aria-label={T.referenceHelp} title={T.referenceHint} aria-expanded={referenceHelp} aria-controls="cov-ref-help" onclick={() => (referenceHelp = !referenceHelp)}>?</button>{/if}</th>{/each}</tr></thead>
          <tbody>
            {#each ROW_TYPES as type (type)}
              {@const data = row.dataTypes?.find((d) => d.type === type)}
              {@const state = nowChip(row, data)}
              {@const sql = type === 'sql' ? sqlRowNote(row) : null}
              <tr data-type={type}>
                <th scope="row">{T.typeName(type)}{#if T.typeHint(type)}<span class="cov-rowhint">{T.typeHint(type)}</span>{/if}
                  {#if typeReason(data)}<span class="cov-rowhint" data-reason>{typeReason(data)}</span>{/if}
                  {#if sql}
                    <span class="cov-rowhint">{sql.cause}</span>
                    {#if sql.details}<button type="button" class="quiet-button cov-more" aria-expanded={sqlOpen} aria-controls="cov-sql-detail" onclick={() => (sqlOpen = !sqlOpen)}>{sqlOpen ? T.hideDetails : T.showDetails}</button>{/if}
                  {/if}
                </th>
                <td><span class="cov-chip {state.tone}" title={state.note}><span aria-hidden="true">{state.mark}</span>{state.word}</span></td>
                {#each columns as column (column.name)}
                  <td>
                    {#if column.result}
                      {@const kind = column.result.kinds.find((k) => k.type === type)}
                      {@const cell = windowChip(row, data, kind)}
                      {#if cell.gaps}
                        <button type="button" class="cov-gapbtn" title={cell.note} onclick={() => void showGaps(column.name, T.typeName(type), cell.gaps ?? [], kind?.missingMore ?? 0)}><span aria-hidden="true">{cell.mark}</span> {cell.word}</button>
                      {:else}
                        <span class="cov-chip {cell.tone}" title={cell.note}><span aria-hidden="true">{cell.mark}</span>{cell.word}</span>
                      {/if}
                    {/if}
                  </td>
                {/each}
              </tr>
              {#if sql?.details}<tr id="cov-sql-detail" hidden={!sqlOpen}><td class="cov-hint" colspan={2 + columns.length}>{sql.details}</td></tr>{/if}
            {/each}
          </tbody>
        </table>
      </div>
      {#if row.copy && columns.some((c) => c.result?.clampedToPull)}<p class="cov-hint">{T.copyWindow(stamp(row.copy.pulledThrough, now))}</p>{/if}
      {#if [investigation, comparison].some((w) => w?.kinds.some((k) => k.state === 'not-recorded'))}<p class="cov-hint">{T.notRecordedHint}{#if comparison?.kinds.some((k) => k.state === 'not-recorded')}{' '}{T.referenceHint}{/if}</p>{/if}
      {#if comparison}<p class="cov-hint" id="cov-ref-help" hidden={!referenceHelp}>{T.referenceHint}</p>{/if}
      {#if gaps}
        <div class="cov-box cov-gaps">
          <p class="cov-row"><strong>{gaps.title}</strong><button type="button" class="secondary-button" onclick={() => (gaps = null)}>{T.closeList}</button></p>
          <ul aria-label={T.gapList}>{#each gaps.list as g (g.from)}<li>{T.gapLine(stamp(g.from, now), stamp(g.to, now))}</li>{/each}{#if gaps.more}<li>{T.moreGaps(gaps.more)}</li>{/if}</ul>
        </div>
      {/if}
      <p class="cov-hint">{retentionLine(row, now)}</p>
    {/if}
  </div>
  <footer class="cov-foot"><button type="button" class="secondary-button" onclick={() => dialog?.close()}>{T.close}</button></footer>
</dialog>

<style>
  .cov { width: min(980px, calc(100vw - 32px)); max-height: calc(100vh - 32px); padding: 0; overflow: auto; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); }
  .cov::backdrop { background: var(--scrim); }
  .cov-head, .cov-foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-5); }
  .cov-head { border-bottom: 1px solid var(--line); }
  .cov-foot { border-top: 1px solid var(--line); }
  .cov-title { margin-right: auto; min-width: 0; overflow-wrap: anywhere; }
  .cov-title h2, .cov-title p, .cov p { margin: 0; }
  .cov-title p, .cov-hint { color: var(--text-2); font-size: 13px; }
  .cov-q { min-width: 40px; border-radius: 50%; }
  .cov-body { display: grid; gap: var(--space-4); padding: var(--space-5); min-width: 0; }
  .cov-headline { display: flex; gap: var(--space-3); align-items: center; min-height: 64px; padding: var(--space-3) var(--space-4); background: var(--surface-2); border: 1px solid var(--line); border-left: 5px solid currentColor; }
  .cov-headline div { display: grid; gap: 4px; justify-items: start; }
  .cov-headline p { color: var(--text); font-size: 18px; font-weight: 600; }
  .cov-headline .cov-hint { color: var(--text-2); font-size: 13px; font-weight: 400; }
  .good { color: var(--tone-ok, var(--accent)); }
  .warn, .cov-warn { color: var(--warn); }
  .bad, .cov-problem { color: var(--bad); }
  .idle { color: var(--text-2); }
  .cov-box { display: grid; gap: var(--space-2); padding: var(--space-3); background: var(--surface-2); border: 1px solid var(--line); min-width: 0; }
  .cov-windows { display: grid; gap: var(--space-3); min-width: 0; }
  .cov-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
  .cov-table { border: 1px solid var(--line); min-width: 0; }
  table { border-collapse: collapse; width: 100%; table-layout: fixed; white-space: normal; font-family: inherit; }
  th, td { padding: 9px var(--space-3); text-align: left; overflow-wrap: anywhere; vertical-align: middle; font-family: inherit; }
  thead { color: var(--text-2); background: var(--surface-2); font-size: 12px; }
  tbody tr { border-top: 1px solid var(--line); }
  .cov-rowhint { display: block; color: var(--text-2); font-size: 12px; font-weight: 400; }
  .cov-chip { display: inline-flex; flex-wrap: wrap; align-items: center; column-gap: 5px; padding: 2px 8px; border-radius: 12px; background: var(--surface-2); font-size: 12px; font-weight: 600; }
  .cov-thq, .cov-more { padding: 0 6px; margin-left: 4px; }
  .cov-more { margin-left: 0; text-decoration: underline; font-size: 12px; }
  .cov-gapbtn { padding: 2px 8px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; color: var(--warn); font-size: 12px; font-weight: 600; text-align: left; text-decoration: underline; }
  .cov-gaps ul { margin: 0; padding-left: 18px; max-height: 190px; overflow-y: auto; font-size: 13px; }
  @media (max-width: 620px) {
    .cov-body, .cov-head, .cov-foot { padding: var(--space-3); }
    th, td { padding: 7px 4px; font-size: 12px; }
  }
</style>
