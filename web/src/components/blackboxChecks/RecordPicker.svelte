<script lang="ts">
  import type { Snippet } from 'svelte';
  import { describeSelection, withTextConsent, type Area, type Catalog, type CatalogItem, type Selection } from '../../lib/blackboxChecks';
  import { PRESET_TIE, pickReduce, TICKS_BACK, type PickAction, type Tie } from '../../lib/blackboxPicker';
  import StartingPoint from './StartingPoint.svelte';
  import CheckPicker from './CheckPicker.svelte';

  // The one "What to record" picker (BBCK-1, BBCK-2, BBCK-6). The Place a Blackbox pop-up, Change on a card and the Open status panels all draw
  // this, so the same press gives the same ticks everywhere. It owns no selection: it reads `selection` and hands the next one to onChange.
  let { catalog, area, selection, onChange, held = [], extra, loadWarning = '' }: {
    catalog: Catalog;
    area: Area;
    selection: Selection;
    onChange: (next: Selection) => void;
    held?: readonly string[];
    extra?: Snippet<[CatalogItem]>;
    loadWarning?: string;
  } = $props();

  let tie = $state<Tie | null>(null);
  let message = $state('');
  // The ticks the last starting-point change threw away, so Undo can give them back.
  let undo = $state<Selection | null>(null);

  const a = $derived(catalog.areas[area]);
  const label = $derived(describeSelection(catalog, area, selection));

  function act(action: PickAction): void {
    const before = selection;
    const result = pickReduce(catalog, area, selection, action);
    tie = result.tie;
    message = result.message;
    undo = result.lost ? before : null;
    onChange(result.selection);
  }

  function undoLast(): void {
    if (!undo) return;
    const back = undo;
    undo = null;
    tie = null;
    message = TICKS_BACK;
    onChange(back);
  }
</script>

<div class="rp" data-record-picker={area}>
  <StartingPoint
    {area}
    points={a.startingPoints}
    pick={label.pick}
    line={label.line}
    resetLabel={label.resetLabel}
    tie={tie?.key === PRESET_TIE ? tie.text : ''}
    canUndo={undo !== null}
    onStart={(id) => act({ type: 'start', id })}
    onReset={() => act({ type: 'reset' })}
    onUndo={undoLast}
  />
  <p class="sr" role="status" aria-live="polite" aria-atomic="true" data-picker-announce>{message}</p>
  <CheckPicker {catalog} {area} {selection} {held} tie={tie?.key === PRESET_TIE ? null : tie} onAction={act} onConsent={(given) => onChange(withTextConsent(selection, given))} {extra} {loadWarning} />
</div>

<style>
  .rp { display: grid; gap: var(--space-4); min-width: 0; }
  .sr { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }
</style>
