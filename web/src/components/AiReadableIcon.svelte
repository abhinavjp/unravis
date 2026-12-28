<script lang="ts">
  let { name }: { name: 'on' | 'off' | 'stale' | 'orphan' | 'unk' | 'shield' | 'ok' } = $props();
</script>

<svg class="ic" viewBox="0 0 24 24" aria-hidden="true">
  {#if name === 'on'}<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z" /><circle cx="12" cy="12" r="3" />
  {:else if name === 'off'}<circle cx="12" cy="12" r="9" /><path d="M6 6l12 12" />
  {:else if name === 'stale' || name === 'orphan'}<path d="M12 3l10 18H2z" /><path d="M12 10v5M12 18v.5" />
  {:else if name === 'unk'}<path d="M9 9a3 3 0 1 1 4 3c-1 .5-1 1-1 2M12 18v.5" /><circle cx="12" cy="12" r="10" />
  {:else if name === 'shield'}<path d="M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6z" />
  {:else}<path d="M4 13l5 5L20 6" />{/if}
</svg>

<style>
  .ic { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; flex: none; }
</style>
