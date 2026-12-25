<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { copyLooksRunning, fileFailureAction, leftOutCount, stopCopyStatus, type CopyStatus } from '../../lib/servers';
  import type { PullState, ServersFlow } from '../../lib/serversFlow.svelte';
  import { visiblePoll } from '../../lib/visibility';
  import StepHeading from './StepHeading.svelte';
  import StepFooter from './StepFooter.svelte';
  import CopyProgress from './CopyProgress.svelte';
  import CopySource from './CopySource.svelte';
  import CopyStatusTag from './CopyStatus.svelte';
  import CopiedFiles from './CopiedFiles.svelte';
  import HelpTip from './HelpTip.svelte';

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
  const stopping = $derived(pulls.some((p) => p.stopping));
  const failed = $derived(pulls.flatMap((p) => (p.result?.files ?? []).filter((f) => f.status === 'failed')));
  const permanentFailures = $derived(failed.filter((f) => fileFailureAction(f.reason) === 'leave-out').length);
  const omissions = $derived(pulls.reduce((sum, p) => sum + leftOutCount(p.leftOut?.map((f) => f.name)), 0));
  const allDone = $derived(pulls.length > 0 && pulls.every((p) => p.state === 'done'));
  const totals = $derived(flow.copyTotals);
  const canGetAgain = $derived(!flow.running && allDone && flow.chosenKeys.length > 0);
  const canContinue = $derived(!flow.running && (allDone || totals.done > 0));
  const allReused = $derived(!flow.running && allDone && !flow.freshRun && !failed.length && !omissions
    && totals.copiedNowBytes === 0 && totals.reusedFiles > 0 && totals.reusedFiles === totals.files);
  const outcome = $derived(flow.freshRun
    ? flow.running ? T.copyGetAgainRunning : stoppedKey ? T.copyGetAgainStopped : allDone && !omissions ? T.copyGetAgainDone : ''
    : allReused ? T.copyNothingNew(totals.files)
    : !flow.running && !stoppedKey && totals.reusedFiles > 0
      ? T.copyReusedOutcome(totals.reusedFiles, totals.files, totals.done - totals.reusedFiles) : '');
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
    : allReused ? T.copyUpToDateTitle
    : !flow.running ? allDone ? T.copyDoneTitle : T.copyPartialTitle : T.pullTitle);
  const remaining = $derived(T.copyRemaining(Math.max(0, totals.files - totals.done - permanentFailures)));
  const notes = $derived<Partial<Record<CopyStatus, string>>>({
    slow: T.copySlowNote, quiet: T.copyQuietNote,
    stuck: T.copyStuckNote + ' ' + remaining, limited: T.copyLimitedNote + ' ' + remaining,
    stopped: (stoppedKey && flow.pulls[stoppedKey].job?.stopReason === 'user' ? T.copyStoppedNote : T.copyStoppedUnknownNote) + ' ' + remaining
  });
  const resumeKey = $derived(flow.running
    ? !automatic && (liveStatus === 'quiet' || liveStatus === 'stuck') ? targets.find((t) => flow.pulls[t.key] === current)?.key : undefined
    : stoppedKey ?? flow.order.find((k) => flow.pulls[k].state === 'failed' && !(flow.pulls[k].result?.files ?? []).some((f) => f.status === 'failed')));
  const dropped = $derived(stoppedKey && flow.pulls[stoppedKey].job?.stopReason === 'connection');
  const interrupted = $derived(!!dropped || status === 'stuck');
  function resume() { if (resumeKey) void flow.resume(resumeKey); }
</script>

