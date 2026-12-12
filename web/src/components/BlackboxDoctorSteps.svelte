<script lang="ts">
  import { portOk, type Step } from '../lib/blackboxDoctor';
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';
  import Consent from './BlackboxDoctorConsent.svelte';
  import Grant from './BlackboxDoctorGrant.svelte';
  import Port from './BlackboxDoctorPort.svelte';

  /**
   * The ordered steps of one list. A step Unravis can do is a consent button; the SQL grant is copy only; a step Unravis cannot do yet shows the
   * command to copy. `done` (the SQL list) ticks a step when the check sees it done. `isCurrent` false dims the list (it comes after another).
   */
  let { steps, done, isCurrent = true, now, grantScript = '', onSignIn, onGuide }: {
    steps: Step[]; done?: boolean[]; isCurrent?: boolean; now: number; grantScript?: string; onSignIn?: () => void; onGuide?: () => void;
  } = $props();
  const s = doctor.state;
  const cur = $derived.by(() => {
    const i = steps.findIndex((st, k) => !(done?.[k]) && s.ends[st.key]?.outcome !== 'done');
    return i < 0 ? steps.length : i;
  });
  const portStep = $derived(steps.findIndex((st, k) => st.kind === 'port' && !done?.[k]));
  $effect(() => { if (isCurrent && portStep >= 0 && portStep === cur) void doctor.readPort(); });
  const consentOf = (st: Step): string => (st.action ? doctor.consentOf(st.action)?.consent : '') || (T.consentPc + (st.does ? ' ' + st.does : ''));
  const busy = $derived(!!s.fixing || !!s.verifying);
  const run = (st: Step) => { void doctor.runStep(st, st.kind === 'port' ? Number(s.port.value) : undefined); };
</script>

<ol class="dc-steps" data-doctor-steps>
  {#each steps as st, i (st.key)}
    {#if done?.[i]}
      <li class="dc-step is-done" data-step={st.key} data-done="true"><span class="dc-n ok" aria-hidden="true">&#10003;</span><div class="dc-st"><b>{st.doneText ?? st.title}</b><span class="dc-tiny">{T.stepDone}</span></div></li>
    {:else}
      {@const later = i > cur && isCurrent}
      {@const here = i === cur && isCurrent}
      <li class="dc-step" class:later data-step={st.key} data-current={here ? 'true' : undefined}>
        <span class="dc-n" aria-hidden="true">{i + 1}</span>
        {#if later}<p class="dc-tiny">{T.later(i + 1, i)}</p>{/if}
        {#if st.kind === 'grant'}
          <Grant step={st} script={grantScript} onAck={(on) => doctor.ackGrant(on)} {onSignIn} {onGuide} />
        {:else if st.kind === 'manual'}
          <div class="dc-st"><b>{st.title}</b>{#if st.where}<span class="dc-where">{T.manualWhere[st.where]}</span>{/if}</div>
          {#if st.detail}<p class="dc-see">{st.detail}</p>{/if}
          {#if here && st.see}<p class="dc-see">{st.see}</p><p class="dc-see"><b>{T.whenItWorked}</b> {st.doneText}</p>{/if}
        {:else}
          <div class="dc-st"><b>{st.title}</b>{#if st.where === 'admin' && !st.action}<span class="dc-where">{T.manualWhere.admin}</span>{/if}</div>
          {#if st.detail}<p class="dc-see">{st.detail}</p>{/if}
          {#if here || s.ends[st.key] || s.fixing?.key === st.key}
            {#if st.kind === 'port'}
              <Port value={s.port.value} answer={s.port.answer} reading={s.port.phase !== 'done'} say={s.port.say} onInput={(v) => doctor.setPort(v)} onFound={() => doctor.usePortFound()} />
            {/if}
            <Consent id={st.key} consent={consentOf(st)} label={T.runIt} cmd={st.kind === 'port' ? (st.cmd ?? '').replace(/<[^>]+>/, s.port.value || '<port>') : (st.cmd ?? '')} where={st.admin ? 'admin' : 'ps'} worked={st.worked}
              canRun={!!st.action} notYet={T.notYet} end={s.ends[st.key]} waiting={s.fixing?.key === st.key} startedAt={s.fixing?.key === st.key ? s.fixing.startedAt : 0} {now}
              verifying={s.verifying === st.action && s.ends[st.key]?.outcome === 'done'}
              primary={st.kind === 'port' && here} disabled={busy || (st.kind === 'port' && !portOk(s.port.value))} why={busy ? '' : st.kind === 'port' ? T.portNeed : ''}
              onRun={() => run(st)} onCancel={() => doctor.cancelWait()} onCheck={() => void doctor.checkNow()} />
          {:else if st.does}<p class="dc-see">{st.does}</p>{/if}
        {/if}
      </li>
    {/if}
  {/each}
</ol>

<style>
  .dc-steps { list-style: none; margin: 0; padding: 0; display: grid; gap: 12px; font-size: 14px; }
  .dc-step { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); padding: 14px 16px 14px 56px; position: relative; display: grid; gap: 8px; }
  .dc-n { position: absolute; left: 16px; top: 14px; width: 28px; height: 28px; border-radius: 50%; border: 1.5px solid var(--text-2); display: grid; place-items: center; font-weight: 600; font-size: 13px; color: var(--text); }
  .later .dc-n { border-style: dashed; color: var(--text-2); }
  .later { background: transparent; }
  .is-done { display: flex; align-items: center; gap: 12px; padding: 10px 14px; opacity: .9; }
  .is-done .dc-n.ok { background: var(--tone-ok); border-color: var(--tone-ok); color: var(--bg); position: static; flex: none; }
  .dc-st { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .dc-st b { font-size: 15px; font-weight: 600; }
  .dc-where { display: inline-flex; align-items: center; gap: 6px; font-size: 12px; font-weight: 500; color: var(--text); padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-2); }
  .dc-see, .dc-tiny { margin: 0; font-size: 13px; color: var(--text-2); }
  .dc-tiny { font-size: 12px; }
</style>
