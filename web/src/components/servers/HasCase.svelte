<script lang="ts">
  import { app } from '../../lib/appState.svelte';
  import { api } from '../../lib/api';
  import { parseWorkspace } from '../../lib/caseWorkspace';
  import { believedState, listCases, type CaseInfo } from '../../lib/cases';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { caseRangeProblem, formatUtc, rangeChoices, rangeLabel, type RangeChoice } from '../../lib/servers';

  let { flow, loading, changeBusy = $bindable(false), onChangeWindows }: { flow: ServersFlow; loading: boolean; changeBusy?: boolean; onChangeWindows: (id: string) => void } = $props();
  let cases = $state<CaseInfo[]>([]);
  let forCase = $state(false);
  let caseListBusy = $state(false);
  let caseListFailed = $state(false);
  let problem = $state('');
  let loadCall: AbortController | undefined;
  let changeCall: AbortController | undefined;

  const range = $derived(flow.caseRange());
  const choices = $derived(rangeChoices(range));
  const busy = $derived(loading || changeBusy);

  $effect(() => {
    forCase = !!flow.caseId;
  });
  $effect(() => {
    void loadCases();
    return () => { loadCall?.abort(); changeCall?.abort(); };
  });

  async function loadCases() {
    loadCall?.abort();
    const call = loadCall = new AbortController();
    caseListBusy = true;
    caseListFailed = false;
    try {
      const result = await listCases(call.signal);
      if (!call.signal.aborted) cases = result.filter((item) => believedState(item) === 'open' && !item.keyLocked);
    } catch {
      if (!call.signal.aborted) caseListFailed = true;
    } finally {
      if (!call.signal.aborted) caseListBusy = false;
    }
  }

  async function chooseCase(id: string) {
    const call = changeCall = new AbortController();
    changeBusy = true;
    problem = '';
    try {
      const windows = id && !(id === app.activeCaseId && (app.screen === 'case' || app.screen === 'running'))
        ? parseWorkspace(await api.caseWorkspace(id, call.signal))?.windows ?? null : null;
      if (!call.signal.aborted) await flow.setPurpose(id, windows);
    } catch {
      if (!call.signal.aborted) problem = T.hasCaseReadFailed;
    } finally {
      if (!call.signal.aborted) changeBusy = false;
    }
  }

  async function setForCase(on: boolean) {
    forCase = on;
    problem = '';
    if (!on && flow.caseId) await chooseCase('');
  }
</script>

<div class="sv-panel">
  <header>
    <h4>{T.hasWhyHeading}</h4><span class="sv-sp"></span>
    <div class="segmented" role="group" aria-label={T.hasWhyHeading}>
      <button type="button" aria-pressed={forCase} disabled={busy} onclick={() => setForCase(true)}>{T.hasForCase}</button>
      <button type="button" aria-pressed={!forCase} disabled={busy} onclick={() => setForCase(false)}>{T.hasNotForCase}</button>
    </div>
  </header>
  <div class="sv-in">
    {#if forCase}
      <label class="sv-field sv-inline">
        <span>{T.landCase}</span>
        <select disabled={busy || caseListBusy} value={flow.caseId}
          onchange={(event) => { const id = event.currentTarget.value; event.currentTarget.value = flow.caseId; void chooseCase(id); }}>
          <option value="" disabled>{T.hasChooseCase}</option>
          {#each cases as item (item.id)}<option value={item.id}>{item.title}</option>{/each}
          {#if flow.caseId && !cases.some((item) => item.id === flow.caseId)}
            <option value={flow.caseId}>{T.hasOpenCase}</option>
          {/if}
        </select>
      </label>
      {#if caseListBusy}<p class="sv-note" role="status">{T.hasCasesLoading}</p>
      {:else if caseListFailed}
        <p class="sv-bad" role="alert">{T.hasCasesFailed} <button type="button" class="quiet-button" onclick={loadCases}>{T.retry}</button></p>
      {:else if !flow.caseId && !cases.length}<p class="sv-note">{T.landNoCase}</p>{/if}
      {#if problem}<p class="sv-bad" role="alert">{problem}</p>{/if}
      {#if flow.caseId}
        {#if range.state === 'ok'}
          <dl class="sv-kv">
            <dt>{T.hasWindow}</dt><dd><b>{formatUtc(range.incident.start)} to {formatUtc(range.incident.end)} UTC</b></dd>
            <dt>{T.hasReference}</dt><dd><b>{formatUtc(range.comparison.start)} to {formatUtc(range.comparison.end)} UTC</b></dd>
          </dl>
          <p class="sv-note">{T.hasReadOnly}</p>
        {:else}<p class="sv-note">{caseRangeProblem(range)}</p>{/if}
        <div class="sv-actions"><button type="button" class="secondary-button" onclick={() => onChangeWindows(flow.caseId)} disabled={busy}>{T.hasCaseChange}</button></div>
      {/if}
    {:else}
      <p class="sv-note">{T.hasNotForCaseNote}</p>
    {/if}
    <p class="window">{T.hasPulledFor}: <strong>{flow.pullHours.length === 1 && flow.pullHours[0] !== null ? T.hasHours(flow.pullHours[0]) : T.hasPulledForValue}</strong></p>
    {#if flow.targets.length > 1}
      <label class="sv-field sv-inline"><span>{T.hasRangeAll}</span>
        <select disabled={busy} onchange={(event) => {
          const value = event.currentTarget.value;
          event.currentTarget.value = '';
          if (value) void flow.setAllRanges(value as RangeChoice);
        }}>
          <option value="">-</option>
          {#each choices as choice (choice)}<option value={choice}>{rangeLabel(choice)}</option>{/each}
        </select>
      </label>
    {/if}
  </div>
</div>

<style>
  .window { margin: 0; font-size: var(--fs-3); }
  .sv-inline { max-width: 360px; }
</style>
