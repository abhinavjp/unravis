<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { etaText, formatBytes, speedText } from '../../lib/servers';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import CopyMeter from './CopyMeter.svelte';

  let { flow, rate, age }: { flow: ServersFlow; rate?: number; age: number | null } = $props();
  const totals = $derived(flow.copyTotals);
  const speed = $derived(speedText(rate));
  const eta = $derived(etaText(totals.bytes, totals.planned, rate));
</script>

<section class="sv-panel overall" aria-label={T.copyOverall}>
  <strong class="percent">{totals.percent}%</strong>
  <CopyMeter label={T.copyOverall} percent={totals.percent} overall />
  <div class="reading">
    <strong class="sv-mono">{T.copySize(formatBytes(totals.bytes), formatBytes(totals.planned))}</strong>
    <span class="sv-sub">{T.copyFilesDone(totals.done, totals.files)}</span>
  </div>
  {#if speed || eta || age !== null}
    <div class="metrics">
      {#if speed}<span class="sv-chip">{speed}</span>{/if}
      {#if eta}<span class="sv-chip">{eta}</span>{/if}
      {#if age !== null}<span class="sv-chip">{T.copyAge(age)}</span>{/if}
    </div>
  {/if}
</section>

<style>
  .overall { padding: var(--space-4); }
  .percent { display: block; font: 600 clamp(40px, 5vw, 56px) / 1 var(--mono); }
  .reading, .metrics { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: baseline; }
  .metrics { margin-top: var(--space-2); }
  .metrics .sv-chip { background: var(--surface-2); border-color: var(--line); }
</style>
