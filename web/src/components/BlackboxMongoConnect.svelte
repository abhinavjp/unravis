<script lang="ts">
  import { onDestroy, tick, untrack } from 'svelte';
  import { BlackboxError, blackboxApi, refusalText, shownTime, type ThisPc } from '../lib/blackbox';
  import { timeZone } from '../lib/timeZone.svelte';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { SOURCES_TEXT } from '../lib/copy/wizardSourcesCopy';
  import { MONGOX_TEXT as T } from '../lib/copy/blackboxMongoConnectCopy';
  import { MONGOC_TEXT } from '../lib/copy/blackboxMongoCopy';
  import { mongoAsksAccept, mongoBodyOk, mongoCredentialBody, mongoSectionOf, type MongoSection } from '../lib/blackboxMongo';
  import { clock, databasesText, mongoScript, mongoStep1Plan, resultText, splitTicks, stepDots, undoPart, type Mode, type MongoFlowSection } from '../lib/blackboxMongoFlow';
  import { READ_ONLY_USER, aclPart, type Skip2 } from '../lib/blackboxRedisFlow';
  import SetupCheck from './blackboxCheck/SetupCheck.svelte';
  import { TOUR_TEXT as TT } from '../lib/copy/blackboxTourCopy';
  import WizardDialog from './blackboxWizard/WizardDialog.svelte';
  import WhyLine from './BlackboxWhyLine.svelte';
  import MongoConnectFields from './wizard/MongoConnectFields.svelte';

  // The "Connect Mongo to the recorder" popup for Mongo on this PC. Every state comes from the recorder's own answer.
  // The server tests the typed login and only then seals it, so a failed test saves nothing. The user name and password live only in
  // this component, are cleared after every call that sends them (even a failed one) and are never kept anywhere else.
  let { thisPc, open, fixEdit = false, onClose, onChecked, onOpenCharts, onTutorial, serverLabel = T.thisPc }: {
    thisPc: ThisPc;
    open: boolean;
    /** Opened by the fix button of a failed Check connection: it lands on the form that types the connection and the login. */
    fixEdit?: boolean;
    onClose: () => void;
    onChecked?: (found: ThisPc) => void;
    onOpenCharts?: () => void;
    onTutorial?: () => void;
    serverLabel?: string;
  } = $props();
  const uid = $props.id();
  const titleId = `${uid}-title`;
  const DEFAULT_ADDRESS = 'localhost:27017';

  // Words this popup needs that the shared copy file does not have yet.
  const X = {
    testList: 'Test and list databases',
    addressLabel: 'Address',
    connectedTo: (host: string): string => 'Connected to: ' + host,
    sameAgain: 'Type the user name and the password you chose in the window. They go to the recorder sealed.'
  };
  const labels = { uri: X.addressLabel, user: T.userLabel, password: T.passwordLabel, auth: SOURCES_TEXT.mongoAuth };

  // The flow helpers know no "denied": it is offered the same way as a refused sign-in.
  const flowOf = (s: MongoSection, databases?: number): MongoFlowSection => ({ kind: s.kind === 'denied' ? 'refused' : s.kind, line: s.line, showScript: s.showScript, script: s.script, lastOK: s.lastOK, databases });

  let dialog = $state<ReturnType<typeof WizardDialog> | null>(null);
  let resultEl = $state<HTMLElement | null>(null);
  let keepEl = $state<HTMLButtonElement | null>(null);
  let scriptArea = $state<HTMLTextAreaElement | null>(null);
  let undoArea = $state<HTMLTextAreaElement | null>(null);

  // What the last test read. A newer answer from the page replaces it.
  let fresh = $state<ThisPc | null>(null);
  // How many databases the last test listed. The count comes from the save answer; the status does not carry it.
  let databases = $state<number | undefined>(undefined);
  $effect(() => { void thisPc; fresh = null; });
  const pc = $derived(fresh ?? thisPc);
  /** A recorded time, in the zone the rest of the page uses (the same words as the status cards). */
  const when = (iso: string): string => shownTime(iso, timeZone.zone);
  const section = $derived(mongoSectionOf(pc, when));
  const flow = $derived(flowOf(section, databases));

  // The shared startMode is typed for Redis kinds, so it does not take "wide".
  const modeFor = (s: MongoSection): Mode => (s.kind === 'recording' ? 'manage' : 'flow');
  let mode = $state<Mode>(untrack(() => modeFor(mongoSectionOf(thisPc, when))));
  let step = $state(1);
  let skip2 = $state<Skip2>('none');
  let busy = $state<'' | 'save' | 'check'>('');
  let everChecked = $state(false);
  let accepted = $state(false);
  // The server said the account can write: the tick is offered even though the last read did not say so.
  let wideAsked = $state(false);
  let address = $state(DEFAULT_ADDRESS);
  let authDb = $state('');
  let user = $state('');
  let password = $state('');
  let scriptShown = $state(false);
  let result = $state('');
  let bad = $state(false);
  let confirming = $state(false);
  let replacing = $state(false);
  let copyNote = $state('');
  let undoNote = $state('');
  // A late answer from a call started before the popup closed or the step changed must not change the screen.
  let token = 0;

  const showTick = $derived(section.kind === 'wide' || wideAsked);
  const plan = $derived(mongoStep1Plan(flow, accepted, busy !== '', everChecked));
  const acl = $derived(aclPart(mongoScript(section.script)));
  const undo = $derived(undoPart(section.script));
  const dots = $derived(stepDots(step, skip2));
  const shown = $derived(busy !== '' ? '' : result !== '' ? result : everChecked || mode === 'manage' ? '' : section.kind === 'wide' ? T.wide : section.line);

  function begin() {
    token++;
    mode = fixEdit ? 'flow' : modeFor(mongoSectionOf(thisPc, when));
    step = 1; skip2 = 'none'; busy = ''; databases = undefined; everChecked = false; accepted = false; wideAsked = false;
    wipe(); result = ''; bad = false; confirming = false; replacing = false; scriptShown = false; copyNote = ''; undoNote = '';
  }
  // Clears every typed value, the fields included.
  function wipe() { address = DEFAULT_ADDRESS; authDb = ''; user = ''; password = ''; }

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

  // The sealed login call: the typed values are cleared whether it worked or not.
  async function sendLogin() {
    try { await blackboxApi.mongoCredential(mongoCredentialBody(address, user, password, authDb, showTick && accepted)).then((a) => { databases = a.databases; }); }
    finally { user = ''; password = ''; }
  }

  // Sends the typed login, then reads again. Gives the new answer, or null when nothing should change on screen.
  async function sendAndRead(): Promise<ThisPc | null> {
    if (busy) return null;
    if (showTick && !accepted) { fail(T.acceptSend); return null; }
    if (address.includes('@') || address.includes('://')) { password = ''; fail(T.addressHasLogin); return null; }
    if (!mongoBodyOk(address, user, password)) { password = ''; fail(T.badInput); return null; }
    const t = ++token;
    result = ''; bad = false;
    try {
      busy = 'save';
      try { await sendLogin(); } catch (e) {
        if (t === token) { if (e instanceof BlackboxError && mongoAsksAccept(e.refusal.reason)) wideAsked = true; fail(errorText(e, T.saveFailed)); }
        return null;
      }
      if (t !== token) return null;
      busy = 'check';
      const found = await blackboxApi.mongoCheck();
      if (t !== token) return null;
      take(found);
      return found;
    } catch (e) { if (t === token) fail(errorText(e, T.checkFailed)); return null; }
    finally { if (t === token) busy = ''; }
  }

  function sayTest(found: ThisPc): string {
    const sec = mongoSectionOf(found, when);
    if (sec.kind !== 'recording') return resultText(flowOf(sec), new Date());
    const count = databasesText(databases);
    const line = X.connectedTo(address.trim()) + (count === '' ? '' : ' ' + count) + '.' + (sec.lastOK ? T.lastRead(sec.lastOK) : '');
    return T.testedAt(line, clock(new Date()));
  }

  async function testLogin() {
    const found = await sendAndRead();
    if (!found) return;
    const sec = mongoSectionOf(found, when);
    result = sayTest(found);
    bad = sec.kind !== 'recording';
    if (mode === 'manage' && sec.kind !== 'recording') mode = 'flow';
    void focusResult();
  }

  async function testScript() {
    const found = await sendAndRead();
    if (!found) return;
    const sec = mongoSectionOf(found, when);
    if (sec.kind === 'recording') { skip2 = 'none'; await go(4); return; }
    fail(sec.kind === 'refused' ? sayTest(found) + ' ' + T.stillRefused : sayTest(found));
  }

  // Manage mode: "Check again" only reads. Removing the saved sign-in is asked first, in place.
  async function checkAgain() {
    if (busy) return;
    const t = ++token;
    busy = 'check'; result = ''; bad = false;
    try {
      const found = await blackboxApi.mongoCheck();
      if (t !== token) return;
      take(found);
      const sec = mongoSectionOf(found, when);
      result = sayTest(found);
      bad = sec.kind !== 'recording';
      if (sec.kind !== 'recording') mode = 'flow';
      void focusResult();
    } catch (e) { if (t === token) fail(errorText(e, T.checkFailed)); }
    finally { if (t === token) busy = ''; }
  }

  async function removeSaved() {
    if (busy) return;
    const t = ++token;
    busy = 'save'; result = ''; bad = false;
    try {
      await blackboxApi.mongoClearCredential();
    } catch (e) { if (t === token) { fail(errorText(e, T.checkFailed)); busy = ''; } return; }
    if (t !== token) return;
    confirming = false;
    try {
      busy = 'check';
      const found = await blackboxApi.mongoCheck();
      if (t !== token) return;
      take(found);
      result = T.removed;
      void focusResult();
    } catch (e) { if (t === token) fail(T.removedNoCheck); }
    finally { if (t === token) busy = ''; }
  }

  async function askRemove() { confirming = true; await tick(); keepEl?.focus({ preventScroll: true }); }
  function replaceLogin() { mode = 'flow'; replacing = true; confirming = false; everChecked = false; result = ''; void go(1); }
  async function toStepTwo() { user = READ_ONLY_USER; password = ''; await go(2); }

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
      if (plan.goes === 'step2') void toStepTwo();
      else if (plan.goes === 'step4') { skip2 = 'already'; void go(4); }
      else if (plan.goes === 'recheck') void testLogin();
    };
    return { back: 0, label: plan.label, disabled: plan.disabled, act };
  });
  const testWord = $derived(busy !== '' ? T.checking : X.testList);
