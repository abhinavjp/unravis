<script lang="ts">
  import type { Tone } from '../lib/blackbox';
  import Icon from './BlackboxStatusIcon.svelte';
  let { tone, word, card = false, hint }: { tone?: Tone | 'busy'; word: string; card?: boolean; hint?: string } = $props();
</script>

<span class="chip {tone ?? ''}" class:in-card={card} title={hint}>
  {#if tone}<Icon kind={tone} size={12} />{/if}{word}
</span>

<style>
  .chip { display: inline-flex; align-items: center; gap: 6px; min-height: 0; padding: 1px 10px; border: 0; border-radius: 999px; font-size: 12px; font-weight: 600; line-height: 1.5; background: var(--surface-2); color: var(--text-2); white-space: nowrap; }
  .chip.good { color: var(--tone-ok); }
  .chip.warn { color: var(--warn); }
  .chip.bad { color: var(--bad); }
  .chip.in-card { justify-self: start; white-space: normal; padding: 1px 8px; gap: 4px; line-height: 1.35; }
</style>
