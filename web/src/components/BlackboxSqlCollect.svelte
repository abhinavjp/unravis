<script lang="ts">
  import { BlackboxError, blackboxApi, refusalText, type ThisPc } from '../lib/blackbox';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { SQLC_TEXT as T } from '../lib/copy/blackboxSqlCopy';
  import { setupLine, sqlSectionOf } from '../lib/blackboxSql';
  import RecordPick from './BlackboxRecordPick.svelte';

  // The SQL part of a Blackbox that runs on this PC. It shows the recorder's own state, and once SQL is recording it offers What to record (BBCK-1, BBCK-2).
  // It asks nothing else of the owner: the SQL service signs in with its own Windows login, so no SQL login is saved in Unravis. "Check again" only reads. Turning it on is one administrator
  // approval and happens only while SQL is not on yet.
  let { thisPc, onChecked, onSaved }: { thisPc: ThisPc; onChecked?: (found: ThisPc) => void; onSaved?: () => void } = $props();
  const uid = $props.id();

  // What "Check again" read last. A newer answer from the page replaces it.
  let fresh = $state<ThisPc | null>(null);
  $effect(() => { void thisPc; fresh = null; });
  const pc = $derived(fresh ?? thisPc);

  let busy = $state<'' | 'check' | 'on'>('');
  let grant = $state('');
  let line = $state('');
  let bad = $state(false);
  let copyNote = $state('');

  const section = $derived(sqlSectionOf(pc, (iso) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); }));

  const reset = () => { grant = ''; line = ''; bad = false; };

  // Check again only reads the recorder's state; it asks for no approval.
  async function checkAgain() {
    if (busy) return;
    busy = 'check'; reset();
    try { const found = await blackboxApi.thisPc(); fresh = found; onChecked?.(found); line = T.checkedNow; }
    catch { bad = true; line = T.checkFailed; }
    finally { busy = ''; }
  }

  // The recorder's own turn-on, with its Windows login. The first call with enable=false only prints the script.
  async function turnOn(enable: boolean) {
    if (busy) return;
    busy = 'on'; reset();
    try {
      const answer = await blackboxApi.sqlSetup({ mode: 'windows', enable });
      if (answer.grantScript && !answer.started) grant = answer.grantScript;
      line = setupLine(answer);
    } catch (e) {
      bad = true;
      line = (e instanceof BlackboxError ? refusalText(e, BB_REFUSAL) : '') || T.failed;
    } finally { busy = ''; }
  }

  async function copyScript(text: string) {
    try { await navigator.clipboard.writeText(text); copyNote = T.copied; } catch { copyNote = T.copyFailed; }
  }
</script>

<section class="sqlc" aria-labelledby="{uid}-h">
  <h4 id="{uid}-h">{T.heading}</h4>
  <p class="note">{T.intro}</p>
  {#if section.line}<p class="say" class:bad={section.kind === 'refused'} role="status">{section.line}</p>{/if}

  {#if section.kind === 'refused'}
    {#if section.script}
      <label class="script-label" for="{uid}-refused-script">{T.scriptLabel}</label>
      <textarea id="{uid}-refused-script" class="script" readonly rows={Math.min(8, section.script.split('\n').length)}>{section.script}</textarea>
    {/if}
    <div class="row">
      {#if section.script}<button type="button" class="secondary-button" data-sqlc-copy-refused onclick={() => void copyScript(section.script)}>{T.copy}</button>{/if}
      <button type="button" class="primary-button" data-sqlc-check-again disabled={busy !== ''} onclick={() => void checkAgain()}>{busy === 'check' ? T.checkingAgain : T.checkAgain}</button>
      <span class="note" role="status">{copyNote}</span>
    </div>
  {/if}

  {#if section.kind === 'recording' || section.kind === 'running'}<RecordPick area="sql" {onSaved} />{/if}

  {#if section.canTurnOn}
    <div class="row">
      <button type="button" class="primary-button" data-sqlc-turn-on disabled={busy !== ''} onclick={() => void turnOn(false)}>{busy === 'on' ? T.turningOn : T.turnOnWindows}</button>
    </div>
    <p class="note">{T.oneApproval}</p>
    <p class="note">{T.startsStandard}</p>
  {/if}

  {#if line}<p class="say" class:bad role="status">{line}</p>{/if}
  {#if grant}
    <label class="script-label" for="{uid}-grant">{T.scriptLabel}</label>
    <textarea id="{uid}-grant" class="script" readonly rows={Math.min(8, grant.split('\n').length)}>{grant}</textarea>
    <div class="row">
      <button type="button" class="secondary-button" data-sqlc-copy-grant onclick={() => void copyScript(grant)}>{T.copy}</button>
      <button type="button" class="primary-button" data-sqlc-ran-it disabled={busy !== ''} onclick={() => void turnOn(true)}>{T.windowsRan}</button>
      <span class="note" role="status">{copyNote}</span>
    </div>
    <p class="note">{T.windowsScriptIntro}</p>
  {/if}
  <p class="note">{T.otherPcs}</p>
</section>

<style>
  .sqlc { display: grid; gap: var(--space-3); min-width: 0; margin-top: var(--space-3); padding-top: var(--space-3); border-top: 1px solid var(--line); }
  h4 { margin: 0; font-size: 14px; font-weight: 600; }
  .note { margin: 0; font-size: 13px; line-height: 1.5; color: var(--text-2); overflow-wrap: anywhere; }
  .row { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
  .say { margin: 0; font-size: 13px; font-weight: 600; }
  .say.bad { color: var(--bad); }
  .script { font-family: var(--mono, ui-monospace, monospace); font-size: 12px; width: 100%; resize: vertical; box-sizing: border-box; }
  .script-label { font-size: 13px; }
</style>
