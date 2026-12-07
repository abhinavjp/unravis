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
  import type { RedisCaseField } from '../../lib/wizardRedisSave';
  import { SOURCES_TEXT, addressProblemText, reachedText, redisSavedText, unreachedText } from '../../lib/copy/wizardSourcesCopy';

  // The case card "Redis connection": Server, Port, User name, Password and Name. "Save connection" always saves to the Redis list (the same list
  // the Blackbox picker uses), then adds the address to the case and says whether the port answered. The password goes to that one call and is
  // cleared at once; it is never shown again and never put into a sentence. "Use it for recording" is offered for Redis on this PC only.
  let { onDone }: { onDone?: () => void } = $props();

  let host = $state('');
  let port = $state('6379');
  let user = $state('');
  let password = $state('');
  let connName = $state('');
  let showPassword = $state(false);
  let busy = $state(false);
  let line = $state('');
  let failed = $state(false);
  let note = $state('');
  let recordingChoice = $state('');
  let bad = $state<{ field: RedisCaseField; message: string } | null>(null);
  let recordingButton = $state<HTMLButtonElement>();
  let fields: Partial<Record<RedisCaseField, HTMLInputElement>> = {};

  function useForRecording() {
    recorderHandoff.savedRedis = recordingChoice;
    onDone?.();
    openSidePanel('blackbox');
  }

  async function save() {
    if (busy) return;
    bad = null; line = ''; note = ''; recordingChoice = ''; failed = false;
    const check = redisSaveInput(host, port, user, password, connName);
    if (!check.ok) { bad = { field: check.field, message: check.message }; fields[check.field]?.focus(); return; }
    busy = true;
    let saved = false;
    let row: { id: string; host: string } | null = null;
    try { row = await api.saveRedisConnection(check.input); saved = true; } catch { saved = false; }
    password = '';
    const result = await addByAddress('redis', check.address);
    busy = false;
    const label = check.input.label;
    const lead = saved ? redisSavedText(label) : SOURCES_TEXT.redisSaveFailed;
    if (!result.ok) {
      failed = !saved;
      const why = result.problem === 'duplicate' ? SOURCES_TEXT.alreadyChosen : result.problem === 'full' ? SOURCES_TEXT.limitFull : addressProblemText(result.problem);
      line = saved ? lead + ' ' + why : why + ' ' + lead;
    } else {
      const answer = sourcesView.reach[result.key];
      failed = !saved || result.reached !== true;
      line = lead + ' ' + (result.reached === true ? reachedText(check.address) : unreachedText(check.address, answer?.state === 'failed' ? answer.reason : 'unknown') + ' ' + SOURCES_TEXT.addrFlagNote);
    }
    if (saved && row) {
      if (localRedis.test(row.host)) {
        const blackbox = await blackboxApi.list().catch(() => null);
        if (blackbox?.thisPc.installed && blackbox.items.some((item) => item.thisPc)) recordingChoice = row.id;
      } else note = SOURCES_TEXT.redisUseThisPcOnly;
    }
    if (recordingChoice) { await tick(); recordingButton?.focus(); }
    else if (result.ok) onDone?.();
  }

  function onKey(event: KeyboardEvent) {
    if (event.key === 'Enter' && !event.isComposing) { event.preventDefault(); event.stopPropagation(); void save(); }
  }
</script>

