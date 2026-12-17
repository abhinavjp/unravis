<script lang="ts">
  import type { Step } from '../lib/blackboxDoctor';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';
  import Cmd from './BlackboxDoctorCmd.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  /**
   * The SQL grant. Unravis never runs it (the Blackbox only prints it and never signs in to SQL Server as an administrator), so this step has
   * no consent button: it is for the person who looks after SQL Server, with the script and a note to send them.
   */
  let { step, script, onAck, onSignIn, onGuide }: { step: Step; script: string; onAck: (on: boolean) => void; onSignIn?: () => void; onGuide?: () => void } = $props();
  let noteCopied = $state(false);
  let manual = $state(false);
  /** What a screen reader hears after a press of the note link (the prototype's announcement). */
  let said = $state('');
  let noteBox = $state<HTMLTextAreaElement>();
  async function copyNote() {
    const text = T.grantNote(script);
    // The line is emptied first, so a second press with the same answer is read out again.
    said = '';
    try { await navigator.clipboard.writeText(text); noteCopied = true; manual = false; setTimeout(() => { said = T.copiedSay; }, 40); } catch {
      manual = true; noteCopied = false; setTimeout(() => { said = T.copyFailed; }, 40);
      queueMicrotask(() => { noteBox?.focus(); noteBox?.select(); });
    }
  }
  const shown = $derived(script.split('\n').filter((l) => !l.startsWith('--')).join('\n'));
</script>

<div class="dc-grant" data-doctor-grant>
  <div class="dc-st"><b>{step.title}</b><span class="dc-where"><Icon kind="rec" size={13} />{T.manualWhere.ssms}</span></div>
  <p class="dc-see">{T.grantWho}</p>
  {#if step.refused}<div class="dc-err" role="alert">{T.grantRefused}</div>{/if}
  {#if script}
    <p class="dc-see">{T.grantOpen}</p>
    <Cmd id="grant" text={shown} label={T.grantScriptLabel} rows={6} />
  {:else}
    <p class="dc-see">{T.grantNoScript}</p>
    {#if onGuide}<div class="dc-row"><button type="button" class="btn" data-act="doctor-grant-guide" data-key="dc-grant-guide" onclick={onGuide}>{T.grantOpenGuide}</button></div>{/if}
  {/if}
  <!-- The approved prototype shows the whole step, also while an earlier step is still open; so does this screen. -->
    <p class="dc-see"><b>{T.whenItWorked}</b> {T.grantWorked}</p>
    <p class="dc-see"><b>{T.grantCannot.split('. ')[0]}.</b> {T.grantCannot.slice(T.grantCannot.indexOf('. ') + 2)}
      {#if script}<button type="button" class="dc-link" data-act="doctor-grant-note" data-key="dc-grant-note" onclick={copyNote}>{noteCopied ? T.grantCopiedNote : T.grantCopyNote}</button>{/if}</p>
    <span class="dc-sr" role="status" data-grant-said>{said}</span>
    {#if manual}<textarea class="dc-script" readonly rows="6" aria-label={T.grantCopyNote} bind:this={noteBox}>{T.grantNote(script)}</textarea>{/if}
    {#if step.acked}
      <p class="dc-see"><b>{T.grantAcked}</b> <button type="button" class="dc-link" data-act="doctor-grant-undo" data-key="dc-grant-undo" onclick={() => onAck(false)}>{T.grantUndo}</button></p>
    {:else if step.unknown}
      <div class="dc-row"><button type="button" class="btn" data-act="doctor-grant-ack" data-key="dc-grant-ack" onclick={() => onAck(true)}>{T.grantAck}</button><span class="dc-see">{T.grantAckHint}</span></div>
    {/if}
    {#if onSignIn}<p class="dc-see">{T.grantOther} <button type="button" class="dc-link" data-act="doctor-signin" data-key="dc-signin" onclick={onSignIn}>{T.grantChange}</button></p>{/if}
</div>

<style>
  .dc-sr { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
  .dc-grant { display: grid; gap: 8px; }
  .dc-st { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .dc-st b { font-size: 15px; font-weight: 600; }
  .dc-where { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 500; color: var(--text); padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-2); }
  /* Matches the prototype's inline 12px font-size on the SQL grant script block. */
  .dc-grant :global(.dc-cmd code) { font-size: 12px; line-height: 1.5; }
  .dc-see { margin: 0; font-size: 13px; color: var(--text-2); }
  .dc-row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .dc-err { padding: 8px 12px; border: 1px solid var(--bad); border-radius: var(--radius-sm); background: color-mix(in srgb, var(--bad) 8%, var(--surface)); font-size: 13px; }
  .dc-link { border: 0; background: transparent; padding: 4px 2px; min-height: 32px; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; font-size: 13px; }
  .dc-script { font-family: var(--mono); font-size: 12px; width: 100%; box-sizing: border-box; resize: vertical; background: var(--surface); color: var(--text); border: 1px solid var(--control-line); padding: 8px; border-radius: var(--radius-sm); }
</style>
