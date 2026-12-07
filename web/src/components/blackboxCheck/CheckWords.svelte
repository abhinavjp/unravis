<script lang="ts">
  import { CHK_TEXT } from '../../lib/copy/blackboxCheckCopy';
</script>

<details class="words">
  <summary>{CHK_TEXT.words}</summary>
  <dl>
    {#each CHK_TEXT.glossary as [term, meaning] (term)}
      <dt>{term}</dt>
      <dd>{meaning}</dd>
    {/each}
  </dl>
</details>

<style>
  .words { color: var(--text-2); font-size: 0.8125rem; }
  summary { cursor: pointer; width: fit-content; }
  summary:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  dl { margin: 6px 0 0; display: grid; grid-template-columns: auto 1fr; gap: 2px 10px; }
  dt { font-weight: 600; color: var(--text); }
  dd { margin: 0; }
</style>
