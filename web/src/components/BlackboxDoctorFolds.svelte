<script lang="ts">
  import { titleOf, type Analysis } from '../lib/blackboxDoctor';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';
  import Full from './BlackboxDoctorFull.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  /** What the check could not look at, what is not in use, and what is fine: three folds, closed. A skipped check is never shown as fine. */
  let { an, kept, hasProblems, now }: { an: Analysis; kept: Record<string, unknown>; hasProblems: boolean; now: number } = $props();
  const couldNot = $derived(an.admin.concat(an.other));
  const optional = $derived([...new Set(an.optional.map((c) => (c.id.startsWith('sql') ? 'SQL Server' : titleOf(c.id))))]);
  const rowText = (c: { reason?: string; say: string }) => (c.reason === 'needs-admin' ? T.needsAdmin : c.reason === 'not-configured' ? T.notSetUp : c.say);
</script>

<div class="dc-folds" data-doctor-folds>
  {#if couldNot.length}
    <details class="dc-fold" data-fold="skipped">
      <summary><Icon kind="idle" size={16} />{T.couldNotCheck}<span class="dc-ct">{couldNot.length}</span></summary>
      <ul class="dc-rows">
        {#each couldNot as c (c.id)}<li><b>{titleOf(c.id)}</b><span>{rowText(c)}</span></li>{/each}
        {#if hasProblems && an.admin.length}<li class="dc-blk"><Full skipped={an.admin} {now} /></li>{/if}
      </ul>
    </details>
  {/if}
  {#if optional.length}
    <details class="dc-fold" data-fold="optional">
      <summary><Icon kind="idle" size={16} />{T.notInUse}<span class="dc-ct">{optional.length}</span></summary>
      <ul class="dc-rows">{#each optional as n (n)}<li><b>{n}</b><span>{T.notInUseRow}</span></li>{/each}</ul>
    </details>
  {/if}
  <details class="dc-fold" data-fold="fine">
    <summary><Icon kind="good" size={16} />{T.fine}<span class="dc-ct">{an.fine.length}</span></summary>
    <ul class="dc-rows">{#each an.fine as c (c.id)}<li><b>{titleOf(c.id)}</b><span>{kept[c.id] ? T.fineAdmin : T.fineRow}</span></li>{/each}</ul>
  </details>
</div>

<style>
  .dc-folds { display: grid; border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .dc-fold { border-bottom: 1px solid var(--line); background: var(--surface); }
  .dc-fold:last-child { border-bottom: 0; }
  :global(dialog.pop.pop) .dc-fold > summary { list-style: none; display: flex; align-items: center; gap: 12px; padding: 10px 14px; cursor: pointer; min-height: 40px; font-size: 14px; font-weight: 500; }
  .dc-fold > summary::-webkit-details-marker { display: none; }
  .dc-fold > summary::before { content: ''; width: 6px; height: 6px; border-right: 1.5px solid currentColor; border-bottom: 1.5px solid currentColor; transform: rotate(-45deg); margin-right: 6px; flex: none; }
  .dc-fold[open] > summary::before { transform: rotate(45deg); }
  .dc-ct { margin-left: auto; color: var(--text-2); font-weight: 400; font-size: 13px; }
  .dc-rows { list-style: none; margin: 0; padding: 0 14px 12px 38px; display: grid; gap: 8px; }
  .dc-rows li { display: grid; grid-template-columns: 160px 1fr; gap: 12px; font-size: 13px; }
  .dc-rows li b { font-weight: 500; }
  .dc-rows li span { color: var(--text-2); }
  .dc-rows li.dc-blk { display: block; }
</style>
