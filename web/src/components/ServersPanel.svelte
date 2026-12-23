<script lang="ts">
  import HelpNote from './HelpNote.svelte';
  import { onDestroy, onMount } from 'svelte';
  import { app, closeSidePanel, openCase, openSidePanel, openTracing } from '../lib/appState.svelte';
  import { SV_TEXT as T } from '../lib/copy/serversCopy';
  import { failureFix, failureText } from '../lib/servers';
  import { ServersFlow } from '../lib/serversFlow.svelte';
  import ServersPage from './servers/ServersPage.svelte';
  import ConnectStep from './servers/ConnectStep.svelte';
  import TrustStep from './servers/TrustStep.svelte';
  import PickStep from './servers/PickStep.svelte';
  import ReachStep from './servers/ReachStep.svelte';
  import HasStep from './servers/HasStep.svelte';
  import PullStep from './servers/PullStep.svelte';
  import LandStep from './servers/LandStep.svelte';

  // The Servers screen: get Blackbox recordings and logs from a remote server through a Salt master. Everything on it comes from the
  // backend. The case's time windows are read from the case and are never written here.
  let { onClose }: { onClose: () => void } = $props();

  const inCase = $derived(!!app.activeCaseId && (app.screen === 'case' || app.screen === 'running'));
  const flow = new ServersFlow({
    activeCaseId: () => inCase ? app.activeCaseId : '',
    windows: () => inCase ? app.savedWindows : null,
    now: () => Date.now()
  });
  const fix = $derived(flow.error ? failureFix(flow.error.reason) : 'none');

  onMount(() => { void flow.load(); });
  onDestroy(() => flow.dispose());

  async function changeWindows(id: string) {
    await closeSidePanel();
    if (app.screen !== 'case' || app.activeCaseId !== id) openCase(id);
    openTracing();
  }

  async function openBlackbox() {
    await closeSidePanel();
    openSidePanel('blackbox');
  }

  function applyFix() {
    if (fix === 'trust') { flow.go('trust'); void flow.fetchKeys(); }
    else if (fix === 'connect') { flow.go('connect'); flow.needSecret = !!flow.server; }
    else if (fix === 'folders') flow.go('reach');
    else if (fix === 'machines') flow.go('pick');
  }

  const fixLabel = $derived(fix === 'trust' ? T.fixTrust : fix === 'connect' ? T.fixConnect : fix === 'folders' ? T.fixFolders : fix === 'machines' ? T.fixMachines : '');
</script>

<ServersPage {inCase} step={flow.step} running={flow.running} onStep={(step) => step === 'has' ? void flow.getMore() : flow.go(step)} {onClose}>
  <HelpNote id="servers" />
  {#if flow.error}
    <div class="notice" role="alert">
      <p>{failureText(flow.error)}</p>
      {#if fixLabel}<button type="button" class="secondary-button" onclick={applyFix}>{fixLabel}</button>{/if}
    </div>
  {/if}

  <svelte:boundary onerror={(error) => console.error(error)}>
  {#if flow.step === 'connect'}
    <ConnectStep {flow} />
  {:else if flow.step === 'trust'}
    <TrustStep {flow} />
  {:else if flow.step === 'pick'}
    <PickStep {flow} />
  {:else if flow.step === 'reach'}
    <ReachStep {flow} />
  {:else if flow.step === 'has'}
    <HasStep {flow} onChangeWindows={changeWindows} />
  {:else if flow.step === 'pull'}
    <PullStep {flow} />
  {:else}
    <LandStep {flow} onOpenBlackbox={openBlackbox} />
  {/if}
  {#snippet failed(_error, reset)}
    <div class="notice" role="alert">
      <p>{T.stepCrashed}</p>
      <button type="button" class="secondary-button" onclick={() => { reset(); if (flow.step === 'pick') void flow.loadMachines(); }}>{T.retry}</button>
    </div>
  {/snippet}
  </svelte:boundary>
</ServersPage>

<style>
  .notice { display: grid; gap: var(--space-2); }
  .notice p { margin: 0; }
</style>
