<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../lib/appState.svelte';
  import type { BlackboxItem, ThisPc } from '../../lib/blackbox';
  import { checks, checkSources, canAsk, sourcesOf } from '../../lib/blackboxCheck.svelte';
  import { CHECK_KINDS, checkKey, stateOf } from '../../lib/blackboxCheck';
  import { CHK_GLYPH, CHK_SHORT, CHK_STATE_WORD, CHK_TEXT, CHK_TONE, chkChipLabel } from '../../lib/copy/blackboxCheckCopy';

  /** The three small marks on a row of the Blackbox list. They show the last result of this page only; nothing is checked from here. */
  let { item, thisPc, onOpen }: { item: BlackboxItem; thisPc?: ThisPc; onOpen: () => void } = $props();
  onMount(() => { void checkSources.load(app.info?.demo === true); });
  const src = $derived(sourcesOf(item, thisPc));
</script>

<div class="chips" role="group" aria-label={CHK_TEXT.chipsLabel} data-check-chips={item.id}>
  <span class="lead" aria-hidden="true">{CHK_TEXT.chipsLabel}</span>
  {#each CHECK_KINDS as k (k)}
    {@const st = stateOf(checks.get(checkKey(item.id, k)), canAsk(src[k]))}
    <button type="button" class="chip {CHK_TONE[st]}" data-chip={k} data-check-state={st} aria-label={chkChipLabel(k, st, '', item.name)} onclick={onOpen}>
      <span aria-hidden="true">{CHK_GLYPH[st]}</span>{CHK_SHORT[k]}<span class="word">{CHK_STATE_WORD[st]}</span>
    </button>
  {/each}
</div>

<style>
  .chips { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font-size: 12px; }
  .lead { color: var(--text-2); }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 1px 8px; min-height: 24px; font: inherit; color: var(--text-2); background: var(--surface-2); border: 1px solid var(--line); border-radius: 999px; cursor: pointer; }
  .chip.good { color: var(--tone-ok, var(--text)); border-color: var(--tone-ok, var(--line)); }
  .chip.bad { color: var(--bad); border-color: var(--bad); }
  .word { font-weight: 600; }
  .chip:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  @media (max-width: 600px) { .chip { min-height: 32px; } }
</style>
