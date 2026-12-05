<script lang="ts">
  import { blackboxApi } from '../lib/blackbox';
  import { api } from '../lib/api';
  import { checkAgain, type FixHelp } from '../lib/blackboxFixHelp';
  import { BBF_TEXT as T } from '../lib/copy/blackboxFixHelpCopy';

  // Guided help on a failed card of this PC (BBST-7): one step at a time, a copy button for the script, and "I ran it, check again".
  // The script is the recorder's own text, safe to run twice, with a placeholder or a prompt where a password goes. This screen never asks
  // for a password and never puts one in the text it copies.
  let { help, onChecked }: { help: FixHelp; onChecked?: () => void } = $props();
  const uid = $props.id();
  let open = $state(false);
  let step = $state(0);
  let note = $state('');
  let bad = $state(false);
  let busy = $state(false);
  let area = $state<HTMLTextAreaElement | null>(null);
  const last = $derived(step === help.steps.length - 1);
  // The script shows on the step that says to run it: the second one.
  const showsScript = $derived(step === 1);

  async function copyScript(): Promise<void> {
    try { await navigator.clipboard.writeText(help.script); note = T.copied; bad = false; return; } catch { /* falls through */ }
    let done = false;
    if (area) { area.focus({ preventScroll: true }); area.select(); try { done = document.execCommand('copy'); } catch { done = false; } }
    note = done ? T.copied : T.copyFailed; bad = !done;
  }

  async function check(): Promise<void> {
    busy = true; note = T.checking; bad = false;
    const r = await checkAgain(help, { checkSql: () => api.checkConnection({ kind: 'sql', thisPc: true }), redisCheck: blackboxApi.redisCheck, mongoCheck: blackboxApi.mongoCheck });
    busy = false; note = r.line; bad = !r.ok;
    if (r.ok) onChecked?.();
  }
</script>

<div class="fix" data-fix-help={help.why}>
  <button type="button" class="quiet-button" aria-expanded={open} aria-controls="{uid}-steps" data-fix-help-toggle={help.why} onclick={() => { open = !open; }}>{open ? T.hide : T.open}</button>
  {#if open}
    <div class="body" id="{uid}-steps">
      <p class="intro">{T.intro}</p>
      <p class="count">{T.stepOf(step + 1, help.steps.length)}</p>
      <p class="step" data-fix-help-step={step}>{help.steps[step]}</p>
      {#if showsScript}
        <textarea bind:this={area} readonly rows={Math.min(10, help.script.split('\n').length + 1)} spellcheck={false} aria-label={T.scriptLabel} data-fix-help-script={help.why}>{help.script}</textarea>
        <div class="actions"><button type="button" class="secondary-button" data-fix-help-copy={help.why} onclick={() => void copyScript()}>{T.copy}</button></div>
      {/if}
      <div class="actions">
        {#if step > 0}<button type="button" class="quiet-button" data-fix-help-previous disabled={busy} onclick={() => { step -= 1; note = ''; }}>{T.previous}</button>{/if}
        {#if !last}<button type="button" class="primary-button" data-fix-help-next onclick={() => { step += 1; note = ''; }}>{T.next}</button>
        {:else}<button type="button" class="primary-button" data-fix-help-check={help.why} disabled={busy} onclick={() => void check()}>{T.check}</button>{/if}
      </div>
      <p class="note" class:bad role="status" data-fix-help-note>{note}</p>
    </div>
  {/if}
</div>

<style>
  .fix { display: grid; gap: var(--space-2); min-width: 0; margin-top: 4px; }
  .fix > button { justify-self: start; }
  .body { display: grid; gap: var(--space-2); min-width: 0; }
  p { margin: 0; font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
  .intro, .count { color: var(--text-2); }
  .step { font-size: 13px; font-weight: 500; }
  textarea { width: 100%; box-sizing: border-box; font-family: var(--mono, ui-monospace, monospace); font-size: 12px; line-height: 1.5; resize: vertical; padding: var(--space-2); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .note { color: var(--text-2); }
  .note.bad { color: var(--bad); }
  @media (max-width: 600px) { .fix button { min-height: 44px; } }
</style>
