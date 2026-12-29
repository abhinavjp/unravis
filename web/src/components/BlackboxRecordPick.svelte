<script module lang="ts">
  /** Which "What to record" folds the person left open on the status screens, so coming back to a card finds it as it was left. */
  const leftOpen: Record<string, boolean> = {};
</script>

<script lang="ts">
  import { restartGate } from '../lib/blackboxRestartGate.svelte';
  import RestartWhy from './BlackboxRestartWhy.svelte';
  import { tick, untrack } from 'svelte';
  import { BlackboxError, blackboxApi, refusalText, type Settings } from '../lib/blackbox';
  import { loadItemsOnce } from '../lib/blackboxItemsApi';
  import { queryTextLine } from '../lib/blackboxSql';
  import { counterState, describeSelection, queryTextNeedsConsent, type Area, type CatalogItem, type Catalog, type Selection } from '../lib/blackboxChecks';
  import { heldIds, recordRequestOf, sameTicks, selectionFromRecord } from '../lib/blackboxPicker';
  import { LV, levelOf, recorderTooOldForLevels, scopeChanged } from '../lib/blackboxLevels';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { CK_TEXT as T } from '../lib/copy/blackboxChecksCopy';
  import { captureLines, captureProblem, DEFAULT_LOG_FOLDER, settingsWithCapture, type RecorderFields } from '../lib/blackboxStatusCapture';
  import { CAPTURE as C } from '../lib/copy/blackboxCaptureCopy';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import Field from './BlackboxStatusField.svelte';
  import RecordPicker from './BlackboxStatusRecordPicker.svelte';

  // The "What to record" panel on the Open status screens (BBCK-1, BBCK-2, BBCK-6). It reads what is saved now from the record route, draws the same
  // RecordPicker the Place a Blackbox pop-up draws, and saves only when the owner presses Save. A save sends settings only: which boxes are ticked
  // on top of a starting point. No password, query text or connection detail is ever part of it. The recorder checks the connection first.
  let { area, bare = false, dirty = $bindable(false), onSaved, settings, ask: leaveAsk = false, initiallyOpen = false, remember = false }: {
    area: Area;
    /** True inside a pop-up that already has its own heading: no fold-out, no "Now:" chip. */
    bare?: boolean;
    dirty?: boolean;
    onSaved?: () => void;
    settings?: Settings;
    ask?: boolean;
    initiallyOpen?: boolean;
    /** Keep the fold as the person left it when the card is opened again (status screens only). */
    remember?: boolean;
  } = $props();

  let catalog = $state<Catalog | null>(null);
  let saved = $state<Selection | null>(null);
  let draft = $state<Selection | null>(null);
  /** What the server said about the load of what is saved now (BL-1195, BL-1203). Empty when it said nothing. */
  let loadWarning = $state('');
  let loadError = $state('');
  let tries = $state(0);
  let busy = $state(false);
  let message = $state('');
  let bad = $state(false);
  // The recorder could not reach the server to test the choice: Save anyway or Keep editing.
  let ask = $state(false);
  let opened = $state(untrack(() => remember && !!leftOpen[area]));
  $effect(() => { if (remember) leftOpen[area] = opened; });
  /** Bumped when the picker starts over (a save or a discard), so its own notes (the tie line and Undo) go with the old choice. */
  let fresh = $state(0);
  let fields = $state<RecorderFields>({ every: 15, folders: DEFAULT_LOG_FOLDER, counters: '' });
  let savedFields = $state<RecorderFields>(untrack(() => ({ ...fields })));
  let counters = $state<string[]>();
  let previousFields: RecorderFields | undefined;
  // The level picker (BL-1018): an older recorder cannot read the level, so the picker says so and offers the update.
  let scopeOld = $state(false);
  let updateNote = $state('');
  // A save that unticks IIS request logs on an old recorder is refused (BL-1219): the save bar offers the update next to the words.
  let iisOld = $state(false);
  $effect(() => {
    void tries;
    if (area !== 'recorder') return;
    const abort = new AbortController();
    void blackboxApi.thisPc().then((pc) => { if (!abort.signal.aborted) scopeOld = pc.installed && recorderTooOldForLevels(pc.recorderCapabilities); }).catch(() => {});
    return () => abort.abort();
  });
  async function updateRecorder(): Promise<void> {
    updateNote = LV.updating;
    try {
      await blackboxApi.updateThisPc();
      const pc = await blackboxApi.thisPc();
      scopeOld = pc.installed && recorderTooOldForLevels(pc.recorderCapabilities);
      updateNote = scopeOld ? LV.updateFailed : LV.updated;
      // The button is gone once the recorder is new enough: put the keyboard on the chosen level so it is not dropped onto the page.
      if (!scopeOld) { await tick(); document.querySelector<HTMLInputElement>('[data-levels] input[data-level]:checked, [data-levels] input[data-level]')?.focus(); }
    } catch { updateNote = LV.updateFailed; }
  }
  async function updateForIisLog(): Promise<void> {
    busy = true; message = LV.updating; bad = false;
    try {
      await blackboxApi.updateThisPc();
      iisOld = false; message = LV.updated;
    } catch { bad = true; message = LV.updateFailed; } finally { busy = false; }
  }
  const isRecorder = $derived(area === 'recorder' && !!settings);
  const extras = $derived(isRecorder ? Number(fields.every !== 15) + Number(captureLines(fields.folders).join('\n') !== DEFAULT_LOG_FOLDER) : 0);
  let fieldError = $state<'folders' | 'counters' | null>(null);
  $effect(() => { if (initiallyOpen) opened = true; });
  $effect(() => {
    if (!settings || area !== 'recorder') return;
    const next = { every: settings.intervalSeconds, folders: settings.logPaths.join('\n'), counters: (settings.counters?.extra ?? []).join('\n') };
    if (JSON.stringify(next) === JSON.stringify(untrack(() => savedFields))) return;
    savedFields = next;
    fields = { ...next };
  });

  const isDirty = $derived(!!catalog && !!saved && !!draft && (!sameTicks(catalog, area, saved, draft) || area === 'recorder' && scopeChanged(saved, draft) || area === 'sql' && !!draft.ticks.qtext && saved.textSize !== draft.textSize || saved.pinned !== draft.pinned || isRecorder && JSON.stringify(fields) !== JSON.stringify(savedFields)));
  $effect(() => { dirty = isDirty; });

  const shortOf = (c: Catalog, s: Selection): string => { const d = describeSelection(c, area, s); return area === 'recorder' && settings ? C.recorderShort(savedFields.every !== 15 || captureLines(savedFields.folders).join('\n') !== DEFAULT_LOG_FOLDER ? T.custom : d.label, savedFields.every) : area === 'sql' && d.pick === 'custom' ? C.sqlShort(counterState(c, area, s).on, c.areas.sql.items.filter((i) => i.kind === 'check' && s.ticks[i.id]).length) : d.label; };
  const now = $derived(catalog && saved ? shortOf(catalog, saved) : '');

  $effect(() => {
    void tries;
    const abort = new AbortController();
    loadError = '';
    if (area === 'recorder') {
      void blackboxApi.recordGet('sql', abort.signal).then((view) => { if (!abort.signal.aborted) counters = view.selected; }).catch(() => {});
    }
    Promise.all([loadItemsOnce(abort.signal), blackboxApi.recordGet(area, abort.signal)]).then(([items, view]) => {
      // An answer for a read that was replaced (another area, or Try again) must not overwrite the newer choice.
      if (abort.signal.aborted) return;
      if (!items.ok) { loadError = items.error; return; }
      catalog = items.catalog;
      saved = selectionFromRecord(items.catalog, area, view);
      loadWarning = view.loadWarning ?? '';
      draft = saved;
    }, (e: unknown) => { if (!abort.signal.aborted) loadError = refusalText(e, BB_REFUSAL); });
    return () => abort.abort();
  });

  function failure(e: unknown): { text: string; anyway: boolean } {
    const reason = e instanceof BlackboxError ? e.refusal.reason : '';
    if (reason === 'check-unreachable') return { text: T.saveAnywayAsk, anyway: true };
    if (reason === 'recorder-too-old' && e instanceof BlackboxError && e.refusal.what === T.iisLogOld) { iisOld = true; return { text: T.iisLogOld, anyway: false }; }
    if (reason === 'recorder-too-old') { if (area === 'recorder' && saved && draft && scopeChanged(saved, draft)) { scopeOld = true; return { text: LV.tooOld, anyway: false }; } return { text: T.tooOld, anyway: false }; }
    if (reason === 'check-refused') return { text: T.refused, anyway: false };
    if (reason === 'config-unreadable') return { text: T.failed, anyway: false };
    return { text: (e instanceof BlackboxError ? refusalText(e, BB_REFUSAL) : '') || T.failed, anyway: false };
  }

  /** Saves the ticks. Returns true when nothing is left unsaved afterwards, so a caller that was about to close can go on. */
  export async function save(saveAnyway = false): Promise<boolean> {
    if (!catalog || !draft || busy) return false;
    if (!isDirty) return true;
    if (isRecorder) {
      fieldError = captureProblem(draft, fields);
      if (fieldError) {
        opened = true;
        message = T.notSaved;
        bad = true;
        await tick();
        document.getElementById('p-' + fieldError)?.focus();
        return false;
      }
    }
    // Query text is kept only after the person pressed "Keep query text": the server refuses the tick without it, so the page does not ask it to.
    if (queryTextNeedsConsent(area, draft)) { opened = true; bad = true; ask = false; message = T.textNeedsConsent; return false; }
    busy = true; bad = false; ask = false; iisOld = false; message = '';
    try {
      const wasText = area === 'sql' && !!saved?.ticks.qtext;
      const wasPl = !!saved?.ticks.processes, wasLevel = saved ? levelOf(saved) : 'top10', levelMoved = area === 'recorder' && !!saved && scopeChanged(saved, draft);
      // The route puts the level back to Top 10 whenever a starting point is sent, so the recorder's level always goes with the request.
      const body = { ...recordRequestOf(catalog, area, draft), ...(area === 'recorder' ? { processScope: levelOf(draft) } : {}) };
      const changedFields = JSON.stringify(fields) !== JSON.stringify(savedFields);
      const customCounters = area === 'recorder' && !!draft.ticks.counters !== !!saved?.ticks.counters;
      const answer = isRecorder && (changedFields || customCounters)
        ? await blackboxApi.thisPc().then((found) => {
            if (!found.settings || !draft || !catalog) throw new Error(T.failed);
            return blackboxApi.apply(settingsWithCapture(catalog, found.settings, draft, fields));
          }).then(() => ({ savedUntested: false }))
        : await blackboxApi.recordSet(saveAnyway ? { ...body, saveAnyway: true } : body);
      if (isRecorder) savedFields = { ...fields };
      // What the route says is saved now is what the screen shows; if that read fails the ticks just sent are the best answer there is.
      const view = await blackboxApi.recordGet(area).catch(() => null);
      saved = view ? selectionFromRecord(catalog, area, view) : draft;
      loadWarning = view?.loadWarning ?? '';
      draft = saved;
      fresh += 1;
      // What the recorder now says it can do decides the words about text that was already kept; a failed read just gives the older words.
      const textLine = area === 'sql' ? queryTextLine(wasText, !!saved.ticks.qtext, await blackboxApi.thisPc().catch(() => undefined)) : '';
      const levelLine = area !== 'recorder' ? '' : wasPl && !saved.ticks.processes ? ' ' + LV.listOff : levelMoved ? ' ' + LV.savedStrip(wasLevel, levelOf(saved)) : '';
      message = T.saved(shortOf(catalog, saved)) + levelLine + (answer.savedUntested ? T.savedUntested : '') + (textLine ? ' ' + textLine : '');
      await onSaved?.();
      return true;
    } catch (e) {
      const f = failure(e);
      bad = true; ask = f.anyway; message = f.text;
      return false;
    } finally { busy = false; }
  }

  export function discard(): void {
    draft = saved; fields = { ...savedFields }; fieldError = null; ask = false; iisOld = false; bad = false; message = T.discarded; fresh += 1;
  }

  function edited(next: Selection): void {
    draft = next; ask = false; iisOld = false; bad = false; message = '';
  }
