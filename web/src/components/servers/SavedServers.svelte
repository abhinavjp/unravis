<script lang="ts">
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';

  let { flow, connectionBusy }: { flow: ServersFlow; connectionBusy: boolean } = $props();
  let forgetAsk = $state('');
</script>

<aside class="sv-saved">
  <section class="sv-panel">
    <header><h4>{T.savedHeading}</h4></header>
    <div class="sv-in">
      {#if flow.list === null}
        <p class="sv-note" role="status">{T.savedLoading}</p>
      {:else if flow.listError}
        <p class="sv-bad" role="alert">{T.savedFailed} {flow.listError} <button type="button" class="quiet-button" onclick={() => flow.load()}>{T.retry}</button></p>
      {:else if flow.list.length === 0}
        <p class="sv-note">{T.savedEmpty}</p>
      {:else}
        <p class="sv-note">{T.savedReason}</p>
        <ul class="sv-list">
          {#each flow.list as s (s.id)}
            <li class="sv-row">
              <div class="sv-row-main">
                <strong>{s.name}</strong>
                <span class="sv-chip">{s.hostKey ? T.savedTrusted : T.savedNotTrusted}</span>
                {#if s.running}<span class="sv-chip sv-chip-live">{T.savedRunning}</span>{/if}
                <span class="sv-note">{s.user}@{s.host}:{s.port}{#if (s.minionIds?.length ?? 0) > 0} . {T.savedMachines(s.minionIds?.length ?? 0)}{/if}</span>
                {#if !s.hasSecret}<span class="sv-note">{T.savedNoSecret}</span>{/if}
              </div>
              {#if forgetAsk === s.id}
                <div class="sv-confirm" role="group" aria-label={T.savedForget + ' ' + s.name}>
                  <p>{T.savedForgetAsk}</p>
                  <div class="sv-actions">
                    <button type="button" class="secondary-button" disabled={!!flow.busy} onclick={async () => { await flow.forget(s); forgetAsk = ''; }}>{T.savedForgetYes}</button>
                    <button type="button" class="quiet-button" onclick={() => { forgetAsk = ''; }}>{T.savedForgetNo}</button>
                  </div>
                </div>
              {:else}
                <div class="sv-actions">
                  <button type="button" class="secondary-button" disabled={connectionBusy} onclick={() => flow.use(s)}>{T.savedUse}</button>
                  <button type="button" class="quiet-button" disabled={!!flow.busy || !!s.running} onclick={() => { forgetAsk = s.id; }}>{T.savedForget}</button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </section>
  <div class="sv-promise-box"><strong>{T.promiseHeading}</strong><ul>{#each T.promises as promise}<li>{promise}</li>{/each}</ul><p>{T.readOnly}</p></div>
</aside>

<style>
  .sv-saved { display: grid; gap: var(--space-4); min-width: 0; }
  .sv-promise-box { padding: var(--space-3) var(--space-4); border: 1px solid var(--line); color: var(--text-2); font-size: var(--fs-3); }
  .sv-promise-box strong { color: var(--text); }
  .sv-promise-box ul { margin-block: var(--space-2); padding-inline-start: var(--space-4); }
  .sv-promise-box p { margin: 0; }
  .sv-list { margin: 0; padding: 0; list-style: none; }
  .sv-confirm { display: grid; gap: var(--space-2); padding: var(--space-2); border: 1px solid var(--line); background: var(--surface-2); }
  .sv-confirm p { margin: 0; }
  .sv-chip-live { color: var(--text); border-color: var(--accent); }
</style>
