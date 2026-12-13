<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { blackboxApi, shownBytes } from '../lib/blackbox';
  import { analyse, headOf, inSqlPlan, isSettled, noStepGuidance, stepsFor, titleOf, verdictOf } from '../lib/blackboxDoctor';
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { visiblePoll } from '../lib/visibility';
  import type { DoctorCheck } from '../lib/blackboxDoctor';
  import { DOC as T, CHECK_TITLE } from '../lib/copy/blackboxDoctorCopy';
  import Folds from './BlackboxDoctorFolds.svelte';
  import Full from './BlackboxDoctorFull.svelte';
  import Icon from './BlackboxStatusIcon.svelte';
  import Steps from './BlackboxDoctorSteps.svelte';

  /**
   * "Check this PC": one screen inside the Blackbox status pop-up. It asks the recorder on this PC (read only), says what is wrong in order, does
   * each step for the person after Windows approves it, and checks the result by itself. Prototype: docs/prototypes/blackbox-doctor-journey.
   */
  let { host, when, grantScript = '', from = '', onDone, onContinue, onRecorder, onOpenCard, onSignIn, onGuide }: {
    host: string; when: (iso?: string) => string; grantScript?: string; from?: string;
    onDone: () => void; onContinue?: () => void; onRecorder: () => void; onOpenCard?: (card: 'mongo' | 'redis' | 'sql') => void; onSignIn?: () => void; onGuide?: () => void;
  } = $props();

  const s = doctor.state;
  let now = $state(Date.now());
  let helpOpen = $state(false);
  let live = $state('');
  let snap = $state<{ phase: 'idle' | 'busy' | 'ok' | 'bad'; text: string }>({ phase: 'idle', text: '' });
  let root = $state<HTMLElement>();

  onMount(() => {
    void doctor.open(from);
    const stopTick = visiblePoll(() => { now = Date.now(); }, 1000);
    const visible = () => doctor.visibility();
    document.addEventListener('visibilitychange', visible);
    return () => { stopTick(); document.removeEventListener('visibilitychange', visible); doctor.close(); };
  });

  const report = $derived(s.report);
  const an = $derived(analyse(report?.checks ?? []));
  const v = $derived(verdictOf(an));
  const settled = $derived(isSettled(report?.checks ?? []));
  const hasProblems = $derived(an.roots.length > 0 || an.bad.length > 0);
  const age = $derived(report?.at ? Math.max(0, now - Date.parse(report.at)) : 0);
  const stale = $derived(age > 10 * 60 * 1000);
  const mins = $derived(Math.round(age / 60000));
  const success = $derived(!hasProblems && an.warn.length === 0 && s.everBad);
  const sqlActive = $derived(an.bad.some(inSqlPlan));
  const roots = $derived(an.roots.filter((r) => !inSqlPlan(r)));
  const plan = $derived(sqlActive ? s.plan : null);
  const planLeft = $derived(plan ? plan.done.filter((d) => !d).length : 0);
  const title = $derived(success ? (an.admin.length ? T.titleFixedPartial : T.titleFixed) : v.title);
  const sub = $derived(success ? v.sub : s.repeats === 1 && hasProblems ? T.subSame1 : s.repeats >= 2 && hasProblems ? T.subSame3 : v.sub);
  const sqlFrom = $derived(from === 'sql' && !!onContinue);
  const elapsed = $derived(Math.max(0, Math.floor((now - s.startedAt) / 1000)));
  const checkingNow = $derived(s.checking);
  const failText = $derived(s.err ? { say: s.err.say || T.fail[s.err.kind].say, next: T.fail[s.err.kind].next } : T.fail.other);
  const lastRoots = $derived(report ? analyse(report.checks ?? []) : undefined);
  const kept = $derived(s.adminKeep);

  // The headline is a new element when the answer arrives: the focus follows it unless the person already moved on to a control of their own.
  let lastPhase = s.phase;
  $effect(() => {
    const phase = s.phase;
    if (phase === lastPhase) return;
    const was = lastPhase;
    lastPhase = phase;
    if (was !== 'running' && was !== 'none') return;
    void tick().then(() => {
      const active = document.activeElement;
      if (!active || active === document.body || active.tagName === 'DIALOG' || !root?.contains(active) && !(active instanceof HTMLElement && active.closest('[data-doctor]'))) {
        root?.querySelector<HTMLElement>('#dt')?.focus({ preventScroll: true });
      }
    });
  });

  // What a screen reader hears: the verdict after a check, what was done, and that Windows is being asked.
  $effect(() => { if (s.fixing) live = T.waitLead + '. ' + T.waitText; });
  $effect(() => { if (s.fixed.length) live = 'Done: ' + s.fixed.join(', ') + '.'; });
  async function checkNow() {
    live = T.runningTitle + '.';
    await doctor.checkNow();
    await tick();
    live = s.err ? T.failedTitle + '.' : v.title + '.';
    root?.querySelector<HTMLElement>('#dt')?.focus({ preventScroll: true });
  }
  async function retry() { await checkNow(); }
  async function saveSnapshot() {
    if (snap.phase === 'busy') return;
    snap = { phase: 'busy', text: T.snapshotBusy };
    try {
      const a = await blackboxApi.snapshot();
      snap = { phase: 'ok', text: T.snapshotSaved(a.dir, shownBytes(a.bytes)) };
    } catch {
      snap = { phase: 'bad', text: T.snapshotFailed + ' ' + T.snapshotFailedNext };
    }
  }
  /** The time of day only, as the approved prototype shows it; a result from another day keeps its date. */
  const clock = (iso?: string) => { const w = when(iso); return age < 12 * 3600 * 1000 ? (/\d{1,2}:\d{2}$/.exec(w)?.[0] ?? w) : w; };
  const tone = (t: string) => (t === 'good' ? 'good' : t === 'warn' ? 'warn' : 'bad');
  const lookList = Object.keys(CHECK_TITLE).map((id) => titleOf(id)).join(', ');
