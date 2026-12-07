<script lang="ts">
  // Step 1 of the Place a Blackbox pop-up (TSK-09): the name. One text input, its hint (the B-06 rule: letters,
  // numbers and dashes, no spaces) and the inline problem line. The component owns no rules and no state of its
  // own: the problem comes from stepProblem in blackboxWizard.ts, and every keystroke goes up through onChange,
  // so the wizard stays the one place that holds the WizardState.
  import { NAME_MAX } from '../../lib/blackbox';
  import { stepProblem, type WizardState } from '../../lib/blackboxWizard';
  import { NAME_COPY } from '../../lib/copy/blackboxNameCopy';
  import { checkName } from '../../lib/blackboxName';

  let {
    wizard,
    onChange,
    showProblem = false
  }: {
    /** The one wizard state. Read here for the name and its problem; changed only through onChange. */
    wizard: WizardState;
    /** Every keystroke, with the typed name already written into a fresh state. */
    onChange: (next: WizardState) => void;
    /** True after the wizard refused a Next on this step, so the problem shows even before the owner has typed. */
    showProblem?: boolean;
  } = $props();

  const uid = $props.id();

  // The problem line waits until the owner has typed something, or until the wizard refused a Next,
  // so a fresh step never opens with a complaint about a box that was never touched.
  let touched = $state(false);
  const problem = $derived(stepProblem(wizard, 'name'));
  // The words and the dash offer come from the one name helper the Add form and the case card also use.
  const check = $derived(checkName(wizard.settings.name));
  const words = $derived(problem === null ? null : check.words);
  const suggestion = $derived(problem === null ? null : check.suggestion);
  const show = $derived(problem !== null && (touched || showProblem));
  // The box stops at the limit, so the owner is told why typing stops instead of left guessing.
  const atLimit = $derived(wizard.settings.name.length >= NAME_MAX);

  function useSuggestion(): void {
    if (suggestion === null) return;
    touched = true;
    onChange({ ...wizard, settings: { ...wizard.settings, name: suggestion } });
  }

  function type(event: Event & { currentTarget: HTMLInputElement }): void {
    touched = true;
    onChange({ ...wizard, settings: { ...wizard.settings, name: event.currentTarget.value } });
  }
</script>

<!-- The label reuses the review row word, the only plain "Name" in the wizard copy. -->
<div class="name-step">
  <label class="name-label" for={uid}>{NAME_COPY.label}</label>
  <input
    id={uid}
    class="name-input"
    type="text"
    data-autofocus
    value={wizard.settings.name}
    maxlength={NAME_MAX}
    autocomplete="off"
    spellcheck="false"
    aria-invalid={show ? 'true' : undefined}
    aria-describedby={show ? `${uid}-hint ${uid}-problem` : `${uid}-hint`}
    oninput={type}
  />
  <p class="name-hint" id={`${uid}-hint`}>{NAME_COPY.hint}</p>
  {#if show && words}
    <p class="inline-error" id={`${uid}-problem`} role="alert">{words}</p>
    {#if suggestion}
      <button type="button" class="secondary-button name-suggest" data-testid="name-suggest" onclick={useSuggestion}>{NAME_COPY.useSuggested(suggestion)}</button>
    {/if}
  {/if}
  {#if atLimit}
    <p class="name-hint name-limit" role="status">{NAME_COPY.limit}</p>
  {/if}
</div>

<style>
  .name-step { display: grid; gap: var(--space-2); min-width: 0; }
  .name-label { color: var(--text); font-size: var(--fs-4); font-weight: 500; }
  .name-input { box-sizing: border-box; width: 100%; min-height: 44px; padding: 0 var(--space-3); color: var(--text); font: inherit; background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); }
  .name-input:focus { border-color: var(--accent); outline: none; box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 12%, transparent); }
  .name-input[aria-invalid='true'] { border-color: var(--bad); }
  .name-suggest { justify-self: start; }
  .name-hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
</style>
