<script lang="ts">
  import type { Snippet } from 'svelte';
  import { describeSelection, withTextConsent, type Area, type Catalog, type CatalogItem, type Selection } from '../lib/blackboxChecks';
  import { PRESET_TIE, pickReduce, REPLACED, TICKS_BACK, type PickAction, type Tie } from '../lib/blackboxPicker';
  import { CK_TEXT as T } from '../lib/copy/blackboxChecksCopy';
  import { CAPTURE } from '../lib/copy/blackboxCaptureCopy';
  import Rows from './BlackboxStatusRecordRows.svelte';
  import { capList, listFold } from '../lib/blackboxListFolds.svelte';

  let { catalog, area, selection, held, onChange, extra, extras, counters, counterLines, onReset, onUndo, savedScope, scopeOld = false, onUpdateRecorder, updateNote = '', tail, loadWarning = '' }: {
    catalog: Catalog; area: Area; selection: Selection; held: readonly string[];
    onChange: (value: Selection) => void; extra?: Snippet<[CatalogItem]>; extras: number;
    counters?: readonly string[]; counterLines: boolean; onReset: () => void; onUndo: () => void;
    savedScope?: string; scopeOld?: boolean; onUpdateRecorder?: () => void; updateNote?: string;
    /** Drawn at the end of the list, inside the disclosure (the Recorder's How often). */
    tail?: Snippet;
    loadWarning?: string;
  } = $props();
  let tie = $state<Tie | null>(null);
  let message = $state('');
  let undo = $state<Selection | null>(null);
  const view = $derived(describeSelection(catalog, area, extras ? { ...selection, pinned: true } : selection));
  const points = $derived([...catalog.areas[area].startingPoints, { id: 'custom', label: T.custom, plain: T.customPlain[area] }]);
  const stats = $derived.by(() => {
    if (area !== 'recorder') return '';
    const items = catalog.areas.recorder.items;
    const total = items.reduce((n, i) => n + i.figures.length, 0);
    const seen = items.reduce((n, i) => n + (i.id === 'sqlHost' ? counters?.length ?? i.figures.length
      : i.kind === 'always' || selection.ticks[i.id] && (i.id !== 'counters' || counterLines) ? i.figures.length : 0), 0);
    return CAPTURE.figures(seen, total);
  });
  const caption = $derived(area !== 'recorder' ? view.line : view.pick === 'custom'
    ? CAPTURE.customLine(catalog.areas[area].startingPoints.find((p) => p.id === selection.basedOn)?.label ?? '', view.changes + extras, stats)
    : CAPTURE.namedLine(view.label, stats));

  // BL-1089: the list is behind "Pick items one by one"; open for Custom or when the person opened it (prototype capOpenL).
  const custom = $derived(view.pick === 'custom');

  function act(action: PickAction) {
    // Pressing Custom asks for the list, so an earlier close no longer counts (BL-1163). Undo, a save and a discard ask for nothing.
    if (action.type === 'start' && action.id === 'custom' && !capList[area]) delete capList[area];
    const before = selection;
    const result = pickReduce(catalog, area, selection, action);
    const resetting = action.type === 'reset' || action.type === 'start' && action.id !== 'custom';
    const replaced = result.lost || resetting && extras > 0;
    tie = result.tie;
    if (replaced && !result.lost && tie) tie = { ...tie, text: tie.text + ' ' + CAPTURE.replaced };
    else if (action.type === 'reset' && replaced && !tie) tie = { key: PRESET_TIE, text: CAPTURE.startedOver(points.find((p) => p.id === result.selection.basedOn)?.label ?? '') + ' ' + CAPTURE.replaced };
    message = replaced ? REPLACED : result.message;
    undo = replaced ? before : null;
    if (resetting) onReset();
    onChange(result.selection);
  }
  function restore() {
    if (!undo) return;
    onChange(undo);
    onUndo();
    undo = null;
    tie = null;
    message = TICKS_BACK;
  }
</script>

