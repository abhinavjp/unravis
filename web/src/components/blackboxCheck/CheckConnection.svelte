<script lang="ts">
  import type { Snippet } from 'svelte';
  import { visiblePoll } from '../../lib/visibility';
  import { checks } from '../../lib/blackboxCheck.svelte';
  import { checkKey, isLocked, plainSentence, seconds, secondsUsed, stateOf } from '../../lib/blackboxCheck';
  import {
    CHK_DEST, CHK_DONE, CHK_DONE_BY_REASON, chkNotSetDone, CHK_DONE_SQL_THIS_PC, CHK_GLYPH, CHK_KIND, CHK_LABEL, chkStateWord, CHK_TEXT, CHK_TONE,
    chkAdminNote, chkFix, chkHelpFoot, type CheckKind
  } from '../../lib/copy/blackboxCheckCopy';
  import { shownTime } from '../../lib/blackbox';
  import { timeZone } from '../../lib/timeZone.svelte';
  import { EDIT_ACTIONS, FIX_LABEL } from '../../lib/blackboxFix';
  import type { CheckConnectionRequest } from '../../lib/types';
  import CheckWords from './CheckWords.svelte';

  /**
   * The one Check box. It asks POST /api/blackbox/check-connection (read-only), shows the result sticker, the app's own sentence,
   * the time of the last check, one Fix line with its next-step button and "What was checked". The status pop-up rows, the wizard
   * SQL and Redis steps and the MongoDB and Redis Connect pop-ups all use this component; they differ only in the fields they give it.
   */
  interface Props {
    /** Where the result is kept: a Blackbox id, or "setup-sql", "setup-redis", "setup-mongo". */
    scope: string;
    kind: CheckKind;
    /** False: nothing is set up to check ("Not set up"). */
    set: boolean;
    /** A short line saying where the check goes. */
    addr?: string;
    /** What a press sends, or a plain sentence saying what is missing. `password` is only given by the password form of a row. */
    body: (password: string) => CheckConnectionRequest | string;
    /** True inside a setup step: no row head, a heading and a note, and the fields come from the step. */
    setup?: boolean;
    intro?: string;
    /** The server's name for the destination notes. */
    server?: string;
    /** SQL Server on this PC asks the recorder's own login, so "What was checked" says so. */
    sqlThisPc?: boolean;
    /** The row is the This PC Blackbox: its sources are set up by the recorder, not by a saved connection. */
    thisPcRow?: boolean;
    /** The script the server admin runs, when the app has one for this source. */
    fixText?: () => string;
    /** Setup only: puts the cursor in the step's password box. */
    focusPassword?: () => void;
    /** Where "Set it up" goes when nothing is set up. Rows only. */
    onSetIt?: () => void;
    /** The line shown under "Fix" for a source that is not set up. */
    notSetFix?: string;
    /** Opens the form that changes this database's details, on top of this pop-up. Every failed state shows its button. */
    onEdit?: (opener: HTMLElement) => void;
    children?: Snippet;
  }
  let { scope, kind, set, addr = '', body, setup = false, intro = '', server = '', sqlThisPc = false, thisPcRow = false, fixText, focusPassword, onSetIt, notSetFix, onEdit, children }: Props = $props();

  const key = $derived(checkKey(scope, kind));
  const entry = $derived(checks.get(key));
  const st = $derived(stateOf(entry, set));
  const res = $derived(entry?.res);
  let now = $state(Date.now());
  let help = $state(false);
  let askPw = $state(false);
  let pw = $state('');
  let note = $state('');
  let problem = $state('');
  let pwInput: HTMLInputElement | undefined = $state();

  // The counter and the refusal lock tick only while they matter.
  $effect(() => {
    const until = entry?.lockUntil ?? 0;
    const running = st === 'run';
    now = Date.now();
    if (!running && until <= Date.now()) return;
    return visiblePoll(() => {
      now = Date.now();
      return running || until > now; // false ends the poll
    }, 250);
  });

  const locked = $derived(isLocked(entry, now));
  const hasResult = $derived(entry?.phase === 'done');
  const busyElsewhere = $derived(checks.allRunning && st !== 'run');
  const when = $derived(entry && entry.phase === 'done' && entry.at ? shownTime(new Date(entry.at).toISOString(), timeZone.zone) : '');
  const code = $derived(res?.reasonCode ?? '');
  const fix = $derived(st === 'notset' ? (notSetFix ?? chkFix('not_set_up', kind, setup)) : res && !res.ok ? chkFix(code, kind, setup) : '');
  const label = $derived(st === 'run' ? CHK_TEXT.stop : hasResult ? CHK_TEXT.again : CHK_TEXT.check);

  /** The step button: "retry" is the main button itself, so it gets no second one. In a setup step the fields are right above. */
  const step = $derived.by(() => {
    if (!res || res.ok) return null;
    const s = res.nextStep;
    if (s.action === 'retry' || s.action === 'none') return null;
    // These used to open the Servers screen or the saved list. The edit button below opens the real form instead.
    if (EDIT_ACTIONS.has(s.action)) return null;
    if (setup) {
      if (s.action === 'open-wizard-login') return { label: 'Type the password above', action: 'focus-pw' };
      return s.action === 'copy-fix-script' || s.action === 'ask-server-admin' ? s : null;
    }
    return s;
  });

  function go(password = ''): void {
    note = '';
    problem = '';
    help = false;
    const request = body(password);
    if (typeof request === 'string') { problem = request; return; }
    askPw = false;
    pw = '';
    void checks.run(key, request);
  }

  function press(): void {
    if (st === 'run') { checks.stop(key); return; }
    go();
  }

  async function doStep(s: { label: string; action: string }): Promise<void> {
    problem = '';
    const dest = (CHK_DEST[s.action] ?? (() => ''))(kind, server);
    if (s.action === 'open-wizard-login' || s.action === 'focus-pw') {
      if (setup) { focusPassword?.(); note = ''; return; }
      askPw = true;
      note = dest;
      queueMicrotask(() => pwInput?.focus());
      return;
    }
    if (s.action === 'copy-fix-script') {
      try {
        await navigator.clipboard.writeText(fixText?.() || chkAdminNote(kind, addr));
        note = dest;
      } catch {
        note = CHK_TEXT.copyFailed;
      }
      return;
    }
    note = dest;
  }

  function setIt(): void {
    if (onSetIt) onSetIt();
  }
  function edit(e: MouseEvent): void {
    note = '';
    if (onEdit && e.currentTarget instanceof HTMLElement) onEdit(e.currentTarget);
  }

  const sentence = $derived(res ? plainSentence(res) : '');
  const headWord = $derived(res && !res.ok ? (CHK_LABEL[code] ?? 'Failed') : '');
  const notSetDone = $derived(chkNotSetDone(kind, { thisPcRow, sqlThisPc, answer: res && !res.ok && res.reasonCode === 'not_set_up' ? plainSentence(res) : '' }));
  const done = $derived(res ? (res.ok ? (sqlThisPc && kind === 'sql' ? CHK_DONE_SQL_THIS_PC : CHK_DONE[kind]) : (CHK_DONE_BY_REASON[code] ?? [])) : []);
  const took = $derived(res ? seconds(code === 'timeout' ? 8000 : res.tookMs) : '');
