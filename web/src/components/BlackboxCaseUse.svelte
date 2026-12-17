<script lang="ts">
  import { app } from '../lib/appState.svelte';
  import { caseUse, stopUsingInCase, useInCase, type CaseUse } from '../lib/blackboxCase';
  import { caseUseApi } from '../lib/blackboxCaseApi';
  import { believedState, getCaseView } from '../lib/cases';
  import { BlackboxError, refusalText, type BlackboxItem } from '../lib/blackbox';
  import { BB_REFUSAL, BB_TEXT as T } from '../lib/copy/blackboxCopy';
  import { onMount } from 'svelte';

  // Add this Blackbox to the case being worked in, so Step 9 reads it. The tag holds the Blackbox name and nothing else.
  let { item }: { item: BlackboxItem } = $props();

  const caseId = $derived(app.activeCaseId);
  // Not placed, Not found and Unreachable read nothing now, so adding them to a case would only give an empty Step 9.
  const placed = $derived(item.state.state !== 'not-placed');
  const readable = $derived(placed && item.state.state !== 'unreachable' && item.state.state !== 'not-found');
  let use = $state<CaseUse | null>(null);
  let busy = $state('');
  let note = $state('');
  let problem = $state('');
  // The case is closed: the server refuses any change to its tags, so the buttons are off up front (D-B-46).
  let caseClosed = $state(false);
  let refreshFailed = $state(false);
  const closed = $derived(!!caseId && caseClosed);

  onMount(() => { void refresh(); });

  // The case calls fail with their own words or with a plain Error. A Blackbox refusal gets its cause and next step;
  // a plain Error keeps its cause and gets the next step added; with no cause the whole sentence is the fallback.
  function caseProblem(error: unknown): string {
    if (error instanceof BlackboxError) return refusalText(error, BB_REFUSAL);
    return error instanceof Error && error.message ? error.message + ' ' + T.caseUseNext : T.caseUseFailed;
  }
  async function refresh() {
    if (!caseId) { use = null; caseClosed = false; return; }
    busy = T.caseUseChecking;
    refreshFailed = false;
    problem = '';
    try {
      const [tags, view] = await Promise.all([caseUseApi.listTags(caseId), getCaseView(caseId).catch(() => null)]);
      use = caseUse(tags, item.name);
      caseClosed = view ? believedState(view) === 'closed' : false;
    } catch (error) {
      use = null;
      problem = caseProblem(error);
      refreshFailed = true;
    } finally {
      busy = '';
    }
  }
  async function run(change: () => Promise<CaseUse>, done: string) {
    if (busy || !caseId) return;
    busy = T.caseUseChecking;
    note = '';
    problem = '';
    try {
      use = await change();
      note = done;
    } catch (error) {
      problem = caseProblem(error);
    } finally {
      busy = '';
    }
  }
  const add = () => run(() => useInCase(caseUseApi, caseId, item.name), T.caseUseAdded);
  const remove = () => run(() => stopUsingInCase(caseUseApi, caseId, item.name), T.caseUseRemoved);
</script>

<section class="bb-case" aria-label={T.caseUseTitle}>
  <h3>{T.caseUseTitle}</h3>
  <p class="bb-note">{T.caseUseIntro}</p>
  {#if !caseId}
    <p class="bb-note">{T.caseUseNoCase}</p>
  {:else if !placed}
    <p class="bb-note">{T.caseUseNotPlaced}</p>
  {:else if !readable && use?.state !== 'this'}
    <p class="bb-note">{T.caseUseNotReadable}</p>
  {:else if use?.state === 'this'}
    {#if !note}<p>{T.caseUseOn}</p>{/if}
  {:else if use?.state === 'other'}
    <p>{T.caseUseOther(use.name)}</p>
  {/if}
  {#if closed}<p class="bb-note">{T.caseUseClosed}</p>{/if}
  <div>
    {#if busy}<p class="bb-note" role="status">{busy}</p>{/if}
    {#if note}<p class="bb-ok" role="status">{note}</p>{/if}
    {#if problem}<div class="inline-error" role="alert">{problem}</div>{/if}
  </div>
  <div class="bb-actions">
    {#if refreshFailed}
      <button type="button" class="secondary-button" data-case-use-retry disabled={!!busy} onclick={refresh}>{T.caseUseRetry}</button>
    {/if}
    {#if use?.state === 'this'}
      <button type="button" class="secondary-button" data-case-use-stop disabled={!!busy || closed} onclick={remove}>{T.caseUseStop}</button>
    {:else}
      <button type="button" class="secondary-button" data-case-use-add disabled={!!busy || !caseId || !readable || closed || use?.state === 'other'} onclick={add}>{T.caseUseButton}</button>
    {/if}
  </div>
</section>

<style>
  .bb-case { display: grid; gap: var(--space-2); padding-top: var(--space-3); border-top: 1px solid var(--line); min-width: 0; }
  .bb-case h3 { margin: 0; font-size: 14px; font-weight: 600; }
  .bb-case p { margin: 0; font-size: 13px; line-height: 1.5; overflow-wrap: anywhere; }
  .bb-case p.bb-note { font-size: 12px; }
</style>
