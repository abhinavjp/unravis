<script lang="ts">
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { FOLDER_KINDS, failureText, formatBytes, planSummary, rangeChoices, rangeLabel, type RangeChoice } from '../../lib/servers';

  // One machine of step 5: a table of what was found in each folder kind, with a tick and a time range per row.
  let { flow, machine, disabled }: { flow: ServersFlow; machine: string; disabled: boolean } = $props();

  const choices = $derived(rangeChoices(flow.caseRange()));
  const mine = $derived(flow.targets.filter((t) => t.machine === machine));
  const missing = $derived(FOLDER_KINDS.filter((k) => !mine.some((t) => t.kind === k.kind)));
  const chosenBytes = $derived(mine.reduce((n, t) => {
    const row = flow.rows[t.key];
    const sum = row?.on && row.plan ? planSummary(row.plan) : null;
    return n + (sum && !sum.empty && !sum.problem ? sum.bytes : 0);
  }, 0));
  const available = $derived(mine.filter(({ key }) => {
    const row = flow.rows[key];
    return row?.state === 'ok' && !!row.plan?.files.length && !row.plan.problem;
  }));
  const allOn = $derived(available.length > 0 && available.every((target) => flow.rows[target.key].on));
  const someOn = $derived(available.some((target) => flow.rows[target.key].on));

  const asRange = (value: string) => value as RangeChoice;
</script>

<div class="sv-panel">
  <header><h4>{machine}</h4><span class="sv-sp"></span><span class="sv-sub">{T.hasChosen(formatBytes(chosenBytes))}</span></header>

  <table class="sv-tbl" aria-label={machine}>
    <colgroup><col class="pick" /><col /><col class="range" /><col class="found" /><col class="size" /></colgroup>
    <thead><tr>
      <th scope="col"><input type="checkbox" checked={allOn} indeterminate={someOn && !allOn} aria-label={T.hasAllItems + ' ' + machine} disabled={disabled || available.length === 0}
        onchange={(event) => { for (const target of available) flow.rows[target.key].on = event.currentTarget.checked; }} /></th>
      <th scope="col">{T.hasWhat}</th><th scope="col">{T.hasHowMuch}</th><th scope="col">{T.hasFound}</th><th scope="col" class="r">{T.hasSize}</th>
    </tr></thead>
    <tbody>
      {#each mine as t (t.key)}
        {@const row = flow.rows[t.key]}
        {#if row}
          {@const sum = row.plan ? planSummary(row.plan) : null}
          <tr>
            <td><input type="checkbox" aria-label={t.label} bind:checked={row.on} disabled={disabled || row.state !== 'ok' || !sum || sum.empty || !!sum.problem} /></td>
            <td><b>{t.label}</b><div class="sv-sub sv-mono">{t.dir}</div></td>
            <td>
              <select aria-label={T.hasRange + ': ' + t.label} value={row.range} disabled={disabled || row.state === 'loading'} onchange={(e) => flow.setRange(t.key, asRange(e.currentTarget.value))}>
                {#each choices as c (c)}<option value={c}>{rangeLabel(c)}</option>{/each}
                {#if !choices.includes(row.range)}<option value={row.range}>{rangeLabel(row.range)}</option>{/if}
              </select>
            </td>
            {#if row.state === 'loading'}
              <td colspan="2" class="sv-sub">{T.hasPlanning}</td>
            {:else if row.state === 'failed' && row.failure}
              <td colspan="2" class="sv-bad">{failureText(row.failure)} <button type="button" class="quiet-button" disabled={disabled} onclick={() => flow.planRow(t.key)}>{T.hasReplan}</button></td>
            {:else if sum}
              {#if sum.problem}
                <td colspan="2" class="sv-bad">{sum.problem}</td>
              {:else if sum.empty}
                <td class="sv-sub">{T.hasEmpty}</td><td class="r"></td>
              {:else}
                <td>{T.hasFileCount(sum.files)}</td><td class="r sv-mono">{formatBytes(sum.bytes)}</td>
              {/if}
            {:else}
              <td></td><td></td>
            {/if}
          </tr>
          {#if sum && sum.skipped > 0}
            <tr class="skipped-note"><td></td><td colspan="4" class="sv-sub">{T.hasSkipped(sum.skipped)} {row.plan?.skipped.slice(0, 3).map((s) => s.name + ': ' + s.reason).join('; ')}</td></tr>
          {/if}
        {/if}
      {/each}
      {#each missing as k (k.kind)}
        <tr class="sv-dim"><td><input type="checkbox" disabled aria-label={k.label} /></td><td>{k.label}</td><td class="sv-sub">{T.hasNotFound}</td><td></td><td class="r"></td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  table { table-layout: fixed; overflow-wrap: anywhere; }
  .pick { width: 42px; }
  .range { width: 28%; }
  .found, .size { width: 17%; }
  @media (max-width: 600px) {
    colgroup { display: none; }
    thead tr { display: block; }
    thead th { display: block; padding-inline: 14px; }
    thead th:not(:first-child) {
      position: absolute;
      width: 1px;
      height: 1px;
      padding: 0;
      border: 0;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
    tbody tr {
      display: grid;
      grid-template-columns: 24px minmax(0, 2fr) repeat(2, minmax(0, 1fr));
      align-items: start;
      gap: 4px 8px;
      padding: 8px 14px;
      border-bottom: 1px solid var(--line);
    }
    tbody tr:last-child { border-bottom: 0; }
    tbody tr > td {
      display: block;
      min-width: 0;
      padding: 0;
      border: 0;
    }
    tbody tr > td:nth-child(2) { grid-column: 2 / -1; }
    tbody tr > td:nth-child(3) { grid-column: 1 / 3; }
    tbody tr > td[colspan="2"] { grid-column: 3 / -1; }
    tbody tr > .r { text-align: left; }
    tbody .skipped-note > td:first-child { display: none; }
    tbody .skipped-note > td:nth-child(2) { grid-column: 1 / -1; }
  }
  select { max-width: 100%; padding: 4px 6px; font: inherit; font-size: var(--fs-3); color: var(--text); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); }
</style>
