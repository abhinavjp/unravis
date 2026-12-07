<script lang="ts">
  import { fmtBytes, type DiskSummary, type Place } from '../lib/blackboxDisks';
  import { DISKS as T } from '../lib/copy/blackboxDisksCopy';
  import Chip from './BlackboxStatusChip.svelte';

  // The per-drive list on the Disk space screen (FID-22): one small box per place, with a bar, a word and a number, never colour alone.
  // LOAD NOT DURATION: a share that is slow to answer is grey and says Still waiting; only Windows saying no makes a row Can't read.
  let { summary, local, onChange }: { summary: DiskSummary; local: boolean; onChange: () => void } = $props();

  const nums = (p: Place): string => p.unreadable ? T.windowsSays(p.why)
    : p.waiting ? T.waitingNums(p.pct, p.freeBytes !== undefined ? fmtBytes(p.freeBytes) : '', p.totalBytes ? fmtBytes(p.totalBytes) : '', p.age)
    : p.skipped || p.pct === undefined ? T.skippedNums
    : T.freeOf(p.freeBytes !== undefined ? fmtBytes(p.freeBytes) : '', p.totalBytes ? fmtBytes(p.totalBytes) : '', p.pct);
  const act = (p: Place): string => p.waiting ? T.waitingAct : p.unreadable ? T.cantReadAct : p.low ? T.lowAct(summary.letter) : '';
</script>

<section class="sec" data-disks-list>
  <h4 class="sec-title">{T.listTitle} <span class="chip">{summary.places.length}</span>
    {#if local}<button type="button" class="btn dk-chg" data-act="dk-open" data-key="dk-open" onclick={onChange}>{T.changeWatched}</button>{/if}
  </h4>
  <ul class="dk-list">
    {#each summary.places as place (place.key)}
      <li class="dk-row {place.tone}" data-place={place.name} data-state={place.state}>
        <div class="dk-top">
          <b>{place.name}</b>
          {#if place.label}<span class="dk-lab">{place.label}</span>{/if}
          {#if place.recording}<span class="tag on">{T.holdsRecordings}</span>{/if}
          <Chip tone={place.tone} word={place.word} />
        </div>
        {#if place.unreadable || place.pct === undefined}
          <div class="dk-meter un" aria-hidden="true"></div>
        {:else}
          <div class="dk-meter {place.tone}" aria-hidden="true"><i style:width="{place.pct}%"></i>{#if place.recording && summary.floor}<u style:left="{summary.floor}%"></u>{/if}</div>
        {/if}
        <p class="dk-nums">{nums(place)}</p>
        {#if act(place)}<p class="dk-nums">{act(place)}</p>{/if}
        {#if place.recording && summary.floor}<p class="dk-nums">{T.stopsBelow(summary.floor)}</p>{/if}
      </li>
    {/each}
  </ul>
</section>

<style>
  :global(.bb-status-pop .dk-list) { display: grid; gap: var(--space-2); margin: 0; padding: 0; list-style: none; }
  :global(.bb-status-pop .dk-row) { display: grid; gap: 6px; padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  :global(.bb-status-pop .dk-row.bad) { border-color: var(--bad); }
  :global(.bb-status-pop .dk-row.warn) { border-color: var(--warn); }
  :global(.bb-status-pop .dk-top) { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; min-width: 0; }
  :global(.bb-status-pop .dk-top b) { font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
  :global(.bb-status-pop .dk-top .chip) { margin-left: auto; }
  :global(.bb-status-pop .btn.dk-chg) { margin-left: auto; min-height: 32px; text-transform: none; letter-spacing: 0; font-size: 13px; font-weight: 400; }
  :global(.bb-status-pop .dk-lab) { color: var(--text-2); font-size: 13px; }
  :global(.bb-status-pop .dk-meter) { position: relative; height: 8px; border-radius: 4px; background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--line); }
  :global(.bb-status-pop .dk-meter > i) { display: block; height: 100%; border-radius: 4px; background: var(--tone-ok); }
  :global(.bb-status-pop .dk-meter.warn > i) { background: var(--warn); }
  :global(.bb-status-pop .dk-meter.bad > i) { background: var(--bad); }
  :global(.bb-status-pop .dk-meter.idle > i) { background: var(--text-2); opacity: .55; }
  :global(.bb-status-pop .dk-meter > u) { position: absolute; top: -4px; bottom: -4px; width: 2px; background: var(--text); text-decoration: none; }
  :global(.bb-status-pop .dk-meter.un) { background: repeating-linear-gradient(90deg, var(--line) 0 6px, transparent 6px 12px); }
  :global(.bb-status-pop .dk-nums) { margin: 0; font-size: 13px; color: var(--text-2); font-variant-numeric: tabular-nums; }
  @media (max-width: 600px) { :global(.bb-status-pop .btn.dk-chg) { min-height: 44px; } }
</style>
