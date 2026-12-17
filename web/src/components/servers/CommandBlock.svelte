<script lang="ts">
  import { untrack } from 'svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';

  // A block of text the person can copy: commands that only read, or a message for the server admin. Nothing here runs by itself.
  // `textLabel` names the text for a screen reader ("Commands to run"); `copyLabel` is the copy button's words. The `pre` has role
  // group because ARIA 1.2 does not allow a name on a generic element, so some screen readers would drop it.
  let { label, text, open = false, textLabel = label, copyLabel = T.copy }: { label: string; text: string; open?: boolean; textLabel?: string; copyLabel?: string } = $props();

  // `open` only sets how the block starts; the element's own state is bound after that. Set straight on the element, it was set
  // again each time the button's words changed, so pressing Copy folded the block shut under the person's pointer.
  let isOpen = $state(untrack(() => open));

  let copyState = $state<'idle' | 'copied' | 'failed'>('idle');
  // One reset timer at a time: a second press starts the 2.5 s again (an earlier timer would cut its "Copied" short), and leaving the page stops it.
  let reset: ReturnType<typeof setTimeout> | undefined;
  $effect(() => () => clearTimeout(reset));

  async function copy() {
    try { await navigator.clipboard.writeText(text); copyState = 'copied'; } catch { copyState = 'failed'; }
    clearTimeout(reset);
    reset = setTimeout(() => { copyState = 'idle'; }, 2500);
  }
</script>

<details class="sv-cmd" bind:open={isOpen}>
  <summary>{label}</summary>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <pre tabindex="0" role="group" aria-label={textLabel}>{text}</pre>
  <div class="sv-cmd-actions">
    <button type="button" class="secondary-button" onclick={copy}>{copyState === 'copied' ? T.copied : copyLabel}</button>
    {#if copyState === 'failed'}<span class="sv-bad" role="status">{T.copyFailed}</span>{/if}
  </div>
</details>

<style>
  .sv-cmd { font-size: 13px; }
  .sv-cmd summary { width: fit-content; font-weight: 500; }
  .sv-cmd pre { margin: var(--space-2) 0; padding: var(--space-3); max-height: 220px; overflow: auto; font-family: var(--mono); font-size: 12px; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; color: var(--text); background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .sv-cmd-actions { display: flex; align-items: center; gap: var(--space-3); }
  .sv-bad { color: var(--bad); font-size: 12px; }
</style>
