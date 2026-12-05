<script lang="ts">
  import type { BlackboxItem } from '../lib/blackbox';
  import { statusRow, type AreaCard } from '../lib/blackboxAreas';
  import { BBA_TEXT as T } from '../lib/copy/blackboxAreasCopy';
  import { BB_TEXT } from '../lib/copy/blackboxCopy';
  import Chip from './BlackboxStatusChip.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  let { item, cards, last, onOpen }: { item: BlackboxItem; cards: AreaCard[]; last: string; onOpen: () => void } = $props();
  const row = $derived(statusRow(cards, item, last));
</script>

<div class="row-top">
  <strong>{item.name}</strong><span class="pill">{item.thisPc ? T.rowThisPc : T.rowAnother}</span>
  {#if !item.thisPc}<Chip word={T.viewOnly} />{/if}
  <Chip tone={row.tone} word={row.word} />
  {#if row.on}<span class="state good"><Icon kind="rec" size={14} />{T.recorderOn}</span>{/if}
</div>
<p>{row.line}</p>
<div><button type="button" class="btn" data-open-for={item.id} data-act="open-status" aria-label={BB_TEXT.openStatus + ': ' + item.name} onclick={onOpen}>{BB_TEXT.openStatus}</button></div>

<style>
  .row-top { font-size: 14px; line-height: 1.5; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); color: var(--text); }
  .row-top strong { font-size: 16px; overflow-wrap: anywhere; }
  .pill { line-height: 1.5; font-size: 12px; font-weight: 500; color: var(--text-2); }
  .state { display: inline-flex; align-items: center; gap: 4px; font-size: 12px; font-weight: 600; color: var(--tone-ok); }
  p { margin: 0; font-size: 13px; }
  .btn { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; gap: 6px; font-size: 14px; line-height: 1.5; color: var(--text-2); }
  .btn:hover { border-color: var(--accent); }
  @media (max-width: 600px) { .btn { min-height: 44px; } }
</style>
