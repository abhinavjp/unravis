<script lang="ts">
  let { id, title, purpose, detail = '' }: { id: string; title: string; purpose: string; detail?: string } = $props();
</script>

<header>
  <div>
    <h1 {id} tabindex="-1" data-step-heading>{title}</h1>
    {#if detail}<span class="sv-sub sv-mono">{detail}</span>{/if}
  </div>
  <p>{purpose}</p>
</header>

<style>
  div { display: flex; align-items: baseline; flex-wrap: wrap; gap: var(--space-2); }
  h1 { margin: 0; font-size: var(--fs-6); font-weight: 600; letter-spacing: -.01em; overflow-wrap: anywhere; }
  p { margin: var(--space-1) 0 0; padding: var(--space-2) var(--space-3); border-inline-start: 2px solid var(--accent); background: var(--surface); color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
</style>
