<script lang="ts">
  import { tick } from 'svelte';
  import { app, closeSidePanel, openCase, openTracing } from '../../lib/appState.svelte';
  import { believedState, listCases, type CaseInfo } from '../../lib/cases';
  import { ackLabelFor, GATING_BANNER } from '../../lib/copy/importCopy';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { addTimeline, checkTimeline, type TimelineChoice } from '../../lib/serversTimeline';
  import CopyDialog from './CopyDialog.svelte';

  let { flow }: { flow: ServersFlow } = $props();
  let dialog = $state<HTMLDialogElement>();
  let picker = $state<HTMLSelectElement>();
  let openButton = $state<HTMLButtonElement>();
  let cases = $state<CaseInfo[]>([]);
  let choices = $state<TimelineChoice[]>([]);
  let selected = $state<string[]>([]);
  let caseId = $state('');
  let loading = $state(false);
  let saving = $state(false);
  let acknowledged = $state(false);
  let problem = $state('');
  let addedTo = $state('');
  let receipt = $state('');
  let skipped = $state<{ name: string; reason: string }[]>([]);
  let call: AbortController | undefined;

  const groups = $derived(flow.copiedGroups);
  const picked = $derived(choices.filter((choice) => selected.includes(choice.group.target.key)));
  const logs = $derived(picked.reduce((count, choice) => count + choice.logs.length, 0));
  const canAdd = $derived(!loading && !saving && picked.length > 0 && (!logs || acknowledged));

  function resetCheck() {
    call?.abort();
    choices = []; selected = []; acknowledged = false; problem = ''; skipped = []; addedTo = '';
    return call = new AbortController();
  }

  async function check(call: AbortController) {
    if (!caseId) return;
    const result = await checkTimeline(groups, caseId, call.signal);
    if (call.signal.aborted) return;
    choices = result;
    const box = result.find((c) => c.box);
    selected = result.filter((c) => c.logs.length || c === box).map((c) => c.group.target.key);
  }

  async function chooseCase() {
    const request = resetCheck();
    loading = true;
    try { await check(request); }
    catch (e) { if (!request.signal.aborted) problem = e instanceof Error ? e.message : T.landNoSources; }
    finally { if (!request.signal.aborted) loading = false; }
  }

  async function show() {
    const request = resetCheck();
    cases = []; caseId = ''; loading = true;
    dialog?.showModal();
    try {
      const available = await listCases(request.signal);
      if (request.signal.aborted) return;
      cases = available.filter((c) => believedState(c) === 'open' && !c.keyLocked);
      caseId = cases.find((c) => c.id === (flow.caseId || app.activeCaseId))?.id ?? cases[0]?.id ?? '';
      await tick();
      picker?.focus();
      await check(request);
    } catch (e) { if (!request.signal.aborted) problem = e instanceof Error ? e.message : T.landNoSources; }
    finally { if (!request.signal.aborted) loading = false; }
  }

  function toggle(choice: TimelineChoice, on: boolean) {
    const key = choice.group.target.key;
    if (!on) selected = selected.filter((id) => id !== key);
    else {
      if (choice.box) selected = selected.filter((id) => !choices.some((c) => c.box && c.group.target.key === id));
      selected = [...selected, key];
    }
    acknowledged = false;
  }

  async function add(event: SubmitEvent) {
    event.preventDefault();
    if (!canAdd) return;
    saving = true; problem = ''; skipped = [];
    try {
      const result = await addTimeline(picked, caseId);
      skipped = result.problems;
      if (result.added) {
        addedTo = T.landAdded(cases.find((c) => c.id === caseId)?.title ?? '');
        receipt = addedTo;
        await tick();
        openButton?.focus();
      }
    } finally { saving = false; }
  }

  async function viewTimeline() {
    dialog?.close();
    await closeSidePanel();
    if (app.activeCaseId !== caseId || app.screen !== 'case') openCase(caseId);
    openTracing();
  }

  $effect(() => () => call?.abort());
</script>

<button type="button" class="secondary-button" aria-haspopup="dialog" disabled={!groups.length} onclick={show}>{T.landTimeline}</button>
{#if receipt}<p class="sv-note receipt" role="status">{receipt}</p>{/if}
<CopyDialog title={addedTo || T.landTimeline} bind:dialog sheet busy={saving} onclose={() => { if (!dialog?.open) call?.abort(); }}>
  {#if addedTo}
    <button type="button" class="primary-button done" bind:this={openButton} onclick={viewTimeline}>{T.landOpenTimeline}</button>
  {:else}
    <form class="sv-form" onsubmit={add}>
      {#if cases.length}
        <label class="sv-field">
          <span>{T.landCase}</span>
          <select bind:this={picker} bind:value={caseId} disabled={saving} onchange={chooseCase}>
            {#each cases as item (item.id)}<option value={item.id}>{item.title}</option>{/each}
          </select>
          <small>{T.landCaseHint}</small>
        </label>
      {:else if !loading && !problem}
        <p class="sv-note">{T.landNoCase}</p>
      {/if}
      <div role="status">
        {#if loading}<p class="sv-note">{T.landChecking}</p>
        {:else if saving}<p class="sv-note">{T.landAdding}</p>{/if}
      </div>
      {#each choices as choice (choice.group.target.key)}
        <div class="choice">
          <label class="sv-check">
            <input type="checkbox" checked={selected.includes(choice.group.target.key)} disabled={saving || (!choice.box && !choice.logs.length)}
              onchange={(event) => toggle(choice, event.currentTarget.checked)} />
            {choice.group.target.label} <span class="sv-sub">{choice.group.target.machine}</span>
          </label>
          {#if choice.box}<p class="sv-note" data-testid="sv-timeline-set">{choice.box.name}</p>{/if}
          {#if choice.problem}<p class="sv-note">{choice.problem}</p>
          {:else if !choice.box}
            <p class="sv-note">{T.landLogsReady(choice.logs.length, choice.group.files.length)}</p>
            {#if choice.logs.length < choice.group.files.length}<p class="sv-note">{T.landLogsUnavailable(choice.group.files.length - choice.logs.length)}</p>{/if}
          {/if}
        </div>
      {/each}
      {#if logs}
        <p class="sv-note">{GATING_BANNER}</p>
        <label class="sv-check"><input type="checkbox" bind:checked={acknowledged} disabled={saving} /> {ackLabelFor(logs)}</label>
      {/if}
      {#if problem}<p class="sv-bad" role="alert">{problem}</p>{/if}
      <div><button type="submit" class="primary-button" disabled={!canAdd}>{T.landAdd}</button></div>
    </form>
  {/if}
  {#if skipped.length}
    <ul>
      {#each skipped as file}
        <li class="sv-note"><b>{file.name}</b> {file.reason}</li>
      {/each}
    </ul>
  {/if}
</CopyDialog>

<style>
  .sv-form, .done { margin-top: var(--space-4); }
  .choice { display: grid; gap: var(--space-1); }
  .choice label { min-height: 32px; cursor: pointer; }
  .receipt { flex-basis: 100%; order: 1; }
  @media (max-width: 600px) { .choice label { min-height: 44px; } }
</style>
