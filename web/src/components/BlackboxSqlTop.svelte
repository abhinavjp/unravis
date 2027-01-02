<script lang="ts">
  // BL-1004 (R1c): the heaviest statements of the range on screen, by query code and figures only, and what is known about
  // deadlocks in it. The same rows and words as `unravis blackbox series --group sqlDmv.qhash`.
  import { SQL_TOP_TEXT as T } from '../lib/copy/blackboxSqlTopCopy';
  import { deadlockLine, topMs, topNotes, topNumber } from '../lib/blackboxSqlTop';
  import type { SeriesAnswer } from '../lib/blackboxSeries';
  import { chartTime } from '../lib/chartTime';

  let { answer, zone }: { answer: SeriesAnswer; zone: string } = $props();
  const sql = $derived(answer.sql!);
  const rows = $derived(sql.topStatements ?? []);
  const deadlocks = $derived(deadlockLine(sql, answer.markers));
</script>

<section class="card bbst" aria-labelledby="bbst-h" data-testid="bb-sql-top">
  <h3 id="bbst-h">{T.title}</h3>
  <p class="hint">{T.intro}</p>
  {#if rows.length}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="scroll" role="region" aria-labelledby="bbst-h" tabindex="0">
      <table>
        <thead><tr><th scope="col" title={T.statementHelp}>{T.statement}</th><th scope="col">{T.cpu}</th><th scope="col">{T.total}</th><th scope="col" title={T.longestHelp}>{T.longest}</th><th scope="col">{T.reads}</th><th scope="col">{T.runs}</th><th scope="col">{T.plans}</th><th scope="col">{T.newPlan}</th></tr></thead>
        <tbody>
          {#each rows as r (r.qHash)}
            <tr>
              <td><code>{r.qHash}</code>{#if r.objects}<span class="obj">{r.objects.join(', ')}{r.objectsMore ? ' ' + T.more(r.objectsMore) : ''}</span>{/if}</td><td>{topMs(r.cpuUs)}</td><td>{topMs(r.elapsedUs)}</td>
              <td>{#if r.longestUs}{topMs(r.longestUs)}{r.longestInRange ? ', ' + T.inRange : ''}{:else}-{/if}</td><td>{topNumber(r.reads)}</td><td>{topNumber(r.execs)}</td>
              <td title={r.plans.join(', ')}>{r.plans.length + r.plansMore}</td>
              <td>{#if r.planSeen}<span title={T.newPlanHelp}>{T.newPlanSeen}{r.planSeenAt ? ' ' + chartTime(r.planSeenAt, zone) : ''}</span>{:else}-{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="hint">{T.statement}: {T.statementHelp}</p>
  {/if}
  <p class="hint">{topNotes(sql).join(' ')}</p>
  {#if deadlocks}<p data-testid="bb-sql-deadlocks"><strong>{T.deadlocks}:</strong> {deadlocks}</p>{/if}
</section>

<style>
  .bbst { display: grid; gap: var(--space-2); padding: var(--space-4); min-width: 0; }
  h3, p { margin: 0; }
  .hint { color: var(--text-2); font-size: var(--fs-3); }
  .scroll { overflow-x: auto; }
  .obj { display: block; color: var(--text-2); }
  table { border-collapse: collapse; width: 100%; font-size: var(--fs-3); }
  th, td { text-align: right; padding: var(--space-1) var(--space-2); border-bottom: 1px solid var(--line); white-space: nowrap; font-variant-numeric: tabular-nums; }
  th:first-child, td:first-child { text-align: left; }
</style>
