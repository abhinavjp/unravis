<script lang="ts">
  import { onMount } from 'svelte';
  import type { BlackboxItem, ThisPc } from '../../lib/blackbox';
  import { checks, checkSources, canAsk, sourcesOf } from '../../lib/blackboxCheck.svelte';
  import { CHECK_KINDS, checkKey, requestFor, stateOf, summaryText, type CheckJob } from '../../lib/blackboxCheck';
  import { CHK_TEXT, type CheckKind } from '../../lib/copy/blackboxCheckCopy';
  import { app, openConnections } from '../../lib/appState.svelte';
  import CheckConnection from './CheckConnection.svelte';

  /**
   * The Connections section of the Blackbox status pop-up: SQL Server, Redis and MongoDB of one Blackbox, each with the shared Check
   * box, and "Check all three". It works for a Blackbox on this PC and on another server, and does not need a recorder installed here.
   * Nothing is asked until a button is pressed.
   */
  let { item, thisPc, onSetUp }: { item: BlackboxItem; thisPc?: ThisPc; onSetUp?: (kind: CheckKind) => void } = $props();

  onMount(() => { void checkSources.load(app.info?.demo === true); });

  const src = $derived(sourcesOf(item, thisPc));
  const states = $derived(CHECK_KINDS.map((k) => stateOf(checks.get(checkKey(item.id, k)), canAsk(src[k]))));
  const summary = $derived(summaryText(states));
  const typed = $derived(checkSources.typedFor(item.id));
  const anySet = $derived(CHECK_KINDS.some((k) => canAsk(src[k])));

  function password(): string { return ''; }

  function all(): void {
    const jobs: CheckJob[] = [];
    for (const k of CHECK_KINDS) {
      const req = requestFor(src[k], password());
      if (typeof req !== 'string') jobs.push({ key: checkKey(item.id, k), body: () => req });
    }
    if (jobs.length) void checks.runAll(jobs);
  }

  function pick(kind: CheckKind, value: string): void {
    checkSources.pick(item.id, kind, value);
    checks.forget(checkKey(item.id, kind));
  }

  function typeAddr(part: Partial<{ host: string; port: string }>): void {
    checkSources.setTyped(item.id, part);
    checks.forget(checkKey(item.id, 'redis'));
  }

  function setIt(kind: CheckKind): void {
    if (onSetUp) onSetUp(kind);
    else void openConnections('saved');
  }
</script>

<section class="conns" data-connections={item.id} aria-labelledby={'conns-' + item.id}>
  <div class="head">
    <h3 id={'conns-' + item.id}>{CHK_TEXT.heading}</h3>
    <button type="button" class="secondary-button" data-check-all disabled={!anySet || checks.allRunning} onclick={all}>{checks.allRunning ? CHK_TEXT.checkAllRunning : CHK_TEXT.checkAll}</button>
  </div>
  <p class="note">{CHK_TEXT.intro}</p>
  <p class="summary" data-check-summary role="status" aria-live="polite">{summary}</p>
  <div class="rows">
    {#each CHECK_KINDS as k (k)}
      {@const r = src[k]}
      <CheckConnection scope={item.id} kind={k} set={canAsk(r)} addr={r.addr} server={item.name} sqlThisPc={r.thisPc}
        body={(pw) => requestFor(r, pw)} onSetIt={() => setIt(k)} fixText={() => (k === 'sql' ? thisPc?.sqlGrantScript : k === 'redis' ? thisPc?.redisAclScript : thisPc?.mongoAclScript) ?? ''}>
        {#if (k === 'sql' || k === 'mongo') && !r.thisPc && r.candidates.length}
          <label class="pick">{CHK_TEXT.pickLabel}
            <select value={r.savedId} onchange={(e) => pick(k, e.currentTarget.value)}>
              <option value="">{CHK_TEXT.pickNone}</option>
              {#each r.candidates as c (c.id)}<option value={c.id}>{c.label}{c.server && c.server !== c.label ? ', ' + c.server : ''}</option>{/each}
            </select>
          </label>
          {#if r.autoPicked}<span class="note">{CHK_TEXT.pickNote(item.name)}</span>{:else if !r.savedId}<span class="note">{CHK_TEXT.pickAny}</span>{/if}
        {/if}
        {#if k === 'redis' && r.askAddress}
          <span class="note">{CHK_TEXT.redisAsk}</span>
          <div class="addr-fields">
            <label>{CHK_TEXT.redisHost}<input type="text" autocomplete="off" spellcheck="false" value={typed.host} oninput={(e) => typeAddr({ host: e.currentTarget.value })} /></label>
            <label class="port">{CHK_TEXT.redisPort}<input type="text" inputmode="numeric" autocomplete="off" value={typed.port} oninput={(e) => typeAddr({ port: e.currentTarget.value })} /></label>
          </div>
        {/if}
      </CheckConnection>
    {/each}
  </div>
</section>

<style>
  .conns { display: grid; gap: var(--space-2, 8px); }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
  h3 { margin: 0; font-size: var(--fs-5, 15px); font-weight: 600; }
  .note { margin: 0; color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .summary { margin: 0; font-size: 13px; font-weight: 600; }
  .summary:empty { display: none; }
  .rows { display: grid; gap: var(--space-3, 12px); }
  .pick, .addr-fields label { display: grid; gap: 2px; font-size: 12px; color: var(--text-2); }
  .pick select, .addr-fields input { font: inherit; color: var(--text); background: var(--surface); border: 1px solid var(--control-line, var(--line)); border-radius: var(--radius-sm, 6px); padding: 6px 8px; min-height: 34px; max-width: 100%; box-sizing: border-box; }
  .addr-fields { display: flex; flex-wrap: wrap; gap: 8px; }
  .addr-fields label { flex: 1 1 180px; }
  .addr-fields .port { flex: 0 0 90px; }
  .addr-fields input:focus-visible, .pick select:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
</style>
