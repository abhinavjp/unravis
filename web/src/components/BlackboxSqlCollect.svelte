<script lang="ts">
  import { onMount } from 'svelte';
  import { BlackboxError, blackboxApi, refusalText, type ThisPc } from '../lib/blackbox';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { SQLC_TEXT as T } from '../lib/copy/blackboxSqlCopy';
  import { QUERY_TEXT_SIZES, SQL_PROFILES, keepsQueryText, profileOf, queryTextSizeOf, setupLine, sqlSectionOf, withProfile, type SqlProfile } from '../lib/blackboxSql';

  // The SQL part of a Blackbox that runs on this PC. It shows the recorder's own state and asks nothing else of the owner: the SQL service
  // signs in with its own Windows login, so no SQL login is saved in Unravis. "Check again" only reads. Turning it on is one administrator
  // approval and happens only while SQL is not on yet.
  let { thisPc, onChecked }: { thisPc: ThisPc; onChecked?: (found: ThisPc) => void } = $props();
  const uid = $props.id();

  // What "Check again" read last. A newer answer from the page replaces it.
  let fresh = $state<ThisPc | null>(null);
  $effect(() => { void thisPc; fresh = null; });
  const pc = $derived(fresh ?? thisPc);

  let profile = $state<SqlProfile>('standard');
  // The profile applied during this visit; the list refreshes later, so this keeps a second press from asking for a second approval.
  let applied = $state<{ profile: SqlProfile; text: boolean; size: number } | null>(null);
  let textOn = $state(false);
  let textSize = $state<number>(1000);
  let busy = $state<'' | 'check' | 'on' | 'apply'>('');
  let grant = $state('');
  let line = $state('');
  let bad = $state(false);
  let copyNote = $state('');

  const current = $derived(applied ?? { profile: profileOf(thisPc.settings), text: keepsQueryText(thisPc.settings), size: queryTextSizeOf(thisPc.settings) });
  const wantText = $derived(profile === 'deep' && textOn);
  // What would change at Apply: the profile, the text flag, or (only while text is on) its size.
  const changed = $derived(profile !== current.profile || wantText !== current.text || (wantText && textSize !== current.size));
  const section = $derived(sqlSectionOf(pc, (iso) => { const d = new Date(iso); return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); }));

  onMount(() => { profile = profileOf(thisPc.settings); textOn = keepsQueryText(thisPc.settings); textSize = queryTextSizeOf(thisPc.settings); });

  const reset = () => { grant = ''; line = ''; bad = false; };

  // Check again only reads the recorder's state; it asks for no approval.
  async function checkAgain() {
    if (busy) return;
    busy = 'check'; reset();
    try { const found = await blackboxApi.thisPc(); fresh = found; onChecked?.(found); line = T.checkedNow; }
    catch { bad = true; line = T.checkFailed; }
    finally { busy = ''; }
  }

  // The profile is read by the SQL service when it starts, so a changed choice is applied to the recorder first.
  async function applyProfile(): Promise<boolean> {
    if (!changed) return true;
    const base = thisPc.settings;
    if (!base) { bad = true; line = T.failed; return false; }
    await blackboxApi.apply(withProfile(base, profile, { on: wantText, size: textSize }));
    applied = { profile, text: wantText, size: textSize };
    return true;
  }

  async function applyChoice() {
    if (busy) return;
    busy = 'apply'; reset();
    try { if (await applyProfile()) line = T.applied; }
    catch (e) { bad = true; line = refusalText(e, BB_REFUSAL) || T.failed; }
    finally { busy = ''; }
  }

  // The recorder's own turn-on, with its Windows login. The first call with enable=false only prints the script.
  async function turnOn(enable: boolean) {
    if (busy) return;
    busy = 'on'; reset();
    try {
      if (!(await applyProfile())) return;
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
      {#if section.script}<button type="button" class="secondary-button" onclick={() => void copyScript(section.script)}>{T.copy}</button>{/if}
      <button type="button" class="primary-button" disabled={busy !== ''} onclick={() => void checkAgain()}>{busy === 'check' ? T.checkingAgain : T.checkAgain}</button>
      <span class="note" role="status">{copyNote}</span>
    </div>
  {/if}

  <label class="field"><span>{T.profileHeading}</span>
    <select bind:value={profile} id="{uid}-profile">{#each SQL_PROFILES as p (p)}<option value={p}>{T.profile[p]}</option>{/each}</select>
  </label>
  {#if profile === 'deep'}
    <p class="note">{T.deepNote}</p>
    <label class="opt"><input type="checkbox" bind:checked={textOn} aria-describedby="{uid}-text-warn" /> <span><b>{T.queryText}</b></span></label>
    <p class="note warn" id="{uid}-text-warn">{T.queryTextWarn}</p>
    {#if textOn}
      <label class="field"><span>{T.queryTextSize}</span>
        <select bind:value={textSize} id="{uid}-text-size">{#each QUERY_TEXT_SIZES as n (n)}<option value={n}>{T.queryTextChars(n)}</option>{/each}</select>
      </label>
    {/if}
  {:else}
    <p class="note">{T.queryTextDeepOnly}</p>
  {/if}
  {#if changed}<p class="note">{T.profileWillApply}</p>{/if}

  {#if section.canTurnOn}
    <div class="row">
      <button type="button" class="primary-button" disabled={busy !== ''} onclick={() => void turnOn(false)}>{busy === 'on' ? T.turningOn : T.turnOnWindows}</button>
    </div>
    <p class="note">{T.oneApproval}</p>
  {:else if changed}
    <div class="row"><button type="button" class="secondary-button" disabled={busy !== ''} onclick={() => void applyChoice()}>{busy === 'apply' ? T.applying : T.applyChoice}</button></div>
  {/if}

  {#if line}<p class="say" class:bad role="status">{line}</p>{/if}
  {#if grant}
    <label class="script-label" for="{uid}-grant">{T.scriptLabel}</label>
    <textarea id="{uid}-grant" class="script" readonly rows={Math.min(8, grant.split('\n').length)}>{grant}</textarea>
    <div class="row">
      <button type="button" class="secondary-button" onclick={() => void copyScript(grant)}>{T.copy}</button>
      <button type="button" class="primary-button" disabled={busy !== ''} onclick={() => void turnOn(true)}>{T.windowsRan}</button>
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
  .opt { display: flex; align-items: flex-start; gap: 8px; font-size: 13px; }
  .opt input { flex: 0 0 auto; margin: 3px 0 0; }
  .opt > span { display: grid; gap: 2px; min-width: 0; }
  .field { display: grid; gap: 4px; font-size: 13px; font-weight: 500; }
  .field select { width: 100%; max-width: 420px; padding: 6px 8px; font: inherit; font-weight: 400; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); box-sizing: border-box; }
  .row { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
  .warn { color: var(--text); border-left: 3px solid var(--warn); padding-left: var(--space-2); }
  .say { margin: 0; font-size: 13px; font-weight: 600; }
  .say.bad { color: var(--bad); }
  .script { font-family: var(--mono, ui-monospace, monospace); font-size: 12px; width: 100%; resize: vertical; box-sizing: border-box; }
  .script-label { font-size: 13px; }
</style>
