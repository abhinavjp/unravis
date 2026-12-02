<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { downloadPulledFile } from '../../lib/serversApi';
  import { errorText, formatBytes } from '../../lib/servers';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import CopyDialog from './CopyDialog.svelte';

  let { flow }: { flow: ServersFlow } = $props();
  const groups = $derived(flow.copiedGroups);
  const anyReused = $derived(groups.some((g) => g.files.some((f) => f.reused)));
  let dialog = $state<HTMLDialogElement>();
  let saving = $state('');
  let problem = $state('');

  async function save(server: string, job: string, name: string) {
    saving = job + '/' + name; problem = '';
    try { await downloadPulledFile(server, job, name); }
    catch (e) { problem = errorText(e); }
    finally { saving = ''; }
  }
</script>

{#if groups.length}
  <button type="button" class="secondary-button" aria-haspopup="dialog" onclick={() => { problem = ''; dialog?.showModal(); }}>{T.copyReview}</button>
{/if}
<CopyDialog title={T.copyReviewTitle} bind:dialog>
  {#if anyReused}<p class="sv-note">{T.copyReviewNote}</p>{/if}
  {#each groups as { target, job, files } (target.key)}
    <h3>{target.label} <small class="sv-sub">{target.machine}</small></h3>
    <ul>
      {#each files as file (file.name)}
        <li><b class="sv-mono">{file.name}</b><span class="sv-sub">{formatBytes(file.outBytes)}</span>
          <span class="sv-sub">{file.reused ? T.copyReusedLabel : T.copyCopiedLabel}</span>
          {#if target.pullKind !== 'blackbox'}
            <button type="button" class="quiet-button" disabled={!!saving} onclick={() => save(job.server, job.id, file.outName)}>
              {saving === job.id + '/' + file.outName ? T.landDownloading : T.landDownload}
            </button>
          {:else}
            <span class="sv-sub">{T.copyDone}</span>
          {/if}
        </li>
      {/each}
    </ul>
  {/each}
  {#if problem}<p class="sv-bad" role="alert">{problem}</p>{/if}
</CopyDialog>

<style>
  h3 { padding-block: var(--space-3) var(--space-1); }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); border-bottom: 1px solid var(--line); padding-block: var(--space-1); }
  li b { flex: 1 1 120px; }
</style>
