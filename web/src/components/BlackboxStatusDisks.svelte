<script module lang="ts">
  /** Whether the person left "Which drives to watch" open, so coming back to the Disk space card finds it as it was left. */
  let leftOpen = false;
</script>

<script lang="ts">
  import { restartGate } from '../lib/blackboxRestartGate.svelte';
  import RestartWhy from './BlackboxRestartWhy.svelte';
  import { tick, untrack } from 'svelte';
  import { BlackboxError, blackboxApi, type Tone } from '../lib/blackbox';
  import {
    addShare, checkAgainstDraft, choiceOf, cloneDraft, countPlaces, DISK_WARN_PERCENT, draftOf, fixedDrives, fmtBytes, hasUnsaved, isOn, listChanged,
    masterState, normalisePath, pathRow, placeOf, removeShare, saveFailure, shortOf, testPath, testResult, tickAll, tickDrive, typedProblem,
    type DiskDraft, type DisksView, type PathTest
  } from '../lib/blackboxDisks';
  import { pacedSleep } from '../lib/visibility';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import { DISKS as T } from '../lib/copy/blackboxDisksCopy';
  import Icon from './BlackboxStatusIcon.svelte';

  // "Which drives to watch" (FID-22), on the Disk space screen of this PC. The same grouped ticks as What to record: a master tick with a mixed
  // state, a locked row for the recording drive, greyed rows for drives that can disappear, a path box with Test and Add, and a sticky Save and
  // Discard bar. It saves ONLY when Save is pressed, and a save sends the WHOLE choice. A path test is polled and never times out into an error.
  let { view, floor, ask: leaveAsk = false, dirty = $bindable(false), initiallyOpen = false, onReload, onSaved }: {
    view: DisksView | null;
    floor?: number;
    ask?: boolean;
    dirty?: boolean;
    initiallyOpen?: boolean;
    onReload: () => Promise<void>;
    onSaved?: () => Promise<void> | void;
  } = $props();

  let saved = $state<DiskDraft | null>(null);
  let draft = $state<DiskDraft | null>(null);
  let typed = $state('');
  let fieldError = $state('');
  let result = $state<{ tone: Tone; text: string } | null>(null);
  let message = $state('');
  let bad = $state(false);
  let busy = $state(false);
  let testing = $state(false);
  let live = $state('');
  let tests = $state<Record<string, PathTest>>({});
  let rowProblems = $state<Record<number, string>>({});
  let tooOldText = $state('');
  let opened = $state(untrack(() => leftOpen));
  $effect(() => { leftOpen = opened; });
  $effect(() => { if (initiallyOpen) opened = true; });
  let statusEl = $state<HTMLElement>();
  let pathEl = $state<HTMLInputElement>();
  let box = $state<HTMLDetailsElement>();
  let controller: AbortController | undefined;
  $effect(() => () => controller?.abort());

  const rec = $derived(view?.recordingDrive.toUpperCase() ?? '');
  const drives = $derived(view?.drives ?? []);
  const fixed = $derived(fixedDrives(drives));
  const apart = $derived(drives.filter((d) => !fixedDrives([d]).length));
  const takes = $derived((view?.recorderTakesIt ?? true) && !tooOldText);
  const changed = $derived(!!draft && !!saved && listChanged(draft, saved));
  const master = $derived(draft ? masterState(draft, drives, rec) : { state: 'none' as const, on: 0, total: 0 });
  const rows = $derived(view?.disks?.rows ?? []);
  // The ages are measured from the moment each reading arrived.
  const now = $derived(view ? Date.now() : 0);
  let masterBox = $state<HTMLInputElement>();
  $effect(() => { if (masterBox) masterBox.indeterminate = master.state === 'some'; });
  $effect(() => { dirty = !!draft && !!saved && hasUnsaved(draft, saved, typed); });

  // The saved choice is what the drives route says. It is read again after a save and by the screen's own poll; ticks the person has not
  // saved are never overwritten by it.
  $effect(() => {
    if (!view) return;
    const fresh = draftOf(view.selection, view.recordingDrive);
    untrack(() => {
      if (!saved || !draft) { saved = fresh; draft = cloneDraft(fresh); return; }
      if (!listChanged(draft, saved) && listChanged(fresh, saved)) { saved = fresh; draft = cloneDraft(fresh); }
    });
  });

  const chip = $derived(changed ? T.notSavedYet : view && saved ? T.now(shortOf(saved, drives, rec)) : '');
  const pct = (free: number | null, total: number | null): number | undefined => (free == null || !total ? undefined : Math.floor((free / total) * 100));
  const liveRow = (path: string) => rows.find((row) => row.path && row.path.toLowerCase() === path.toLowerCase());

  /** Where the box is, so it can be opened and shown (the Watch other drives too and Change what is watched buttons). */
  export async function show(): Promise<void> {
    opened = true;
    await tick();
    box?.scrollIntoView({ block: 'start' });
    masterBox?.focus({ preventScroll: true });
  }

  function say(text: string) { live = text; }
  function problem(text: string, show = false) {
    fieldError = text;
    result = null;
    pathEl?.focus({ preventScroll: true });
    if (show) pathEl?.scrollIntoView({ block: 'center' });
  }
  const edited = () => { message = ''; bad = false; result = null; fieldError = ''; rowProblems = {}; };

  function tickOne(letter: string, on: boolean) {
    if (!draft) return;
    draft = tickDrive(draft, drives, rec, letter, on);
    edited();
    say(T.ticked(countPlaces(draft, drives, rec) - draft.shares.length, fixed.length));
  }
  function tickEvery(on: boolean) {
    if (!draft) return;
    draft = tickAll(draft, on);
    edited();
    say(T.ticked(countPlaces(draft, drives, rec) - draft.shares.length, fixed.length));
  }

  function add() {
    if (!draft) return;
    const text = checkAgainstDraft(typed, draft, drives, rec);
    if (text) { problem(text); return; }
    draft = addShare(draft, typed);
    typed = ''; message = ''; bad = false; fieldError = ''; rowProblems = {};
    result = { tone: 'good', text: T.added };
    say(T.added);
    pathEl?.focus({ preventScroll: true });
  }

  function drop(index: number) {
    if (!draft) return;
    const path = draft.shares[index];
    if (path === undefined) return;
    draft = removeShare(draft, index);
    message = ''; bad = false; fieldError = ''; rowProblems = {};
    result = { tone: 'good', text: T.removed(path) };
    say(result.text);
    pathEl?.focus({ preventScroll: true });
  }

  /** Test this path. It asks again every second or so until the share answers; there is no time limit and a slow share is never an error. */
  async function test() {
    if (!draft || testing) return;
    const text = checkAgainstDraft(typed, draft, drives, rec, true);
    if (text) { problem(text); return; }
    const path = normalisePath(typed).path;
    fieldError = '';
    testing = true;
    controller?.abort();
    controller = new AbortController();
    const signal = controller.signal;
    try {
      const answer = await testPath((p) => blackboxApi.disksTest(p, signal), path, {
        sleep: (ms) => pacedSleep(ms, signal), signal, onWaiting: () => { result = { tone: 'idle', text: T.testWaiting }; }
      });
      if (!answer) return;
      tests = { ...tests, [path.toLowerCase()]: answer };
      result = testResult(answer, { recording: rec });
      say(result.text);
    } catch (e) {
      // Only when this app cannot be reached: the share's own answer, however slow, is never an error.
      if (!signal.aborted) result = { tone: 'bad', text: e instanceof BlackboxError ? e.refusal.what || e.refusal.error : T.failed };
    } finally { testing = false; }
  }

  function onPathKey(event: KeyboardEvent) {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    event.stopPropagation();
    add();
  }

  /** Saves the whole choice. Returns true when nothing is left unsaved afterwards, so a caller that was about to leave can go on. */
  export async function save(): Promise<boolean> {
    if (!draft || !saved || !view || busy) return false;
    const typedText = typedProblem(typed);
    if (typedText) {
      opened = true; bad = true; message = T.notSaved;
      problem(typedText, true);
      await tick();
      statusEl?.focus({ preventScroll: true });
      return false;
    }
    if (!changed) return true;
    busy = true; bad = false; message = ''; fieldError = ''; rowProblems = {};
    try {
      const answer = await blackboxApi.disksSave(choiceOf(draft));
      const after = draftOf(answer.after, answer.recordingDrive ?? view.recordingDrive);
      const unreadable = after.shares.some((path) => tests[path.toLowerCase()]?.state === 'unreachable');
      saved = after; draft = cloneDraft(after); typed = ''; result = null;
      message = answer.wrote === false ? T.savedNothing : T.saved(shortOf(after, drives, rec)) + (unreadable ? T.savedCantRead : '');
      say(message);
      // The screen reads the drives route again (and the list) after a save; the new rows appear after the recorder's next sample.
      if (onSaved) await onSaved(); else await onReload();
      await tick();
      statusEl?.focus({ preventScroll: true });
      statusEl?.scrollIntoView({ block: 'nearest' });
      return true;
    } catch (e) {
      const failure = saveFailure(e instanceof BlackboxError ? { ...e.refusal } : {});
      bad = true; message = T.notSaved; opened = true;
      if (failure.tooOld) { tooOldText = failure.text; fieldError = ''; }
      else {
        fieldError = failure.text;
        rowProblems = Object.fromEntries(failure.indexes.map((i) => [i, failure.text]));
      }
      await tick();
      statusEl?.focus({ preventScroll: true });
      return false;
    } finally { busy = false; }
  }

  export function discard(): void {
    if (!saved) return;
    draft = cloneDraft(saved); typed = ''; result = null; fieldError = ''; rowProblems = {}; bad = false; message = T.discarded;
    say(message);
    void tick().then(() => statusEl?.focus({ preventScroll: true }));
  }

  async function update() {
    if (busy) return;
    busy = true; bad = false; message = '';
    try {
      await blackboxApi.updateThisPc();
      message = T.tooOldUpdated;
      tooOldText = '';
      await onReload();
    } catch (e) {
      bad = true; message = e instanceof BlackboxError ? e.refusal.what || e.refusal.error : T.failed;
    } finally { busy = false; }
  }

  const footing = $derived(draft ? T.footLocal(countPlaces(draft, drives, rec), draft.shares.length > 0) + (draft.shares.length ? T.footShare : '') : '');