{#snippet source(target: (typeof targets)[number], showMachine: boolean)}
  {@const pull = flow.pulls[target.key]}
  <CopySource {target} {pull} files={flow.rows[target.key]?.plan?.files} status={sourceStatus(pull)}
    locked={flow.running} {showMachine} onFile={(name) => void flow.actOnFile(target.key, name)}
    onResume={!flow.running && (pull.state === 'stopped' || pull.state === 'failed' && !pull.result?.files.some((file) => file.status === 'failed')) ? () => void flow.resume(target.key) : undefined} />
{/snippet}

{#snippet copyTable(list: typeof targets, showMachine: boolean)}
  <table class="sv-tbl" aria-label={T.copyTable}>
    <colgroup><col /><col class="progress-col" /><col class="status-col" /><col class="size-col" /></colgroup>
    <thead><tr><th scope="col">{T.hasWhat}</th><th scope="col">{T.pullColProgress}</th><th scope="col">{T.pullColStatus}</th><th scope="col" class="r">{T.hasSize}</th></tr></thead>
    {#each list as target (target.key)}{@render source(target, showMachine)}{/each}
  </table>
{/snippet}

<section class="sv-block" aria-labelledby="sv-pull-title">
  <StepHeading id="sv-pull-title" {title} purpose={T.copyPurpose} detail={machines.length > 1 ? T.copyMachines(machines.length) : machines[0] ?? ''} />
  {#if flow.note === 'attached'}<p class="sv-note">{T.pullAttached}</p>{/if}
  <CopyProgress {flow} rate={automatic || age !== null && age >= 30 ? undefined : progress?.bytesPerSec} age={automatic ? null : age} running={copyLooksRunning(!!current, age)} />
  <div class="copy-notice" class:interrupted aria-live="polite">
    {#if automatic}<p class="sv-note">{T.copyAuto}</p>
    {:else}
      {#if dropped}<h4>{T.copyDroppedLink}</h4>{/if}
      <CopyStatusTag {status} count={status === 'doneLeftOut' ? omissions : failed.length} />
      {#if status === 'slow'}
        <div class="help-row"><p class="sv-note">{notes.slow}</p><HelpTip id="help-slow-link" label={T.copySlowHelpLabel} text={T.copySlowHelp} /></div>
      {:else if notes[status]}<p class="sv-note">{notes[status]}</p>{/if}
      <!-- Only after a dropped link: under "stuck" it would say Unravis starts again by itself right below "Press Resume the copy"
           (the approved prototype's stuck note has no such line). -->
      {#if dropped}
        <p class="sv-note">{T.copyAutoNote}</p>
      {/if}
      {#if pulls.some((p) => p.stopping)}<p class="sv-note">{T.pullStopping}</p>{/if}
    {/if}
    {#if outcome}<p class="sv-note">{outcome}</p>{/if}
  </div>
  <div class="sv-panel sources">
    {#key flow.order}
      {@render copyTable(first, false)}
      {#if others.length}
        <details>
          <summary>{T.copyOtherMachines}</summary>
          {@render copyTable(others, true)}
        </details>
      {/if}
    {/key}
  </div>
  {#snippet copyActions()}
    <CopiedFiles {flow} />
    {#if canGetAgain}
      <button type="button" class="secondary-button" title={T.copyGetAgainHint} onclick={() => flow.getAgain()}>{T.copyGetAgain}</button>
      <p class="sv-note again-help">{T.copyGetAgainHint}</p>
    {/if}
    {#if flow.running && resumeKey}
      <button type="button" class="secondary-button stop" disabled={stopping} onclick={() => flow.stop()}>{T.pullStop}</button>
    {/if}
    {#if status === 'stuck' && resumeKey}
      <div class="help-row resume-help"><HelpTip id="help-resume" label={T.copyResumeHelpLabel} text={T.copyResumeHelp} /></div>
    {/if}
    {#if canContinue && resumeKey}
      <button type="button" class="secondary-button" onclick={() => flow.goLand()}>{T.copyContinue}</button>
    {/if}
  {/snippet}
  <StepFooter back={() => flow.getMore()} backDisabled={flow.running} extra={copyActions}
    primary={resumeKey ? { label: T.pullResume, disabled: stopping, onclick: resume }
      : flow.running ? { label: T.pullStop, danger: true, disabled: stopping, onclick: () => flow.stop() }
      : canContinue ? { label: T.copyContinue, onclick: () => flow.goLand() } : undefined} />
</section>

<style>
  .copy-notice { display: grid; gap: var(--space-1); margin-bottom: var(--space-1); }
  summary { padding: var(--space-2) var(--space-4); color: var(--text-2); cursor: pointer; overflow-wrap: anywhere; }
  details { border-top: 1px solid var(--line); }
  .interrupted { border: 1px solid var(--bad); background: var(--surface); padding: var(--space-3) var(--space-4); }
  .interrupted h4 { color: var(--bad); }
  table { table-layout: fixed; overflow-wrap: anywhere; }
  .progress-col { width: 28%; }
  .status-col { width: 30%; }
  .size-col { width: 18%; }
  .stop { color: var(--bad); border-color: var(--bad); }
  .help-row { position: relative; min-height: 20px; padding-right: 28px; }
  .resume-help { order: 2; min-width: 20px; max-width: 36ch; }
  .again-help { order: 1; flex-basis: 100%; text-align: end; }
  @media (max-width: 600px) {
    summary { min-height: 44px; align-content: center; }
    .progress-col, .size-col { width: 20%; }
    .again-help { text-align: start; }
  }
</style>