</script>

{#snippet extra(item: CatalogItem)}
  {#if item.id === 'logsCatalogue'}
    <label for="p-folders">{C.folders}</label>
    <textarea id="p-folders" rows="3" spellcheck={false} autocomplete="off" aria-describedby="h-p-folders e-p-folders" aria-invalid={fieldError === 'folders'} bind:value={fields.folders} oninput={() => { fieldError = null; message = ''; }}></textarea>
    <span class="hint" id="h-p-folders">{C.foldersHint(DEFAULT_LOG_FOLDER)}</span><span class="f-err" id="e-p-folders" hidden={fieldError !== 'folders'}>{C.foldersError}</span>
  {:else if item.id === 'counters'}
    <label for="p-counters">{C.counters}</label>
    <textarea id="p-counters" rows="3" spellcheck={false} autocomplete="off" aria-describedby="h-p-counters e-p-counters" aria-invalid={fieldError === 'counters'} bind:value={fields.counters} oninput={() => { fieldError = null; message = ''; }}></textarea>
    <span class="hint" id="h-p-counters">{C.countersHint}</span><span class="f-err" id="e-p-counters" hidden={fieldError !== 'counters'}>{C.countersError}</span>
  {/if}
{/snippet}

{#snippet body()}
  {#if catalog && draft}
    {#key fresh}<RecordPicker {catalog} {area} {loadWarning} selection={draft} onChange={edited} held={isRecorder ? [] : heldIds(area)}
      extra={isRecorder ? extra : undefined} {extras} counters={counters?.filter((id) => catalog?.areas.sql.items.some((i) => i.kind === 'counter' && i.id === id))}
      counterLines={captureLines(fields.counters).length > 0} savedScope={saved?.processScope} {scopeOld} {updateNote} onUpdateRecorder={() => void updateRecorder()}
      onReset={() => { if (isRecorder) { previousFields = { ...fields }; fields = { ...fields, every: 15, folders: DEFAULT_LOG_FOLDER }; } }}
      onUndo={() => { if (previousFields) { fields = previousFields; previousFields = undefined; } }}>
      {#snippet tail()}
      {#if isRecorder}<Field id="p-every" label={C.every} value={String(fields.every)} options={[5, 15, 30, 60].map((n) => [String(n), C.everyValue(n)])} hint={C.everyHint}
    onchange={(value) => { fields.every = Number(value); message = ''; }} />{/if}
      {/snippet}
    </RecordPicker>{/key}
    {#if isDirty}
      <div class="pbar" id="cap-bar" data-record-bar data-dirty="1">
        <span class="cue" data-record-cue>{leaveAsk ? DETAIL.answerAsk : T.notSavedYet}</span>
        {#if area === 'recorder' && saved && draft && scopeChanged(saved, draft)}<span class="chg" data-record-changed>{LV.changed(levelOf(saved), levelOf(draft))}.</span>{/if}
        {#if leaveAsk}{:else if ask}
          <button type="button" class="primary-button" data-record-anyway disabled={busy || !!restartGate.reason} onclick={() => void save(true)}>{T.saveAnyway}</button>
          <button type="button" class="secondary-button" data-record-keep onclick={() => { ask = false; message = ''; }}>{T.keepEditing}</button>
        {:else}
          <button type="button" class="btn primary" data-record-save data-act="cap-save" data-key="cap-save" disabled={busy || !!restartGate.reason} aria-describedby={restartGate.reason ? 'rst-why-rec' : undefined} onclick={() => void save()}>{busy ? T.saving : DETAIL.saveRestart}</button>
          <RestartWhy id="rst-why-rec" />
          {#if iisOld}<button type="button" class="btn" data-record-update disabled={busy} onclick={() => void updateForIisLog()}>{LV.updateButton}</button>{/if}
          <button type="button" class="btn" data-record-discard data-act="cap-discard" data-key="cap-discard" disabled={busy} onclick={discard}>{T.discard}</button>
        {/if}
        <span class="cap-status msg" class:bad role={bad ? 'alert' : 'status'} data-record-message>{message}</span>
      </div>
    {:else}
      <div class="cap-clean" id="cap-bar" data-record-bar data-dirty="0"><span class="cap-status" class:good={!bad && message !== ''} class:bad role={bad ? 'alert' : 'status'} data-record-message>{message}</span></div>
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
  <details class="cap" id="cap" data-cap={area} data-record-pick={area} bind:open={opened}>
    <summary>{T.panelTitle}{#if now}{' '}<span class="chip" data-record-now>{T.panelNow(now)}</span>{/if}</summary>
    <div class="cap-body" id="cap-body">{@render body()}</div>
  </details>
{/if}

<style>
  .chip { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); overflow-wrap: anywhere; }
  .pick { display: grid; gap: var(--space-4); min-width: 0; margin-top: var(--space-3); }
  .cue { font-size: 13px; font-weight: 600; }
  .chg { flex: 1 1 100%; font-size: 13px; color: var(--text); }
  .msg { font-size: 13px; overflow-wrap: anywhere; flex: 1 1 200px; }
  .msg.ok { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); font-weight: 600; }
  .msg.bad { color: var(--bad); font-weight: 600; }
  .primary-button, .secondary-button { min-height: 40px; }
  .gate { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
  .gate p { margin: 0 0 var(--space-2); overflow-wrap: anywhere; }
  @media (max-width: 600px) { .primary-button, .secondary-button { min-height: 44px; } }
</style>
