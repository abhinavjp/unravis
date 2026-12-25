<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte';
  import { BlackboxError, blackboxApi, refusalText, shownTime, type ThisPc } from '../lib/blackbox';
  import { timeZone } from '../lib/timeZone.svelte';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { FIX_TEXT } from '../lib/blackboxFix';
  import type { Settings } from '../lib/blackbox';
  import { REDISX_TEXT as T } from '../lib/copy/blackboxRedisConnectCopy';
  import { parsePort } from '../lib/blackboxCheck';
  import { redisBodyOk, redisCredentialBody, redisFarAddress, redisSectionOf } from '../lib/blackboxRedis';
  import { READ_ONLY_USER, aclPart, mayCheck, resultText, scriptWithPasswordHash, skip2For, splitTicks, startMode, step1Plan, stepDots, stepTwoText, undoPart, type Mode, type Skip2 } from '../lib/blackboxRedisFlow';
  import SetupCheck from './blackboxCheck/SetupCheck.svelte';
  import { TOUR_TEXT as TT } from '../lib/copy/blackboxTourCopy';
  import WizardDialog from './blackboxWizard/WizardDialog.svelte';
  import WhyLine from './BlackboxWhyLine.svelte';

  // The "Connect Redis to the recorder" popup for Redis on this PC. Every state comes from the recorder's own answer.
  // The recorder can only test a password that is already sealed, so Check saves a typed password first. The password lives only in
  // this component, is cleared after every call that sends it (even a failed one) and is never kept anywhere else.
  let { thisPc, open, fixEdit = false, onClose, onChecked, onApplied, onOpenCharts, onOpenWhole, onTutorial, serverLabel = T.thisPc }: {
    thisPc: ThisPc;
    open: boolean;
    /** Opened by the fix button of a failed Check connection: it lands on the form that changes the port and the password. */
    fixEdit?: boolean;
    onClose: () => void;
    /** The port was saved (the recorder restarted to use it). */
    onApplied?: () => void;
    onChecked?: (found: ThisPc) => void;
    onOpenCharts?: () => void;
    /** Opens the status pop-up's whole Redis form (the one place a Redis on another computer is signed in). */
    onOpenWhole?: () => void;
    onTutorial?: () => void;
    serverLabel?: string;
  } = $props();
  const uid = $props.id();
  const titleId = `${uid}-title`;
  const DEFAULT_PORT = 6379;

  let dialog = $state<ReturnType<typeof WizardDialog> | null>(null);
  let resultEl = $state<HTMLElement | null>(null);
  let keepEl = $state<HTMLButtonElement | null>(null);
  let undoArea = $state<HTMLTextAreaElement | null>(null);

  // What the last Check read. A newer answer from the page replaces it.
  let fresh = $state<ThisPc | null>(null);
  $effect(() => { void thisPc; fresh = null; });
  const pc = $derived(fresh ?? thisPc);
  /** A recorded time, in the zone the rest of the page uses (the same words as the status cards). */
  const when = (iso: string): string => shownTime(iso, timeZone.zone);
  const section = $derived(redisSectionOf(pc, when));
  // BL-1205: this pop-up knows only the Redis on this PC. Its password calls send no address, so with a recorder that reads a Redis on another
  // computer they would go to this PC's own Redis (and could switch the recorder to it). They are refused here, whatever opened the pop-up.
  const farAt = $derived(redisFarAddress(pc));
  let farStop = $state(false);
  function refuseFar(): boolean {
    if (!farAt) return false;
    wipe();
    farStop = true;
    fail(T.farStop(farAt));
    return true;
  }
  const port = $derived(thisPc.settings?.redis?.port || DEFAULT_PORT);

  let mode = $state<Mode>('flow');
  let step = $state(1);
  let skip2 = $state<Skip2>('none');
  let busy = $state<'' | 'save' | 'check'>('');
  let everChecked = $state(false);
  let accepted = $state(false);
  let user = $state('');
  let password = $state('');
  let showPassword = $state(false);
  let newPassword = $state('');
  let showNew = $state(false);
  let scriptShown = $state(false);
  let result = $state('');
  let bad = $state(false);
  let confirming = $state(false);
  let replacing = $state(false);
  let portText = $state('');
  let portBusy = $state(false);
  let portNote = $state('');
  let portBad = $state(false);
  let copyNote = $state('');
  let undoNote = $state('');
  // A late answer from a call started before the popup closed or the step changed must not change the screen.
  let token = 0;

  const plan = $derived(step1Plan(section, accepted, busy !== '', everChecked));
  // The script on screen always keeps the placeholder. Copy puts a one-way hash of the password in, never the password.
  const scriptForCopy = async () => aclPart(await scriptWithPasswordHash(section.script, newPassword));
  // The script box holds only the lines that make the user; the undo text lives in the "Undo later" disclosure.
  const acl = $derived(aclPart(section.script));
  const undo = $derived(undoPart(section.script));
  const dots = $derived(stepDots(step, skip2));
  const shown = $derived(busy !== '' ? '' : result !== '' ? result : everChecked || mode === 'manage' ? '' : section.kind === 'old' ? T.old : section.line);

  function begin() {
    token++;
    mode = fixEdit ? 'flow' : startMode(redisSectionOf(thisPc, when));
    portText = String(thisPc.settings?.redis?.port || DEFAULT_PORT); portNote = ''; portBad = false; portBusy = false;
    step = 1; skip2 = 'none'; busy = ''; everChecked = false; accepted = false;
    wipe(); farStop = false; result = ''; bad = false; confirming = false; replacing = false; scriptShown = false; copyNote = ''; undoNote = '';
  }
  // Clears every typed value, the fields included.
  function wipe() { user = ''; password = ''; newPassword = ''; showPassword = false; showNew = false; }

  $effect(() => { const o = open; untrack(() => { if (o) begin(); else { token++; busy = ''; wipe(); } }); });
  onDestroy(() => { token++; });

  const errorText = (e: unknown, fallback: string): string => (e instanceof BlackboxError ? refusalText(e, BB_REFUSAL) : '') || fallback;
  // Focus stays as before; the dialog's own scroll area then brings the result into view (a phone shows it below the fold).
  const focusResult = async () => {
    await tick();
    resultEl?.focus({ preventScroll: true });
    resultEl?.scrollIntoView({ block: 'nearest', behavior: 'auto' });
  };
  async function go(n: number) { step = n; result = ''; bad = false; await tick(); dialog?.focusStep(); }
  function fail(text: string) { result = text; bad = true; void focusResult(); }

  function take(found: ThisPc) { fresh = found; everChecked = true; onChecked?.(found); }

  // The sealed credential call: the typed values are cleared whether it worked or not.
  async function sendPassword(name: string, value: string) {
    if (farAt) { user = ''; password = ''; newPassword = ''; throw new Error('far'); } // never reached: check and testScript refuse first
    try { await blackboxApi.redisCredential(redisCredentialBody(name, value)); }
    finally { user = ''; password = ''; newPassword = ''; }
  }

  async function check() {
    if (busy) return;
    if (password !== '' && refuseFar()) return;
    if (password !== '' && !mayCheck(section, accepted, false)) { fail(T.acceptSend); return; }
    const t = ++token;
    result = ''; bad = false;
    try {
      if (password !== '') {
        if (!redisBodyOk(user, password)) { password = ''; fail(T.badInput); return; }
        busy = 'save';
        try { await sendPassword(user, password); } catch (e) { if (t === token) fail(errorText(e, T.saveFailed)); return; }
        if (t !== token) return;
      }
      busy = 'check';
      const found = await blackboxApi.redisCheck();
      if (t !== token) return;
      take(found);
      const sec = redisSectionOf(found, when);
      result = resultText(sec, new Date());
      bad = sec.kind === 'refused' || sec.kind === 'down' || sec.kind === 'denied' || sec.kind === 'not-trusted';
      if (mode === 'manage' && sec.kind !== 'recording') mode = 'flow';
      void focusResult();
    } catch (e) { if (t === token) fail(errorText(e, T.checkFailed)); }
    finally { if (t === token) busy = ''; }
  }

  async function testScript() {
    if (busy) return;
    if (newPassword !== '' && refuseFar()) return;
    if (!redisBodyOk(READ_ONLY_USER, newPassword)) { fail(newPassword === '' ? T.needPassword : T.badInput); newPassword = ''; return; }
    const t = ++token;
    result = ''; bad = false;
    try {
      busy = 'save';
      try { await sendPassword(READ_ONLY_USER, newPassword); } catch (e) { if (t === token) fail(errorText(e, T.saveFailed)); return; }
      if (t !== token) return;
      busy = 'check';
      const found = await blackboxApi.redisCheck();
      if (t !== token) return;
      take(found);
      const sec = redisSectionOf(found, when);
      if (sec.kind === 'recording') { skip2 = 'none'; busy = ''; await go(4); return; }
      fail(stepTwoText(sec, new Date()));
    } catch (e) { if (t === token) fail(errorText(e, T.checkFailed)); }
    finally { if (t === token) busy = ''; }
  }

  // Manage mode: "Check again" only reads. Removing the saved password is asked first, in place.
  async function removeSaved() {
    if (busy) return;
    if (refuseFar()) { confirming = false; return; } // the saved login belongs to the other computer: nothing is removed from here
    const t = ++token;
    busy = 'save'; result = ''; bad = false;
    try {
      await blackboxApi.redisClearCredential();
    } catch (e) { if (t === token) { fail(errorText(e, T.checkFailed)); busy = ''; } return; }
    if (t !== token) return;
    confirming = false;
    try {
      busy = 'check';
      const found = await blackboxApi.redisCheck();
      if (t !== token) return;
      take(found);
      result = T.removed;
      void focusResult();
    } catch (e) { if (t === token) fail(T.removedNoCheck); }
    finally { if (t === token) busy = ''; }
  }

  /** Saves a new port for the recorder's Redis reading. The recorder restarts to use it, and the line says so. */
  async function savePort() {
    if (portBusy || busy) return;
    const base = thisPc.settings;
    const n = parsePort(portText);
    if (!base) { portBad = true; portNote = T.portNoSettings; return; }
    if (n === 0) { portBad = true; portNote = T.portBad; return; }
    portBusy = true; portBad = false; portNote = '';
    try {
      const next = JSON.parse(JSON.stringify({ ...base, redis: { ...(base.redis ?? {}), port: n } })) as Settings;
      await blackboxApi.apply(next);
      portNote = T.portSaved(n);
      onApplied?.();
    } catch (e) { portBad = true; portNote = errorText(e, T.portFailed); }
    finally { portBusy = false; }
  }

  async function askRemove() { confirming = true; await tick(); keepEl?.focus({ preventScroll: true }); }
  function replacePassword() { mode = 'flow'; replacing = true; confirming = false; everChecked = false; result = ''; void go(1); }

  // The clipboard first; if it is not allowed, the visible text is selected and copied by hand.
  function selectAndCopy(area: HTMLTextAreaElement | null): boolean {
    if (!area) return false;
    area.focus({ preventScroll: true });
    area.select();
    try { return document.execCommand('copy'); } catch { return false; }
  }
  async function copy(text: string, area: HTMLTextAreaElement | null, say: (note: string) => void) {
    try { await navigator.clipboard.writeText(text); say(T.copied); }
    catch { say(selectAndCopy(area) ? T.copied : T.copyFailed); }
  }

  const primary = $derived.by(() => {
    if (mode === 'manage' || step === 4) return { back: 0, label: T.done, disabled: false, act: onClose };
    if (step === 2) return { back: 1, label: busy ? T.testing : T.ranIt, disabled: busy !== '', act: () => void testScript() };
    const act = () => {
      if (plan.goes === 'step2') void go(2);
      else if (plan.goes === 'step4') { skip2 = skip2For(section); void go(4); }
      else if (plan.goes === 'recheck') void check();
    };
    return { back: 0, label: plan.label, disabled: plan.disabled, act };
  });
  const checkWord = $derived(busy === 'save' ? T.saving : busy === 'check' ? T.checking : T.check);
