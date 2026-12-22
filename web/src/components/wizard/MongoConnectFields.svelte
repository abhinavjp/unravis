<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { TLSMode } from '../../lib/types';
  import { SOURCES_TEXT } from '../../lib/copy/wizardSourcesCopy';

  // The shared Mongo connection fields: address, user, password and the login database, with the encryption choice when the host asks for it.
  // The caller owns every value (the password too): this component keeps nothing of its own, so nothing typed here outlives the caller's variable.
  type Labels = { uri: string; user: string; password: string; auth: string };
  let {
    uid,
    uri = $bindable(''),
    username = $bindable(''),
    password = $bindable(''),
    authSource = $bindable(''),
    tlsMode = $bindable<TLSMode>('system'),
    addressEl = $bindable<HTMLInputElement | undefined>(),
    labels = { uri: SOURCES_TEXT.mongoUri, user: SOURCES_TEXT.mongoUser, password: SOURCES_TEXT.mongoPassword, auth: SOURCES_TEXT.mongoAuth },
    showTls = false,
    moreOptions = true,
    reveal = true,
    invalid = false,
    describedBy = '',
    passwordPlaceholder = '',
    userPlaceholder = '',
    hint = SOURCES_TEXT.mongoUriHint,
    placeholder = '',
    onedit,
    onpassword,
    onkey,
    onca,
    middle
  }: {
    uid: string;
    uri?: string;
    username?: string;
    password?: string;
    authSource?: string;
    tlsMode?: TLSMode;
    addressEl?: HTMLInputElement;
    labels?: Labels;
    showTls?: boolean;
    // true: the login database sits under a "More options" fold. false: it sits in the row with user and password.
    moreOptions?: boolean;
    // true: a button shows or hides the password while it is typed.
    reveal?: boolean;
    invalid?: boolean;
    describedBy?: string;
    passwordPlaceholder?: string;
    userPlaceholder?: string;
    // The words under the address box and its placeholder; the default hint is for the full connection address.
    hint?: string;
    placeholder?: string;
    onedit?: () => void;
    onpassword?: () => void;
    onkey?: (event: KeyboardEvent) => void;
    onca?: (event: Event) => void;
    // Extra fields that sit between the encryption choice and the user name.
    middle?: Snippet;
  } = $props();

  let shown = $state(false);
</script>

<div class="field">
  <label for="{uid}-uri">{labels.uri}</label>
  <input id="{uid}-uri" type="text" bind:this={addressEl} bind:value={uri} {placeholder} oninput={onedit} autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="2000"
    aria-describedby="{uid}-uri-hint{describedBy !== '' ? ' ' + describedBy : ''}" aria-invalid={invalid ? true : undefined} onkeydown={onkey} />
  <p class="hint" id="{uid}-uri-hint">{hint}</p>
</div>
{#if showTls}
  <div class="field">
    <label for="{uid}-tls">{SOURCES_TEXT.mongoTls}</label>
    <select id="{uid}-tls" bind:value={tlsMode}>
      <option value="system">{SOURCES_TEXT.mongoTlsSystem}</option>
      <option value="custom">{SOURCES_TEXT.mongoTlsCustom}</option>
      <option value="insecure">{SOURCES_TEXT.mongoTlsInsecure}</option>
      <option value="uri">{SOURCES_TEXT.mongoTlsUri}</option>
      <option value="off">{SOURCES_TEXT.mongoTlsOff}</option>
    </select>
    {#if tlsMode === 'custom'}<label for="{uid}-ca">{SOURCES_TEXT.mongoCa}</label><input id="{uid}-ca" type="file" accept=".pem,.crt,application/x-pem-file" onchange={onca} />{/if}
    {#if tlsMode === 'insecure'}<p class="hint" role="alert">{SOURCES_TEXT.mongoTlsInsecureWarning}</p>{/if}
    {#if tlsMode === 'off'}<p class="hint" role="alert">{SOURCES_TEXT.mongoTlsOffWarning}</p>{/if}
  </div>
{/if}
{@render middle?.()}
{#snippet authField()}
  <div class="field">
    <label for="{uid}-auth">{labels.auth}</label>
    <input id="{uid}-auth" type="text" bind:value={authSource} oninput={onedit} autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="120" onkeydown={onkey} />
  </div>
{/snippet}
<div class="pair">
  <div class="field">
    <label for="{uid}-user">{labels.user}</label>
    <input id="{uid}-user" type="text" bind:value={username} placeholder={userPlaceholder} oninput={onedit} autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="200" onkeydown={onkey} />
  </div>
  <div class="field">
    <label for="{uid}-pass">{labels.password}</label>
    <div class="cred-row">
      <input id="{uid}-pass" type={shown ? 'text' : 'password'} bind:value={password} oninput={onpassword} placeholder={passwordPlaceholder} autocomplete="new-password" spellcheck="false" maxlength="500" onkeydown={onkey} />
      {#if reveal}<button type="button" class="quiet-button" data-reveal-password aria-pressed={shown} onclick={() => { shown = !shown; }}>{shown ? SOURCES_TEXT.mongoHidePassword : SOURCES_TEXT.mongoShowPassword}</button>{/if}
    </div>
  </div>
  {#if !moreOptions}{@render authField()}{/if}
</div>
{#if moreOptions}
  <details class="more">
    <summary>{SOURCES_TEXT.mongoMoreOptions}</summary>
    {@render authField()}
  </details>
{/if}

<style>
  .pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: var(--space-3); }
  .field { display: grid; gap: var(--space-1); align-content: start; min-width: 0; }
  .field label { font-size: var(--fs-3); font-weight: 600; }
  .field input, .field select { box-sizing: border-box; width: 100%; max-width: 100%; min-height: 44px; padding: 8px 10px; color: var(--text); background: var(--bg); border: var(--hairline-width) solid var(--control-line); border-radius: var(--radius-sm); font: inherit; font-size: var(--fs-4); }
  .field input:focus-visible, .field select:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .field input[aria-invalid='true'] { border-color: var(--bad); }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .cred-row { display: flex; gap: var(--space-2); align-items: center; }
  .more[open] { display: grid; gap: var(--space-2); }
  .more summary { cursor: pointer; font-size: var(--fs-3); font-weight: 600; min-height: 36px; }
</style>
