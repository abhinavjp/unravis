<script lang="ts">
  import { timeZone } from '../lib/timeZone.svelte';
  import { onMount } from 'svelte';
  import { BlackboxError, blackboxApi, guessKind, needsKey, refusalText, shownTime, type BlackboxItem, type StateInfo, type TestAnswer } from '../lib/blackbox';
  import { BB_REFUSAL, BB_TEXT as T, addFailReasonsFor, ageWords, intervalWords } from '../lib/copy/blackboxCopy';
  import { NAME_COPY } from '../lib/copy/blackboxNameCopy';
  import { checkName } from '../lib/blackboxName';
  import { NAME_MAX } from '../lib/blackbox';
  import Sticker from './BlackboxSticker.svelte';

  // Add a Blackbox that already runs: by folder, network share, or address and port. No network scan.
  // The read key goes up once in the add request. It is sealed on this PC and never comes back.
  let { initialLocation = '', initialName = '', onAdded, onOpen, onCancel }: {
    initialLocation?: string;
    initialName?: string;
    onAdded: (item: BlackboxItem) => void;
    onOpen: (item: BlackboxItem) => void;
    onCancel: () => void;
  } = $props();

  type Outcome =
    | { kind: 'none' }
    | { kind: 'working'; what: 'add' | 'check' }
    | { kind: 'checked'; answer: TestAnswer }
    | { kind: 'failed'; text: string; state?: StateInfo }
    | { kind: 'duplicate'; existing: BlackboxItem };

  // The fields start from the values the page passes in, then belong to the form.
  // svelte-ignore state_referenced_locally
  let location = $state(initialLocation);
  // svelte-ignore state_referenced_locally
  let name = $state(initialName);
  let key = $state('');
  let showKey = $state(false);
  let outcome = $state<Outcome>({ kind: 'none' });
  let problem = $state('');
  let first = $state<HTMLInputElement>();

  const wantsKey = $derived(needsKey(location));
  const busy = $derived(outcome.kind === 'working');
  // Which field the current message is about, so that field can point at it (D-C-23).
  const locationBad = $derived(problem === T.locationEmpty);
  const keyBad = $derived(problem === T.keyNeeded);
  // The name is optional here (the Blackbox names itself), but a name that is typed follows the same rule, and says
  // the same thing, as the Place wizard and the case card. The line waits until the name was typed or Add was pressed.
  let nameTouched = $state(false);
  const nameCheck = $derived(checkName(name.trim(), true));
  const nameShown = $derived(nameTouched && nameCheck.problem !== null);

  onMount(() => first?.focus());

  function body() { return { name: name.trim(), location: location.trim(), key: wantsKey ? key : '' }; }
  function checkInput(): boolean {
    problem = '';
    if (nameCheck.problem !== null) { nameTouched = true; return false; }
    if (!location.trim()) { problem = T.locationEmpty; return false; }
    if (wantsKey && !key) { problem = T.keyNeeded; return false; }
    return true;
  }
  function failed(error: unknown) {
    if (error instanceof BlackboxError && error.refusal.reason === 'duplicate' && error.refusal.existing) {
      outcome = { kind: 'duplicate', existing: error.refusal.existing };
      return;
    }
    const state = error instanceof BlackboxError ? error.refusal.state : undefined;
    outcome = { kind: 'failed', text: refusalText(error, BB_REFUSAL), state };
  }
  async function add() {
    if (busy || !checkInput()) return;
    outcome = { kind: 'working', what: 'add' };
    try {
      const item = await blackboxApi.add(body());
      key = '';
      onAdded(item);
    } catch (error) { failed(error); }
  }
  async function check() {
    if (busy || !checkInput()) return;
    outcome = { kind: 'working', what: 'check' };
    try {
      outcome = { kind: 'checked', answer: await blackboxApi.test(body()) };
    } catch (error) { failed(error); }
  }
</script>