</script>

{#snippet guide(check: DoctorCheck)}
  {@const g = noStepGuidance(check)}
  {#if g}
    <div class="dc-step dc-nosteps" data-doctor-noguide={check.id}>
      <div class="dc-st"><b>{headOf(check)}</b></div>
      <p class="dc-say dc-sayline">{g.say ? g.say.replace(/\.$/, '') + '.' : T.noSteps.fallback}</p>
      <p class="dc-see">{g.card && onOpenCard ? T.noSteps.hint : T.noSteps.hintAgain}</p>
      <div class="dc-row">
        {#if g.card && onOpenCard}
          <button type="button" class="btn primary" data-act="doctor-open-card" data-card={g.card} data-key="dc-open-{g.card}" onclick={() => onOpenCard?.(g.card!)}>{T.noSteps[g.card]}</button>
        {:else}
          <button type="button" class="btn primary" data-act="doctor-check" data-key="dc-again-{check.id}" disabled={checkingNow} onclick={checkNow}>{T.noSteps.again}</button>
        {/if}
      </div>
    </div>
  {/if}
{/snippet}

<div class="dc-doc" bind:this={root} data-doctor data-phase={s.phase} data-tone={s.phase === 'result' ? v.tone : undefined}>
  {#if s.phase === 'running' || (s.phase === 'none')}
    <div class="dc-head" data-state="running">
      <span class="dc-ico"><Icon kind="rec" size={32} /></span>
      <div class="dc-txt"><h3 id="dt" tabindex="-1">{T.runningTitle}</h3>
        <p role="status">{T.runningSub(host)} {#if elapsed >= 8}<b>{T.runningSlow}</b>{/if}</p></div>
      <span class="dc-tiny">{T.seconds(elapsed)}</span>
    </div>
    <div class="dc-bar" aria-hidden="true"><i></i></div>
    <p class="dc-note">{T.runningLooking(lookList)}</p>
    <p class="dc-note">{T.runningReadOnly}</p>
  {:else if s.phase === 'failed'}
    <div class="dc-head warn" data-state="failed" data-fail={s.err?.kind}>
      <span class="dc-ico"><Icon kind="warn" size={32} /></span>
      <div class="dc-txt"><h3 id="dt" tabindex="-1">{T.failedTitle}</h3><p>{failText.say} {T.failedAbout}</p></div>
    </div>
    <div class="dc-step" data-doctor-failed>
      <div class="dc-st"><b>{failText.next}</b></div>
      {#if s.err && (s.err.kind === 'timeout' || s.err.kind === 'other')}<Full skipped={[]} {now} bare />{/if}
      <div class="dc-row">
        <button type="button" class="btn primary" data-act="doctor-retry" data-key="dc-retry" onclick={retry}>{T.failedRetry}</button>
        {#if s.err && ['blocked', 'unsupported', 'unreadable'].includes(s.err.kind)}<button type="button" class="btn" data-act="doctor-recorder" data-key="dc-recorder" onclick={onRecorder}>{T.failedOpenRecorder}</button>{/if}
      </div>
    </div>
    <p class="dc-note">{T.failedNothing}</p>
    {#if s.err?.kind === 'rate' && lastRoots && lastRoots.roots.length}
      <h4 class="dc-h4">{T.failedStepsFromLast}</h4>
      <Steps steps={stepsFor(lastRoots.roots[0])} {now} {grantScript} {onSignIn} {onGuide} />
    {/if}
  {:else if report}
    <div class="dc-head {tone(v.tone)}" data-state="result" data-verdict={v.tone}>
      <span class="dc-ico"><Icon kind={tone(v.tone) as 'good' | 'warn' | 'bad'} size={32} /></span>
      <div class="dc-txt"><h3 id="dt" tabindex="-1">{title}</h3>{#if sub}<p>{sub}</p>{/if}</div>
      <div class="dc-act">
        {#if success}
          <button type="button" class="btn primary" data-act={sqlFrom ? 'doctor-continue' : 'doctor-done'} data-key="dc-finish" onclick={sqlFrom ? onContinue : onDone}>{sqlFrom ? T.continueSql : T.done}</button>
          <button type="button" class="btn" data-act="doctor-check" data-key="dc-recheck" disabled={checkingNow} onclick={checkNow}>{T.checkNow}</button>
        {:else}
          <button type="button" class="btn strong" data-act="doctor-check" data-key="dc-recheck" disabled={checkingNow} onclick={checkNow}>{T.checkNow}</button>
        {/if}
      </div>
    </div>
    <div class="dc-meta">
      <span>{age < 60000 ? T.checkedJust : T.checkedAt} <b>{clock(report.at)}</b> {T.checkedOn} <b>{host}</b> {T.thisPc}{s.count > 1 ? ' · ' + T.checkNumber(s.count) : ''}</span>
      {#if s.fixed.length}<span class="dc-fixed"><Icon kind="good" size={14} /> {T.doneSince} <b>{s.fixed.join(', ')}</b></span>{/if}
      {#if checkingNow}<span class="dc-chk" role="status"><span class="dc-spin"></span>{elapsed >= 8 ? T.checkingSlow : T.checking}</span>
      {:else if s.backoff}<span class="dc-tiny">{T.autoBackoff}</span>
      {:else if s.note}<span class="dc-tiny">{s.note}</span>
      {:else if !stale && !settled}<span class="dc-tiny">{T.autoNote}</span>{/if}
    </div>
    {#if s.partialWhat && hasProblems}
      <div class="dc-stale" role="status" data-partial><Icon kind="warn" size={16} /><span>{T.partialBanner(s.partialWhat)}</span></div>
    {/if}
    {#if stale}
      <div class="dc-stale" role="status" data-stale><Icon kind="warn" size={16} /><span>{T.stale(mins)}</span><button type="button" class="btn" data-act="doctor-check" data-key="dc-recheck2" onclick={checkNow}>{T.checkNow}</button></div>
    {/if}
    {#if hasProblems}
      {#if roots.length}
        {#if noStepGuidance(roots[0])}
          <div>{@render guide(roots[0])}</div>
        {:else}
          <div><div class="dc-next"><h4>{T.nextHeading}</h4><span class="dc-tiny">{T.nextSub}</span></div>
            <Steps steps={stepsFor(roots[0])} {now} {grantScript} {onSignIn} {onGuide} /></div>
        {/if}
        {#each roots.slice(1) as r (r.id)}
          {#if noStepGuidance(r)}
            <details class="dc-then"><summary>{T.nextHeadingThen}: {headOf(r)}</summary>
              <div class="dc-then-in">{@render guide(r)}</div></details>
          {:else}
            <details class="dc-then"><summary>{T.nextHeadingThen}: {headOf(r)}<span class="dc-ct">{T.thenCount(stepsFor(r).length)}</span></summary>
              <div class="dc-then-in"><Steps steps={stepsFor(r)} isCurrent={false} {now} {grantScript} {onSignIn} {onGuide} /></div></details>
          {/if}
        {/each}
        {#if plan && plan.steps.length}
          <details class="dc-then"><summary>{T.nextHeadingThen}: {T.sqlHeading}<span class="dc-ct">{T.thenLeft(planLeft)}</span></summary>
            <div class="dc-then-in"><Steps steps={plan.steps} done={plan.done} {now} {grantScript} {onSignIn} {onGuide} /></div></details>
        {/if}
      {:else if plan && plan.steps.length}
        <div><div class="dc-next"><h4>{T.nextHeading}: {T.sqlHeading}</h4><span class="dc-tiny">{T.sqlLeft(planLeft, plan.steps.length)}</span></div>
          <p class="dc-see">{T.nextSub}</p>
          <Steps steps={plan.steps} done={plan.done} {now} {grantScript} {onSignIn} {onGuide} /></div>
      {/if}
      {#if s.repeats >= 2}
        <div class="dc-bundle" data-doctor-snapshot>
          <b>{T.snapshotTitle}</b><span class="dc-tiny">{T.snapshotNote}</span>
          <div class="dc-row"><button type="button" class="btn" data-act="doctor-snapshot" data-key="dc-snapshot" disabled={snap.phase === 'busy'} onclick={saveSnapshot}>{T.snapshotButton}</button></div>
          {#if snap.text}<p class={snap.phase === 'bad' ? 'dc-err' : 'dc-say'} role="status">{snap.text}</p>{/if}
        </div>
      {/if}
    {/if}
    {#each an.warn as w (w.id)}
      <div class="dc-head warn dc-warn" data-state="warning"><span class="dc-ico"><Icon kind="warn" size={28} /></span>
        <div class="dc-txt"><h3>{T.warnTitle(titleOf(w.id))}</h3><p class="dc-sayline">{w.say.replace(/\.$/, '')}.</p><p>{T.warnNote}</p></div></div>
    {/each}
    {#if !hasProblems && an.admin.length}<Full skipped={an.admin} {now} />{/if}
    <Folds {an} {kept} {hasProblems} {now} />
    <div class="dc-foot-note"><button type="button" class="dc-help" data-act="doctor-help" aria-expanded={helpOpen} aria-controls="dc-cover" aria-label={T.coverHelp} onclick={() => { helpOpen = !helpOpen; }}>?</button><span>{T.coverNote(host)}</span></div>
    {#if helpOpen}<p class="dc-helpnote" id="dc-cover">{T.coverHelpText}</p>{/if}
  {/if}
  <div class="sr" role="status" aria-live="polite" data-doctor-live>{live}</div>
</div>

<style>
  /* A long list of steps scrolls inside the pop-up and leaves a margin above and below it, as the approved prototype does. */
  /* The approved prototype's pop-up header and footer are slimmer than the other Blackbox pop-up screens (28 px close button, 36 px Back); the target stays above the 24 px minimum. */
  :global(dialog.bb-status-pop:has([data-doctor]) .pop-head .x) { min-width: 28px; min-height: 28px; width: 28px; height: 28px; font-size: 18px; }
  :global(dialog.bb-status-pop:has([data-doctor]) .pop-foot .btn) { min-height: 35px; }
  :global(dialog.bb-status-pop:has([data-doctor]) .pop-head) { min-height: 57px; box-sizing: border-box; align-items: center; }
  :global(dialog.bb-status-pop:has([data-doctor])) { height: min(616px, calc(100vh - 48px)); max-height: none; }
  .dc-doc { max-width: 860px; margin: 0 auto; width: 100%; display: grid; gap: 16px; min-width: 0; }
  .dc-doc > .dc-head:first-child { position: sticky; top: calc(-1 * var(--space-5)); z-index: 3; }
  .dc-head { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-4) var(--space-5); border: 1px solid var(--line); border-left: 6px solid var(--pending); border-radius: var(--radius-sm); background: var(--surface-2); }
  .dc-head.good { border-left-color: var(--tone-ok); } .dc-head.warn { border-left-color: var(--warn); } .dc-head.bad { border-left-color: var(--bad); }
  .dc-txt { flex: 1 1 0; min-width: 0; }
  .dc-txt h3 { margin: 0; font-size: 20px; font-weight: 600; line-height: 1.25; letter-spacing: -0.2px; color: var(--text); }
  .dc-txt h3:focus { outline: none; }
  .dc-txt h3:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .dc-txt p { margin: 2px 0 0; color: var(--text-2); font-size: 13px; }
  .dc-warn { padding: 12px 16px; }
  .dc-warn h3 { font-size: 16px; }
  .dc-warn .dc-sayline { font-size: 14px; color: var(--text); }
  .dc-ico { flex: none; width: 32px; height: 32px; color: var(--text-2); display: inline-flex; align-items: center; justify-content: center; }
  .good .dc-ico { color: var(--tone-ok); } .warn .dc-ico { color: var(--warn); } .bad .dc-ico { color: var(--bad); }
  .dc-head[data-state='running'] .dc-ico { color: var(--accent); }
  .dc-act { flex: none; margin-left: auto; display: flex; gap: 8px; align-items: center; flex-wrap: wrap; justify-content: flex-end; }
  .btn.strong { font-weight: 600; border-color: var(--text-2); }
  .dc-act .btn.primary { padding: 6px 12px; font-size: 14px; font-weight: 600; }
  .dc-meta { display: flex; align-items: center; gap: 10px; color: var(--text-2); font-size: 13px; flex-wrap: wrap; }
  .dc-meta b { color: var(--text); font-weight: 600; }
  .dc-fixed { display: inline; }
  .dc-fixed :global(svg) { display: inline-block; vertical-align: -2px; margin-right: 2px; }
  .dc-chk { display: inline-flex; align-items: center; gap: 8px; font-size: 12px; color: var(--text-2); }
  .dc-spin { width: 12px; height: 12px; border: 2px solid var(--line); border-top-color: var(--accent); border-radius: 50%; animation: dc-spn .9s linear infinite; }
  @keyframes dc-spn { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .dc-spin { animation: none; } }
  .dc-tiny { font-size: 12px; color: var(--text-2); }
  .dc-note, .dc-see { margin: 0; font-size: 13px; color: var(--text-2); line-height: 1.5; }
  .dc-bar { height: 4px; background: var(--line); border-radius: 2px; overflow: hidden; }
  .dc-bar i { display: block; height: 100%; background: var(--accent); width: 35%; animation: dc-ind 1.4s ease-in-out infinite; }
  @keyframes dc-ind { 0% { margin-left: -35%; } 100% { margin-left: 100%; } }
  @media (prefers-reduced-motion: reduce) { .dc-bar i { animation: none; width: 100%; opacity: .4; } }
  .dc-stale { border-left: 3px solid var(--warn); padding: 8px 12px; background: color-mix(in srgb, var(--warn) 10%, var(--surface)); display: flex; gap: 12px; align-items: center; font-size: 13px; }
  .dc-stale :global(svg) { flex: none; color: var(--warn); }
  .dc-stale .btn { margin-left: auto; min-height: 32px; }
  .dc-next { display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; margin-bottom: 8px; }
  .dc-next h4, .dc-h4 { margin: 0; font-size: 15px; }
  .dc-step { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); padding: 14px 16px; display: grid; gap: 8px; }
  .dc-st { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .dc-st b { font-size: 15px; font-weight: 600; }
  .dc-row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .dc-then { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  :global(dialog.pop.pop) .dc-then > summary { list-style: none; display: flex; align-items: center; gap: 10px; padding: 10px 14px; cursor: pointer; min-height: 40px; font-size: 14px; font-weight: 500; }
  .dc-then > summary::-webkit-details-marker { display: none; }
  .dc-then > summary::before { content: ''; width: 6px; height: 6px; border-right: 1.5px solid currentColor; border-bottom: 1.5px solid currentColor; transform: rotate(-45deg); margin-right: 6px; flex: none; }
  .dc-then[open] > summary::before { transform: rotate(45deg); }
  .dc-ct { margin-left: auto; color: var(--text-2); font-weight: 400; font-size: 13px; }
  .dc-then-in { padding: 0 14px 14px; }
  .dc-bundle { border-left: 3px solid var(--pending); padding: 10px 14px; background: var(--surface-2); display: grid; gap: 8px; font-size: 13px; }
  .dc-bundle b { font-size: 14px; font-weight: 600; }
  .dc-say { margin: 0; font-size: 13px; font-weight: 600; }
  .dc-err { margin: 0; padding: 8px 12px; border: 1px solid var(--bad); border-radius: var(--radius-sm); background: color-mix(in srgb, var(--bad) 8%, var(--surface)); font-size: 13px; }
  .dc-foot-note { font-size: 13px; color: var(--text-2); display: flex; gap: 8px; align-items: center; }
  .dc-help { width: 28px; height: 28px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; font-size: 12px; font-weight: 600; padding: 0; line-height: 1; color: var(--text-2); flex: none; }
  .dc-helpnote { margin: 0; font-size: 13px; padding: 8px 12px; background: var(--surface-2); border-radius: var(--radius-sm); color: var(--text); }
  @media (max-width: 600px) {
    .dc-head { flex-wrap: wrap; }
    .dc-act { width: 100%; margin-left: 0; justify-content: flex-start; }
  }
</style>
