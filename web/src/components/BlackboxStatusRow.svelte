<script lang="ts">
  import type { BlackboxItem } from '../lib/blackbox';
  import { chartsCaption, statusRow, type AreaCard } from '../lib/blackboxAreas';
  import { BBA_TEXT as T } from '../lib/copy/blackboxAreasCopy';
  import { BB_TEXT } from '../lib/copy/blackboxCopy';
  import Chip from './BlackboxStatusChip.svelte';
  import Icon from './BlackboxStatusIcon.svelte';
  import { restartHead, restartOf, restartReason } from '../lib/blackboxRestart';

  let { item, cards, last, restartNote = '', onOpen, onCharts }: { item: BlackboxItem; cards: AreaCard[]; last: string; restartNote?: string; onOpen: () => void; onCharts: () => void } = $props();
  // BL-1049: while the recorder restarts the row is neutral, and red only after the grace the server reports.
  const restart = $derived(restartOf(item));
  const head = $derived(restart ? restartHead(restart) : null);
  const row = $derived.by(() => {
    const plain = statusRow(cards, item, last);
    if (head) return { ...plain, tone: head.tone, word: head.text, on: false, line: head.counter ? head.sub + ' ' + head.counter : head.sub };
    return restartNote && item.thisPc ? { ...plain, line: restartNote + ' ' + plain.line } : plain;
  });
  const why = $derived(restartReason(restart));
  const noReading = $derived(!item.facts?.lastSample);
  const wait = $derived(chartsCaption(item, cards[0]));
</script>

<div class="row-top">
  <strong>{item.name}</strong><span class="pill">{item.thisPc ? T.rowThisPc : T.rowAnother}</span>
  {#if !item.thisPc}<Chip word={T.viewOnly} hint={T.viewOnlyHint} />{/if}
  <Chip tone={row.tone} word={row.word} />
  {#if row.on}<span class="state good"><Icon kind="rec" size={14} />{T.recorderOn}</span>{/if}
</div>
<p>{row.line}</p>
<div>
  <div class="row-btns">
    <button type="button" class="btn" data-open-for={item.id} data-act="open-status" aria-label={BB_TEXT.openStatus + ': ' + item.name} onclick={onOpen}>{BB_TEXT.openStatus}</button>
    <button type="button" class="btn" data-act="open-charts" data-where="row" data-charts-for={item.id} aria-label={T.chartsLabel(item.name)}
      disabled={noReading || !!why} title={noReading ? wait : why || undefined} aria-describedby={noReading || why ? 'cc-row-' + item.id : undefined} onclick={onCharts}><Icon kind="chart" />{T.charts}</button>
  </div>
  {#if noReading || why}<p class="cc-note" id={'cc-row-' + item.id}>{noReading ? wait : why}</p>{/if}
</div>

<style>
  .row-top { font-size: 14px; line-height: 1.5; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); color: var(--text); }
  .row-top strong { font-size: 16px; overflow-wrap: anywhere; }
  .pill { line-height: 1.5; font-size: 12px; font-weight: 500; color: var(--text-2); }
  .state { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; font-weight: 600; color: var(--tone-ok); }
  p { margin: 0; font-size: 13px; color: var(--text-2); }
  .btn { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; gap: 6px; font-size: 14px; line-height: 1.5; color: var(--text-2); }
  .btn:hover:not(:disabled) { border-color: var(--accent); }
  .btn:disabled { opacity: .45; border-style: dashed; cursor: not-allowed; }
  .row-btns { display: flex; flex-wrap: wrap; gap: var(--space-2); font-size: 14px; line-height: 1.5; color: var(--text-2); }
  p.cc-note { margin: 6px 0 0; font-size: 12px; line-height: 16px; color: var(--text); }
  @media (max-width: 600px) { .btn { min-height: 44px; } .row-btns .btn { flex: 1 1 auto; justify-content: center; } }
</style>