<div class="cw-card">
  <h3>{SOURCES_TEXT.redisCardHeading}</h3>
  <div class="fld">
    <label for="cw-host">{SOURCES_TEXT.redisHost}</label>
    <input id="cw-host" type="text" bind:this={fields.host} bind:value={host} maxlength="260" placeholder={SOURCES_TEXT.redisHostPlaceholder} autocomplete="off" autocapitalize="off" spellcheck="false"
      aria-describedby="e-cw-host h-cw-host" aria-invalid={bad?.field === 'host' ? true : undefined} onkeydown={onKey} />
    <span class="hint" id="h-cw-host">{SOURCES_TEXT.redisHostHint}</span>
    <span class="f-err" id="e-cw-host" hidden={bad?.field !== 'host'}>{bad?.field === 'host' ? bad.message : ''}</span>
  </div>
  <div class="fld">
    <label for="cw-port">{SOURCES_TEXT.redisPort}</label>
    <input id="cw-port" type="text" inputmode="numeric" bind:this={fields.port} bind:value={port} maxlength="5" autocomplete="off" spellcheck="false"
      aria-describedby="e-cw-port h-cw-port" aria-invalid={bad?.field === 'port' ? true : undefined} onkeydown={onKey} />
    <span class="hint" id="h-cw-port">{SOURCES_TEXT.redisPortHint}</span>
    <span class="f-err" id="e-cw-port" hidden={bad?.field !== 'port'}>{bad?.field === 'port' ? bad.message : ''}</span>
  </div>
  <div class="fld">
    <label for="cw-usr">{SOURCES_TEXT.redisUser}</label>
    <input id="cw-usr" type="text" bind:this={fields.user} bind:value={user} maxlength="120" placeholder={SOURCES_TEXT.redisUserPlaceholder} autocomplete="off" autocapitalize="off" spellcheck="false"
      aria-describedby="e-cw-usr h-cw-usr" onkeydown={onKey} />
    <span class="hint" id="h-cw-usr">{SOURCES_TEXT.redisUserHint}</span>
    <span class="f-err" id="e-cw-usr" hidden></span>
  </div>
  <div class="fld">
    <label for="cw-pw">{SOURCES_TEXT.redisPassword}</label>
    <input id="cw-pw" type={showPassword ? 'text' : 'password'} bind:this={fields.password} bind:value={password} maxlength="256" autocomplete="new-password" spellcheck="false"
      aria-describedby="e-cw-pw h-cw-pw" aria-invalid={bad?.field === 'password' ? true : undefined} onkeydown={onKey} />
    <span class="hint" id="h-cw-pw">{SOURCES_TEXT.redisPasswordHint}</span>
    <span class="f-err" id="e-cw-pw" hidden={bad?.field !== 'password'}>{bad?.field === 'password' ? bad.message : ''}</span>
    <label class="showpw"><input type="checkbox" bind:checked={showPassword} /> {SOURCES_TEXT.redisShowPassword}</label>
  </div>
  <div class="fld">
    <label for="cw-name">{SOURCES_TEXT.redisName}</label>
    <input id="cw-name" type="text" bind:value={connName} maxlength="120" placeholder={SOURCES_TEXT.redisNamePlaceholder} autocomplete="off" aria-describedby="h-cw-name" onkeydown={onKey} />
    <span class="hint" id="h-cw-name">{SOURCES_TEXT.redisNameHint}</span>
  </div>
  <div class="cw-foot"><button type="button" class="primary-button" data-key="cw-save" disabled={busy} onclick={() => void save()}>{busy ? SOURCES_TEXT.redisSaving : SOURCES_TEXT.redisSave}</button></div>
  <div id="cw-res" role="status" aria-live="polite">
    {#if line}<p class="line" class:bad={failed}>{line}</p>{/if}
    {#if note}<p class="hint">{note}</p>{/if}
  </div>
  {#if recordingChoice}
    <p class="hint"><strong>{FORM.caseNext}</strong> {FORM.caseHint}</p>
    <button type="button" class="primary-button" data-act="cw-use" data-key="cw-use" bind:this={recordingButton} onclick={useForRecording}>{FORM.caseUse}</button>
  {/if}
</div>

<style>
  .cw-card { display: grid; gap: var(--space-3); min-width: 0; max-width: 640px; }
  .cw-card h3 { margin: 0; font-size: 15px; color: var(--text); }
  .fld { display: grid; gap: var(--space-1); min-width: 0; }
  .fld label { font-size: var(--fs-3); font-weight: 600; }
  .fld input[type='text'], .fld input[type='password'] { box-sizing: border-box; width: 100%; max-width: 100%; min-height: 44px; padding: 8px 10px; color: var(--text); background: var(--bg); border: var(--hairline-width) solid var(--control-line); border-radius: var(--radius-sm); font: inherit; font-size: var(--fs-4); }
  .fld input:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .fld input[aria-invalid='true'] { border-color: var(--bad); }
  .showpw { font-weight: 400; display: flex; gap: var(--space-2); align-items: center; }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .f-err { color: var(--bad); font-size: var(--fs-3); }
  .f-err[hidden] { display: none; }
  .cw-foot { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; }
  .line { margin: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .line.bad { color: var(--text); }
</style>
