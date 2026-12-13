<script lang="ts">
  import { restartGate } from '../lib/blackboxRestartGate.svelte';

  // The one line beside a button that is off while the recorder restarts (BL-1049). Shows nothing when the button is on.
  let { id }: { id: string } = $props();
</script>

{#if restartGate.reason}<span class="foot-hint rst-why" {id}>{restartGate.reason}</span>{/if}

<style>
  .rst-why { align-self: center; font-size: 12px; color: var(--text-2); }
</style>
