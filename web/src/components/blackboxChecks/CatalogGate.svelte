<script lang="ts">
  import type { Snippet } from 'svelte';
  import { loadItemsOnce } from '../../lib/blackboxItemsApi';
  import type { Catalog } from '../../lib/blackboxChecks';
  import { CK_TEXT as T } from '../../lib/copy/blackboxChecksCopy';

  // Reads the list of what can be recorded (GET /api/blackbox/items) and gives it to the picker. A picker with no list would show nothing to pick,
  // so a failed read says so in words and offers Try again.
  let { children }: { children: Snippet<[Catalog]> } = $props();

  let catalog = $state<Catalog | null>(null);
  let error = $state('');
  let tries = $state(0);

  $effect(() => {
    void tries;
    const abort = new AbortController();
    error = '';
    loadItemsOnce(abort.signal).then((r) => {
      // A read this effect has let go of (Try again pressed again, or the gate left the page) does not write over the newer one.
      if (abort.signal.aborted) return;
      if (r.ok) catalog = r.catalog;
      else error = r.error;
    }, () => {});
    return () => abort.abort();
  });
</script>

{#if catalog}
  {@render children(catalog)}
{:else if error}
  <div class="gate" role="alert" data-catalog-error>
    <p>{T.loadFailed} {error}</p>
    <button type="button" class="btn" onclick={() => (tries += 1)}>{T.tryAgain}</button>
  </div>
{:else}
  <p class="gate" role="status" data-catalog-loading>{T.loading}</p>
{/if}

<style>
  .gate { margin: 0; padding: var(--space-3); color: var(--text-2); font-size: var(--fs-3); }
  .gate p { margin: 0 0 var(--space-2); }
  .btn { min-height: 40px; padding: 0 var(--space-4); border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .btn:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
</style>
