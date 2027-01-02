<script lang="ts">
  import { tick } from 'svelte';
  import { cancelAllowed, countdown } from '../lib/blackboxApproval';
  import { FIX_WAIT_SECONDS, endLines, type FixEnd } from '../lib/blackboxDoctor';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';
  import Cmd from './BlackboxDoctorCmd.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  /**
   * One change Unravis can make after Windows approval, in every state it can be in: ready (the consent words and one button), waiting for the
   * Windows box, reading the result, ended (cancelled, not allowed, failed, timed out, refused, busy, could not be asked), and the copy
   * command that stays collapsed unless running it here is not possible.
   */
  let { id, consent, label, cmd, where = 'admin', worked = '', canRun, notYet = '', end, waiting, startedAt = 0, now, verifying = false, disabled = false, why = '', primary = false, rechecks = true, stoppedNext = '', onRun, onCancel, onCheck }: {
    id: string; consent: string; label: string; cmd: string; where?: 'admin' | 'ps'; worked?: string;
    /** False when Unravis cannot make this change (not built yet, or the full check is not in this version). */
    canRun: boolean; notYet?: string;
    end?: FixEnd; waiting: boolean; startedAt?: number; now: number; verifying?: boolean;
    disabled?: boolean; why?: string;
    /** The Enter key in the port box presses this button. */
    primary?: boolean;
    /** False for a step that changes nothing the check can see (the support bundle): no Check now, and no "Unravis checks by itself". */
    rechecks?: boolean;
    /** What to say after Stop waiting when nothing is re-checked. */
    stoppedNext?: string;
    onRun: () => void; onCancel: () => void; onCheck: () => void;
  } = $props();

  let open = $state(false);
  let root = $state<HTMLElement>();
  const left = $derived(Math.max(0, FIX_WAIT_SECONDS - Math.floor((now - startedAt) / 1000)));
  const lines = $derived(end ? (!rechecks && end.outcome === 'stopped' && stoppedNext ? { ...endLines(end), next: stoppedNext } : endLines(end)) : undefined);
  /** The copy command opens by itself only when running it here cannot work (or did not). */
  const forced = $derived(!canRun || (!!end && ['not-permitted', 'refused', 'timed-out', 'failed', 'stopped'].includes(end.outcome)));
  const text = $derived(cmd || end?.manual[0] || '');

  $effect(() => {
    // A new state (waiting, ended) takes the focus so the person (and a screen reader) lands on what just happened.
    if (waiting || (end && end.outcome !== 'done')) void tick().then(() => root?.querySelector<HTMLElement>('[data-doctor-focus]')?.focus({ preventScroll: false }));
  });
  function cancel() { if (cancelAllowed(startedAt, Date.now())) onCancel(); }
</script>

