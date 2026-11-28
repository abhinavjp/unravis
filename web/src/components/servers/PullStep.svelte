<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { fileFailureAction, leftOutCount, stopCopyStatus, type CopyStatus } from '../../lib/servers';
  import type { PullState, ServersFlow } from '../../lib/serversFlow.svelte';
  import { visiblePoll } from '../../lib/visibility';
  import CopyProgress from './CopyProgress.svelte';
  import CopySource from './CopySource.svelte';
  import CopyStatusTag from './CopyStatus.svelte';
  import CopiedFiles from './CopiedFiles.svelte';

  let { flow }: { flow: ServersFlow } = $props();
  let now = $state(Date.now());
  const targets = $derived(flow.order.flatMap((key) => flow.targets.filter((t) => t.key === key)));
  const machines = $derived([...new Set(targets.map((t) => t.machine))]);
  const first = $derived(targets.filter((t) => t.machine === machines[0]));
  const others = $derived(targets.filter((t) => t.machine !== machines[0]));
  const pulls = $derived(flow.order.map((k) => flow.pulls[k]));
  const current = $derived(pulls.find((p) => p.state === 'running'));
  const automatic = $derived(pulls.some((p) => p.continuing));
  const stoppedKey = $derived(flow.order.find((k) => flow.pulls[k].state === 'stopped'));
  const failed = $derived(pulls.flatMap((p) => (p.result?.files ?? []).filter((f) => f.status === 'failed')));
  const permanentFailures = $derived(failed.filter((f) => fileFailureAction(f.reason) === 'leave-out').length);
  const omissions = $derived(pulls.reduce((sum, p) => sum + leftOutCount(p.leftOut?.map((f) => f.name)), 0));
  const allDone = $derived(pulls.length > 0 && pulls.every((p) => p.state === 'done'));
  const canContinue = $derived(!flow.running && (allDone || flow.copyTotals.done > 0));
  const progress = $derived(current?.job?.progress);
  const age = $derived.by(() => {
    if (current?.job?.state !== 'running') return null;
    if (progress?.quietSeconds !== undefined) return Math.max(0, progress.quietSeconds + Math.floor((now - (current.sampledAt ?? now)) / 1000));
    const timestamp = Date.parse(progress?.lastDataAt ?? '');
    return Number.isFinite(timestamp) ? Math.max(0, Math.floor((now - timestamp) / 1000)) : null;
  });
  $effect(() => {
    if (!current) return;
    return visiblePoll(() => { now = Date.now(); }, 1000, { immediate: true });
  });

  const liveStatus = $derived<CopyStatus>((age ?? 0) >= 180 ? 'stuck' : (age ?? 0) >= 30 ? 'quiet'
    : progress?.bytesPerSec && progress.bytesPerSec < 1_000_000 ? 'slow' : 'copying');

  function sourceStatus(p: PullState): CopyStatus {
    switch (p.state) {
      case 'queued': return 'waiting';
      case 'running': return liveStatus === 'slow' ? 'copying' : liveStatus;
      case 'stopped': return stopCopyStatus(p.job?.stopReason);
      case 'done': return p.leftOut?.length && !p.result?.files?.length ? 'leftOut' : 'done';
      case 'failed': return p.result?.files?.some((f) => f.status === 'failed' && fileFailureAction(f.reason) === 'leave-out') ? 'notCopied' : 'failed';
    }
  }

  const status = $derived<CopyStatus>(automatic ? 'copying' : current ? liveStatus
    : stoppedKey ? stopCopyStatus(flow.pulls[stoppedKey].job?.stopReason)
    : failed.length ? permanentFailures ? 'partialDone' : 'failedFile'
    : allDone ? omissions ? 'doneLeftOut' : 'done' : flow.running ? 'copying' : 'failed');
  const title = $derived(status === 'limited' ? T.copyLimitedTitle : stoppedKey && !flow.running ? T.copyStoppedTitle
    : status === 'failedFile' && failed.length === 1 ? T.copyFailedTitle
    : !flow.running ? allDone ? T.copyDoneTitle : T.copyPartialTitle : T.pullTitle);
  const remaining = $derived(T.copyRemaining(Math.max(0, flow.copyTotals.files - flow.copyTotals.done - permanentFailures)));
  const notes = $derived<Partial<Record<CopyStatus, string>>>({
    slow: T.copySlowNote, quiet: T.copyQuietNote,
    stuck: T.copyStuckNote + ' ' + remaining, limited: T.copyLimitedNote + ' ' + remaining,
    stopped: (stoppedKey && flow.pulls[stoppedKey].job?.stopReason === 'user' ? T.copyStoppedNote : T.copyStoppedUnknownNote) + ' ' + remaining
  });
  const resumeKey = $derived(flow.running
    ? !automatic && (liveStatus === 'quiet' || liveStatus === 'stuck') ? targets.find((t) => flow.pulls[t.key] === current)?.key : undefined
    : stoppedKey ?? flow.order.find((k) => flow.pulls[k].state === 'failed' && !(flow.pulls[k].result?.files ?? []).some((f) => f.status === 'failed')));
