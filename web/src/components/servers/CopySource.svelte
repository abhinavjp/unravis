<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { activeFiles, copyPercent, failureText, formatBytes, type CopyStatus, type PlanFile, type PullTarget } from '../../lib/servers';
  import type { PullState } from '../../lib/serversFlow.svelte';
  import CopyMeter from './CopyMeter.svelte';
  import CopyStatusTag from './CopyStatus.svelte';
  import FailedFiles from './FailedFiles.svelte';

  let { target, pull, files, status, locked, showMachine, onFile }: {
    target: PullTarget; pull: PullState; files?: PlanFile[]; status: CopyStatus;
    locked: boolean; showMachine: boolean; onFile: (name: string) => void;
  } = $props();
  const progress = $derived(pull.job?.progress);
  const result = $derived(pull.result?.files ?? []);
  const failed = $derived(result.filter((f) => f.status === 'failed'));
  const byName = $derived(new Map(result.map((f) => [f.name, f.status])));
  const active = $derived(pull.state === 'running' ? activeFiles(progress, files) : []);
  const activeNames = $derived(new Set(active.map((f) => f.name)));
  const names = $derived(files?.map((f) => ({ name: f.name, size: f.size })) ?? result.map((f) => ({ name: f.name, size: f.rawBytes })));
  const count = $derived(pull.state === 'done' ? result.filter((f) => f.status === 'done').length : progress?.filesDone ?? 0);
  const percent = $derived(copyPercent(count, files?.length ?? progress?.filesTotal ?? result.length));
  const size = $derived(pull.state === 'done' && pull.leftOut?.length ? pull.planned : progress?.planBytes || pull.planned);
</script>

<section class="copy-source">
  <div class="source-grid">
    <h4>{target.label}{#if showMachine} <small class="sv-sub">{target.machine}</small>{/if}</h4>
    <div class="bar"><CopyMeter label={target.label + ' ' + target.machine} {percent} /></div>
    <CopyStatusTag {status} />
    {#if size || status !== 'leftOut'}<span class="size sv-sub sv-mono">{formatBytes(size)}</span>{/if}
  </div>
  {#each active as file (file.name)}
    <div class="active-line">
      <b class="sv-mono">{file.name}</b>
      <div class="bar"><CopyMeter label={file.name} percent={copyPercent(file.bytes, file.size)} /></div>
      <span class="sv-sub sv-mono">{T.copySize(formatBytes(file.bytes), formatBytes(file.size))}</span>
    </div>
  {/each}
  {#if pull.failure}<p class="sv-bad">{failureText(pull.failure)}</p>{/if}
  <FailedFiles files={failed} kind={target.pullKind} disabled={locked} action={onFile} />
  <FailedFiles files={pull.leftOut ?? []} kind={target.pullKind} />
  {#if names.length}
    <details>
      <summary><span>{T.copyFileList}</span><span>{T.copyHideFiles}</span></summary>
      <p class="sv-note sv-mono">{target.dir}</p>
      <ul>
        {#each names as file (file.name)}
          {@const state = byName.get(file.name)}
          <li><b class="sv-mono">{file.name}</b><span class="sv-sub">{formatBytes(file.size)}</span>
            <span class="sv-sub">{state === 'done' ? T.copyDone : state === 'failed' ? T.pullFailedStatus : activeNames.has(file.name) ? T.pullCopyingStatus : T.copyWaiting}</span></li>
        {/each}
      </ul>
    </details>
  {/if}
</section>

<style>
  .copy-source { padding: var(--space-3) var(--space-4); overflow-wrap: anywhere; }
  .source-grid { display: grid; grid-template-columns: minmax(0, 160px) minmax(0, 1fr) minmax(95px, auto) auto; align-items: center; gap: var(--space-3); }
  h4 { font-size: var(--fs-4); }
  .size { text-align: right; }
  .active-line, li { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto; align-items: center; gap: var(--space-2); padding-block: var(--space-1); }
  details { margin-top: var(--space-1); }
  summary { cursor: pointer; color: var(--text-2); font-size: var(--fs-2); }
  details[open] summary span:first-child, details:not([open]) summary span:last-child { display: none; }
  ul { list-style: none; padding: 0; margin: 0; }
  li { grid-template-columns: minmax(0, 1fr) auto auto; border-bottom: 1px solid var(--line); }
  @media (max-width: 600px) {
    .source-grid { grid-template-columns: minmax(0, 1fr) minmax(0, auto) auto; gap: var(--space-2); }
    .active-line { grid-template-columns: minmax(0, 1fr) auto; }
    .bar { grid-column: 1 / -1; grid-row: 2; }
    summary { min-height: 44px; align-content: center; }
  }
</style>
