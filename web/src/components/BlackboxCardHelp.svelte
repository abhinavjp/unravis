<script lang="ts">
  import { cardHelp } from '../lib/blackboxWhy';
  import type { HelpScripts } from '../lib/blackbox';
  import { splitTicks } from '../lib/blackboxRedisFlow';
  import { BBY_TEXT as Y, type HelpDb } from '../lib/copy/blackboxWhyCopy';
  import WhyLine from './BlackboxWhyLine.svelte';

  // "How to set it up" on a database card of a Blackbox on another server (BBFLOW-8). Unravis cannot act on that server, so there is no button
  // that promises an action: the plain steps for an admin there, the recorder's own script text, and "Copy the fix" to send it on.
  // Nothing here asks for or shows a password.
  let { db, scripts }: { db: HelpDb; scripts?: HelpScripts } = $props();
  const uid = $props.id();
  const help = $derived(cardHelp(db, scripts));
  let open = $state(false);
  let note = $state('');
  let bad = $state(false);
  let area = $state<HTMLTextAreaElement | null>(null);

  // The clipboard first; if the browser does not allow it, the visible text is selected and copied by hand.
  async function copyFix(): Promise<void> {
    try { await navigator.clipboard.writeText(help.copyText); note = Y.copied; bad = false; return; } catch { /* falls through */ }
    let done = false;
    if (area) { area.focus({ preventScroll: true }); area.select(); try { done = document.execCommand('copy'); } catch { done = false; } }
    note = done ? Y.copied : Y.copyFailed; bad = !done;
  }
</script>

<div class="how" data-help={db}>
  <button type="button" class="secondary-button" aria-expanded={open} aria-controls="{uid}-how" data-help-toggle={db} onclick={() => { open = !open; }}>{open ? Y.howHide : Y.howOpen}</button>
  {#if open}
    <div class="body" id="{uid}-how">
      <p class="intro">{Y.howIntro}</p>
      <h4>{Y.howStepsLabel}</h4>
      <ol>
        {#each help.steps as step, i (i)}
          <li>{#each splitTicks(step) as part}{#if part.code}<code>{part.text}</code>{:else}{part.text}{/if}{/each}</li>
        {/each}
      </ol>
      <h4>{Y.howScriptLabel}</h4>
      {#if help.script}
        <textarea bind:this={area} readonly rows={Math.min(10, help.script.split('\n').length + 1)} spellcheck={false} aria-label={Y.howScriptLabel} data-help-script={db}>{help.script}</textarea>
      {:else}
        <p class="intro">{Y.howNoScript}</p>
      {/if}
      <div class="actions">
        <button type="button" class="primary-button" data-help-copy={db} onclick={() => void copyFix()}>{Y.copyFix}</button>
        <span class="note" class:bad role="status" data-help-note={db}>{note}</span>
      </div>
      <WhyLine thisPc={false} surface="connect" />
    </div>
  {/if}
</div>

<style>
  .how { display: grid; gap: var(--space-2); min-width: 0; margin-top: 4px; }
  .how > button { justify-self: start; }
  @media (max-width: 600px) { .how button { min-height: 44px; } }
  .body { display: grid; gap: var(--space-2); min-width: 0; }
  p, ol { margin: 0; font-size: 12px; line-height: 1.5; }
  ol { padding-left: 18px; display: grid; gap: 4px; }
  .intro { color: var(--text-2); }
  h4 { margin: 0; font-size: 12px; font-weight: 600; }
  code { font-family: var(--mono, ui-monospace, monospace); font-size: 12px; overflow-wrap: anywhere; }
  textarea { width: 100%; box-sizing: border-box; font-family: var(--mono, ui-monospace, monospace); font-size: 12px; line-height: 1.5; resize: vertical; padding: var(--space-2); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
  .note { font-size: 12px; color: var(--text-2); }
  .note.bad { color: var(--bad); }
</style>