</script>

{#snippet ticks(text: string)}{#each splitTicks(text) as part}{#if part.code}<code>{part.text}</code>{:else}{part.text}{/if}{/each}{/snippet}

<!-- The one place a password field is made: the same Show/Hide, no autofill, no spell check. -->
{#snippet pwField(id: string, label: string, value: string, set: (v: string) => void, reveal: boolean, toggle: () => void, hint: string, placeholder: string)}
  <div class="field">
    <label for={id}>{label}</label>
    <div class="pwrow">
      <input {id} type={reveal ? 'text' : 'password'} {value} {placeholder} name={`db-cred-${id}`} autocomplete="new-password" spellcheck={false} aria-describedby={hint ? `${id}-h` : undefined} oninput={(e) => set(e.currentTarget.value)} />
      <button type="button" class="quiet-button" data-redisx-show-password aria-pressed={reveal} aria-controls={id} onclick={toggle}>{T.showPassword}</button>
    </div>
    {#if hint}<p class="hint" id="{id}-h">{@render ticks(hint)}</p>{/if}
  </div>
{/snippet}

{#snippet resultPanel(text: string, boxed: boolean = false)}
  <p class="result" class:bad class:boxed id="{uid}-result" role="status" tabindex="-1" bind:this={resultEl}>{text}</p>
  {#if farStop && onOpenWhole}<div class="row"><button type="button" class="secondary-button" data-far-open-whole onclick={onOpenWhole}>{T.farOpen}</button></div>{/if}
{/snippet}

<WizardDialog
  bind:this={dialog}
  {open}
  {titleId}
  fixEditor="redis"
  busy={busy !== '' || portBusy}
  finished={true}
  enterNeedsButton
  flat
  labels={{ close: T.closeLabel, leaveTitle: T.leaveTitle, leaveBody: T.leaveBody, keepGoing: T.keepGoing, leave: T.leave, busyNote: T.busyNote }}
  onLeave={onClose}
  onPrimary={() => {}}
>
  {#snippet rail()}{/snippet}

  {#snippet header()}
    <h2 id={titleId} class="title" tabindex="-1">{mode === 'manage' ? T.manageTitle : T.title}</h2>
    <div class="subrow">
      <p class="sub">{serverLabel}</p>
      {#if onTutorial}<button type="button" class="secondary-button tut" title={TT.startHint} disabled={busy !== ''} data-tour="tutorial-connect" data-redisx-tour onclick={onTutorial}>{TT.start}</button>{/if}
    </div>
    {#if mode === 'flow'}
      <p class="stepline">{T.stepLine(step, T.stepLabels[step - 1])}</p>
      <ol class="steps" aria-label={T.stepsLabel}>
        {#each dots as d (d.n)}
          <li class="st" class:cur={step === d.n} class:done={d.done} aria-current={step === d.n ? 'step' : undefined}>
            <span class="dot" aria-hidden="true">{d.done ? '✓' : d.n}</span>
            <span>{d.label}{#if d.done}<span class="sr-only">{T.stepDone}</span>{/if}{#if d.caption}<span class="sub2">{d.caption}</span>{/if}</span>
          </li>
        {/each}
      </ol>
    {/if}
  {/snippet}

  {#snippet body()}
    <WhyLine thisPc={true} surface="connect" />
    {#if mode === 'manage'}
      <div class="row">
        <span class="pill" class:ok={section.kind === 'recording'} class:warn={section.needsAction}>{section.kind === 'recording' ? T.manageChip : section.chip}</span>
        <span>{section.kind !== 'recording' ? section.line : section.hasCredential ? T.hasPassword : T.noPassword}</span>
      </div>
      {#if confirming}
        <div class="confirm" role="group" aria-label={T.removeLabel}>
          <p>{T.removeAsk}</p>
          <div class="row">
            <button type="button" class="secondary-button" data-redisx-keep bind:this={keepEl} onclick={() => { confirming = false; }}>{T.keep}</button>
            <button type="button" class="secondary-button" data-redisx-remove disabled={busy !== ''} onclick={() => void removeSaved()}>{T.remove}</button>
          </div>
        </div>
      {:else}
        <div class="row">
          {#if section.hasCredential}<button type="button" class="secondary-button" data-redisx-replace onclick={replacePassword}>{T.replace}</button>{/if}
          <button type="button" class="secondary-button" data-redisx-check-again disabled={busy !== ''} onclick={() => void check()}>{busy ? T.checking : T.checkAgain}</button>
          {#if section.hasCredential}<button type="button" class="secondary-button" data-redisx-remove-ask onclick={() => void askRemove()}>{T.remove}</button>{/if}
        </div>
      {/if}
      {@render resultPanel(shown)}
      <SetupCheck kind="redis" scope="popup" defaultHost="127.0.0.1" defaultPort={String(port)} server={serverLabel} fixText={() => acl} />

    {:else if step === 1}
      {#if replacing}<p class="note">{T.replacingNote}</p>{/if}
      <p class="note">{T.note}</p>
      <p>{T.introLocal}</p>
      <div class="form">
        {#if fixEdit}
          <div class="field" data-fix-address>
            <label for="{uid}-host">{T.hostLabel}</label>
            <input id="{uid}-host" name="redis-host" type="text" value="127.0.0.1" readonly aria-describedby="{uid}-host-h" />
            <p class="hint" id="{uid}-host-h">{T.hostHint}</p>
          </div>
          <div class="field">
            <label for="{uid}-port">{T.portLabel}</label>
            <div class="pwrow">
              <input id="{uid}-port" name="redis-port" type="text" inputmode="numeric" autocomplete="off" bind:value={portText} aria-describedby="{uid}-port-h" />
              <button type="button" class="secondary-button" data-fix-save-port disabled={portBusy || busy !== ''} onclick={() => void savePort()}>{portBusy ? T.portSaving : T.portSave}</button>
            </div>
            <p class="hint" id="{uid}-port-h">{FIX_TEXT.portChangeRestarts}</p>
            {#if portNote}<p class="hint" class:bad={portBad} role="status" data-fix-port-note>{portNote}</p>{/if}
          </div>
        {:else}
          <div class="field">
            <p class="sum" id="{uid}-addr">{T.address(port)}</p>
            <p class="hint" id="{uid}-addr-h">{T.addressHint}</p>
          </div>
        {/if}
        {#if section.hasUserStep}
          <div class="field">
            <label for="{uid}-user">{T.userLabel}</label>
            <input id="{uid}-user" type="text" bind:value={user} placeholder={T.userPlaceholder} autocomplete="off" spellcheck={false} aria-describedby="{uid}-user-h" />
            <p class="hint" id="{uid}-user-h">{T.userHint}</p>
          </div>
        {/if}
        {@render pwField(`${uid}-pw`, T.passwordLabel, password, (v) => { password = v; }, showPassword, () => { showPassword = !showPassword; }, section.hasUserStep ? '' : T.passwordHintOld, T.passwordPlaceholder)}
      </div>
      <div class="row">
        <button type="button" class="secondary-button" data-redisx-check disabled={busy !== ''} onclick={() => void check()}>{checkWord}</button>
      </div>
      {#if plan.note}<p class="note">{plan.note}</p>{/if}
      {@render resultPanel(shown, result === '' && section.kind === 'old')}
      {#if section.kind === 'old' && busy === ''}
        <label class="check"><input type="checkbox" bind:checked={accepted} /><span>{T.accept}</span></label>
      {/if}
      <SetupCheck kind="redis" scope="popup" defaultHost="127.0.0.1" defaultPort={String(port)} server={serverLabel} fixText={() => acl} getPassword={() => password} />

    {:else if step === 2}
      <p>{@render ticks(T.leadLocal + T.tool)}</p>
      <p class="note">{T.userFixed(READ_ONLY_USER)}</p>
      {@render pwField(`${uid}-newpw`, T.newPasswordLabel, newPassword, (v) => { newPassword = v; }, showNew, () => { showNew = !showNew; }, T.newPasswordHint, '')}
      <div class="row">
        <button type="button" class="secondary-button" data-redisx-script-toggle aria-expanded={scriptShown} aria-controls="{uid}-script" onclick={() => { scriptShown = !scriptShown; }}>{scriptShown ? T.hideScript : T.showScript}</button>
      </div>
      <div class="script" id="{uid}-script" hidden={!scriptShown}>
        <p class="note">{T.scriptNote}</p>
        <label for="{uid}-script-text">{T.scriptLabel}</label>
        <textarea id="{uid}-script-text" readonly spellcheck={false} rows={Math.max(3, Math.min(10, acl.split('\n').length + 1))} value={acl}></textarea>
        <div class="row">
          <button type="button" class="secondary-button" data-redisx-copy-script onclick={async () => { await copy(await scriptForCopy(), null, (n) => { copyNote = n; }); }}>{T.copyScript}</button>
          <span class="note" role="status">{copyNote}</span>
        </div>
      </div>
      {#if undo !== ''}
        <details class="undo">
          <summary>{T.undoSummary}</summary>
          <div class="script">
            <label for="{uid}-undo-text">{T.undoLabel}</label>
            <textarea id="{uid}-undo-text" readonly spellcheck={false} rows={Math.min(4, undo.split('\n').length)} value={undo} bind:this={undoArea}></textarea>
            <div class="row">
              <button type="button" class="secondary-button" data-redisx-copy-undo onclick={() => void copy(undo, undoArea, (n) => { undoNote = n; })}>{T.copyUndo}</button>
              <span class="note" role="status">{undoNote}</span>
            </div>
          </div>
        </details>
      {/if}
      {@render resultPanel(shown)}

    {:else}
      <div class="row">
        <span class="pill ok">{T.recordingChip}</span>
        {#if section.lastOK}<span class="sum">{T.firstReading(section.lastOK)}</span>{/if}
      </div>
      <p>{T.readsEvery}</p>
      {#if accepted}<p>{T.oldNote}</p>{/if}
      {#if onOpenCharts}
        <h3 class="h">{T.whereHeading}</h3>
        <div class="row">
          <span>{T.chartsRow}</span>
          <button type="button" class="secondary-button" data-redisx-open-charts onclick={onOpenCharts}>{T.openCharts}</button>
        </div>
      {/if}
    {/if}
  {/snippet}

  {#snippet footer()}
    {#if primary.back}<button type="button" class="quiet-button" data-redisx-back disabled={busy !== ''} onclick={() => void go(primary.back)}>{T.back}</button>{/if}
    <button type="button" data-redisx-close class="secondary-button" onclick={() => dialog?.requestLeave()}>{T.close}</button>
    <button type="button" class="primary-button" data-redisx-primary disabled={primary.disabled} onclick={primary.act}>{primary.label}</button>
  {/snippet}
</WizardDialog>

<style>
  .subrow { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2) var(--space-3); }
  .tut { min-height: 40px; }
  .title { margin: 0; font-size: 20px; font-weight: 600; line-height: 1.3; overflow-wrap: anywhere; }
  .title:focus { outline: none; }
  .sub { margin: 0; font-size: 13px; color: var(--text-2); }
  .stepline { margin: 0; font-size: 14px; font-weight: 600; }
  .steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-2); margin: 0; padding: 0; list-style: none; }
  .st { display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: start; gap: 6px; font-size: 12px; color: var(--text-2); }
  .st.cur { color: var(--text); font-weight: 600; }
  .dot { display: grid; place-items: center; width: 20px; height: 20px; border-radius: 50%; font-size: 11px; font-weight: 600; background: var(--surface-2); color: var(--text-2); }
  .st.cur .dot { color: var(--accent-ink); background: var(--accent); }
  .st.done .dot { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); background: color-mix(in srgb, var(--tone-ok) 14%, var(--surface)); }
  .sub2 { display: block; font-weight: 400; }
  .sr-only { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }

  p { margin: 0; overflow-wrap: anywhere; }
  code { font-family: var(--mono, ui-monospace, monospace); font-size: 12px; }
  .form { display: grid; gap: var(--space-5); min-width: 0; }
  .field { display: grid; gap: 6px; min-width: 0; }
  .field label, .script label, .check { font-size: 13px; font-weight: 500; }
  .hint { font-size: 12px; color: var(--text-2); }
  .hint.bad { color: var(--bad); }
  .note { font-size: 13px; color: var(--text-2); }
  .sum, .h { font-size: 14px; font-weight: 600; margin: 0; }
  input[type="text"], input[type="password"], textarea { width: 100%; min-height: 40px; padding: 6px 10px; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-sizing: border-box; }
  textarea { font-family: var(--mono, ui-monospace, monospace); font-size: 12px; min-height: 0; resize: vertical; overflow-wrap: anywhere; }
  .pwrow { display: flex; gap: var(--space-2); }
  .pwrow input { flex: 1 1 auto; min-width: 0; }
  .pwrow button { flex: none; min-width: 64px; min-height: 40px; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
  .result { padding: var(--space-2) var(--space-3); font-size: 14px; font-weight: 600; scroll-margin-bottom: 84px; }
  .result:empty { display: none; }
  .result.boxed { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
  .result.bad { color: var(--bad); border: 1px solid var(--bad); border-radius: var(--radius-sm); background: color-mix(in srgb, var(--bad) 10%, var(--surface)); }
  .result.bad.boxed { outline-color: var(--bad); }
  .result:focus { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
  .check { display: flex; align-items: center; gap: var(--space-2); min-height: 40px; margin-bottom: var(--space-5); }
  .check input { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); }
  .script { display: grid; gap: var(--space-2); min-width: 0; }
  .script[hidden] { display: none; }
  .script textarea { margin-bottom: var(--space-2); }
  .undo > summary { width: fit-content; cursor: pointer; }
  .undo[open] > summary { margin-bottom: var(--space-3); }
  .confirm { display: grid; gap: var(--space-3); }
  .pill { display: inline-block; padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; line-height: 1.5; color: var(--text-2); background: var(--surface-2); }
  .pill.ok { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); background: color-mix(in srgb, var(--tone-ok) 10%, var(--surface)); }
  .pill.warn { color: var(--warn); background: color-mix(in srgb, var(--warn) 10%, var(--surface)); }
  .primary-button { margin-left: auto; }
  /* A primary that cannot be used yet is the faded primary, as in the prototype, not a grey neutral button. */
  .primary-button:disabled { opacity: .55; color: var(--accent-ink); background: var(--accent); border-color: var(--accent); }
  @media (max-width: 640px) {
    .steps { gap: var(--space-1); }
    .st { grid-template-columns: minmax(0, 1fr); justify-items: start; gap: 2px; }
  }
  .secondary-button, .primary-button, .quiet-button { min-height: 40px; }
</style>
