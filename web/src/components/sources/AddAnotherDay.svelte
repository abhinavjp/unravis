<script lang="ts">
  import { onMount } from 'svelte';
  import { dayListView, fetchLaneDays, groupSources, readableByDay, runNotice, shiftDays, type LaneDay, type LaneRunResult, type LaneSource } from '../../lib/lanes';
  import { DAY_TEXT, HUB_TEXT, NUTSHELL } from '../../lib/copy/sourcesCopy';
  import LaneRunner from './LaneRunner.svelte';
  import StateSticker from './StateSticker.svelte';
  import './sources.css';

  // Screen 113: read another day of a SQL Server the case already holds. Only SQL can be read by day; MongoDB keeps just the latest profiler
  // entries, so it is listed as "Not by day" with the reason. The new range starts as the same hours on the next day. The days already held
  // are never replaced: a day is added next to them.
  let { caseId, readOnly = false, onGone, onDone, onCancel, onReadSql }: { caseId: string; readOnly?: boolean; onGone?: () => void; onDone?: () => void; onCancel?: () => void; onReadSql?: () => void } = $props();

  let days = $state.raw<LaneDay[]>([]);
  let loaded = $state(false);
  let pickKey = $state('');
  let said = $state<{ good: boolean; text: string } | null>(null);

  const sources = $derived<LaneSource[]>(groupSources(days));
  const byDay = $derived(sources.filter(s => readableByDay(s.kind)));
  const picked = $derived(byDay.find(s => s.key === pickKey) ?? byDay[0] ?? null);
  const latest = $derived(picked ? picked.days[0] : null);
  const preset = $derived(latest ? shiftDays(latest.incident, 1) : null);
  const range = (w: { start: string; end: string }) => `${w.start.slice(0, 16).replace('T', ' ')} to ${w.end.slice(0, 16).replace('T', ' ')}`;

  // A failed read must not look like "the case holds nothing" (RV-UI-8): it says so, keeps the days already shown and offers Try again.
  let loadFailed = $state(false);
  const shown = $derived(dayListView({ loaded, loadFailed, daysHeld: days.length, byDayCount: byDay.length, canReadSql: !!onReadSql }));
  async function load() {
    try { days = await fetchLaneDays(caseId); loadFailed = false; } catch { loadFailed = true; }
    loaded = true;
  }
  onMount(() => { void load(); });
  async function ran(result: LaneRunResult) {
    // One sentence for the last press only: this page says it (ownNotice), because loading the new day replaces the runner below.
    said = result.saved ? { good: true, text: DAY_TEXT.added } : runNotice(result);
    await load();
    if (result.saved) onDone?.();
  }
</script>

<section class="src" aria-labelledby="day-head" data-add-day>
  <div class="nutshell"><b>{NUTSHELL}</b><p>{DAY_TEXT.lead}</p></div>
  <h3 id="day-head">{DAY_TEXT.heading}</h3>

  {#if shown.view === 'failed'}
    <div class="empty"><p class="say bad" role="alert" data-load-failed>{DAY_TEXT.loadFailed}</p><div class="actions"><button type="button" class="btn-primary" data-load-retry onclick={() => void load()}>{DAY_TEXT.tryAgain}</button></div></div>
  {:else if shown.view === 'empty'}
    <div class="empty"><p>{DAY_TEXT.nothingHeld}</p><p class="hint">{DAY_TEXT.onlyByDay}</p>{#if onReadSql}<div class="actions"><button type="button" class="btn-primary" data-read-first onclick={() => onReadSql?.()}>{DAY_TEXT.readFirst}</button></div>{/if}</div>
  {:else}
    {#if shown.stale}<p class="say bad" role="alert" data-load-failed>{DAY_TEXT.refreshFailed} <button type="button" class="btn" data-load-retry onclick={() => void load()}>{DAY_TEXT.tryAgain}</button></p>{/if}
    <div class="field">
      <h4>{DAY_TEXT.holds}</h4>
      <ul class="rows">
        {#each sources as source (source.key)}
          <li data-source={source.key}>
            <span class="what">
              <span class="name">{source.label}{source.database ? ' · ' + source.database : ''}</span>
              {#if readableByDay(source.kind)}
                {#each source.days as day (day.id)}<span class="hint">{DAY_TEXT.inCase}: {range(day.incident)}</span>{/each}
              {:else}
                <span class="hint">{DAY_TEXT.notByDay}. {DAY_TEXT.profilerWhy}</span>
              {/if}
            </span>
            <StateSticker word={source.days[0]?.state ?? 'Cannot test yet'} />
          </li>
        {/each}
      </ul>
    </div>
    {#if byDay.length > 1}
      <div class="field">
        <label for="day-pick">{DAY_TEXT.pickSource}</label>
        <select id="day-pick" value={picked?.key ?? ''} onchange={(e) => { pickKey = e.currentTarget.value; }}>
          {#each byDay as source (source.key)}<option value={source.key}>{source.label}{source.database ? ' · ' + source.database : ''}</option>{/each}
        </select>
      </div>
    {/if}
    {#if readOnly}
      <p class="hint" data-read-only>{HUB_TEXT.readOnlyWhy}</p>
    {:else if picked && latest && preset}
      {#key picked.key + preset.start}
        <LaneRunner {caseId} kind="sql" {days} database={picked.database} lockDatabase incident={preset} reference={latest.reference}
          connectionLabel={picked.label} ownNotice onStart={() => { said = null; }} onRan={ran} {onGone} />
      {/key}
      <p class="hint">{DAY_TEXT.prefill}</p>
      <p class="hint" data-reference-stays>{DAY_TEXT.referenceStays}</p>
      <p class="hint">{DAY_TEXT.expects}</p>
      <p class="hint">{DAY_TEXT.emptyDay}</p>
      <p class="hint">{DAY_TEXT.rerun}</p>
    {/if}
    {#if said}<p class="say {said.good ? 'good' : 'bad'}" role={said.good ? 'status' : 'alert'} data-said>{said.text}</p>{/if}
  {/if}
  {#if onCancel && shown.cancel}<div class="actions"><button type="button" class="btn" data-day-cancel onclick={() => onCancel?.()}>{DAY_TEXT.cancel}</button></div>{/if}
</section>