</script>

<details class="cap" id="dk" data-disks-picker bind:open={opened} bind:this={box}>
  <summary>{T.pickTitle}{#if chip}{' '}<span class="chip" class:warn={changed} id="dk-chip" data-disks-now>{chip}</span>{/if}</summary>
  <div class="cap-body" id="dk-body">
    {#if view && draft && saved}
      {#if !takes}
        <div class="dk-old" role="alert" data-disks-too-old>
          <p>{tooOldText || view.tooOld || T.tooOldFallback}</p>
          <button type="button" class="btn" data-act="dk-update" data-key="dk-update" disabled={busy} onclick={() => void update()}>{T.tooOldUpdate}</button>
          <span class="cap-status msg" class:bad role={bad ? 'alert' : 'status'}>{message}</span>
        </div>
      {/if}
      <p class="dk-note">{rec ? T.note(rec, floor) : T.noteNoLetter}</p>
      <h4 class="wz-h2">{T.chooseHeading}</h4>
      <div class="wz-groups">
        <div class="wz-list">
          <h5 class="wz-h3">{T.drivesGroup}</h5>
          <div class="wz-row">
            <label class="wz-h">
              <input type="checkbox" data-dk-master disabled={!takes} bind:this={masterBox} checked={master.state === 'all'}
                onchange={(e) => tickEvery(e.currentTarget.checked)} />
              <span class="wz-t"><span class="wz-name"><b>{T.masterName}</b></span><span class="wz-d">{T.masterPlain}</span></span>
              <span class="cnt">{T.countOf(master.on, master.total)}</span>
            </label>
          </div>
          {#each fixed as drive (drive.letter)}
            {@const recording = drive.letter === rec}
            {@const free = pct(drive.freeBytes, drive.totalBytes)}
            {@const low = free !== undefined && free < DISK_WARN_PERCENT}
            {@const hardFull = recording && free !== undefined && floor !== undefined && free < floor}
            <div class="wz-row dk-sub">
              {#snippet words()}
                <span class="wz-t">
                  <span class="wz-name">
                    <b>{drive.letter}:</b>{#if drive.label}<span class="dk-lab">{drive.label}</span>{/if}
                    {#if recording}<span class="tag on">{T.holdsRecordings}</span>{/if}
                    {#if low}<span class="tag" class:bad={hardFull} class:warn={!hardFull}>{hardFull ? T.tooFull : recording ? T.gettingFull : T.lowOnSpace}</span>{/if}
                  </span>
                  <span class="wz-d">{free === undefined || drive.freeBytes == null ? '' : T.freeNow(fmtBytes(drive.freeBytes), free)}{#if recording}{free === undefined ? T.alwaysOn : '. ' + T.alwaysOn}{:else if low}{'. ' + T.onlyCanStopShort(rec).trim()}{/if}</span>
                </span>
                <span class="cnt">{drive.totalBytes ? fmtBytes(drive.totalBytes) : ''}</span>
              {/snippet}
              {#if recording}
                <div class="wz-h lock"><span class="lockok" role="img" aria-label={T.alwaysOn} title={T.alwaysOn}><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg></span>{@render words()}</div>
              {:else}
                <label class="wz-h"><input type="checkbox" data-dk={drive.letter} disabled={!takes} checked={isOn(draft, rec, drive.letter)} onchange={(e) => tickOne(drive.letter, e.currentTarget.checked)} />{@render words()}</label>
              {/if}
            </div>
          {/each}
          {#each apart as drive (drive.letter)}
            <div class="wz-row dk-sub">
              <label class="wz-h dis"><input type="checkbox" disabled data-dk-apart={drive.letter} />
                <span class="wz-t">
                  <span class="wz-name"><b>{drive.letter}:</b>{#if drive.label}<span class="dk-lab">{drive.label}</span>{/if}<span class="tag">{drive.type === 'removable' ? T.removable : drive.type === 'network' ? T.network : drive.type === 'optical' ? T.optical : drive.type}</span></span>
                  <span class="wz-d">{drive.note || T.notOffered}</span>
                </span>
                <span class="cnt">{drive.totalBytes ? fmtBytes(drive.totalBytes) : ''}</span>
              </label>
            </div>
          {/each}
        </div>
        <div class="wz-list">
          <h5 class="wz-h3">{T.sharesGroup}</h5>
          {#if draft.shares.length}
            {#each draft.shares as path, i (path)}
              {@const live = liveRow(path)}
              {@const row = pathRow(path, live ? placeOf(live, { floor, now }) : undefined, tests[path.toLowerCase()], saved, { recording: rec, now })}
              <div class="wz-row" data-path-row={path}>
                <div class="wz-h lock">
                  <span class="lockok {row.tone}" role="img" aria-label={row.word}><Icon kind={row.tone} size={18} /></span>
                  <span class="wz-t">
                    <span class="wz-name"><b class="dk-pn">{path}</b>{#if row.isNew}<span class="tag warn">{T.notSavedYet}</span>{/if}{#if row.tag}<span class="tag" class:warn={row.tone === 'warn'}>{row.tag}</span>{/if}</span>
                    <span class="wz-d">{row.line}</span>
                    {#if rowProblems[i]}<span class="f-err" role="alert">{rowProblems[i]}</span>{:else if row.act}<span class="wz-d">{row.act}</span>{/if}
                  </span>
                  <button type="button" class="linkbtn" disabled={!takes} data-act="dk-remove" data-key="dk-remove-{i}" aria-label={T.removeLabel(path)} onclick={() => drop(i)}>{T.remove}</button>
                </div>
              </div>
            {/each}
          {:else}
            <p class="hint dk-none">{T.noneAdded}</p>
          {/if}
          <div class="dk-add">
            <label for="dk-path">{T.addLabel}</label>
            <div class="dk-addrow">
              <input type="text" id="dk-path" disabled={!takes} bind:this={pathEl} bind:value={typed} placeholder={T.placeholder} autocomplete="off" spellcheck={false}
                aria-invalid={fieldError ? 'true' : 'false'} aria-describedby="h-dk-path e-dk-path" onkeydown={onPathKey} oninput={() => { fieldError = ''; }} />
              <button type="button" class="btn" data-act="dk-test" data-key="dk-test" disabled={!takes} aria-describedby="h-dk-test" aria-busy={testing} onclick={() => void test()}>{T.testButton}</button>
              <button type="button" class="btn" data-act="dk-add" data-key="dk-add" disabled={!takes} aria-describedby="h-dk-add" onclick={add}>{T.addButton}</button>
            </div>
            <span class="hint" id="h-dk-path">{T.addHint}</span>
            <span class="hint" id="h-dk-test"><b>{T.testBold}</b> {T.testHint}</span>
            <span class="hint" id="h-dk-add"><b>{T.addBold}</b> {T.addHintText}</span>
            <span class="f-err" id="e-dk-path" hidden={!fieldError} role="alert">{fieldError}</span>
            <p class="dk-res {result?.tone ?? ''}" id="dk-res" role="status" data-disks-result>{result?.text ?? ''}</p>
          </div>
        </div>
      </div>
      <p class="hint" id="dk-foot">{footing}</p>
      {#if changed}
        <div class="pbar" id="dk-bar" data-disks-bar data-dirty="1">
          <span class="cue">{leaveAsk ? DETAIL.answerAsk : T.notSavedYet}</span>
          {#if !leaveAsk}
            <button type="button" class="btn primary" data-act="dk-save" data-key="dk-save" disabled={busy || !takes || !!restartGate.reason} aria-describedby={restartGate.reason ? 'rst-why-dk' : undefined} onclick={() => void save()}>{busy ? T.saving : DETAIL.saveRestart}</button>
            <RestartWhy id="rst-why-dk" />
            <button type="button" class="btn" data-act="dk-discard" data-key="dk-discard" disabled={busy} onclick={discard}>{T.discard}</button>
          {/if}
          <span class="cap-status msg" class:bad id="dk-status" tabindex="-1" bind:this={statusEl} role={bad ? 'alert' : 'status'}>{message}</span>
        </div>
      {:else}
        <div class="cap-clean" id="dk-bar" data-disks-bar data-dirty="0">
          <span class="cap-status msg" class:good={!bad && message !== ''} class:bad id="dk-status" tabindex="-1" bind:this={statusEl} role={bad ? 'alert' : 'status'}>{message}</span>
        </div>
      {/if}
    {:else}
      <p class="hint" role="status" data-disks-loading>{T.loading}</p>
    {/if}
  </div>
  <p class="sr" id="dk-live" role="status" aria-live="polite">{live}</p>
</details>

<style>
  :global(.bb-status-pop .dk-note) { margin: 0; padding: 6px 10px; border-left: 3px solid var(--accent); font-size: 13px; color: var(--text); }
  :global(.bb-status-pop .dk-old) { display: grid; gap: var(--space-2); padding: var(--space-3); border: 1px solid var(--warn); border-radius: var(--radius-sm); }
  :global(.bb-status-pop .wz-row.dk-sub .wz-h) { padding-left: calc(var(--space-3) + 20px); }
  :global(.bb-status-pop .wz-h.dis) { cursor: default; opacity: .85; }
  :global(.bb-status-pop .wz-h:has(input:disabled)) { cursor: default; color: var(--text-2); }
  :global(.bb-status-pop .wz-h:has(input:disabled):hover) { background: none; }
  :global(.bb-status-pop .lockok.warn) { color: var(--warn); }
  :global(.bb-status-pop .lockok.bad) { color: var(--bad); }
  :global(.bb-status-pop .lockok.idle) { color: var(--text-2); }
  :global(.bb-status-pop .tag.bad) { border-color: var(--bad); color: var(--bad); }
  :global(.bb-status-pop .dk-pn) { overflow-wrap: anywhere; }
  :global(.bb-status-pop .dk-none) { margin: 0; padding: var(--space-3); }
  :global(.bb-status-pop .dk-add) { display: grid; gap: 6px; padding: var(--space-3); border-top: 1px solid var(--line); }
  :global(.bb-status-pop .dk-add > label) { font-weight: 600; font-size: 13px; }
  :global(.bb-status-pop .dk-addrow) { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  :global(.bb-status-pop .dk-addrow input[type="text"]) { flex: 1 1 200px; min-width: 0; min-height: 36px; padding: 4px 10px; background: var(--bg); color: var(--text); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 13px; }
  :global(.bb-status-pop .dk-addrow input[aria-invalid="true"]) { border-color: var(--bad); }
  :global(.bb-status-pop .dk-res) { margin: 0; min-height: 0; font-size: 13px; color: var(--text-2); }
  :global(.bb-status-pop .dk-res:empty) { display: none; }
  :global(.bb-status-pop .dk-res.good) { color: var(--tone-ok); font-weight: 600; }
  :global(.bb-status-pop .dk-res.warn) { color: var(--warn); font-weight: 600; }
  :global(.bb-status-pop .dk-res.bad) { color: var(--bad); font-weight: 600; }
  .chip { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); overflow-wrap: anywhere; }
  .chip.warn { color: var(--warn); }
  .cue { font-size: 13px; font-weight: 600; }
  .msg { font-size: 13px; overflow-wrap: anywhere; flex: 1 1 200px; }
  .msg.good { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); font-weight: 600; }
  .msg.bad { color: var(--bad); font-weight: 600; }
  @media (max-width: 600px) {
    :global(.bb-status-pop .dk-addrow input[type="text"]) { min-height: 44px; font-size: 16px; }
    :global(.bb-status-pop .dk-addrow .btn) { flex: 1 1 auto; justify-content: center; }
    :global(.bb-status-pop .wz-row.dk-sub .wz-h) { padding-left: var(--space-3); }
  }
</style>
