<script lang="ts">
  import RouteCards from './RouteCards.svelte';
  import SavedServers from './SavedServers.svelte';
  import StepHeading from './StepHeading.svelte';
  import HelpTip from './HelpTip.svelte';
  import StepFooter from './StepFooter.svelte';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { connectProblems, findConnection, matchesConnection, type AuthKind } from '../../lib/servers';

  // Step 1. The saved servers, then the form for a new one. A password or key is read from its field at the moment of sending,
  // and the field is emptied after it is saved. It is never held in this page's state.
  let { flow }: { flow: ServersFlow } = $props();

  const form = $derived(flow.draft);
  let hasSecret = $state(false);
  let tried = $state(false);
  let passwordEl = $state<HTMLInputElement>();
  let passphraseEl = $state<HTMLInputElement>();
  let keyEl = $state<HTMLInputElement>();

  // The secret-only form for a saved server that has none.
  const secretAuth = $derived<AuthKind>(flow.server?.auth ?? 'password');
  const saved = $derived(matchesConnection(form, flow.server) ? flow.server : findConnection(form, flow.list));
  const savedSecret = $derived(!!saved?.hasSecret);
  const problems = $derived(connectProblems(form, hasSecret || savedSecret));
  const connectionBusy = $derived(flow.busy === 'connect' || flow.busy === 'secret' || flow.busy === 'forget');

  function clearSecrets() {
    if (passwordEl) passwordEl.value = '';
    if (passphraseEl) passphraseEl.value = '';
    if (keyEl) keyEl.value = '';
    hasSecret = false;
  }

  function noteSecret() {
    hasSecret = form.auth === 'password' ? !!passwordEl?.value : !!keyEl?.files?.length;
  }

  function switchAuth(auth: AuthKind) {
    if (form.auth === auth) return;
    clearSecrets();
    form.auth = auth;
  }

  async function readSecret(auth: AuthKind): Promise<string> {
    if (auth === 'password') return passwordEl?.value ?? '';
    const file = keyEl?.files?.[0];
    return file ? await file.text() : '';
  }

  async function submit(event: Event) {
    event.preventDefault();
    tried = true;
    if (problems.length || connectionBusy) return;
    const element = event.currentTarget as HTMLFormElement;
    const draft = form;
    const auth = draft.auth;
    let secret = '', passphrase = '';
    try {
      secret = await readSecret(auth);
      if (!element.isConnected || draft !== form || draft.auth !== auth || connectionBusy) return;
      passphrase = secret && auth === 'key' ? passphraseEl?.value ?? '' : '';
      if (await flow.connect(draft, secret, passphrase)) clearSecrets();
    } finally { secret = ''; passphrase = ''; }
  }

  async function submitSecret(event: Event) {
    event.preventDefault();
    if (connectionBusy) return;
    const element = event.currentTarget as HTMLFormElement;
    const server = flow.server;
    const auth = secretAuth;
    let secret = '', passphrase = '';
    try {
      secret = await readSecret(auth);
      if (!element.isConnected || server !== flow.server || connectionBusy) return;
      passphrase = secret && auth === 'key' ? passphraseEl?.value ?? '' : '';
      if (secret && await flow.saveSecret(auth, secret, passphrase)) clearSecrets();
    } finally { secret = ''; passphrase = ''; }
  }

</script>

