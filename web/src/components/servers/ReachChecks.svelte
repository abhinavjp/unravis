<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { testChecks } from '../../lib/servers';
  import type { TestState } from '../../lib/serversFlow.svelte';
  import { visiblePoll } from '../../lib/visibility';

  let { test, folderCount, limited = false }: { test?: TestState; folderCount: number; limited?: boolean } = $props();
  let secs = $state(0);
  $effect(() => {
    if (test?.state !== 'running') return;
    secs = 0;
    return visiblePoll(() => { secs += 1; }, 1000);
  });
  const result = $derived(test?.state === 'done' ? test.result : undefined);
  const details = $derived(result ? testChecks(result, folderCount).slice(2) : []);
  const readable = $derived((result?.folders ?? []).filter((folder) => folder.ok));
  const list = $derived([
    { label: T.reachMasterCheck, passed: !!result },
    { label: T.reachMachineCheck, passed: !!result },
    { label: T.reachPermissionCheck, passed: readable.length > 0 },
    { label: T.reachInventoryCheck, passed: readable.some((folder) => folder.files > 0) }
  ]);
</script>

<ul class="checks" aria-live="polite">
  {#each list as check (check.label)}
    {@const status = result ? check.passed ? 'ok' : 'bad' : test?.state === 'failed' ? 'skipped' : 'pending'}
    <li>
      <span class:passed={status === 'ok'} class:failed={status === 'bad'} aria-hidden="true">
        {status === 'ok' ? '✓' : status === 'bad' ? '×' : '○'}
      </span>
      <span>{check.label}</span>
      <span class="sv-sub">{status === 'ok' ? T.reachPassed : status === 'bad' ? T.reachNotPassed : status === 'skipped' ? T.reachSkipped : T.reachChecking}</span>
    </li>
  {/each}
</ul>
{#if test?.state === 'running' && secs >= 5 && !limited}
  <p class="sv-sub wait">{T.reachWaiting} {secs} {T.reachSecondsSoFar}.</p>
{/if}
{#if details.length}
  <details class="sv-in">
    <summary>{T.reachDetails}</summary>
    <ul class="checks detail">
      {#each details as line (line.id)}
        <li><strong>{line.text}</strong>{#if line.note}<span class="sv-sub">{line.note}</span>{/if}</li>
      {/each}
    </ul>
  </details>
{/if}

<style>
  .checks { margin: 0; padding: 0 var(--space-4); list-style: none; font-size: var(--fs-3); }
  .checks li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); padding: var(--space-2) 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
  .checks li:last-child { border-bottom: 0; }
  .passed { color: var(--tone-ok); }
  .failed { color: var(--bad); }
  .detail { padding: 0; }
  .wait { margin: 0; padding: var(--space-2) var(--space-4) var(--space-3); }
</style>