<!-- The display hook wraps the picker without adding any landmarks or controls. -->
<div class="record-options" data-record-picker={area}>
  <fieldset class="wz-pre" class:p4={points.length === 4}>
    <legend>{T.startingPoint}</legend>
    {#each points as point (point.id)}
      <label class="pre"><span class="pre-top"><input type="radio" name="cp" value={point.id} checked={view.pick === point.id}
        onchange={() => act({ type: 'start', id: point.id })} /> {point.label}</span><small>{point.plain}</small></label>
    {/each}
  </fieldset>
  <p class="based" id="cap-based" data-picker-line>
    <span>{caption}</span>
    {#if view.pick === 'custom'}
      <button type="button" class="linkbtn" data-act="p-reset" data-key="p-reset" data-picker-reset onclick={() => act({ type: 'reset' })}>{view.resetLabel}</button>
    {/if}
  </p>
  {#if tie?.key === PRESET_TIE}<p class="tie-note" data-picker-tie aria-hidden="true">{tie.text}</p>{/if}
  {#if undo}<button type="button" class="linkbtn" data-act="p-undo" data-key="p-undo" data-picker-undo onclick={restore}>{T.undo}</button>{/if}
  <p class="cap-one" id="cap-one">{custom ? T.ownList : T.goodStart(view.label)}</p>
  {#if area === 'sql'}<p class="hint" id="cap-gloss">{T.sqlGlossShort}</p>{/if}
  <details id="cap-list" class="cap-list" data-cl={area} use:listFold={{ key: area, initial: capList[area] ?? custom }}>
    <summary>{T.pickOneByOne}</summary>
    <div class="cap-in">
      <Rows {loadWarning} {catalog} {area} {selection} {held} {extra} {counters} {counterLines} {savedScope} {scopeOld} {onUpdateRecorder} {updateNote} tie={tie?.key === PRESET_TIE ? null : tie} onAction={act} onConsent={(given) => onChange(withTextConsent(selection, given))} />
      {@render tail?.()}
    </div>
  </details>
  <p class="sr" role="status" aria-live="polite" aria-atomic="true" id="cap-live" data-picker-announce>{message}</p>
</div>

<style>
  .record-options { display: contents; }
  :global(.bb-status-pop .cap-one) { margin: 0; font-size: 14px; color: var(--text); }
  :global(.bb-status-pop .cap-list), :global(.bb-status-pop .cap-grp) { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  :global(.bb-status-pop .cap-list > summary), :global(.bb-status-pop .cap-grp > summary) { list-style: none; cursor: pointer; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-height: 40px; padding: 6px var(--space-3); font-weight: 600; }
  :global(.bb-status-pop .cap-list > summary::-webkit-details-marker), :global(.bb-status-pop .cap-grp > summary::-webkit-details-marker) { display: none; }
  :global(.bb-status-pop .cap-list > summary::before), :global(.bb-status-pop .cap-grp > summary::before) { content: ""; width: 7px; height: 7px; border-right: 2px solid var(--text-2); border-bottom: 2px solid var(--text-2); transform: rotate(-45deg); flex: none; margin-right: 4px; }
  :global(.bb-status-pop .cap-list[open] > summary::before), :global(.bb-status-pop .cap-grp[open] > summary::before) { transform: rotate(45deg); }
  :global(.bb-status-pop .cap-list > summary:focus-visible), :global(.bb-status-pop .cap-grp > summary:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
  :global(.bb-status-pop .cap-in) { display: grid; gap: var(--space-3); padding: 0 var(--space-3) var(--space-3); min-width: 0; }
  :global(.bb-status-pop .cap-grp > .cap-in) { padding: var(--space-2) var(--space-3) var(--space-3); }
  :global(.bb-status-pop .cap-grp > .wz-list) { border: 0; border-top: 1px solid var(--line); border-radius: 0; }
  :global(.bb-status-pop .cap-grp .chip) { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); }
  :global(.bb-status-pop .based) { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); min-height: 32px; font-size: 13px; color: var(--text-2); }
  :global(.bb-status-pop .tie-note) { margin: var(--space-1) 0 0; padding: 6px 10px; border-left: 3px solid var(--accent); font-size: 13px; color: var(--text); }
  @media (max-width: 859px) { :global(.bb-status-pop .record-options .wz-pre) { grid-template-columns: 1fr; } :global(.bb-status-pop .record-options .wz-pre.p4) { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