<section class="sv-block" aria-labelledby="sv-connect-title">
  <StepHeading id="sv-connect-title" title={flow.needSecret ? flow.server?.name || T.connectTitle : T.connectTitle} purpose={flow.needSecret ? T.secretNeeded : T.connectLead} />

  {#if flow.needSecret && flow.server}
    <form id="sv-secret-form" class="sv-form" onsubmit={submitSecret} autocomplete="off">
      {#if secretAuth === 'password'}
        <div class="sv-field"><label for="field-password">{T.fieldPassword}</label>
          <input id="field-password" type="password" bind:this={passwordEl} autocomplete="off" oninput={() => { hasSecret = !!passwordEl?.value; }} />
          <HelpTip id={flow.needSecret ? "help-saved-password" : "help-password"} label={T.helpLabel(T.fieldPassword)} text={T.fieldPasswordHelp} /></div>
      {:else}
        <div class="sv-field"><label for="field-keyfile">{T.fieldKeyFile}</label>
          <input id="field-keyfile" type="file" bind:this={keyEl} onchange={() => { hasSecret = !!keyEl?.files?.length; }} />
          <small>{T.fieldChooseKeyReason}</small></div>
        <div class="sv-field"><label for="field-passphrase">{T.fieldPassphrase}</label>
          <input id="field-passphrase" type="password" bind:this={passphraseEl} autocomplete="off" />
          <small>{T.fieldPassphraseHelp}</small></div>
      {/if}

    </form>
    <StepFooter back={() => flow.reset()} primary={{ label: T.secretSave, form: "sv-secret-form", disabled: !hasSecret || connectionBusy, busyLabel: connectionBusy ? T.working : undefined }} />
  {:else}
    <RouteCards bind:os={form.os} />
    <div class="sv-columns">
    <form id="sv-connect-form" class="sv-form" onsubmit={submit} autocomplete="off" novalidate>
      <div class="sv-field"><label for="field-host">{T.fieldHost}</label><HelpTip id="help-host" label={T.helpLabel(T.fieldHost)} text={T.fieldHostHelp} /><input id="field-host" type="text" bind:value={form.host} autocomplete="off" spellcheck="false" /></div>
      <div class="sv-two">
        <div class="sv-field"><label for="field-port">{T.fieldPort}</label><HelpTip id="help-port" label={T.helpLabel(T.fieldPort)} text={T.fieldPortHelp} /><input id="field-port" type="number" min="1" max="65535" value={form.port} oninput={(event) => { form.port = event.currentTarget.value; }} /></div>
        <div class="sv-field"><label for="field-user">{T.fieldUser}</label><HelpTip id="help-user" label={T.helpLabel(T.fieldUser)} text={T.fieldUserHelp} /><input id="field-user" type="text" bind:value={form.user} autocomplete="off" spellcheck="false" /></div>
      </div>
      <div class="sv-field">
        <label for="field-name">{T.fieldName}</label>
        <input id="field-name" type="text" bind:value={form.name} aria-describedby="help-name" />
        <small id="help-name">{T.fieldNameHelp}</small>
      </div>
      <div class="sv-field">
        <label for="field-seed">{T.fieldSeed}</label>
        <input id="field-seed" type="text" bind:value={form.seedMachine} spellcheck="false" aria-describedby="help-seed" />
        <small id="help-seed">{T.fieldSeedHelp}</small>
      </div>
      <fieldset class="sv-field"><legend>{T.fieldAuth}</legend><div class="segmented" role="group" aria-label={T.fieldAuth}>
        <button type="button" aria-pressed={form.auth === 'password'} onclick={() => switchAuth('password')}>{T.authPassword}</button>
        <button type="button" aria-pressed={form.auth === 'key'} onclick={() => switchAuth('key')}>{T.authKey}</button>
      </div></fieldset>
      {#if form.auth === 'password'}
        <div class="sv-field"><label for="field-password">{T.fieldPassword}</label>
          <input id="field-password" type="password" bind:this={passwordEl} autocomplete="new-password" placeholder={savedSecret ? T.secretKeepLocal : undefined} oninput={noteSecret} />
          <HelpTip id={flow.needSecret ? "help-saved-password" : "help-password"} label={T.helpLabel(T.fieldPassword)} text={T.fieldPasswordHelp} /></div>
      {:else}
        <div class="sv-field"><label for="field-keyfile">{T.fieldKeyFile}</label>
          <input id="field-keyfile" type="file" bind:this={keyEl} onchange={noteSecret} aria-describedby={savedSecret ? 'sv-saved-key' : undefined} />
          {#if savedSecret}<small id="sv-saved-key">{T.secretKeepLocal}</small>{/if}
          <small>{T.fieldChooseKeyReason}</small></div>
        <div class="sv-field"><label for="field-passphrase">{T.fieldPassphrase}</label>
          <input id="field-passphrase" type="password" bind:this={passphraseEl} autocomplete="new-password" />
          <small>{T.fieldPassphraseHelp}</small></div>
      {/if}

      {#if tried && problems.length}
        <ul class="sv-problems" role="alert">{#each problems as p (p)}<li>{p}</li>{/each}</ul>
      {/if}

    </form>
    <SavedServers {flow} {connectionBusy} />
    </div>
    <StepFooter primary={{ label: T.connectGo, form: "sv-connect-form", disabled: connectionBusy, busyLabel: connectionBusy ? T.connecting : undefined }} />
  {/if}
</section>

<style>
  .sv-columns { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(0, 1fr); gap: var(--space-6); align-items: start; }
  .sv-two { display: grid; grid-template-columns: minmax(0, 90px) minmax(0, 1fr); gap: var(--space-3); }
  .sv-problems { margin: 0; padding-inline-start: var(--space-5); color: var(--bad); font-size: var(--fs-3); }
  @media (max-width: 760px) { .sv-columns { grid-template-columns: minmax(0, 1fr); gap: var(--space-4); } }
</style>