</script>

{#snippet sticker()}
  <span class="sticker {CHK_TONE[st]}" data-check-state={st}><span class="glyph" aria-hidden="true">{CHK_GLYPH[st]}</span>{chkStateWord(st, code)}</span>
{/snippet}

{#snippet mainButton()}
  {#if st !== 'notset' || set}
    <button type="button" class="secondary-button" data-check-btn disabled={busyElsewhere || (st !== 'run' && locked)} aria-label={setup ? undefined : label + ': ' + CHK_KIND[kind]} aria-describedby={locked ? 'lock-' + key : undefined} title={locked ? CHK_TEXT.lockWait : undefined} onclick={press}>{label}</button>
  {/if}
{/snippet}

{#snippet result()}
  <div class="chk-result" data-check-result aria-live="polite">
    {#if st === 'run'}
      <p class="running" role="status"><span class="spin" aria-hidden="true"></span><span>{CHK_TEXT.running(secondsUsed(entry?.startedAt ?? now, now))}</span></p>
    {:else if st === 'notset'}
      <p>{CHK_TEXT.notSet}</p>
      {#if fix}<p class="fix" data-check-fix><b>Fix:</b><span>{fix}</span></p>{/if}
      <div class="actions">
        {#if !setup && onSetIt}<button type="button" class="secondary-button" data-set-it onclick={setIt}>{CHK_TEXT.setIt}</button>{/if}
        <button type="button" class="quiet-button" data-check-help="notset" aria-expanded={help} onclick={() => (help = !help)}>{CHK_TEXT.help}</button>
      </div>
      {#if help}
        <div class="help" data-check-help-list="notset">
          <strong>{CHK_TEXT.help}</strong>
          <ul>{#each notSetDone as line (line)}<li>{line}</li>{/each}</ul>
        </div>
      {/if}
    {:else if entry?.stopped}
      <p class="note" role="status">{CHK_TEXT.stopped}</p>
    {:else if entry?.error}
      <p>{entry.error}</p>
    {:else if res}
      <p data-check-sentence>{#if headWord}<strong>{headWord}.</strong>{' '}{/if}{sentence}{#if res.ok && res.version}{' Version ' + res.version + '.'}{/if}</p>
      {#if fix}<p class="fix" data-check-fix><b>Fix:</b><span>{fix}</span></p>{/if}
      {#if code === 'login_refused'}<p class="note" id={'lock-' + key} data-check-lock>{CHK_TEXT.lock}</p>{/if}
      <div class="actions">
        {#if onEdit}<button type="button" class="secondary-button" data-check-edit={kind} onclick={edit}>{FIX_LABEL[kind]}</button>{/if}
        {#if step}<button type="button" class="secondary-button" data-check-step={step.action} onclick={() => doStep(step)}>{step.label}</button>{/if}
        <button type="button" class="quiet-button" data-check-what aria-expanded={help} onclick={() => (help = !help)}>{CHK_TEXT.help}</button>
      </div>
    {/if}
    {#if note}<p class="dest" role="status">{note}</p>{/if}
    {#if problem}<p class="note bad" role="alert">{problem}</p>{/if}
    {#if help && res && st !== 'notset'}
      <div class="help">
        <strong>{CHK_TEXT.help}</strong>
        <ul>{#each done as line (line)}<li>{line}</li>{/each}</ul>
        <span>{chkHelpFoot(code, took, res.ok ? res.version : undefined)}</span>
      </div>
    {/if}
    {#if askPw && !setup}
      <div class="pwd" role="group" aria-label={CHK_TEXT.redisPasswordLabel}>
        <label>{CHK_TEXT.redisPasswordLabel}<input type="password" name="db-cred-check" autocomplete="new-password" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); go(pw); } }} bind:value={pw} bind:this={pwInput} aria-describedby={'pwn-' + key} /></label>
        <span class="note" id={'pwn-' + key}>{CHK_TEXT.redisPasswordNote}</span>
        <button type="button" class="secondary-button" data-check-pw-go onclick={() => go(pw)} disabled={st === 'run' || busyElsewhere}>{CHK_TEXT.redisPasswordGo}</button>
      </div>
    {/if}
  </div>
{/snippet}

{#if setup}
  <section class="chk setup" data-check={kind} data-check-scope={scope} aria-label={CHK_TEXT.setupHeading}>
    <h3>{CHK_TEXT.setupHeading}</h3>
    {#if intro}<p class="note">{intro}</p>{/if}
    {@render children?.()}
    <div class="actions">
      {@render mainButton()}
      {@render sticker()}
      {#if when && (st === 'ok' || st === 'fail')}<span class="when">{CHK_TEXT.lastChecked(when)}</span>{/if}
    </div>
    {@render result()}
    <CheckWords />
  </section>
{:else}
  <div class="chk row" data-check={kind} data-check-scope={scope}>
    <div class="main">
      <div class="head"><span class="name">{CHK_KIND[kind]}</span>{@render sticker()}</div>
      {#if set && addr}<span class="addr">{addr}</span>{/if}
      {#if when && st !== 'notset'}<span class="when" data-check-when>{CHK_TEXT.lastChecked(when)}</span>{/if}
      {@render children?.()}
    </div>
    <div class="side">{@render mainButton()}</div>
    {@render result()}
  </div>
{/if}

<style>
  .chk { font-size: 0.875rem; line-height: 1.45; color: var(--text); }
  .chk p { margin: 0; }
  .note { color: var(--text-2); font-size: 0.8125rem; }
  .note.bad { color: var(--bad); }
  .glyph { display: inline-block; min-width: 1em; text-align: center; font-weight: 700; }
  .row { display: grid; grid-template-columns: 1fr auto; gap: 8px 12px; padding: 10px 12px; border: 1px solid var(--line); border-radius: var(--radius-sm, 6px); background: var(--surface); }
  .setup { display: grid; gap: 10px; margin: 12px 0 16px; padding: 12px 14px; border: 1px dashed var(--accent); border-radius: var(--radius-sm, 6px); }
  .setup h3 { margin: 0; font-size: 0.9375rem; font-weight: 600; }
  .main { display: grid; gap: 2px; min-width: 0; }
  .head { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .name { font-weight: 600; }
  .addr, .when { color: var(--text-2); font-size: 0.8125rem; overflow-wrap: anywhere; }
  .side { align-self: start; }
  .row .chk-result { grid-column: 1 / -1; }
  .sticker { display: inline-flex; align-items: center; gap: 4px; font-size: 0.8125rem; font-weight: 600; padding: 1px 8px; border-radius: 999px; border: 1px solid var(--line); background: var(--surface-2); color: var(--text-2); }
  .sticker.good { color: var(--tone-ok); border-color: var(--tone-ok); }
  .sticker.bad { color: var(--bad); border-color: var(--bad); }
  .chk-result { display: grid; gap: 8px; margin-top: 4px; }
  .chk-result:empty { display: none; }
  .fix { display: flex; gap: 6px; align-items: baseline; }
  .fix b { color: var(--text); white-space: nowrap; }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .running { display: flex; gap: 8px; align-items: center; color: var(--text-2); }
  .spin { width: 14px; height: 14px; border: 2px solid var(--line); border-top-color: var(--accent); border-radius: 50%; animation: turn 0.9s linear infinite; flex: none; }
  @keyframes turn { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
  .dest { padding: 6px 10px; border-left: 3px solid var(--accent); background: var(--surface-2); color: var(--text); }
  .help { padding: 8px 12px; background: var(--surface-2); border-radius: var(--radius-sm, 6px); display: grid; gap: 4px; }
  .help ul { margin: 0; padding-left: 18px; }
  .help span { color: var(--text-2); font-size: 0.8125rem; }
  .pwd { display: grid; gap: 6px; max-width: 360px; }
  .pwd label { display: grid; gap: 2px; font-size: 0.8125rem; color: var(--text-2); }
  .pwd input { font: inherit; color: var(--text); background: var(--surface); border: 1px solid var(--control-line, var(--line)); border-radius: var(--radius-sm, 6px); padding: 6px 8px; min-height: 34px; width: 100%; box-sizing: border-box; }
  button { font: inherit; min-height: 32px; }
  button:focus-visible, input:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  @media (max-width: 520px) { .row { grid-template-columns: 1fr; } }
</style>
