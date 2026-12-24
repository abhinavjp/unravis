<script lang="ts">
  import { onMount } from 'svelte';
  import type { BlackboxItem } from '../lib/blackbox';
  import { SD_TEXT as T } from '../lib/copy/serverDetailsCopy';
  import { changeKind, changeSentence, dotNetName, groupByDay, isStale, readServerDetails, type ChangeKind, type FactsAnswer, type SetFact, type Span } from '../lib/serverDetails';
  import { formatTime } from '../lib/time';
  import { timeZone } from '../lib/timeZone.svelte';

  // Server details of one Blackbox (BL-1325): how the server is set up now, and below it what changed in the chosen time.
  let { item, onClose }: { item: BlackboxItem; onClose: () => void } = $props();

  const PAGE = 20;
  let dialog = $state<HTMLDialogElement>();
  let span = $state<Span>('24h');
  let answer = $state.raw<FactsAnswer | null>(null);
  let busy = $state(true);
  let failed = $state('');
  let kind = $state<'all' | ChangeKind>('all');
  let limit = $state(PAGE);
  let run = 0;

  const when = (iso: string) => formatTime(iso, { zone: timeZone.zone, precision: 'minute', suffix: false, fallback: '' });
  const day = (iso: string) => formatTime(iso, { zone: timeZone.zone, precision: 'minute', suffix: false, fallback: '' }).replace(/,? \d{2}:\d{2}$/, '');
  const clock = (iso: string) => when(iso).match(/\d{2}:\d{2}$/)?.[0] ?? '';
  let loadedAt = $state(Date.now());
  const certDay = (iso: string) => formatTime(iso, { zone: timeZone.zone, precision: 'minute', year: true, suffix: false, fallback: '' }).replace(/,? \d{2}:\d{2}$/, '');
  const latest = $derived(answer?.facts.latest ?? null);
  const changes = $derived(answer?.facts.changes ?? []);
  const kinds = $derived((['restart', 'service', 'settings', 'certificate'] as const).map((k) => ({ k, n: changes.filter((c) => changeKind(c.what) === k).length })).filter((k) => k.n));
  const shown = $derived(kind === 'all' ? changes : changes.filter((c) => changeKind(c.what) === kind));
  const groups = $derived(groupByDay(shown, limit, day));
  const sets = $derived<[string, SetFact | undefined][]>([[T.tasks, latest?.scheduledTasks], [T.firewall, latest?.firewall], [T.dns, latest?.dns], [T.bindings, latest?.iisBindings], [T.pools, latest?.iisPools]]);

  async function load() {
    const mine = ++run;
    busy = true;
    failed = '';
    try {
      const got = await readServerDetails(item.id, span);
      if (mine !== run) return;
      answer = got;
      loadedAt = Date.now();
    } catch (error) {
      if (mine !== run) return;
      answer = null;
      failed = error instanceof Error ? error.message : T.readError;
    } finally {
      if (mine === run) busy = false;
    }
  }

  function pick(next: Span) {
    if (next === span) return;
    span = next;
    answer = null;
    kind = 'all';
    limit = PAGE;
    void load();
  }

  onMount(() => { dialog?.showModal(); void load(); });
</script>

<!-- Esc closes this pop-up only. -->
<svelte:window onkeydowncapture={(e) => { if (e.key !== 'Escape' || !dialog?.open) return; e.preventDefault(); e.stopPropagation(); dialog.close(); }} />

