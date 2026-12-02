<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { StateLine } from '../lib/tracing/sourceStates';
  import { SOURCE_STATE_TEXT } from '../lib/tracing/sourceStates';
  import { SOURCES_TEXT, chipText, isChipOn, sourcesSummary, type SourceChip, type SourceSelection } from '../lib/tracing/sources';

  // The "Sources traced" row of the timeline (the chip row of the wireframe). Every source is a button that is on or off; with all of them
  // off nothing is traced and the screen says so. A saved audit database that is not connected is listed as such, with a way to connect it.
  // The row only reports clicks: the screen decides what they mean and keeps the choice.
  let { chips, saved, selection, disabled = false, onToggle, onAll, onNone, onConnect, actions, stateLines = [], flags = {}, onStateAction }: {
    chips: SourceChip[];
    saved: string[];
    selection: SourceSelection;
    disabled?: boolean;
    onToggle: (id: string) => void;
    onAll: () => void;
    onNone: () => void;
    onConnect: () => void;
    /** Buttons for the right end of the row (Start tracing, Add evidence), drawn by the screen. */
    actions?: Snippet;
    /** What the case holds for each source that shows nothing, with the one button that fixes it (BL-880). */
    stateLines?: StateLine[];
    /** The short word beside a chip, by source id, from the server's state for it. A chip with no entry keeps its old flag. */
    flags?: Record<string, string>;
    onStateAction?: (line: StateLine) => void;
  } = $props();

  const summary = $derived(sourcesSummary(selection, chips));
  const allOn = $derived(chips.length > 0 && chips.every((chip) => isChipOn(selection, chip.id, chip.capped === true) || chip.capped === true));
  const noneOn = $derived(chips.every((chip) => !isChipOn(selection, chip.id, chip.capped === true)));
</script>