</script>

{#snippet ticks(text: string)}{#each splitTicks(text) as part}{#if part.code}<code>{part.text}</code>{:else}{part.text}{/if}{/each}{/snippet}

<!-- The one place the sign-in fields are made. The password box refuses autofill and is never echoed anywhere. -->
{#snippet loginFields()}
  <div class="form">
    <MongoConnectFields {uid} hint={MONGOC_TEXT.addressHint} placeholder={MONGOC_TEXT.addressPlaceholder} bind:uri={address} bind:username={user} bind:password bind:authSource={authDb} {labels} passwordPlaceholder={T.passwordPlaceholder} userPlaceholder={T.userPlaceholder} />
  </div>
{/snippet}

{#snippet wideTick()}
  {#if showTick && busy === ''}
    <label class="check"><input type="checkbox" bind:checked={accepted} /><span>{T.accept}</span></label>
  {/if}
{/snippet}

{#snippet resultPanel(text: string, boxed: boolean = false)}
  <p class="result" class:bad class:boxed id="{uid}-result" role="status" tabindex="-1" bind:this={resultEl}>{text}</p>
{/snippet}

<WizardDialog
  bind:this={dialog}
  {open}
  {titleId}
  fixEditor="mongo"
  busy={busy !== ''}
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
      {#if onTutorial}<button type="button" class="secondary-button tut" title={TT.startHint} disabled={busy !== ''} data-tour="tutorial-connect" data-mongox-tour onclick={onTutorial}>{TT.start}</button>{/if}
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
            <button type="button" class="secondary-button" data-mongox-keep bind:this={keepEl} onclick={() => { confirming = false; }}>{T.keep}</button>
            <button type="button" class="secondary-button" data-mongox-remove disabled={busy !== ''} onclick={() => void removeSaved()}>{T.remove}</button>
          </div>
        </div>
      {:else}
        <div class="row">
          <button type="button" class="secondary-button" data-mongox-replace disabled={busy !== ''} onclick={replaceLogin}>{T.replace}</button>
          <button type="button" class="secondary-button" data-mongox-check-again disabled={busy !== ''} onclick={() => void checkAgain()}>{busy ? T.checking : T.checkAgain}</button>
          {#if section.hasCredential}<button type="button" class="secondary-button" data-mongox-remove-ask onclick={() => void askRemove()}>{T.remove}</button>{/if}
        </div>
      {/if}
      {@render resultPanel(shown)}
      <SetupCheck kind="mongo" scope="popup" thisPc server={serverLabel} />

    {:else if step === 1}
      {#if replacing}<p class="note">{T.replacingNote}</p>{/if}
      <p class="note">{T.note}</p>
      <p>{T.introLocal}</p>
      {@render loginFields()}
      <div class="row">
        <button type="button" class="secondary-button" data-mongox-test disabled={busy !== ''} onclick={() => void testLogin()}>{testWord}</button>
      </div>
      {#if plan.note && !(plan.note === T.nextLocked && (result !== '' || wideAsked))}<p class="note">{plan.note}</p>{/if}
      {@render resultPanel(shown, result === '' && section.kind === 'wide')}
      {@render wideTick()}
      <SetupCheck kind="mongo" scope="popup" thisPc server={serverLabel} />

    {:else if step === 2}
      <p>{@render ticks(T.leadLocal + T.tool)}</p>
      <p class="note">{T.scriptNote}</p>
      <p class="note">{T.passwordPromptHint}</p>
      <div class="row">
        <button type="button" class="secondary-button" data-mongox-script-toggle aria-expanded={scriptShown} aria-controls="{uid}-script" onclick={() => { scriptShown = !scriptShown; }}>{scriptShown ? T.hideScript : T.showScript}</button>
      </div>
      <div class="script" id="{uid}-script" hidden={!scriptShown}>
        <label for="{uid}-script-text">{T.scriptLabel}</label>
        <textarea id="{uid}-script-text" readonly spellcheck={false} rows={Math.max(3, Math.min(10, acl.split('\n').length + 1))} value={acl} bind:this={scriptArea}></textarea>
        <div class="row">
          <button type="button" class="secondary-button" data-mongox-copy-script onclick={() => void copy(acl, scriptArea, (n) => { copyNote = n; })}>{T.copyScript}</button>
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
              <button type="button" class="secondary-button" data-mongox-copy-undo onclick={() => void copy(undo, undoArea, (n) => { undoNote = n; })}>{T.copyUndo}</button>
              <span class="note" role="status">{undoNote}</span>
            </div>
          </div>
        </details>
      {/if}
      <p class="note">{X.sameAgain}</p>
      {@render loginFields()}
      {@render resultPanel(shown)}
      {@render wideTick()}

    {:else}
      <div class="row">
        <span class="pill ok">{T.recordingChip}</span>
        {#if section.lastOK}<span class="sum">{T.firstReading(section.lastOK)}</span>{/if}
      </div>
      <p>{T.readsEvery}</p>
      {#if showTick && accepted}<p>{T.wide}</p>{/if}
      {#if onOpenCharts}
        <h3 class="h">{T.whereHeading}</h3>
        <div class="row">
          <span>{T.chartsRow}</span>
          <button type="button" class="secondary-button" data-mongox-open-charts onclick={onOpenCharts}>{T.openCharts}</button>
        </div>
      {/if}
    {/if}
  {/snippet}

  {#snippet footer()}
    {#if primary.back}<button type="button" class="quiet-button" data-mongox-back disabled={busy !== ''} onclick={() => void go(primary.back)}>{T.back}</button>{/if}
    <button type="button" class="secondary-button" data-mongox-close onclick={() => dialog?.requestLeave()}>{T.close}</button>
    <button type="button" class="primary-button" data-mongox-primary disabled={primary.disabled} onclick={primary.act}>{primary.label}</button>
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
  .script label, .check { font-size: 13px; font-weight: 500; }
  .note { font-size: 13px; color: var(--text-2); }
  .sum, .h { font-size: 14px; font-weight: 600; margin: 0; }
  textarea { width: 100%; padding: 6px 10px; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-sizing: border-box; font-family: var(--mono, ui-monospace, monospace); font-size: 12px; resize: vertical; overflow-wrap: anywhere; }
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
