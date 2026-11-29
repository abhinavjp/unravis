<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import type { CopyStatus } from '../../lib/servers';

  let { status, count = 1 }: { status: CopyStatus; count?: number } = $props();
  const labels: Record<CopyStatus, [string, string]> = {
    waiting: ['○', T.copyWaiting],
    copying: ['↓', T.pullCopyingStatus],
    slow: ['↓', T.copySlow],
    quiet: ['◷', T.copyQuiet],
    stuck: ['▲', T.copyStuck],
    limited: ['■', T.copyLimited],
    stopped: ['■', T.pullStoppedStatus],
    done: ['✓', T.copyDone],
    doneLeftOut: ['✓', ''],
    failed: ['×', T.pullFailedStatus],
    failedFile: ['▲', ''],
    partialDone: ['▲', T.copyPartialDone],
    leftOut: ['–', T.copyLeftOut],
    notCopied: ['▲', T.copyNotCopied]
  };
  const label = $derived(status === 'doneLeftOut' ? count === 1 ? T.copyDoneLeftOut : T.copyDoneOmissions(count)
    : status === 'failedFile' ? count === 1 ? T.copyFailedFile : T.copyFailedFiles(count) : labels[status][1]);
</script>

<span class="status" class:ok={status === 'done' || status === 'doneLeftOut'} class:bad={status === 'stuck' || status === 'failed'}
  class:warn={status === 'limited' || status === 'stopped' || status === 'failedFile' || status === 'partialDone' || status === 'notCopied'}>
  <span aria-hidden="true">{labels[status][0]}</span> {label}
</span>

<style>
  .status { font-size: var(--fs-3); font-weight: 500; overflow-wrap: anywhere; }
  .ok { color: var(--tone-ok); }
  .bad { color: var(--bad); }
  .warn { color: var(--pending); }
</style>
