<script lang="ts">
  import { BBC_TEXT as T } from '../lib/copy/blackboxChartsCopy';
  import { parseRange } from '../lib/blackboxRange';
  import StampField from '../lib/components/StampField.svelte';

  let { from, to, zone, zoneName, onShow, onClose }: { from: string; to: string; zone: string; zoneName: string; onShow: (startMs: number, endMs: number) => void; onClose: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let start = $state(from);
  // svelte-ignore state_referenced_locally
  let end = $state(to);
  let error = $state('');

  function submit(e: Event) {
    e.preventDefault();
    const r = parseRange(start, end, zone, Date.now());
    if (r.error) { error = { missing: T.rangeMissing, invalid: T.rangeInvalid, order: T.rangeOrder, future: T.rangeFuture }[r.error]; return; }
    error = '';
    onShow(r.startMs, r.endMs);
  }
  // Esc closes only this form, not the charts around it.
  function keys(e: KeyboardEvent) { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); onClose(); } }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<form class="bbc-range-form" data-bbc-range-form novalidate onsubmit={submit} onkeydown={keys} aria-label={T.custom}>
  <div role="group" aria-label={T.rangeFrom} data-bbc-range-from><span>{T.rangeFrom}</span> <StampField bind:value={start} label={T.rangeFrom} /></div>
  <div role="group" aria-label={T.rangeTo} data-bbc-range-to><span>{T.rangeTo}</span> <StampField bind:value={end} label={T.rangeTo} /></div>
  <span class="bbc-note">{T.timesIn(zoneName)}</span>
  <button type="submit" class="primary-button" data-bbc-range-show>{T.rangeShow}</button>
  {#if error}<p class="inline-error" role="alert">{error}</p>{/if}
</form>

<style>
  .bbc-range-form { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-2) var(--space-4); border-bottom: 1px solid var(--line); }
  .bbc-range-form > div { display: flex; align-items: center; gap: var(--space-2); }
  .bbc-range-form p { flex-basis: 100%; margin: 0; }
</style>
