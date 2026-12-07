<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../lib/appState.svelte';
  import type { BlackboxItem, ThisPc } from '../../lib/blackbox';
  import { checks, checkSources, canAsk, sourcesOf } from '../../lib/blackboxCheck.svelte';
  import { CHECK_KINDS, checkKey, stateOf } from '../../lib/blackboxCheck';
  import { CHK_GLYPH, CHK_SHORT, CHK_STATE_WORD, CHK_TEXT, CHK_TONE, chkChipLabel, CHK_KIND } from '../../lib/copy/blackboxCheckCopy';

  /** The three small marks on a row of the Blackbox list. They show the last result of this page only; nothing is checked from here. */
  let { item, thisPc, onOpen }: { item: BlackboxItem; thisPc?: ThisPc; onOpen: () => void } = $props();
  onMount(() => { void checkSources.load(app.info?.demo === true); });
  const src = $derived(sourcesOf(item, thisPc));
</script>

<div class="chips" role="group" aria-label={CHK_TEXT.chipsLabel} data-check-chips={item.id}>
  <span class="lead" aria-hidden="true">{CHK_TEXT.chipsLabel}</span>
  {#each CHECK_KINDS as k (k)}
    {@const st = stateOf(checks.get(checkKey(item.id, k)), canAsk(src[k]))}
    <button type="button" class="chip {CHK_TONE[st]}" data-chip={k} data-check-state={st} aria-label={chkChipLabel(k, st, '', item.name)} title={CHK_KIND[k] + ': ' + CHK_STATE_WORD[st]} onclick={onOpen}>
      <span class="glyph" aria-hidden="true">{CHK_GLYPH[st]}</span>{CHK_SHORT[k]}
    </button>
  {/each}
</div>

<style>
  .chips { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 6px 0 2px; }
  .lead { color: var(--text-2); font-size: 0.8125rem; margin-right: 2px; white-space: nowrap; }
  .chip { display: inline-flex; align-items: center; gap: 4px; padding: 2px 10px; min-height: 28px; font: inherit; font-size: 0.8125rem; white-space: nowrap; color: var(--text); background: var(--surface); border: 1px solid var(--control-line, var(--line)); border-radius: 999px; cursor: pointer; }
  .chip:hover { background: var(--surface-2); }
  .glyph { display: inline-block; min-width: 1em; text-align: center; font-weight: 700; }
  .chip.good { border-color: var(--tone-ok, var(--line)); }
  .chip.good .glyph { color: var(--tone-ok, var(--text)); }
  .chip.bad { border-color: var(--bad); }
  .chip.bad .glyph { color: var(--bad); }
  .chip.idle { color: var(--text-2); }
  .chip:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
</style>
