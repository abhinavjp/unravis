<script lang="ts">
  // BL-1073: the settings changes of the recorder on this PC, and the undo of the newest one. Screen only. Windows asks
  // before the list is read and before anything is undone. Query text is never switched back on without a second yes.
  import { BlackboxError, blackboxApi, type ConfigChange, type ConfigChanges } from '../lib/blackbox';
  import { CHANGES as T } from '../lib/copy/blackboxSettingsChangesCopy';

  let { when, onChanged }: { when: (iso?: string) => string; onChanged: () => Promise<void> } = $props();

  let list = $state<ConfigChanges>();
  let busy = $state<'' | 'read' | 'undo'>('');
  let step = $state<'' | 'ask' | 'text'>('');
  let target = $state(0);
  let problem = $state('');
  let done = $state('');

  const say = (error: unknown): string => error instanceof BlackboxError ? [error.refusal.what ?? error.refusal.error, error.refusal.next].filter(Boolean).join(' ') : String(error);

  async function read() {
    busy = 'read';
    problem = '';
    step = '';
    try { list = await blackboxApi.configHistory(); }
    catch (error) { problem = say(error); list = undefined; }
    finally { busy = ''; }
  }
  function ask(row: ConfigChange) {
    target = row.seq;
    step = 'ask';
    problem = '';
    done = '';
  }
  async function undo(confirmQueryText: boolean) {
    busy = 'undo';
    problem = '';
    try {
      const answer = await blackboxApi.configRollback(target, confirmQueryText);
      done = [T.done, answer.sqlNote].filter(Boolean).join(' ');
      step = '';
      list = undefined;
      await onChanged();
    } catch (error) {
      if (error instanceof BlackboxError && error.refusal.reason === 'confirm-query-text') step = 'text';
      else {
        step = '';
        problem = say(error);
        list = undefined; // what was on screen may be out of date: read it again before another try
      }
    } finally { busy = ''; }
  }
</script>

<div class="changes">
  <p>{T.intro}</p>
  <p><button type="button" class="btn" data-act="changes-read" disabled={!!busy} onclick={() => void read()}>{list ? T.again : T.read}</button></p>
  <p role="status" aria-live="polite">{busy === 'read' ? T.reading : busy === 'undo' ? T.working : done}</p>
  {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
  {#if list}
    {#if !list.verified}<p class="bad">{T.unverified(list.problem ?? '')}</p>{/if}
    {#if list.pending}<p class="bad">{T.pending}</p>{/if}
    {#if !list.changes.length}
      <p>{T.none}</p>
    {:else}
      <ul>
        {#each list.changes as row (row.seq)}
          <li data-seq={row.seq}>
            <span class="what"><strong>{row.seq}. {row.detail}</strong><span class="meta">{when(row.at)} · {row.who} · {T.results[row.result] ?? row.result}</span></span>
            {#if row.seq === list.undo && !step}<button type="button" class="btn" data-act="changes-undo" disabled={!!busy} onclick={() => ask(row)}>{T.undo}</button>{/if}
            {#if row.seq === target && step}
              <div class="ask">
                {#if step === 'text'}
                  <p role="alert">{T.textAsk}</p>
                  <p>{T.textWarning}</p>
                  <button type="button" class="btn danger" data-act="changes-text-yes" disabled={!!busy} onclick={() => void undo(true)}>{T.textYes}</button>
                {:else}
                  <p>{T.ask(row.seq)}</p>
                  <button type="button" class="btn primary" data-act="changes-yes" disabled={!!busy} onclick={() => void undo(false)}>{T.yes}</button>
                {/if}
                <button type="button" class="btn" data-act="changes-no" disabled={!!busy} onclick={() => (step = '')}>{T.no}</button>
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
</div>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; justify-content: space-between; padding: var(--space-3) 0; border-top: 1px solid var(--line); }
  .what { display: flex; flex-direction: column; min-width: 0; overflow-wrap: anywhere; }
  .meta { color: var(--text-2); }
  .ask { flex: 1 1 100%; }
  .bad { color: var(--bad); }
</style>