<div class="bb-add">
  <h3 tabindex="-1">{T.addTitle}</h3>
  <section class="bb-block" aria-label={T.addWhere}>
    <h4>{T.addWhere}</h4>
    <label class="bb-field"><span>{T.addPlace}</span>
      <input bind:this={first} type="text" bind:value={location} autocomplete="off" spellcheck="false" placeholder={'D:\\UnravisBlackbox'} aria-invalid={locationBad ? 'true' : undefined} aria-describedby={locationBad ? 'bb-add-help bb-add-error' : 'bb-add-help'} oninput={() => { if (locationBad) problem = ''; }} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }} />
    </label>
    <p class="bb-note" id="bb-add-help">{T.addPlaceHelp}</p>
    <label class="bb-field"><span>{T.addName}</span><input type="text" bind:value={name} maxlength={NAME_MAX} autocomplete="off" spellcheck="false" aria-invalid={nameShown ? 'true' : undefined} aria-describedby={nameShown ? 'bb-add-name-help bb-add-name-problem' : 'bb-add-name-help'} oninput={() => { nameTouched = true; }} /></label>
    <p class="bb-note" id="bb-add-name-help">{T.addNameHelp}</p>
    {#if nameShown && nameCheck.words}
      <p class="inline-error" id="bb-add-name-problem" role="alert">{nameCheck.words}</p>
      {#if nameCheck.suggestion}
        <button type="button" class="secondary-button bb-name-suggest" data-testid="name-suggest" onclick={() => { name = nameCheck.suggestion ?? name; }}>{NAME_COPY.useSuggested(nameCheck.suggestion)}</button>
      {/if}
    {/if}
    {#if wantsKey}
      <label class="bb-field"><span>{T.addKey}</span>
        <input type={showKey ? 'text' : 'password'} bind:value={key} autocomplete="off" spellcheck="false" aria-invalid={keyBad ? 'true' : undefined} aria-describedby={keyBad ? 'bb-add-key-help bb-add-error' : 'bb-add-key-help'} oninput={() => { if (keyBad) problem = ''; }} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }} />
      </label>
      <label class="bb-check"><input type="checkbox" bind:checked={showKey} /><span>{T.addKeyShow}</span></label>
      <p class="bb-note" id="bb-add-key-help">{T.addKeyHelp}</p>
      <p class="bb-note">{T.addHttpNote}</p>
    {/if}
  </section>

  <div>
    {#if problem}<div class="inline-error" id="bb-add-error" role="alert">{problem}</div>{/if}
    {#if outcome.kind === 'working'}<p class="bb-note" role="status">{outcome.what === 'add' ? T.adding : T.checking}</p>{/if}
    {#if outcome.kind === 'checked'}
      <div class="bb-result" role="status">
        <p><Sticker info={outcome.answer.state} /> <strong>{outcome.answer.name}</strong></p>
        <p class="bb-note">{outcome.answer.state.detail}</p>
        {#if outcome.answer.facts}<p class="bb-note">{T.lastSample}: {ageWords(outcome.answer.facts.lastSample) || shownTime(outcome.answer.facts.lastSample, timeZone.zone)}. {intervalWords(outcome.answer.facts.intervalSeconds, outcome.answer.facts.effectiveIntervalSeconds)}.</p>{/if}
        <p class="bb-note">{T.addLooksGood}</p>
      </div>
    {/if}
    {#if outcome.kind === 'failed'}
      <div class="inline-error" role="alert">
        <strong>{T.addFailTitle}</strong>
        <p>{outcome.text}</p>
        {#if outcome.state?.detail}<p>{outcome.state.detail}</p>{/if}
        <p>{T.addNothingChanged}</p>
      </div>
      <details class="bb-reasons">
        <summary>{T.addFailLikely}</summary>
        <ul>{#each addFailReasonsFor(guessKind(location)) as reason, i (i)}<li>{reason}</li>{/each}</ul>
      </details>
    {/if}
    {#if outcome.kind === 'duplicate'}
      <div class="notice" role="status">
        <strong>{T.duplicateTitle}</strong>
        <p>{T.duplicateText(outcome.existing.name)}</p>
        <button type="button" class="secondary-button" data-add-open-existing onclick={() => { if (outcome.kind === 'duplicate') onOpen(outcome.existing); }}>{T.duplicateOpen}</button>
      </div>
    {/if}
  </div>

  <div class="bb-actions">
    <button type="button" class="primary-button" data-add-confirm disabled={busy} onclick={add}>{T.addButton}</button>
    <button type="button" class="secondary-button" data-add-check disabled={busy} onclick={check}>{outcome.kind === 'checked' || outcome.kind === 'failed' ? T.addLookAgain : T.check}</button>
    <button type="button" class="secondary-button" data-add-cancel onclick={onCancel}>{T.cancel}</button>
  </div>
</div>

<style>
  .bb-add { display: grid; gap: var(--space-4); min-width: 0; }
  .bb-add h3 { margin: 0; font-size: var(--fs-5); font-weight: 600; }
  .bb-block { display: grid; gap: var(--space-2); margin: 0; padding: 0; border: 0; min-width: 0; }
  .bb-block h4 { margin: 0; font-size: 14px; font-weight: 600; }
  .bb-field { display: grid; gap: 4px; font-size: 13px; font-weight: 500; }
  .bb-field input { width: 100%; max-width: 460px; padding: 6px 8px; font: inherit; font-weight: 400; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); box-sizing: border-box; }
  .bb-name-suggest { justify-self: start; }
  .bb-check { display: flex; align-items: center; gap: 8px; font-size: 13px; }
  .bb-result p { margin: 0 0 4px; font-size: 13px; }
  .bb-reasons { margin-top: var(--space-2); font-size: 13px; }
  .bb-reasons ul { margin: var(--space-2) 0 0; padding-left: 18px; display: grid; gap: 4px; color: var(--text-2); }
  .inline-error p, .notice p { margin: 4px 0 0; }
</style>
