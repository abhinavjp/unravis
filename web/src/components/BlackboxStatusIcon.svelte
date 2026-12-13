<script lang="ts">
  import type { Tone } from '../lib/blackbox';
  let { kind, size = 16 }: { kind: Tone | 'rec' | 'chev' | 'chart' | 'busy' | 'shield'; size?: number } = $props();
</script>

<svg class:spin={kind === 'busy'} width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width={kind === 'rec' || kind === 'chev' || kind === 'chart' || kind === 'shield' ? 2 : 2.4} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  {#if kind === 'warn'}
    <path d="M12 3 2.5 20h19z M12 10v4.5 M12 17.5v.1" />
  {:else if kind === 'busy'}
    <circle cx="12" cy="12" r="9" opacity=".25" /><path d="M12 3a9 9 0 0 1 9 9" />
  {:else if kind === 'chev'}
    <path d="m9 6 6 6-6 6" />
  {:else if kind === 'chart'}
    <path d="M4 4v16h16"/><path d="m7.5 15 3.5-4.5 3 2.5 4.5-6"/>
  {:else if kind === 'shield'}
    <path d="M12 3 4.5 6v5.5c0 4.6 3.2 7.8 7.5 9.5 4.3-1.7 7.5-4.9 7.5-9.5V6z" />
  {:else if kind === 'rec'}
    <circle cx="12" cy="12" r="8" /><circle cx="12" cy="12" r="3.5" fill="currentColor" />
  {:else}
    <circle cx="12" cy="12" r="9" />
    {#if kind === 'good'}<path d="m8 12.5 3 3 5-6" />
    {:else if kind === 'bad'}<path d="M12 7.5v5 M12 16v.1" />
    {:else}<path d="M8.5 12h7" />{/if}
  {/if}
</svg>

<style>
  .spin { animation: rst-spin 1.2s linear infinite; }
  @keyframes rst-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
</style>
