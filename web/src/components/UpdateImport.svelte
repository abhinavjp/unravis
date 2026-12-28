<script lang="ts">
  import { api, type UpdateImportReply } from '../lib/api';
  import { IMPORT_TEXT as T } from '../lib/copy/updatesCopy';
  import { refreshUpdateStatus } from '../lib/updateState.svelte';

  // Offline update (BL-149): the server checks the folder and starts setup; this only shows its answer in words.
  let folder = $state('');
  let busy = $state(false);
  let answer = $state<UpdateImportReply | null>(null);
  let failed = $state(false);

  const said = $derived(failed ? T.noAnswer : !answer ? null : answer.started ? T.started(answer.version ?? '') : (T.refused[answer.code] ?? T.noAnswer));

  async function run(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !folder.trim()) return;
    busy = true;
    answer = null;
    failed = false;
    try {
      // The demo answers with the canned code named in the address (#import=bad-hash); a real build ignores it.
      answer = await api.updateImport(folder, /import=([a-z-]+)/.exec(location.hash)?.[1] ?? '');
      if (answer.started) await refreshUpdateStatus();
    } catch { failed = true; }
    finally { busy = false; }
  }
</script>

<section class="import" aria-labelledby="upd-import-h" data-testid="updates-import">
  <h3 id="upd-import-h">{T.title}</h3>
  <p class="help">{T.help}</p>
  <form onsubmit={run}>
    <label for="upd-import-folder">{T.field}</label>
    <div class="row">
      <input id="upd-import-folder" type="text" bind:value={folder} placeholder={T.placeholder} autocomplete="off" spellcheck="false" aria-describedby="upd-import-help" data-testid="updates-import-folder" />
      <button type="submit" class="secondary-button" disabled={busy || !folder.trim()} data-testid="updates-import-run">{busy ? T.busy : T.button}</button>
    </div>
    <p class="help" id="upd-import-help">{T.fieldHelp}</p>
  </form>
  <div aria-live="polite">
    {#if said}
      <div class="said" class:bad={!answer?.started} data-testid="updates-import-result" data-code={answer?.code ?? 'no-answer'}>
        <b>{said.title}</b>
        <span>{said.next}</span>
      </div>
    {/if}
  </div>
</section>

<style>
  .import { display: grid; gap: var(--space-2); padding-top: var(--space-4); border-top: 1px solid var(--line); }
  h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .help { margin: 0; color: var(--text-2); font-size: 12.5px; line-height: 1.5; }
  form { display: grid; gap: var(--space-1); }
  label { font-size: 13.5px; font-weight: 500; }
  .row { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  input { flex: 1 1 260px; min-width: 0; min-height: 34px; padding: 6px 10px; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font: inherit; font-size: 13px; }
  input:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .said { display: grid; gap: 2px; padding: var(--space-3); border: 1px solid var(--accent); border-radius: var(--radius-sm); background: var(--surface-2); font-size: 13px; line-height: 1.5; }
  .said.bad { border-color: var(--bad); }
  .said span { color: var(--text-2); }
</style>
