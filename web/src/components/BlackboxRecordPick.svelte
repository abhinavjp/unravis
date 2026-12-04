<script lang="ts">
  import { BlackboxError, blackboxApi, refusalText } from '../lib/blackbox';
  import { loadItemsOnce } from '../lib/blackboxItemsApi';
  import { describeSelection, type Area, type Catalog, type Selection } from '../lib/blackboxChecks';
  import { heldIds, recordRequestOf, sameTicks, selectionFromRecord } from '../lib/blackboxPicker';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { CK_TEXT as T } from '../lib/copy/blackboxChecksCopy';
  import RecordPicker from './blackboxChecks/RecordPicker.svelte';

  // The "What to record" panel on the Open status screens (BBCK-1, BBCK-2, BBCK-6). It reads what is saved now from the record route, draws the same
  // RecordPicker the Place a Blackbox pop-up draws, and saves only when the owner presses Save. A save sends settings only: which boxes are ticked
  // on top of a starting point. No password, query text or connection detail is ever part of it. The recorder checks the connection first.
  let { area, bare = false, dirty = $bindable(false), onSaved }: {
    area: Area;
    /** True inside a pop-up that already has its own heading: no fold-out, no "Now:" chip. */
    bare?: boolean;
    dirty?: boolean;
    onSaved?: () => void;
  } = $props();

  let catalog = $state<Catalog | null>(null);
  let saved = $state<Selection | null>(null);
  let draft = $state<Selection | null>(null);
  let loadError = $state('');
  let tries = $state(0);
  let busy = $state(false);
  let message = $state('');
  let bad = $state(false);
  // The recorder could not reach the server to test the choice: Save anyway or Keep editing.
  let ask = $state(false);
  let open = $state(false);

  const isDirty = $derived(!!catalog && !!saved && !!draft && !sameTicks(catalog, area, saved, draft));
  $effect(() => { dirty = isDirty; });

  const shortOf = (c: Catalog, s: Selection): string => { const d = describeSelection(c, area, s); return T.short(d.label, d.changes); };
  const now = $derived(catalog && saved ? shortOf(catalog, saved) : '');

  $effect(() => {
    void tries;
    const abort = new AbortController();
    loadError = '';
    Promise.all([loadItemsOnce(abort.signal), blackboxApi.recordGet(area, abort.signal)]).then(([items, view]) => {
      if (!items.ok) { loadError = items.error; return; }
      catalog = items.catalog;
      saved = selectionFromRecord(items.catalog, area, view);
      draft = saved;
    }, (e: unknown) => { if (!abort.signal.aborted) loadError = refusalText(e, BB_REFUSAL); });
    return () => abort.abort();
  });

  function failure(e: unknown): { text: string; anyway: boolean } {
    const reason = e instanceof BlackboxError ? e.refusal.reason : '';
    if (reason === 'check-unreachable') return { text: T.saveAnywayAsk, anyway: true };
    if (reason === 'recorder-too-old') return { text: T.tooOld, anyway: false };
    if (reason === 'check-refused') return { text: T.refused, anyway: false };
    if (reason === 'config-unreadable') return { text: T.failed, anyway: false };
    return { text: (e instanceof BlackboxError ? refusalText(e, BB_REFUSAL) : '') || T.failed, anyway: false };
  }

  /** Saves the ticks. Returns true when nothing is left unsaved afterwards, so a caller that was about to close can go on. */
  export async function save(saveAnyway = false): Promise<boolean> {
    if (!catalog || !draft || busy) return false;
    if (!isDirty) return true;
    busy = true; bad = false; ask = false; message = '';
    try {
      const body = recordRequestOf(catalog, area, draft);
      const answer = await blackboxApi.recordSet(saveAnyway ? { ...body, saveAnyway: true } : body);
      // What the route says is saved now is what the screen shows; if that read fails the ticks just sent are the best answer there is.
      const view = await blackboxApi.recordGet(area).catch(() => null);
      saved = view ? selectionFromRecord(catalog, area, view) : draft;
      draft = saved;
      message = T.saved(shortOf(catalog, saved)) + (answer.savedUntested ? T.savedUntested : '');
      onSaved?.();
      return true;
    } catch (e) {
      const f = failure(e);
      bad = true; ask = f.anyway; message = f.text;
      return false;
    } finally { busy = false; }
  }

  function discard(): void {
    draft = saved; ask = false; bad = false; message = T.discarded;
  }

  function edited(next: Selection): void {
    draft = next; ask = false; bad = false; message = '';
  }
</script>

{#snippet body()}
  {#if catalog && draft}
    <RecordPicker {catalog} {area} selection={draft} onChange={edited} held={heldIds(area)} />
    {#if isDirty}
      <div class="bar" data-record-bar data-dirty="1">
        <span class="cue" data-record-cue>{T.notSavedYet}</span>
        {#if ask}
          <button type="button" class="primary-button" data-record-anyway disabled={busy} onclick={() => void save(true)}>{T.saveAnyway}</button>
          <button type="button" class="secondary-button" data-record-keep onclick={() => { ask = false; message = ''; }}>{T.keepEditing}</button>
        {:else}
          <button type="button" class="primary-button" data-record-save disabled={busy} onclick={() => void save()}>{busy ? T.saving : T.save}</button>
          <button type="button" class="secondary-button" data-record-discard disabled={busy} onclick={discard}>{T.discard}</button>
        {/if}
        <span class="msg" class:bad role={bad ? 'alert' : 'status'} data-record-message>{message}</span>
      </div>
    {:else}
      <div class="clean" data-record-bar data-dirty="0"><span class="msg" class:ok={!bad && message !== ''} class:bad role={bad ? 'alert' : 'status'} data-record-message>{message}</span></div>
    {/if}
  {:else if loadError}
    <div class="gate" role="alert" data-record-load-error>
      <p>{T.panelLoadFailed} {loadError}</p>
      <button type="button" class="secondary-button" data-record-retry onclick={() => (tries += 1)}>{T.tryAgain}</button>
    </div>
  {:else}
    <p class="gate" role="status" data-record-loading>{T.loading}</p>
  {/if}
{/snippet}

{#if bare}
  <div class="pick" data-record-pick={area}>{@render body()}</div>
{:else}
  <details class="cap" data-record-pick={area} bind:open>
    <summary>{T.panelTitle}{#if now} <span class="chip" data-record-now>{T.panelNow(now)}</span>{/if}</summary>
    <div class="pick">{@render body()}</div>
  </details>
{/if}

<style>
  .cap { margin-top: var(--space-3); border-top: 1px solid var(--line); padding-top: var(--space-3); min-width: 0; }
  summary { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-height: 40px; font-size: 14px; font-weight: 600; cursor: pointer; }
  summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .chip { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); overflow-wrap: anywhere; }
  .pick { display: grid; gap: var(--space-4); min-width: 0; margin-top: var(--space-3); }
  .bar, .clean { position: sticky; bottom: 0; z-index: 1; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3); min-height: 48px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .clean { border-color: transparent; background: transparent; padding-left: 0; }
  .cue { font-size: 13px; font-weight: 600; }
  .msg { font-size: 13px; overflow-wrap: anywhere; flex: 1 1 200px; }
  .msg.ok { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); font-weight: 600; }
  .msg.bad { color: var(--bad); font-weight: 600; }
  .primary-button, .secondary-button { min-height: 40px; }
  .gate { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
  .gate p { margin: 0 0 var(--space-2); overflow-wrap: anywhere; }
  @media (max-width: 600px) { .primary-button, .secondary-button { min-height: 44px; } }
</style>