<div class="dc-run" bind:this={root} data-doctor-run={id}>
  {#if waiting}
    <div class="dc-wait" data-state="waiting" data-doctor-focus tabindex="-1" role="status">
      <p class="dc-wait-h"><Icon kind="rec" size={16} /><b>{T.waitLead}</b><span class="dc-count" data-doctor-counter>{T.waitCounter(countdown(left))}</span></p>
      <p>{T.waitText}</p>
      <div class="dc-row"><button type="button" class="btn" data-act="doctor-cancel" data-key={'dc-cancel-' + id} onclick={cancel}>{T.waitCancel}</button></div>
    </div>
  {:else if verifying}
    <p class="dc-say" role="status" data-state="verifying"><span class="dc-spin" aria-hidden="true"></span>{T.waitVerify}</p>
  {:else if end}
    {#if end.outcome === 'done'}
      <div class="dc-ok" role="status" data-state="done"><Icon kind="good" size={14} /><span>{T.out.done}</span></div>
    {:else}
      <div class={end.outcome === 'partial' ? 'dc-note' : 'dc-err'} role="alert" data-state={end.outcome} data-doctor-focus tabindex="-1">
        <p>{lines?.say}</p>
        <div class="dc-row">
          {#if rechecks && (end.outcome === 'timed-out' || end.outcome === 'stopped' || end.outcome === 'network' || end.outcome === 'unexpected')}
            <button type="button" class="btn primary" data-act="doctor-check-now" data-key={'dc-chk-' + id} onclick={onCheck}>{T.checkNowAfter}</button>
          {/if}
          {#if canRun && end.outcome !== 'not-permitted' && end.outcome !== 'session'}
            <button type="button" class="btn" data-act="doctor-run" data-key={'dc-run-' + id} {disabled} onclick={onRun}>{end.outcome === 'cancelled' ? T.askAgain : T.tryAgain}</button>
          {/if}
          {#if lines?.next}<span class="dc-next">{lines.next}</span>{/if}
        </div>
      </div>
    {/if}
  {:else if canRun}
    <div class="dc-consent" data-state="ready">
      <p>{consent}</p>
      <div class="dc-row">
        <button type="button" class="btn primary" data-act="doctor-run" data-key={'dc-run-' + id} data-primary={primary ? '' : undefined} {disabled} title={disabled ? why : undefined} aria-describedby={disabled && why ? 'dc-why-' + id : undefined} onclick={onRun}>{label}</button>
        {#if disabled && why}<span class="dc-see" id={'dc-why-' + id}>{why}</span>{/if}
      </div>
    </div>
  {:else if notYet}
    <p class="dc-see" data-state="not-yet">{notYet}</p>
  {/if}
  {#if text}
    <details class="dc-fb" open={open || forced} ontoggle={(e) => { if (!forced) open = e.currentTarget.open; }}>
      <summary data-act="doctor-fallback" data-key={'dc-fb-' + id}>{T.copyHeading}</summary>
      <div class="dc-fb-in">
        {#if where === 'admin'}<p class="dc-see"><span class="dc-where"><Icon kind="shield" size={13} />{T.manualWhere.admin}</span> {T.copyAdminHow}</p>{/if}
        <Cmd {id} {text} />
        {#if worked}<p class="dc-see"><b>{T.whenItWorked}</b> {worked}{#if rechecks} {T.noPressNeeded}{/if}</p>{/if}
      </div>
    </details>
  {/if}
</div>

<style>
  .dc-run { display: grid; gap: 8px; }
  .dc-row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .dc-consent { display: grid; gap: 8px; margin-top: 10px; padding: 12px 14px; border: 1px solid var(--line); border-left: 4px solid var(--accent); border-radius: 2px; background: var(--surface-2); }
  .dc-consent p, .dc-wait p, .dc-err p, .dc-note p { margin: 0; font-size: 13px; }
  .dc-wait { display: grid; gap: 8px; padding: 12px 14px; border: 1px solid var(--accent); border-radius: var(--radius-sm); background: var(--surface-2); }
  .dc-wait:focus { outline: none; }
  .dc-wait:focus-visible, .dc-err:focus-visible, .dc-note:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .dc-wait-h { display: flex; align-items: center; gap: 8px; }
  .dc-wait-h b { font-size: 14px; font-weight: 600; }
  .dc-count { margin-left: auto; font-size: 13px; color: var(--text-2); font-variant-numeric: tabular-nums; }
  .dc-next { font-size: 12px; color: var(--text-2); }
  .dc-err { display: grid; gap: 6px; padding: 8px 12px; border-left: 3px solid var(--bad); background: color-mix(in srgb, var(--bad) 8%, var(--surface)); }
  .dc-note { display: grid; gap: 6px; padding: 8px 12px; border-left: 3px solid var(--warn); background: color-mix(in srgb, var(--warn) 10%, var(--surface)); }
  .dc-consent .btn, .dc-err .btn, .dc-note .btn { padding: 6px 12px; font-size: 13px; font-weight: 600; }
  .dc-err .btn:not(.primary), .dc-note .btn:not(.primary) { border-color: transparent; }
  .dc-err .btn:not(.primary):hover:not(:disabled), .dc-note .btn:not(.primary):hover:not(:disabled) { background: var(--surface-2); }
  .dc-consent .btn.primary:disabled { opacity: 1; color: var(--text-2); background: var(--surface-2); border: 1px solid var(--control-line); }
  /* Phones keep the 44 px touch height. */
  @media (min-width: 601px) { .dc-consent .btn, .dc-err .btn, .dc-note .btn { min-height: 0; } }
  .dc-err:focus, .dc-note:focus { outline: none; }
  .dc-ok { display: flex; align-items: center; gap: 8px; padding: 10px 14px; border: 1px solid var(--tone-ok); border-radius: var(--radius-sm); font-size: 13px; font-weight: 600; }
  .dc-ok :global(svg) { color: var(--tone-ok); flex: none; }
  .dc-say { margin: 0; display: flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 600; }
  .dc-see { margin: 0; font-size: 13px; color: var(--text-2); }
  .dc-spin { width: 12px; height: 12px; border: 2px solid var(--line); border-top-color: var(--accent); border-radius: 50%; animation: dc-spin .9s linear infinite; }
  @keyframes dc-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .dc-spin { animation: none; } }
  .dc-fb { margin-top: 10px; border-top: 1px dashed var(--line); padding-top: 6px; }
  :global(dialog.pop.pop) .dc-fb > summary { display: list-item; list-style: revert; cursor: pointer; font-size: 13px; color: var(--text-2); padding: 4px 0; min-height: 28px; }
  :global(dialog.pop.pop) .dc-fb > summary::before, :global(dialog.pop.pop) .dc-fb > summary::after { content: none; display: none; }
  :global(dialog.pop.pop) .dc-fb > summary::-webkit-details-marker { display: inline-block; }
  :global(dialog.pop.pop) .dc-fb > summary:hover { color: var(--text); }
  .dc-where { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 500; color: var(--text); padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-2); }
  .dc-fb-in { display: grid; gap: 8px; padding: 6px 0 2px; }
</style>