<!-- The sources row of the one controls card (the wireframe's `Sources` row): the label, the chips, then Start tracing and Add evidence at the right end.
     It has no card of its own; the screen draws the card around it. -->
<section class="trace-sources" aria-label={SOURCES_TEXT.label} data-testid="trace-sources">
  <div class="ts-row">
    <h3>{SOURCES_TEXT.label}</h3>
    {#if chips.length === 0 && saved.length === 0}
      <p class="ts-note ts-empty" data-testid="sources-empty">{SOURCES_TEXT.noSources}</p>
    {:else}
      <div class="ts-chips" role="group" aria-label={SOURCES_TEXT.label}>
        {#each chips as chip (chip.id)}
          <button type="button" class="chip" data-source-id={chip.id} aria-pressed={isChipOn(selection, chip.id, chip.capped === true)} aria-describedby={chip.noFile && stateLines.length === 0 ? 'ts-not-imported-reason' : undefined} title={flags[chip.id] ? undefined : chip.noFile ? SOURCES_TEXT.notImportedTitle : chip.capped ? SOURCES_TEXT.cappedTitle : undefined} disabled={disabled || chip.noFile === true} onclick={() => onToggle(chip.id)}>{chipText(chip)}{#if chip.noFile}<span class="ts-chip-flag" data-testid="chip-not-imported"><span aria-hidden="true"> · </span>{flags[chip.id] ?? SOURCES_TEXT.notImported}</span>{:else if flags[chip.id]}<span class="ts-chip-flag" data-testid="chip-state"><span aria-hidden="true"> · </span>{flags[chip.id]}</span>{:else if chip.capped}<span class="ts-chip-flag" data-testid="chip-capped"><span aria-hidden="true"> · </span>{SOURCES_TEXT.cappedFlag}</span>{/if}</button>
        {/each}
        {#each saved as name (name)}
          <span class="ts-saved" data-testid="source-saved">
            <span class="ts-saved-name">{SOURCES_TEXT.kindAudit} · {name}</span>
            <span class="ts-saved-state">{SOURCES_TEXT.savedNotConnected}</span>
            <button type="button" class="secondary-button ts-connect" title={SOURCES_TEXT.connectTitle} {disabled} onclick={onConnect}>{SOURCES_TEXT.connect}</button>
          </span>
        {/each}
      </div>
      {#if chips.some((c) => c.noFile) && stateLines.length === 0}<p class="ts-note" id="ts-not-imported-reason" data-testid="chip-not-imported-reason">{SOURCES_TEXT.notImportedTitle}</p>{/if}
    {/if}
    {#if actions}<span class="ts-actions">{@render actions()}</span>{/if}
  </div>
  <!-- Why a source shows nothing, one line for each state, and the button that fixes it. -->
  {#if stateLines.length > 0}
    <ul class="ts-states" aria-label={SOURCE_STATE_TEXT.heading} data-testid="source-states">
      {#each stateLines as line (line.key)}
        <li data-state={line.state}>
          <span class="ts-state-text">{line.text}</span>
          {#if line.action}<button type="button" class="secondary-button ts-connect" title={line.action.title} disabled={disabled} onclick={() => onStateAction?.(line)} data-testid="state-action">{line.action.label}</button>{/if}
        </li>
      {/each}
    </ul>
  {/if}
  <!-- What is traced, in words, and the two bulk choices behind it: the prototype's Sources row has only the chips and the buttons, so these wait in a disclosure. -->
  {#if chips.length > 0}
    <details class="ts-more" data-testid="sources-more">
      <summary data-testid="sources-summary"><span role="status">{summary}</span></summary>
      <span class="ts-bulk">
        <button type="button" class="chip-clear" onclick={onAll} disabled={disabled || allOn} data-testid="sources-all">{SOURCES_TEXT.selectAll}</button>
        <button type="button" class="chip-clear" onclick={onNone} disabled={disabled || noneOn} data-testid="sources-none">{SOURCES_TEXT.clearAll}</button>
      </span>
    </details>
  {/if}
</section>

<style>
  /* No padding, border or background: the sources row sits flush inside the controls card, at the card's own edge at every width. */
  .trace-sources { display: grid; gap: var(--space-2); min-width: 0; margin: 0; padding: 0; }
  .ts-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-width: 0; }
  .ts-row h3 { margin: 0; color: var(--text-2); font-size: var(--fs-2); font-weight: 400; }
  .ts-bulk { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); }
  .ts-actions { display: inline-flex; flex-wrap: wrap; gap: var(--space-2); margin-left: auto; }
  .ts-bulk .chip-clear:disabled { opacity: 0.45; text-decoration: none; }
  .ts-empty { flex: 1 1 12rem; }
  .ts-chips { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-width: 0; }
  .ts-chips .chip { max-width: 100%; white-space: normal; overflow-wrap: anywhere; text-align: left; }
  .ts-chips .chip[aria-pressed='false'] { opacity: 0.7; }
  .ts-chips .chip:disabled { cursor: default; }
  .ts-chips .chip:focus-visible, .chip-clear:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .ts-saved { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); padding: 2px var(--space-2); border: var(--hairline-width) dashed var(--line); border-radius: var(--radius-sm); color: var(--text-2); font-size: var(--fs-2); }
  .ts-saved-name { color: var(--text); overflow-wrap: anywhere; }
  .ts-saved-state { font-style: italic; }
  .ts-chip-flag { font-style: italic; }
  .ts-connect { min-height: 26px; padding: 2px var(--space-3); font-size: var(--fs-2); }
  .ts-states { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--space-1); color: var(--text-2); font-size: var(--fs-2); }
  .ts-states li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-width: 0; }
  .ts-state-text { overflow-wrap: anywhere; min-width: 0; }
  .ts-note { margin: 0; color: var(--text-2); font-size: var(--fs-2); }
  .ts-more { color: var(--text-2); font-size: var(--fs-2); }
  .ts-more > summary { cursor: pointer; width: fit-content; }
  .ts-more > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .ts-more[open] > .ts-bulk { margin-top: var(--space-1); }
  /* Touch targets on a phone, a tablet and any touch screen. */
  @media (max-width: 1024px), (pointer: coarse) {
    .ts-chips .chip, .ts-connect, .ts-bulk .chip-clear { min-height: var(--space-10); }
  }
  /* A phone: the two buttons take the row to themselves and share it, instead of floating right with a gap on the left. */
  @media (max-width: 720px) {
    .ts-actions { flex: 1 1 100%; margin-left: 0; }
    .ts-actions > :global(button) { flex: 1 1 0; }
  }
</style>
