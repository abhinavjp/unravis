<script lang="ts">
  import { titleOf, type DoctorCheck } from '../lib/blackboxDoctor';
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';
  import Consent from './BlackboxDoctorConsent.svelte';

  /** "N checks were skipped": the full check with Windows approval (asked every time), or the copy command when this version cannot run it. */
  let { skipped, now, bare = false }: { skipped: DoctorCheck[]; now: number; bare?: boolean } = $props();
  const s = doctor.state;
  const names = $derived(skipped.map((c) => titleOf(c.id)).join(' and '));
  const fixing = $derived(s.fixing?.key === 'fullcheck');
</script>

<div class="dc-bundle" class:bare data-doctor-full>
  {#if !bare}<b>{T.skippedHead(skipped.length, names)}</b>{/if}
  <Consent id="fullcheck" consent={T.fullConsent} label={T.fullButton} cmd="unravis-blackbox doctor" where="admin" worked="It prints one line per check and the steps for anything not fine."
    canRun={s.fullCheck !== 'no'} notYet={T.fullNotBuilt} end={s.ends.fullcheck} waiting={fixing} startedAt={fixing ? s.fixing?.startedAt : 0} {now}
    disabled={!!s.fixing || !!s.verifying} onRun={() => void doctor.fullCheck()} onCancel={() => doctor.cancelWait()} onCheck={() => void doctor.checkNow()} />
</div>

<style>
  .dc-bundle { border-left: 3px solid var(--pending); padding: 10px 14px; background: var(--surface-2); display: grid; gap: 8px; font-size: 13px; }
  .dc-bundle.bare { border-left: 0; padding: 0; background: transparent; }
  .dc-bundle b { font-weight: 600; font-size: 14px; }
</style>
