<script lang="ts">
  // BL-1073: Status and Settings changes of the Blackbox on this PC. Where it is not offered, only the status shows.
  import type { Snippet } from 'svelte';
  import Changes from './BlackboxSettingsChanges.svelte';
  import { CHANGES as T } from '../lib/copy/blackboxSettingsChangesCopy';

  let { enabled, when, onChanged, children }: { enabled: boolean; when: (iso?: string) => string; onChanged: () => Promise<void>; children: Snippet } = $props();
  let tab = $state<'status' | 'changes'>('status');
</script>

{#if enabled}
  <div class="bbt-tabs" role="tablist" aria-label={T.tabs}>
    <button type="button" role="tab" id="bbt-status" aria-selected={tab === 'status'} aria-controls="bbt-panel" data-act="tab-status" onclick={() => (tab = 'status')}>{T.status}</button>
    <button type="button" role="tab" id="bbt-changes" aria-selected={tab === 'changes'} aria-controls="bbt-panel" data-act="tab-changes" onclick={() => (tab = 'changes')}>{T.tab}</button>
  </div>
  <div role="tabpanel" id="bbt-panel" aria-labelledby={tab === 'status' ? 'bbt-status' : 'bbt-changes'} class="bbt-panel">
    {#if tab === 'status'}{@render children()}{:else}<Changes {when} {onChanged} />{/if}
  </div>
{:else}
  {@render children()}
{/if}

<style>
  .bbt-tabs { display: flex; flex-wrap: wrap; gap: var(--space-2); border-bottom: 1px solid var(--line); }
  .bbt-tabs button { min-height: 40px; padding: 4px 14px; border: 0; border-bottom: 3px solid transparent; background: transparent; color: var(--text-2); }
  .bbt-panel { display: contents; } /* no box of its own: the pop-up body lays the panel's content out, as before the tabs */
  .bbt-tabs button[aria-selected='true'] { border-bottom-color: var(--control-line); color: inherit; font-weight: 600; }
</style>
