<script lang="ts">
  let { label, percent, overall = false }: { label: string; percent: number; overall?: boolean } = $props();
</script>

<div class="sv-meter" class:overall role="progressbar" aria-label={label} aria-valuemin="0" aria-valuemax="100" aria-valuenow={percent}>
  <i style:width={percent + '%'}></i>
</div>

<style>
  .sv-meter.overall { height: 12px; margin-block: var(--space-3); }
</style>
