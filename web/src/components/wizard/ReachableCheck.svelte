<script lang="ts">
  import { addByAddress, sourcesView } from '../../lib/wizardSources.svelte';
  import { tick } from 'svelte';
  import { openSidePanel } from '../../lib/appState.svelte';
  import { blackboxApi } from '../../lib/blackbox';
  import { localRedis } from '../../lib/blackboxStatusConnection';
  import { recorderHandoff } from '../../lib/blackboxStatusHandoff.svelte';
  import { FORM } from '../../lib/copy/blackboxConnectionCopy';
  import { api } from '../../lib/api';
  import { redisSaveInput } from '../../lib/wizardRedisSave';
  import { ADDRESS_KINDS } from '../../lib/wizardSources';
  import type { AddressKind } from '../../lib/wizardSources';
  import { SOURCES_TEXT, addressProblemText, kindLabel, reachedText, unreachedText } from '../../lib/copy/wizardSourcesCopy';

  // SQL Server or Redis on another computer, by its address. The address is checked for a reply on that port; it is added either way, and one
  // that did not answer stays on the list, marked, so the person decides. For Redis, a user name, password or name typed here is also saved to
  // the Redis list (BBST-8); the password goes to that one call and is cleared once the address was accepted (it stays in the field for a retry when the address was not).
  let { kind, onDone }: { kind: AddressKind; onDone?: () => void } = $props();

  const uid = $props.id();
  let text = $state('');
  let busy = $state(false);
  let line = $state('');
  let failed = $state(false);
  let field = $state<HTMLInputElement>();
  let user = $state('');
  let password = $state('');
  let connName = $state('');
  let recordingChoice = $state('');
  let recordingButton = $state<HTMLButtonElement>();

  function useForRecording() {
    recorderHandoff.savedRedis = recordingChoice;
    onDone?.();
    openSidePanel('blackbox');
  }

  // "Redis address", not "Redis by address: address" (CASES-14).
  const label = $derived(kindLabel(kind) + ' ' + SOURCES_TEXT.addrLabel.toLocaleLowerCase());

  async function add() {
    if (busy || !ADDRESS_KINDS.includes(kind)) return;
    busy = true; failed = false; line = SOURCES_TEXT.addrChecking;
    recordingChoice = '';
    const typed = text;
    const save = kind === 'redis' ? redisSaveInput(typed, user, password, connName) : null;
    const result = await addByAddress(kind, text);
    busy = false;
    if (!result.ok) {
      failed = true;
      line = result.problem === 'duplicate' ? SOURCES_TEXT.alreadyChosen : result.problem === 'full' ? SOURCES_TEXT.limitFull : addressProblemText(result.problem);
      field?.focus();
      return;
    }
    const shown = text.trim();
    text = '';
    let saved = '';
    if (save) {
      try {
        const row = await api.saveRedisConnection(save);
        saved = ' ' + SOURCES_TEXT.redisSaved;
        if (localRedis.test(row.host)) {
          const blackbox = await blackboxApi.list().catch(() => null);
          if (blackbox?.thisPc.installed && blackbox.items.some((item) => item.thisPc)) recordingChoice = row.id;
        }
      } catch { saved = ' ' + SOURCES_TEXT.redisSaveFailed; }
    }
    user = ''; password = ''; connName = '';
    failed = result.reached !== true;
    const answer = sourcesView.reach[result.key];
    line = result.reached === true ? reachedText(shown) : unreachedText(shown, answer?.state === 'failed' ? answer.reason : 'unknown') + ' ' + SOURCES_TEXT.addrFlagNote;
    line += saved;
    if (recordingChoice) { await tick(); recordingButton?.focus(); }
    else onDone?.();
  }

  function onKey(event: KeyboardEvent) {
    if (event.key === 'Enter' && !event.isComposing) { event.preventDefault(); event.stopPropagation(); void add(); }
  }
</script>

<div class="box">
  <label for="{uid}-addr">{label}</label>
  <input id="{uid}-addr" type="text" bind:this={field} bind:value={text} maxlength="260" autocomplete="off" autocapitalize="off" spellcheck="false"
    aria-describedby="{uid}-hint {uid}-line" aria-invalid={failed && line !== '' ? true : undefined} onkeydown={onKey} />
  <p class="hint" id="{uid}-hint">{SOURCES_TEXT.addrHint}</p>
  {#if kind === 'redis'}
    <p class="hint">{SOURCES_TEXT.redisSaveIntro}</p>
    <label for="{uid}-user">{SOURCES_TEXT.redisUser}</label>
    <input id="{uid}-user" type="text" bind:value={user} maxlength="120" autocomplete="off" autocapitalize="off" spellcheck="false" onkeydown={onKey} />
    <label for="{uid}-pw">{SOURCES_TEXT.redisPassword}</label>
    <input id="{uid}-pw" type="password" bind:value={password} maxlength="256" autocomplete="new-password" spellcheck="false" aria-describedby="{uid}-pwhint" onkeydown={onKey} />
    <p class="hint" id="{uid}-pwhint">{SOURCES_TEXT.redisPasswordHint}</p>
    <label for="{uid}-name">{SOURCES_TEXT.redisName}</label>
    <input id="{uid}-name" type="text" bind:value={connName} maxlength="120" autocomplete="off" onkeydown={onKey} />
  {/if}
  <div class="actions"><button type="button" class="secondary-button" disabled={busy} aria-label="{SOURCES_TEXT.addrCheck}: {kindLabel(kind)}" onclick={() => void add()}>{busy ? SOURCES_TEXT.addrChecking : SOURCES_TEXT.addrCheck}</button></div>
  <p class="line" class:bad={failed} id="{uid}-line" role="status" hidden={line === ''}>{line}</p>
  {#if recordingChoice}
    <p class="hint"><strong>{FORM.caseNext}</strong> {FORM.caseHint}</p>
    <button type="button" class="primary-button" data-act="cw-use" bind:this={recordingButton} onclick={useForRecording}>{FORM.caseUse}</button>
  {/if}
</div>

<style>
  .box { display: grid; gap: var(--space-2); min-width: 0; max-width: 640px; }
  .box label { font-size: var(--fs-3); font-weight: 600; }
  .box input { box-sizing: border-box; width: 100%; max-width: 100%; min-height: 44px; padding: 8px 10px; color: var(--text); background: var(--bg); border: var(--hairline-width) solid var(--control-line); border-radius: var(--radius-sm); font: inherit; font-size: var(--fs-4); }
  .box input:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .box input[aria-invalid='true'] { border-color: var(--bad); }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .line { margin: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .line.bad { color: var(--text); }
  .line[hidden] { display: none; }
</style>
