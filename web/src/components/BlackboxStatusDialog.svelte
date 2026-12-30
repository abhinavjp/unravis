<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import type { BlackboxItem, HelpScripts, ThisPc, Tone } from '../lib/blackbox';
  import { chartsCaption, needsYou, type AreaCard, type Headline } from '../lib/blackboxAreas';
  import { adminButton, button, dbMode, doctorScreen, detailButtons, detailSay, isDatabase, recorderMode, screenFor, type Button, type Next, type Screen, type SessionState } from '../lib/blackboxDetail';
  import { ThisPcAsker, namesWith, type ThisPcAnswers } from '../lib/blackboxThisPc';
  import { blackboxApi } from '../lib/blackbox';
  import { editConnection, sqlOpenDraft, type ConnectionDraft, type PartialConnection } from '../lib/blackboxStatusConnection';
  import { noteTitle } from '../lib/blackboxStatusActions';
  import { guideButtons, guideId, guideKind, guideWords } from '../lib/blackboxStatusGuide';
  import { statusRun } from '../lib/blackboxStatusRun.svelte';
  import { timeZone } from '../lib/timeZone.svelte';
  import { BBA_TEXT as A } from '../lib/copy/blackboxAreasCopy';
  import { BB_TEXT } from '../lib/copy/blackboxCopy';
  import { DETAIL as T } from '../lib/copy/blackboxDetailCopy';
  import { FORM } from '../lib/copy/blackboxConnectionCopy';
  import { sqlSignInView, sqlWho } from '../lib/blackboxSql';
  import { BBW_TEXT } from '../lib/copy/blackboxWholeCopy';
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { DOC } from '../lib/copy/blackboxDoctorCopy';
  import Doctor from './BlackboxDoctor.svelte';
  import Chip from './BlackboxStatusChip.svelte';
  import Overview from './BlackboxStatusOverview.svelte';
  import Tabs from './BlackboxStatusTabs.svelte';
  import Detail from './BlackboxStatusDetail.svelte';
  import Lead from './BlackboxStatusLead.svelte';
  import Guide from './BlackboxStatusGuide.svelte';
  import SqlSetup from './BlackboxStatusSqlSetup.svelte';
  import DbChange from './BlackboxStatusDbChange.svelte';
  import SaveRow from './BlackboxStatusSaveRow.svelte';
  import TimeZone from './BlackboxStatusTimeZone.svelte';
  import StatusResult from './BlackboxStatusResult.svelte';
  import RestartStrip from './BlackboxRestartStrip.svelte';
  import { restartOf, restartHeadline, restartReason } from '../lib/blackboxRestart';
  import Warning from './BlackboxStatusWarning.svelte';
  import { countdown } from '../lib/blackboxApproval';
  import { APPROVAL } from '../lib/copy/blackboxApprovalCopy';
  import type { DisksView, LeavePicker } from '../lib/blackboxDisks';
  let { item, cards, headline, initial, savedRedis = '', restartNote = '', pc, helpScripts, zone, when, onClose, onCharts, onCoverage, onDetails, onRefresh, onItem, onPc, session, disks = null, onDisks = async () => {} }: {
    item: BlackboxItem; cards: AreaCard[]; headline: Headline; initial?: Screen; savedRedis?: string; pc: ThisPc;
    /** "Restarted. Recording again." once the recorder answers again after a restart (BL-1049). */
    restartNote?: string;
    helpScripts?: HelpScripts; zone: string; when: (iso?: string) => string;
    onClose: () => void; onCharts: () => void; onCoverage?: () => void; onDetails?: () => void; onRefresh: () => Promise<void>; onItem: (next: BlackboxItem) => void; onPc: (next: ThisPc) => void;
    session: SessionState;
    /** Which drives are watched (this PC only), read by the panel and polled while the status is open. */
    disks?: DisksView | null; onDisks?: () => Promise<void>;
  } = $props();
  const initialNav = (): Screen[] => initial ? initial.view === 'detail' || initial.view === 'doctor' ? [initial] : [screenFor(initial.id), initial] : [];
  let nav = $state(untrack(initialNav));
  let dialog: HTMLDialogElement;
  let body: HTMLElement;
  let pressedBackdrop = false;
  let dirty = $state(false);
  let moreOpen = $state(false);
  let picker = $state<LeavePicker>();
  let next = $state<Next>();
  let confirmation = $state('');
  let pending = $state<{ proceed: () => void; from: HTMLElement | null; key?: string }>();
  let left = false;
  let previousInitial = untrack(() => initial?.id);
  $effect(() => {
    const target = initial?.id;
    if (target === previousInitial) return;
    previousInitial = target;
    nav = initialNav();
    resetScroll();
    focus(target ? '#dt' : '#hl');
  });
  // HOTFIX-TRUST (BL-1208): the server says whether a typed SQL server is this PC (its own addresses, aliases and name); the one list of names below is what the whole form reads.
  let answers = $state<ThisPcAnswers>({});
  const asker = new ThisPcAsker((server) => blackboxApi.sqlThisPc(server).then((a) => a.thisPc === true), (key, answer) => { answers = { ...answers, [key]: answer }; });
  const names = $derived(namesWith(pc.ownNames ?? [], answers));
  const namesNow = () => namesWith(pc.ownNames ?? [], answers);
  const pcWithNames = (): ThisPc => (names.length === (pc.ownNames ?? []).length ? pc : { ...pc, ownNames: [...names] });
  const runner = untrack(() => statusRun({
    item: () => item, pc: pcWithNames, settleThisPc: (server) => asker.needs(server, pc.ownNames ?? []) ? asker.settle(server, pc.ownNames ?? []) : undefined, cards: () => cards, scripts: () => helpScripts,
    when: () => when(new Date().toISOString()), refresh: () => onRefresh(), updateItem: (x) => onItem(x), updatePc: (x) => onPc(x),
    focus, onNext: showNext, onZone: () => back(), server: () => !item.thisPc
  }, session));
  const status = runner.state;
  const screen = $derived(nav.at(-1));
  const doctorOpen = $derived(screen?.view === 'doctor');
  /** Check this PC is offered for this PC only: the recorder it asks is the one on this computer. */
  const canDoctor = $derived(item.thisPc && pc.installed !== false);
  const trouble = $derived(cards.some(needsYou));
  const card = $derived(cards.find((c) => c.id === screen?.id));
  const mode = $derived(card ? dbMode(card, session) : 'unknown');
  const rec = $derived(recorderMode(item, pc, session));
  /** The disk pause says why the recorder stopped (the prototype has no Find out why then), so the doctor is for the stops that do not say. */
  const reasonKnown = $derived(rec === 'disk');
  /** The check was opened from the overview (Find out why) while SQL Server is what needs the person: Done continues with SQL Server, not back to the overview. */
  let sqlAtEntry = $state(false); // read when the check opens: a fix can clear the SQL trouble while the check is still on screen
  const fromOverviewSql = $derived(screen?.key === 'doctor-why' && sqlAtEntry);
  function toSql() {
    runner.clear({ password: true });
    if (doctor.state.count > 1) void onRefresh();
    nav = [...nav.slice(0, -1), screenFor('sql')];
    resetScroll();
    focus('#dt');
  }
  const db = $derived(isDatabase(screen?.id) ? screen.id : undefined);
  const resultInForm = $derived(screen?.view === 'sql-setup' || screen?.view === 'db-change');
  // A recorder that reads Redis on another server keeps its address sealed with the password, so the sign-in form alone cannot change it: the whole form opens.
  const partial = $derived<PartialConnection>(screen?.view === 'db-change' && screen.key !== 'whole' && (mode === 'signin' || mode === 'address') && !(db === 'redis' && mode === 'signin' && pc.redisRemoteAddress) ? mode : 'full');
  const guided = $derived(item.thisPc && card ? guideId(card, mode, rec, pc) : undefined);
  const showGuide = $derived(guided && (guided === 'sql' ? screen?.view === 'sql-grant' : screen?.view === 'detail') ? guided : undefined);
  const kind = $derived(showGuide && card ? guideKind(showGuide, card) : undefined);
  const guide = $derived(showGuide ? runner.guide(showGuide) : undefined);
  const words = $derived(showGuide && kind && guide ? guideWords(showGuide, kind, guide, pc, helpScripts, db ? runner.drafts[db].user : '', sqlWho(sqlSignInView(pc, item.thisPc, session)) ?? FORM.recorderLogin, sqlSignInView(pc, item.thisPc, session).grantLogin) : undefined);
  const guideActions = $derived(showGuide && kind && guide && words ? guideButtons(showGuide, kind, guide, words.script) : []);
  const draft = $derived(db ? runner.drafts[db] : undefined);
  let typedServer = false;
  // The typed SQL server is asked about after a pause in typing; leaving the form (or typing on) cancels the waiting ask.
  $effect(() => {
    if (db === 'sql' && draft) {
      const typed = typedServer;
      typedServer = false;
      asker.type(draft.server, pc.ownNames ?? [], typed);
    }
    return () => asker.cancel();
  });
  // The SQL form starts on the server the card uses (prototype `sqlOpen`: `r ? r.srv || '' : g ? 'sql01' : ''`): the No access card (".": This PC fallback) and a recording card's "Change connection" (known server only).
  let filledFor: Screen | undefined;
  $effect(() => {
    const s = screen;
    if (s?.view !== 'sql-setup' || filledFor === s) return;
    filledFor = s;
    untrack(() => {
      if (mode === 'setup' || runner.mutation) return;
      const next = sqlOpenDraft(runner.drafts.sql, pc, item.thisPc, mode === 'grant');
      if (next !== runner.drafts.sql) runner.drafts.sql = next;
    });
  });
  const refused = $derived(mode === 'signin' && card?.access !== 'denied');
  const waiting = $derived(status.waiting);
  // BL-1049: the restart of the recorder on this PC. Neutral while it lasts, red only after the grace the server reports.
  const restart = $derived(restartOf(item));
  let again = $state(false);
  $effect(() => { if (restart?.kind !== 'late') again = false; });
  const shownHeadline = $derived(restart ? restartHeadline(restart, again) : headline);
  const why = $derived(restartReason(restart));
  async function checkAgain() {
    await onRefresh();
    again = restartOf(item)?.kind === 'late';
  }
  // The buttons that restart or stop the recorder, or save a change that restarts it.
  const restarts = new Set(['start-rec', 'stop', 'stop-yes', 'save', 'ask-save']);
  const recorded = $derived(db && status.done?.kind === db ? status.done : undefined);
  /** Prototype `rf`: the Test only / Start recording result of a form sits under its buttons in the pop-up foot (not while the "recording started" screen shows it in the body). */
  const inFoot = $derived(screen?.view === 'db-change' && !recorded);
  const stopping = $derived(!!restart && item.restarting?.reason === 'stop');
  $effect(() => {
    if ((screen?.view === 'sql-setup' || inFoot) && status.message) {
      dialog?.querySelector('#res')?.scrollIntoView({ block: 'nearest' });
    }
  });
  /** The chip of the connection screen: Needs you while Windows is asked, Recording once it started. */
  const chip = $derived<{ tone: Tone; word: string } | undefined>(waiting ? { tone: 'idle', word: APPROVAL.chipWaiting } : recorded ? { tone: 'good', word: APPROVAL.chipDone } : undefined);
  function focus(selector: string) {
    void tick().then(() => { if (!left) dialog?.querySelector<HTMLElement>(selector)?.focus({ preventScroll: true }); });
  }
  function resetScroll() { if (body) body.scrollTop = 0; }
  onMount(() => {
    const opener = document.activeElement;
    dialog.showModal();
    focus(screen ? '#dt' : '#hl');
    return () => {
      left = true;
      runner.clear({ password: true });
      dialog.close();
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
    };
  });
  function maybeLeave(proceed: () => void) {
    if (runner.mutation) return;
    if (!dirty) { proceed(); return; }
    const from = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    pending = { proceed, from, key: from?.dataset.key };
    status.message = undefined;
    focus('[data-key="ask-save"]');
  }
  async function answerAsk(choice: 'save' | 'discard' | 'keep') {
    const request = pending;
    if (!request) return;
    pending = undefined;
    if (choice === 'keep') {
      await tick();
      if (request.from?.isConnected) request.from.focus();
      else if (request.key) focus('[data-key="' + request.key + '"]');
      return;
    }
    if (choice === 'save' && !(await picker?.save())) return;
    if (choice === 'discard') picker?.discard();
    request.proceed();
  }
  function navigate(to: Screen) {
    maybeLeave(() => {
      runner.clear();
      next = undefined;
      confirmation = '';
      if (to.view === 'tz') status.zone = timeZone.choice;
      nav = [...nav, to];
      resetScroll();
      focus(to.view === 'sql-grant' ? '#g-h' : '#dt');
    });
  }
  function back() {
    const from = screen;
    if (!from) return;
    if (from.view === 'sql-grant' && runner.guide('sql').step === 2) {
      runner.clear();
      runner.editGuide('sql', { step: 1, still: '' });
      focus('#g-h');
      return;
    }
    runner.clear({ password: true });
    // The check may have started the recorder or changed a setting: read the cards again, so the screen behind it is not out of date.
    if (from.view === 'doctor' && doctor.state.count > 1) void onRefresh();
    const key = from.view === 'detail' ? 'card:' + from.id : from.key;
    nav = nav.slice(0, -1);
    next = undefined;
    resetScroll();
    const target = nav.length ? '#dt' : '#hl';
    void tick().then(() => {
      if (!left) (dialog.querySelector<HTMLElement>(`[data-key="${key}"]`) ?? dialog.querySelector<HTMLElement>(target))?.focus({ preventScroll: true });
    });
  }
  function showNext(value: Next) {
    runner.clear({ password: true });
    nav = [screenFor(value.id)];
    next = value;
    resetScroll();
    focus(value.state === 'ok' ? '[data-key="done"]' : '#dt');
  }
  function done() {
    const text = next?.confirmation;
    maybeLeave(() => { back(); confirmation = text ?? ''; });
  }
  /** Close note: the note and the copied line go, and the focus returns to the button that copied it, else the first button that can copy a note, the primary button or Close. */
  function closeNote() {
    const from = runner.closeNote();
    void tick().then(() => {
      if (left) return;
      const queries = [from && `[data-key="${from}"]`, '[data-act="admin"]', '[data-act="g-note"]', '[data-primary]', '[data-act="close"]'].filter(Boolean) as string[];
      const target = queries.map((q) => dialog.querySelector<HTMLElement>(q)).find((el) => el && el.getClientRects().length && !(el as HTMLButtonElement).disabled);
      target?.focus({ preventScroll: true });
    });
  }
  /** "Copy a Redis security note" under the Redis server field. */
  function copyRedisNote() { void runner.perform(button('redis-far', FORM.farNote), screen); }
  function cancel(event: Event) {
    event.preventDefault();
    event.stopPropagation();
    const openHelp = dialog.querySelector<HTMLElement>('[aria-expanded="true"][data-act="help"], [aria-expanded="true"][data-act="doctor-help"]');
    if (doctorOpen && doctor.state.fixing) doctor.cancelWait();
    else if (status.waiting) runner.cancelWaiting();
    else if (openHelp) { openHelp.click(); openHelp.focus(); }
    else if (pending) void answerAsk('keep');
    else if (status.warning && !status.busy) void answerWarning('warn-cancel');
    else if (status.stop) void runner.perform(button('stop-no', BB_TEXT.stopKeep), screen);
    else if (status.note) closeNote();
    else if (screen) maybeLeave(back);
    else maybeLeave(onClose);
  }
  function onKey(event: KeyboardEvent) {
    if (event.key === 'Escape') { cancel(event); return; }
    if (event.key === 'Enter' && event.target instanceof HTMLInputElement && ['text', 'password'].includes(event.target.type)) {
      const target = event.target.closest('.cap') ? dialog.querySelector('[data-act="cap-save"]') : dialog.querySelector('[data-primary]');
      if (target instanceof HTMLButtonElement) { event.preventDefault(); target.click(); }
    }
    if (event.key !== 'Tab') return;
    event.stopPropagation();
    const controls = [...dialog.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [tabindex="0"]')].filter((control) => control.getClientRects().length);
    const first = controls[0], last = controls.at(-1);
    if (event.shiftKey ? document.activeElement === first : document.activeElement === last) {
      event.preventDefault();
      (event.shiftKey ? last : first)?.focus();
    }
  }
  function pick(value: ConnectionDraft) {
    if (db && !runner.mutation) { runner.drafts[db] = value; runner.edited(); }
  }
  function edit<K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) {
    if (key === 'server') typedServer = true;
    if (db && draft) pick(editConnection(db, draft, key, value, names));
  }
  /** BBC-03: "Save this connection" sits above the foot buttons of the SQL form and of the whole Redis and MongoDB forms, not in the narrow sign-in or address forms. */
  const keepRow = $derived(resultInForm && !recorded && !!db && !!draft && (screen?.view === 'sql-setup' || partial === 'full'));
  /** "Test again" under the SQL script: the same as Test only. */
  function testAgain() {
    if (db === 'sql' && card) void runner.submit('sql', mode, partial, false, card.title, refused);
  }
  /** "Change the sign-in" from the check: the approved check prototype (D5) opens the form on Windows Authentication, the recorder's own login. A form the person already filled in is left alone. */
  function changeSignIn() {
    const sql = runner.drafts.sql;
    if (!runner.mutation && !sql.pick && !sql.server.trim() && !sql.user.trim() && !sql.password && !sql.savedPassword && sql.auth !== 'windows') { runner.drafts.sql = { ...sql, auth: 'windows' }; runner.edited(); }
    navigate(screenFor('sql', 'sub:db-change', 'sql-setup'));
  }
  function expandWhole() {
    if (!screen || runner.mutation) return;
    runner.edited();
    screen.key = 'whole';
    focus('#dt');
  }
  function openStatus() {
    if (!db) return;
    runner.clear({ password: true });
    nav = [screenFor(db)];
    resetScroll();
    focus('#dt');
  }
  /** The other-server box. Choose Encryption and Cancel only close it; the other button sends the same request again with its token. */
  async function answerWarning(key: 'warn-go' | 'warn-choose' | 'warn-cancel') {
    const warning = status.warning;
    if (!warning || !db || !card) return;
    if (key === 'warn-go') { void runner.submit(db, mode, partial, warning.mode === 'save', card.title, refused, true); return; }
    runner.closeWarning();
    if (key === 'warn-cancel') { focus('[data-key="save"]'); return; }
    await tick();
    const group = dialog.querySelector<HTMLElement>('fieldset.enc');
    dialog.querySelector<HTMLElement>('input[name="m-tls"]:checked')?.focus({ preventScroll: true });
    group?.scrollIntoView({ block: 'center' });
    group?.classList.add('flash');
    setTimeout(() => group?.classList.remove('flash'), 2000);
  }
  function act(b: Button) {
    if (b.key === 'approve-cancel') { runner.cancelWaiting(); return; }
    if (b.key === 'open-status') { openStatus(); return; }
    if (b.key === 'done-close') { maybeLeave(onClose); return; }
    if (b.screen) { navigate(b.screen); return; }
    if (b.key === 'done') { done(); return; }
    if (db && (b.key === 'save' || b.key === 'test')) { void runner.submit(db, mode, partial, b.key === 'save', card?.title ?? db, refused); return; }
    if (db && (b.key === 'check' || b.key === 'g-check' && showGuide && kind)) {
      void runner.check(db, mode, b.key === 'g-check' && showGuide && kind ? { id: showGuide, kind } : undefined); return;
    }
    void runner.perform(b, screen, showGuide, kind);
  }
  const gated = (b: Button): boolean => !!why && restarts.has(b.key);
  const footer = $derived(doctorOpen ? []
    : !card || !screen ? !item.thisPc && cards.some(needsYou) ? [adminButton] : canDoctor && !trouble ? [button('doctor-foot', DOC.checkPc, 'quiet', doctorScreen('doctor-foot'))] : []
    : recorded ? [button('open-status', APPROVAL.backToStatus, 'primary'), button('done-close', APPROVAL.close)]
    : resultInForm ? [...(status.warning?.mode === 'test' ? [] : [button('test', FORM.test)]), ...(db === 'redis' && status.redisRefusals >= 2 ? [adminButton] : []), button('save', status.failure && !status.failure.blocked ? APPROVAL.tryAgain : status.anyway ? FORM.anyway : mode === 'setup' ? A.start : FORM.save, status.warning ? undefined : 'primary')]
    : screen.view === 'tz' ? [button('tz-save', T.save, 'primary')]
    : screen.view === 'sql-grant' ? guideActions
    : detailButtons(card, item, pc, mode, rec, !!showGuide, next));