<dialog bind:this={dialog} class="sd" aria-labelledby="sd-title" onclose={onClose}>
  <header class="sd-head">
    <div class="sd-title"><h2 id="sd-title">{T.title}</h2><p>{T.host(item.name)}{#if latest}{' '}{T.lastReading(when(latest.t))}{/if}</p></div>
    <button type="button" class="secondary-button" disabled={busy} onclick={() => void load()}>{T.refresh}</button>
  </header>
  <div class="sd-body" aria-busy={busy}>
    <div class="sd-row" role="group" aria-label={T.spanLabel}>
      <span>{T.spanLabel}</span>
      {#each ['24h', '7d'] as const as s (s)}<button type="button" class="secondary-button sd-pick" aria-pressed={span === s} onclick={() => pick(s)}>{T.span[s]}</button>{/each}
    </div>
    {#if failed}
      <div class="sd-note bad" role="alert"><p>{failed}</p><button type="button" class="primary-button" onclick={() => void load()}>{T.retry}</button></div>
    {:else if busy && !answer}
      <p class="sd-note" role="status">{T.loading}</p>
    {:else if !latest}
      <p class="sd-note warn" role="status">{T.noReading(T.spanWords[span])}</p>
    {:else}
      {#if isStale(latest.t, loadedAt)}<p class="sd-note warn">{T.stale(when(latest.t))}</p>{/if}
      {#if latest.pendingReboot}<p class="sd-note warn">{T.rebootPending}</p>{/if}
      <section aria-labelledby="sd-setup">
        <h3 id="sd-setup">{T.setup}</h3>
        <dl>
          <dt>{T.windows}</dt><dd>{latest.os || T.notRead}</dd>
          <dt>{T.iis}</dt><dd>{latest.iis || T.notFound}</dd>
          <dt>{T.dotnet}</dt><dd>{latest.dotNetRelease ? dotNetName(latest.dotNetRelease) : T.notFound}</dd>
          {#each latest.sql as q (q.instance)}<dt>{T.sqlOf(q.instance)}</dt><dd>{q.version || T.notRead}</dd>{:else}<dt>{T.sql}</dt><dd>{T.notFound}</dd>{/each}
          <dt>{T.serverTimeZone}</dt><dd>{latest.zone || T.notRead}</dd>
          <dt>{T.restartedAt}</dt><dd>{latest.bootTime ? when(latest.bootTime) : T.notRead}</dd>
        </dl>
        <h4>{T.services}</h4>
        <dl>{#each latest.services as s (s.name)}<dt>{s.name}</dt><dd>{T.service(s.state, s.start)}</dd>{:else}<dt>{T.services}</dt><dd>{T.none}</dd>{/each}</dl>
        <h4>{T.certificates}</h4>
        <dl>{#each latest.certificates as c (c.id)}<dt>{c.id}</dt><dd class:warn={c.state === 'ends-soon'} class:bad={c.state === 'expired'}>{T.certificate(certDay(c.notAfter), c.daysLeft)}</dd>{:else}<dt>{T.certificates}</dt><dd>{latest.unread.includes('certs') ? T.notRead : T.none}</dd>{/each}</dl>
        <h4>{T.otherSettings}</h4>
        <dl>
          <dt>{T.updates}</dt>
          <dd>{#if latest.hotfixes}<details><summary>{T.updatesCount(latest.hotfixes.length)}</summary><p>{latest.hotfixes.join(', ')}</p></details>{:else}{T.notRead}{/if}</dd>
          {#each sets as [label, set] (label)}<dt>{label}</dt><dd>{set ? T.items(set.count) : !latest.iis && (label === T.bindings || label === T.pools) ? T.notFound : T.notRead}</dd>{/each}
        </dl>
        {#if latest.unread.length}<p class="sd-hint">{T.unreadNote(latest.unread.join(', '))}</p>{/if}
      </section>

      <section class="sd-changes" aria-labelledby="sd-changes">
        <h3 id="sd-changes">{T.changes}</h3>
        <p class="sd-hint">{T.readings(answer?.facts.readings ?? 0, T.spanWords[span])}</p>
        {#if (answer?.facts.readings ?? 0) < 2}
          <p class="sd-note">{T.oneReading}</p>
        {:else if !changes.length}
          <p class="sd-note good">{T.noChanges(T.spanWords[span])}</p>
        {:else}
          {#if kinds.length > 1}
            <div class="sd-row" role="group" aria-label={T.filterLabel}>
              <button type="button" class="secondary-button sd-pick" aria-pressed={kind === 'all'} onclick={() => { kind = 'all'; limit = PAGE; }}>{T.kinds.all} ({changes.length})</button>
              {#each kinds as k (k.k)}<button type="button" class="secondary-button sd-pick" aria-pressed={kind === k.k} onclick={() => { kind = k.k; limit = PAGE; }}>{T.kinds[k.k]} ({k.n})</button>{/each}
            </div>
          {:else}
            <p class="sd-hint">{T.count(changes.length)}</p>
          {/if}
          {#each groups as g (g.day)}
            <h4>{g.day}</h4>
            <ul>{#each g.changes as c, i (c.t + c.what + (c.name ?? '') + i)}<li><time datetime={c.t}>{clock(c.t)}</time><span>{changeSentence(c, when)}</span></li>{/each}</ul>
          {/each}
          {#if shown.length > limit}<button type="button" class="secondary-button" onclick={() => (limit += PAGE)}>{T.showMore(Math.min(PAGE, shown.length - limit))}</button>{/if}
          {#if answer?.facts.changesMore}<p class="sd-hint">{T.leftOut(answer.facts.changesMore)}</p>{/if}
          <p class="sd-hint">{T.whenNote} {T.setsNote}</p>
        {/if}
      </section>
    {/if}
  </div>
  <footer class="sd-foot"><button type="button" class="secondary-button" onclick={() => dialog?.close()}>{T.close}</button></footer>
</dialog>

<style>
  .sd[open] { display: flex; flex-direction: column; }
  .sd { width: min(760px, calc(100vw - 32px)); max-height: calc(100vh - 32px); padding: 0; overflow: hidden; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); }
  .sd::backdrop { background: var(--scrim); }
  .sd-head, .sd-foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-5); }
  .sd-head { border-bottom: 1px solid var(--line); }
  .sd-foot { border-top: 1px solid var(--line); }
  .sd-title { margin-right: auto; min-width: 0; overflow-wrap: anywhere; }
  .sd h2, .sd h3, .sd h4, .sd p { margin: 0; }
  .sd-title p, .sd-hint { color: var(--text-2); font-size: 13px; }
  .sd-body { display: grid; grid-auto-rows: max-content; flex: 1 1 auto; min-height: 0; overflow: auto; gap: var(--space-4); padding: var(--space-5); min-width: 0; }
  section { display: grid; gap: var(--space-2); min-width: 0; }
  .sd-changes { border-top: 1px solid var(--line); padding-top: var(--space-4); }
  h4 { font-size: 13px; color: var(--text-2); margin-top: var(--space-2) !important; }
  .sd-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .sd-pick[aria-pressed='true'] { border-color: var(--accent); color: var(--accent); }
  .sd-note { padding: var(--space-3) var(--space-4); background: var(--surface-2); border-left: 4px solid var(--line); }
  .sd-note.warn { border-left-color: var(--warn); }
  .sd-note.bad { border-left-color: var(--bad); }
  .sd-note.good { border-left-color: var(--tone-ok, var(--accent)); }
  dd.warn { color: var(--warn); }
  dd.bad { color: var(--bad); }
  dl { display: grid; grid-template-columns: minmax(120px, 220px) 1fr; margin: 0; }
  dt, dd { margin: 0; padding: 6px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; font-size: 14px; }
  dt { color: var(--text-2); padding-right: var(--space-3); }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: grid; grid-template-columns: 56px 1fr; gap: var(--space-3); padding: 7px 0; border-bottom: 1px solid var(--line); font-size: 14px; }
  time { color: var(--text-2); font-variant-numeric: tabular-nums; }
  @media (max-width: 620px) {
    .sd-body, .sd-head, .sd-foot { padding: var(--space-3); }
    dl { grid-template-columns: 1fr; }
    dt { border-bottom: 0; padding-bottom: 0; }
  }
</style>