</script>

{#snippet source(target: (typeof targets)[number], showMachine: boolean)}
  {@const pull = flow.pulls[target.key]}
  <CopySource {target} {pull} files={flow.rows[target.key]?.plan?.files} status={sourceStatus(pull)}
    locked={flow.running} {showMachine} onFile={(name) => void flow.actOnFile(target.key, name)} />
{/snippet}

<section class="sv-block" aria-labelledby="sv-pull-title">
  <div class="heading">
    <h3 id="sv-pull-title">{title}</h3>
    <span class="sv-sub sv-mono">{machines.length > 1 ? T.copyMachines(machines.length) : machines[0] ?? ''}</span>
  </div>
  {#if flow.note === 'attached'}<p class="sv-note">{T.pullAttached}</p>{/if}
  <CopyProgress {flow} rate={automatic || age !== null && age >= 30 ? undefined : progress?.bytesPerSec} age={automatic ? null : age} />
  <div class="copy-notice" aria-live="polite">
    {#if automatic}<p class="sv-note">{T.copyAuto}</p>
    {:else}
      <CopyStatusTag {status} count={status === 'doneLeftOut' ? omissions : failed.length} />
      {#if notes[status]}<p class="sv-note">{notes[status]}</p>{/if}
      {#if pulls.some((p) => p.stopping)}<p class="sv-note">{T.pullStopping}</p>{/if}
    {/if}
  </div>
  <div class="sv-panel sources">
    {#each first as target (target.key)}{@render source(target, false)}{/each}
    {#if others.length}
      <details>
        <summary>{T.copyOtherMachines}</summary>
        {#each others as target (target.key)}{@render source(target, true)}{/each}
      </details>
    {/if}
  </div>
  <footer>
    {#if !flow.running}<button type="button" class="secondary-button" onclick={() => flow.go('has')}>{T.back}</button>{/if}
    <span class="sv-sp"></span>
    <CopiedFiles {flow} />
    {#if flow.running}
      <button type="button" class="secondary-button stop" disabled={pulls.some((p) => p.stopping)} onclick={() => flow.stop()}>{T.pullStop}</button>
    {/if}
    {#if resumeKey}
      <button type="button" class="primary-button" disabled={pulls.some((p) => p.stopping)} onclick={() => resumeKey && flow.resume(resumeKey)}>{T.pullResume}</button>
    {/if}
    {#if canContinue}
      <button type="button" class={resumeKey ? 'secondary-button' : 'primary-button'} onclick={() => flow.goLand()}>{T.copyContinue}</button>
    {/if}
  </footer>
</section>

<style>
  .heading { display: grid; gap: var(--space-1); }
  .heading h3 { font-size: var(--fs-6); }
  .copy-notice { display: grid; gap: var(--space-1); margin-bottom: var(--space-1); }
  summary { padding: var(--space-2) var(--space-4); color: var(--text-2); cursor: pointer; overflow-wrap: anywhere; }
  details { border-top: 1px solid var(--line); }
  .sources :global(.copy-source + .copy-source) { border-top: 1px solid var(--line); }
  footer { position: sticky; bottom: 0; z-index: 2; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); padding-block: var(--space-3); border-top: 1px solid var(--line); background: var(--bg); }
  .stop { color: var(--bad); border-color: var(--bad); }
  @media (max-width: 600px) {
    summary { min-height: 44px; align-content: center; }
    footer { position: static; }
  }
</style>
