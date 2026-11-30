<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { fileFailureAction, type FileResult } from '../../lib/servers';

  let { files, kind, disabled = false, omitted = true, action }: {
    files: FileResult[]; kind: string; disabled?: boolean; omitted?: boolean; action?: (name: string) => void;
  } = $props();

  function reason(file: FileResult): string {
    switch (file.reason) {
      case 'not-plain-text': return kind === 'sqlserver' && /^errorlog$/i.test(file.name) ? T.copySqlReason : T.copyTextReason;
      case 'too-big': return T.copyLargeReason;
      case 'job-limit': return T.copyJobLimitReason;
      case 'gone': return T.copyGoneReason;
      case 'mismatch': return T.copyMismatchReason;
      case 'disk': return T.copyDiskReason;
      default: return T.copyRetryReason;
    }
  }
</script>

{#each files as file (file.name)}
  <div class="failure">
    <p class="sv-note"><b class="sv-mono">{file.name}</b>{#if !action} <span class="sv-sub">{omitted ? T.copyLeftOut : T.copyNotCopied}</span>{/if}<br />{reason(file)}</p>
    {#if action}
      <button type="button" class="secondary-button" {disabled} onclick={() => action?.(file.name)}>
        {fileFailureAction(file.reason) === 'leave-out' ? T.copyLeaveOut : T.copyRetryFile}
      </button>
    {/if}
  </div>
{/each}

<style>
  .failure { display: grid; justify-items: start; gap: var(--space-1); border-left: 2px solid var(--pending); padding-left: var(--space-3); margin-block: var(--space-2); }
  .failure span { margin-inline-start: var(--space-2); }
</style>