</script>
{#snippet control(b: Button)}
  {@const hint = b.key === 'snap' ? 'snap-hint' : b.key === 'save' ? 'save-hint' : undefined}
  {#snippet press()}
    <button type="button" class="btn {b.style ?? ''}" data-act={b.screen ? 'goto' : b.key === 'start-rec' ? 'rec-start' : b.key}
      data-tour={initial?.id === screen?.id && (b.key === 'g-check' || b.key === 'sub:db-change') ? 'connect-access' : undefined} data-to={b.screen?.view} data-id={b.screen?.id ?? screen?.id} data-key={b.key} data-primary={b.style === 'primary' ? '' : undefined}
      aria-describedby={hint ?? (gated(b) ? 'rst-why-f' : undefined)} disabled={!!status.busy && b.key !== 'approve-cancel' && (!b.screen || runner.mutation) || b.key === 'save' && !!status.failure?.blocked || gated(b)} onclick={() => act(b)}>
      {status.busy === b.key && !waiting && ['check', 'g-check', 'save', 'test'].includes(b.key) ? T.checking : b.label}
    </button>
  {/snippet}
  {#if hint}<span class="bcap">{@render press()}<span class="foot-hint" id={hint} hidden={b.key === 'save' && !status.anyway}>{b.key === 'save' ? FORM.anywayHint : T.snapshotHint}</span></span>
  {:else}{@render press()}{/if}
  {#if status.copied === b.key}<span class="copied" aria-hidden="true">{A.copied}</span>{/if}
{/snippet}
{#snippet formResults()}
  <div id="warn" aria-live="polite">{#if status.warning}<Warning warning={status.warning} busy={!!status.busy} onAnswer={(k) => void answerWarning(k)} />{/if}</div>
  <div id="res" role="status" aria-live="polite" tabindex="-1">
    {#if status.message}<StatusResult result={status.message} {control} counter={waiting ? APPROVAL.counter(countdown(waiting.left)) : ''} />{/if}
  </div>
{/snippet}
{#snippet formWarn()}
  <div id="warn" aria-live="polite">{#if status.warning}<Warning warning={status.warning} busy={!!status.busy} onAnswer={(k) => void answerWarning(k)} />{/if}</div>
{/snippet}
{#snippet footResult()}
  <div id="res" role="status" aria-live="polite" tabindex="-1">
    {#if status.message && !(stopping && status.message.lead === T.stopped)}<StatusResult result={status.message} {control} counter={waiting ? APPROVAL.counter(countdown(waiting.left)) : ''} />{/if}
  </div>
{/snippet}
{#snippet restartStrip()}
  {#if restart}<RestartStrip view={restart} {again} onCheckAgain={() => void checkAgain()} />{/if}
{/snippet}
{#snippet guideContent()}
  {#if showGuide && kind && guide && words}
    {#key showGuide + ':' + kind + ':' + guide.step}
      <Guide id={showGuide} {kind} progress={guide} {words} user={draft?.user ?? ''} password={draft?.password ?? ''} problem={status.problem}
        onUser={(v) => edit('user', v)} onPassword={(v) => edit('password', v)}
        onVersion={(version) => { runner.edited(); runner.editGuide('sql', { version, copied: undefined }); status.copied = ''; }}
        buttons={guideActions} {control} />
    {/key}
  {/if}
{/snippet}
{#snippet closeX()}
  <!-- The approved Check this PC prototype reads the heading first and the close button after it; CSS order keeps the button at the right edge either way. -->
  <button type="button" class="x" data-act="close" aria-label={BB_TEXT.popClose} onclick={() => maybeLeave(onClose)}>&times;</button>
{/snippet}
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog class="pop bb-status-pop" id="pop" bind:this={dialog} aria-labelledby="pt" oncancel={cancel} onkeydown={onKey}
  onpointerdown={(e) => { pressedBackdrop = e.target === dialog; }}
  onpointerup={(e) => { if (pressedBackdrop && e.target === dialog) maybeLeave(onClose); pressedBackdrop = false; }}>
  <div class="pop-head">
    {#if !doctorOpen}{@render closeX()}{/if}
    <h2 id="pt">{item.name} <span class="pill">{item.thisPc ? A.thisPc : A.another}</span>{#if !item.thisPc}<Chip word={A.viewOnly} hint={A.viewOnlyHint} />{/if}</h2>
    {#if doctorOpen}{@render closeX()}{/if}
  </div>
  <div class="pop-body" bind:this={body}>
    {#if screen && doctorOpen}
      <Doctor host={item.name} {when} grantScript={pc.sqlGrantScript || helpScripts?.sql || ''} from={screen.id === 'sql' || fromOverviewSql ? 'sql' : 'status'}
        onDone={() => maybeLeave(back)} onContinue={() => maybeLeave(fromOverviewSql ? toSql : back)} onRecorder={() => navigate(screenFor('recorder'))}
        onSignIn={changeSignIn} onGuide={() => navigate(screenFor('sql', 'sub:sql-grant', 'sql-grant'))} onArea={(id) => navigate(screenFor(id))} />
    {:else if screen && card}
      {#key screen.id + ':' + screen.view}
        {#if screen.view === 'detail'}
          <Detail {card} {item} {pc} {mode} {rec} {zone} {when} {session} onDoctor={canDoctor ? () => navigate(doctorScreen('doctor-' + card.id, card.id)) : undefined} checked={status.checked[card.id]} {next} guide={showGuide ? guideContent : undefined}
            fixed={status.fixed} top={restartStrip} ask={!!pending} bind:dirty bind:picker onSaved={onRefresh} {disks} {onDisks} openDisk={() => navigate(screenFor('disk', 'goto-disk'))} />
        {:else}
          <div class="detail-wrap">
            {@render restartStrip()}
            <Lead {card} host={item.name} {mode} {chip} />
            {#if screen.view === 'sql-setup' && draft}
              <SqlSetup {draft} problem={status.problem} running={mode === 'ok'} results={formWarn} thisPc={item.thisPc} pcName={item.name} ownNames={names} settle={async (server) => { await asker.settle(server, pc.ownNames ?? []); return namesNow(); }} script={pc.sqlGrantScript || helpScripts?.sql || ''} listVersion={status.listVersion.sql} {moreOpen} onMore={(o) => (moreOpen = o)} onEdit={edit} onPick={pick} onProblem={runner.setProblem} onAgain={testAgain} onCopied={runner.copyResult} />
            {:else if screen.view === 'sql-grant'}
              {@render guideContent()}
            {:else if screen.view === 'db-change' && db && db !== 'sql' && draft}
              {@const say = mode === 'setup' ? '' : detailSay(card, item, pc, mode, rec)}
              {#if !recorded}
                {#if say}<p>{say}</p>{/if}
                <DbChange kind={db} {partial} {draft} problem={status.problem} {refused} initial={db === 'redis' ? savedRedis : ''}
                  locked={!!waiting} local={item.thisPc} server={!item.thisPc} ownNames={pc.ownNames ?? []} listVersion={status.listVersion[db]} results={formWarn} copied={status.copied === 'redis-far'} onEdit={edit} onPick={pick} onProblem={runner.setProblem} onWhole={expandWhole} onNote={copyRedisNote} />
              {:else}
                <p>{APPROVAL.doneCharts}</p>
                {@render formResults()}
              {/if}
            {:else if screen.view === 'tz'}
              <TimeZone bind:value={status.zone} />
            {/if}
          </div>
        {/if}
      {/key}
    {:else}
      <Tabs enabled={canDoctor} {when} onChanged={onRefresh}>
      <Overview {cards} onDoctor={canDoctor && trouble && !reasonKnown ? () => { sqlAtEntry = cards.some((c) => c.id === 'sql' && needsYou(c)); navigate(doctorScreen('doctor-why')); } : undefined} headline={status.notice && !restart ? { ...shownHeadline, sub: status.notice } : shownHeadline} confirmation={restart ? '' : confirmation || restartNote}
        restarting={!!restart} late={restart?.kind === 'late'} onCheckAgain={() => void checkAgain()} onOpen={(id) => navigate(screenFor(id))}
        {onCharts} {onCoverage} {onDetails} chartsLabel={A.chartsLabel(item.name)} chartsReady={!!item.facts?.lastSample} chartsCaption={chartsCaption(item, cards[0], session, pc)} />
      </Tabs>
    {/if}
  </div>
  <div class="pop-foot">
    {#if keepRow && db && draft}<SaveRow kind={db} {draft} locked={!!waiting} onEdit={edit} />{/if}
    <div class="foot-row">
      <div class="foot-l">{#if !recorded}<button type="button" class="btn" data-act={screen ? 'back' : 'close'} data-key={screen ? 'back' : 'close'} onclick={() => maybeLeave(screen ? back : onClose)}>{screen ? BBW_TEXT.back : BB_TEXT.popClose}</button>{/if}</div>
      <div class="foot-r">
        {#if why && (pending || status.stop)}<span class="foot-hint rst-why" id="rst-why-f">{why}</span>{/if}
        {#if pending}
          <span class="ask" id="ask-q">{T.ask}</span>
          <button type="button" class="btn primary" data-act="ask-save" data-key="ask-save" aria-describedby="ask-q{why ? ' rst-why-f' : ''}" disabled={!!why} onclick={() => void answerAsk('save')}>{T.saveRestart}</button>
          <button type="button" class="btn" data-act="ask-discard" data-key="ask-discard" aria-describedby="ask-q" onclick={() => void answerAsk('discard')}>{T.discard}</button>
          <button type="button" class="btn" data-act="ask-keep" data-key="ask-keep" aria-describedby="ask-q" onclick={() => void answerAsk('keep')}>{T.keep}</button>
        {:else if status.stop}
          <span class="ask">{A.stopQuestion}</span>
          {@render control(button('stop-no', BB_TEXT.stopKeep))}
          {@render control(button('stop-yes', A.stopYes, 'danger'))}
        {:else}
          {#each footer as b, index (b.key)}
            {#if gated(b) && index === footer.findIndex(gated)}<span class="foot-hint rst-why" id="rst-why-f">{why}</span>{/if}
            {@render control(b)}
          {/each}
        {/if}
      </div>
    </div>
    {#if !resultInForm}{@render footResult()}{:else if screen?.view === 'sql-setup' || inFoot}{@render footResult()}{/if}
    {#if status.note}
      <section class="sec note-sec">
        <div class="note-head">
          <h4 class="sec-title">{noteTitle(status.noteFrom)}</h4>
          <button type="button" class="x" data-act="note-close" data-key="note-close" aria-label={A.closeNote} onclick={closeNote}>&times;</button>
        </div>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre tabindex="0" id="note" class="notebox">{status.note}</pre>
      </section>
    {/if}
  </div>
  <div id="g-live" class="sr" role="status" aria-live="polite">{words?.title}</div>
</dialog>

<style>
  :global(.bb-status-pop .note-head) { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); }
</style>
