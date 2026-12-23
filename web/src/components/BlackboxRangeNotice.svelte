<script lang="ts">
  import { BBC_TEXT as T } from '../lib/copy/blackboxChartsCopy';
  import { coverageSegments } from '../lib/blackboxRange';
  import type { LoadStatus } from '../lib/blackboxRangeLoad';

  let { fromMs, toMs, loadedFromMs, oldestMs, keepDays, status, progress, gaps, stamp, onStartAtOldest, onKeepDays, onStop, onLoadRest }: {
    fromMs: number; toMs: number; loadedFromMs: number; oldestMs: number | null; keepDays: number | null; status: LoadStatus; progress: number;
    gaps: Array<{ from: string; to: string }>; stamp: (ms: number) => string;
    onStartAtOldest: () => void; onKeepDays: (() => void) | null; onStop: () => void; onLoadRest: () => void;
  } = $props();

  const before = $derived(oldestMs !== null && fromMs < oldestMs);
  const segments = $derived(coverageSegments(fromMs, toMs, loadedFromMs, oldestMs, gaps));
  const kinds = { saved: T.kindSaved, none: T.gapLabel, unloaded: T.notLoadedLabel };
  const label = $derived(T.coverageLabel(segments.map((s) => kinds[s.kind] + ' ' + stamp(s.startMs) + ' ' + T.coverageTo + ' ' + stamp(s.endMs)).join('; ')));
  const partial = $derived(status !== 'done');

  // Said aloud once per state change (not per percent). The region stays in the page so a screen reader hears it change.
  const said = $derived([
    before && oldestMs !== null ? T.partWarningTitle + ' ' + T.partWarningBody(stamp(oldestMs), keepDays) : '',
    status === 'loading' ? T.sayLoading : status === 'done' ? T.sayShown : T.olderNotLoaded
  ].filter(Boolean).join(' '));
  // The Stop / Load the rest button goes away when the range is whole: focus moves to the notice region, not to the page body.
  let region = $state<HTMLDivElement>();
  let action = $state<HTMLButtonElement>();
  $effect.pre(() => {
    if (status === 'done' && action && document.activeElement === action) region?.focus();
  });
</script>

<div class="visually-hidden" role="status" tabindex="-1" data-bbc-range-said bind:this={region}>{said}</div>

{#if before || partial || segments.some((s) => s.kind !== 'saved')}
  <div class="bbc-range-notice" data-bbc-range-notice>
    {#if before && oldestMs !== null}
      <p><strong>{T.partWarningTitle}</strong> {T.partWarningBody(stamp(oldestMs), keepDays)}</p>
      <p class="bbc-range-acts">
        {#if oldestMs < toMs}<button type="button" class="secondary-button" data-bbc-start-oldest onclick={onStartAtOldest}>{T.startAtOldest}</button>{/if}
        {#if onKeepDays && keepDays}<button type="button" class="quiet-button" data-bbc-keep-days title={T.keepLongerHint} onclick={onKeepDays}>{T.keepLonger}</button>{/if}
      </p>
    {/if}
    {#if partial}
      <p class="bbc-range-acts" data-bbc-partial>
        <span>{status === 'loading' ? T.loadingOlder(Math.floor(progress * 100)) : T.olderNotLoaded}</span>
        <!-- One button for both actions, so focus stays on it when the state changes. -->
        <button bind:this={action} type="button" class="secondary-button" data-bbc-load-stop={status === 'loading' ? '' : null} data-bbc-load-rest={status === 'loading' ? null : ''}
          onclick={() => (status === 'loading' ? onStop() : onLoadRest())}>{status === 'loading' ? T.stopLoading : T.loadRest}</button>
      </p>
    {/if}
    <div class="bbc-range-strip" role="img" aria-label={label}>
      {#each segments as s (s.kind + s.startMs)}<span class={s.kind} style:width={((s.endMs - s.startMs) / (toMs - fromMs)) * 100 + '%'} title={kinds[s.kind]}></span>{/each}
    </div>
    <p class="bbc-note">{T.coverageKey}</p>
  </div>
{/if}

<style>
  .bbc-range-notice { padding: var(--space-2) var(--space-4); border-bottom: 1px solid var(--line); }
  .bbc-range-notice p { margin: 0 0 var(--space-2); }
  .bbc-range-acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
  .bbc-range-strip { display: flex; height: 10px; border: 1px solid var(--control-line); border-radius: 5px; overflow: hidden; margin-bottom: var(--space-2); }
  .bbc-range-strip .saved { background: var(--accent); }
  .bbc-range-strip .none { background: repeating-linear-gradient(45deg, var(--surface-2) 0 4px, var(--control-line) 4px 6px); }
  .bbc-range-strip .unloaded { background: var(--surface-2); }
</style>
