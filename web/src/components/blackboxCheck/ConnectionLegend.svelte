<script lang="ts">
  import { CHK_GLYPH, CHK_STATE_WORD, CHK_TEXT } from '../../lib/copy/blackboxCheckCopy';
  /** What the marks on the Blackbox list mean. The same four words as the stickers of the Connections section. */
  const marks = ['ok', 'fail', 'idle', 'notset'] as const;
</script>

<p class="legend" aria-label="Meaning of the marks" data-check-legend>
  <span class="key">{CHK_TEXT.chipsLegend}</span>
  {#each marks as st (st)}<span><b aria-hidden="true">{CHK_GLYPH[st]}</b> {CHK_STATE_WORD[st].toLowerCase()}</span>{/each}
</p>

<style>
  .legend { display: flex; flex-wrap: wrap; gap: 4px 12px; margin: 0; font-size: 12px; color: var(--text-2); }
  .key { font-weight: 600; color: var(--text); }
</style>
