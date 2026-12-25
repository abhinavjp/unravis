<script lang="ts">
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { DOC as T, STEP_WORDS } from '../lib/copy/blackboxDoctorCopy';
  import Consent from './BlackboxDoctorConsent.svelte';

  /**
   * "Still stuck?" after the same result twice: the recorder's own notes from the last 2 hours in one zip, saved after Windows approval
   * (the recordings folder and the recorder's settings are for administrators only, so an unelevated copy cannot work). Approved design:
   * docs/prototypes/blackbox-doctor-journey (the bundle block). Asked again on every press; it changes no settings.
   */
  let { now }: { now: number } = $props();
  const s = doctor.state;
  const W = STEP_WORDS.bundle;
  const waiting = $derived(s.fixing?.key === 'bundle');
</script>

<section class="dc-bundle" aria-label={W.title} data-doctor-bundle>
  <b>{T.bundleTitle}</b><span class="dc-tiny">{T.bundleNote}</span>
  <Consent id="bundle" consent={T.bundleConsent + ' ' + W.does} label={T.bundleButton} cmd="unravis-blackbox bundle --since 2h" where="admin" worked={W.worked}
    canRun={true} end={s.ends.bundle} {waiting} startedAt={waiting ? s.fixing?.startedAt : 0} {now}
    rechecks={false} stoppedNext={T.bundleStoppedNext} disabled={!!s.fixing || !!s.verifying} onRun={() => void doctor.saveBundle()} onCancel={() => doctor.cancelWait()} onCheck={() => void doctor.checkNow()} />
  {#if s.bundle && !waiting}<div class="dc-ok" role="status" data-doctor-bundle-saved><pre>{T.bundleWrote(s.bundle.path)}
{T.bundleSend}</pre><p>{T.bundleManifest}</p></div>{/if}
  <span class="dc-tiny">{T.bundleAdmin}</span>
</section>

<style>
  .dc-bundle { border-left: 3px solid var(--pending); padding: 10px 14px; background: var(--surface-2); display: grid; gap: 8px; font-size: 13px; }
  .dc-bundle b { font-weight: 600; font-size: 14px; }
  .dc-tiny { font-size: 12px; color: var(--text-2); }
  .dc-ok { padding: 8px 10px; border-left: 3px solid var(--tone-ok); background: var(--surface); }
  .dc-ok p { margin: 6px 0 0; font-size: 12px; }
  .dc-ok pre { margin: 0; font: 12px/1.5 var(--mono, ui-monospace, monospace); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
