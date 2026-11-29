<script lang="ts">
  import { STEP_ORDER, type Step } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';

  let { step, running, onStep }: { step: Step; running: boolean; onStep: (step: Step) => void } = $props();
  const current = $derived(STEP_ORDER.indexOf(step));
</script>

<nav aria-label={T.stepsLabel}>
  <ol>
    {#each STEP_ORDER as item, index (item)}
      <li class:done={index < current} aria-current={item === step ? 'step' : undefined}>
        {#if index < current}
          <button type="button" disabled={running} onclick={() => onStep(item)}>
            <b aria-hidden="true">✓</b>{T.steps[index]}
          </button>
        {:else}
          <span><b aria-hidden="true">{index + 1}</b>{T.steps[index]}</span>
        {/if}
      </li>
    {/each}
  </ol>
</nav>

<style>
  ol { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); list-style: none; margin: 0; padding: 0; border: 1px solid var(--line); background: var(--bg); }
  li { border-inline-end: 1px solid var(--line); color: var(--text-2); min-width: 0; }
  li:last-child { border-inline-end: 0; }
  li > span, button { display: flex; align-items: baseline; gap: var(--space-2); box-sizing: border-box; height: 100%; width: 100%; padding: var(--space-2) var(--space-3); font: inherit; font-size: var(--fs-2); text-align: start; overflow-wrap: anywhere; }
  button { border: 0; background: transparent; color: inherit; }
  button:hover:not(:disabled) { background: var(--surface-2); }
  b { font-family: var(--mono); font-weight: 500; }
  .done { color: var(--text); }
  .done b { color: var(--tone-ok); }
  [aria-current='step'] { background: var(--surface-2); color: var(--text); font-weight: 600; box-shadow: inset 0 -2px var(--accent); }
  @media (max-width: 760px) {
    ol { grid-template-columns: repeat(4, minmax(0, 1fr)); }
    li:nth-child(-n+4) { border-bottom: 1px solid var(--line); }
    li:nth-child(4) { border-inline-end: 0; }
    li > span, button { min-height: 44px; padding-inline: var(--space-2); gap: var(--space-1); }
  }
</style>
