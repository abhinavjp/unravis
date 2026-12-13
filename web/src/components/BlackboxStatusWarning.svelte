<script lang="ts">
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import { warningView } from '../lib/blackboxWholeAsk';
  import type { RemoteAsk } from '../lib/blackboxWhole';
  import Icon from './BlackboxStatusIcon.svelte';

  // The "Another server" box (BL-1040). It sits under the Encryption choice, never blocks, and is answered with the same request sent again.
  let { warning, busy = false, onAnswer }: {
    warning: { mode: 'save' | 'test'; plain: boolean; insecure: boolean; ask: RemoteAsk };
    busy?: boolean;
    onAnswer: (key: 'warn-go' | 'warn-choose' | 'warn-cancel') => void;
  } = $props();
  const view = $derived(warningView(warning));
</script>

<div class="result warn warnbox" role="group" aria-label={T.otherServerLabel}>
  <span class="r-ico"><Icon kind="warn" /></span>
  <span>
    {#each view.lines as line, i (i)}<p>{line}</p>{/each}
    <span class="r-acts">
      {#each view.buttons as b (b.key)}
        <button type="button" class="btn {b.primary ? 'primary' : ''}" data-act={b.key} data-key={b.key} disabled={busy} onclick={() => onAnswer(b.key)}>{b.label}</button>
      {/each}
    </span>
  </span>
</div>

<style>
  .warnbox p { margin: 0 0 var(--space-1); }
  :global(.bb-status-pop .result.warn) { border-left-color: var(--warn); }
  :global(.bb-status-pop .result.warn .r-ico) { color: var(--warn); }
  :global(.bb-status-pop .audit-line) { margin-top: var(--space-2); }
</style>
