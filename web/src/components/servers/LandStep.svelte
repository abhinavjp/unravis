<script lang="ts">
  import { blackboxApi, type BlackboxItem } from '../../lib/blackbox';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { countText, formatBytes, resultSummary } from '../../lib/servers';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { pulledBlackbox } from '../../lib/serversTimeline';
  import CopiedFiles from './CopiedFiles.svelte';
  import FailedFiles from './FailedFiles.svelte';
  import UseTimeline from './UseTimeline.svelte';

  let { flow, onOpenBlackbox }: { flow: ServersFlow; onOpenBlackbox: () => void } = $props();
  let blackboxes = $state<BlackboxItem[]>([]);
  const groups = $derived(flow.copiedGroups);
  const total = $derived(groups.reduce((count, group) => count + group.files.length, 0));
  const machines = $derived([...new Set(flow.targets.filter((t) => flow.order.includes(t.key)).map((t) => t.machine))]);
  const others = $derived(groups.filter((g) => g.target.machine !== machines[0]));
  const outcomes = $derived(flow.targets.filter((t) => flow.order.includes(t.key)).map((target) => ({
    target, leftOut: flow.pulls[target.key]?.leftOut ?? [],
    failed: (flow.pulls[target.key]?.result?.files ?? []).filter((f) => f.status === 'failed'),
    stopped: flow.pulls[target.key]?.state === 'stopped'
  })));
  const leftOut = $derived(outcomes.some((o) => o.leftOut.length));
  const missing = $derived(outcomes.some((o) => o.failed.length || o.stopped));

  $effect(() => {
    const recordings = groups.filter((group) => group.target.pullKind === 'blackbox');
    if (!recordings.length) return;
    const call = new AbortController();
    let retry: ReturnType<typeof setTimeout>;
    async function refresh(attempt: number) {
      try {
        const list = await blackboxApi.list(call.signal);
        if (call.signal.aborted) return;
        blackboxes = list.items;
        if (attempt >= 4 || recordings.every((group) => pulledBlackbox(group, list.items))) return;
      } catch {
        if (call.signal.aborted || attempt >= 4) return;
      }
      retry = setTimeout(() => void refresh(attempt + 1), 1000);
    }
    void refresh(0);
    return () => { call.abort(); clearTimeout(retry); };
  });
</script>

{#snippet row(group: (typeof groups)[number], showMachine: boolean)}
  {@const { target, job, files } = group}
  {@const pull = flow.pulls[target.key]}
  {@const sum = resultSummary(pull.result)}
  {@const box = target.pullKind === 'blackbox' ? pulledBlackbox(group, blackboxes) : undefined}
  <div class="row">
    <div class="name">
      <b>{target.label}{#if showMachine} <small class="sv-sub">{target.machine}</small>{/if}</b>
      {#if box}
        <small class="sv-sub">{box.state.detail || box.state.label}</small>
        <button type="button" class="quiet-button" onclick={onOpenBlackbox}>{T.landOpenBlackbox}</button>
      {:else if job.blackboxNote}
        <small class="sv-sub">{job.blackboxNote}</small>
      {/if}
      {#if sum.notChecked}<small class="sv-sub">{T.landNotChecked(sum.notChecked)}</small>{/if}
      {#if sum.changed}<small class="sv-sub">{T.landChanged(sum.changed)}</small>{/if}
      {#if sum.linesHidden}<small class="sv-sub">{T.landHidden(sum.linesHidden)}</small>{/if}
      {#if sum.linesDropped}<small class="sv-sub">{T.landDropped(sum.linesDropped)}</small>{/if}
    </div>
    <span class="sv-sub">{T.hasFiles(files.length, formatBytes(sum.bytes))}</span>
  </div>
{/snippet}

<section class="sv-block" aria-labelledby="sv-land-title">
  <div class="heading">
    <h3 id="sv-land-title">{T.landTitle}</h3>
    <span class="sv-sub sv-mono">{machines.length > 1 ? T.copyMachines(machines.length) : machines[0] ?? ''}</span>
  </div>
  <p class="sv-lead">{T.landCopyLead}</p>
  <div class="sv-panel">
    <header><h4>{T.landWhat}</h4><span class="sv-sub">{countText(total, 'file')}</span></header>
    {#each groups.filter((g) => g.target.machine === machines[0]) as group (group.target.key)}
      {@render row(group, false)}
    {/each}
    {#if others.length}
      <details>
        <summary>{T.copyOtherMachines}</summary>
        {#each others as group (group.target.key)}{@render row(group, true)}{/each}
      </details>
    {/if}
    {#if !groups.length}<p class="row sv-note">{T.landEmpty}</p>{/if}
  </div>
  {#if leftOut}
    <div class="sv-panel">
      <header><h4>{T.landWhatLeftOut}</h4></header>
      <div class="sv-in">
        {#each outcomes as { target, leftOut } (target.key)}
          <FailedFiles files={leftOut} kind={target.pullKind} />
        {/each}
      </div>
    </div>
  {/if}
  {#if missing}
    <div class="sv-panel">
      <header><h4>{T.landWhatMissing}</h4></header>
      <div class="sv-in">
        {#each outcomes as { target, failed, stopped } (target.key)}
          <FailedFiles files={failed} kind={target.pullKind} omitted={false} />
          {#if stopped}<p class="sv-note"><b>{target.label} {target.machine}</b> {T.landStoppedHeading}</p>{/if}
        {/each}
      </div>
    </div>
  {/if}
  <footer>
    <button type="button" class="secondary-button" onclick={() => flow.go('pull')}>{T.back}</button>
    <span class="sv-sp"></span>
    <CopiedFiles {flow} />
    <UseTimeline {flow} />
  </footer>
</section>

<style>
  .heading, .name { display: grid; gap: var(--space-1); }
  .heading h3 { font-size: var(--fs-6); }
  .name { min-width: 0; flex: 1 1 220px; justify-items: start; }
  .row { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2) var(--space-4); padding: var(--space-3) var(--space-4); margin: 0; overflow-wrap: anywhere; }
  .row + .row, details { border-top: 1px solid var(--line); }
  summary { padding: var(--space-2) var(--space-4); color: var(--text-2); cursor: pointer; }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); padding-block: var(--space-3); border-top: 1px solid var(--line); }
  @media (max-width: 600px) { summary { min-height: 44px; align-content: center; } }
</style>
