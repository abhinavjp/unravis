<script lang="ts">
  import { CK_TEXT as T } from '../../lib/copy/blackboxChecksCopy';
  import type { Area } from '../../lib/blackboxChecks';

  // The "Starting point" choice of every What to record picker (BBCK-1, BBCK-2): Standard, Everything, Deep or Custom (an area's own sets come from
  // the catalog). It draws what it is given and says what was chosen; the choice itself is made by pickReduce in RecordPicker. Real radio buttons:
  // the arrow keys move the choice, a tap picks, and every word is on screen (nothing waits for a hover).
  let { area, points, pick, line, resetLabel, tie = '', canUndo = false, onStart, onReset, onUndo }: {
    area: Area;
    points: { id: string; label: string; plain: string }[];
    /** The starting point the ticks add up to, or "custom". */
    pick: string;
    /** The sentence under the choice: "Everything set. ..." or "Custom, based on Everything: 1 change. ..." */
    line: string;
    resetLabel: string;
    /** A sentence about what the last choice did; shown under the line. */
    tie?: string;
    canUndo?: boolean;
    onStart: (id: string) => void;
    onReset: () => void;
    onUndo: () => void;
  } = $props();
  const uid = $props.id();

  const options = $derived([...points, { id: 'custom', label: T.custom, plain: T.customPlain[area] }]);
</script>

<div class="sp" data-starting-point={area}>
  <fieldset class="options" class:four={options.length > 3}>
    <legend>{T.startingPoint}</legend>
    {#each options as option (option.id)}
      <label class="option" class:on={pick === option.id}>
        <span class="top"><input type="radio" name="{uid}-sp" value={option.id} checked={pick === option.id} onchange={() => onStart(option.id)} /> <b>{option.label}</b></span>
        <small>{option.plain}</small>
      </label>
    {/each}
  </fieldset>
  <p class="based" data-picker-line class:custom={pick === 'custom'}>
    <span>{line}</span>
    {#if pick === 'custom'}<button type="button" class="link" data-picker-reset onclick={onReset}>{resetLabel}</button>{/if}
  </p>
  {#if tie}
    <p class="tie" data-picker-tie>{tie}</p>
  {/if}
  {#if canUndo}<button type="button" class="link" data-picker-undo onclick={onUndo}>{T.undo}</button>{/if}
</div>

<style>
  .sp { display: grid; gap: var(--space-2); min-width: 0; }
  fieldset { min-width: 0; margin: 0; padding: 0; border: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: var(--space-2); }
  legend { padding: 0; margin-bottom: var(--space-2); font-size: var(--fs-3); font-weight: 600; }
  .option { display: grid; gap: 2px; align-content: start; min-height: 48px; padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); cursor: pointer; }
  .option.on { border-color: var(--accent); background: var(--surface-2); }
  .option:focus-within { outline: 2px solid var(--focus); outline-offset: 2px; }
  .top { display: flex; align-items: center; gap: var(--space-2); }
  .top input { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); }
  small { color: var(--text-2); font-size: var(--fs-3); line-height: 1.4; overflow-wrap: anywhere; }
  .based { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); margin: 0; color: var(--text-2); font-size: var(--fs-3); min-height: 32px; }
  .based::before { content: ''; flex: 0 0 auto; width: 8px; height: 8px; border-radius: 50%; background: var(--accent); }
  .based.custom::before { background: var(--warn); }
  .tie { margin: 0; padding: var(--space-1) var(--space-3); border-left: 3px solid var(--accent); color: var(--text-2); font-size: var(--fs-3); }
  .link { justify-self: start; min-width: 40px; min-height: 32px; padding: 0 var(--space-1); border: 0; background: none; color: var(--accent); font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .link:hover { color: var(--text); }
  .link:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
</style>
