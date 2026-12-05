<script lang="ts">
  import { INTERVALS, settingsProblem } from '../../lib/blackbox';
  import type { CatalogItem } from '../../lib/blackboxChecks';
  import { buildSettings, stepProblem } from '../../lib/blackboxWizard';
  import type { WizardState } from '../../lib/blackboxWizard';
  import { BBW_TEXT } from '../../lib/copy/blackboxWizardCopy';
  import SegmentedControl from './SegmentedControl.svelte';
  import WizardPick from './WizardPick.svelte';

  const INTERVAL_OPTIONS: { value: number; label: string }[] = INTERVALS.map((value) => ({
    value,
    label: value + ' ' + BBW_TEXT['record.seconds']
  }));

  let { wizard = $bindable() }: { wizard: WizardState } = $props();
  const id = $props.id();

  // What is recorded comes from the shared What to record picker (the same one the Open status Recorder panel draws). This step adds the two lists
  // only the Place pop-up can write: the log folders and the extra Windows counters, each under its own tick, and how often to read.
  const countersProblem = $derived(
    wizard.collectorRows.counters &&
      (settingsProblem(buildSettings(wizard)) === 'counters' || stepProblem(wizard, 'record') === 'counters')
  );
  const logProblem = $derived(
    settingsProblem(buildSettings(wizard)) === 'logs' || stepProblem(wizard, 'record') === 'logs'
  );

  let intervalChoice = $state(wizard.settings.intervalSeconds);
  $effect(() => {
    intervalChoice = wizard.settings.intervalSeconds;
  });

  function chooseInterval() {
    wizard = { ...wizard, settings: { ...wizard.settings, intervalSeconds: intervalChoice } };
  }
</script>

{#snippet lists(item: CatalogItem)}
  {#if item.id === 'logsCatalogue'}
    <div class="log-folders">
      <label for={`${id}-log-folders`}>{BBW_TEXT['record.logFolders']}</label>
      <textarea
        id={`${id}-log-folders`}
        rows="4"
        spellcheck="false"
        bind:value={wizard.logPathsText}
        aria-invalid={logProblem}
        aria-describedby={`${id}-log-folders-help${logProblem ? ` ${id}-log-folders-error` : ''}`}
      ></textarea>
      <p class="hint" id={`${id}-log-folders-help`}>{BBW_TEXT['record.logFoldersHelp']}</p>
      {#if logProblem}
        <p class="error" id={`${id}-log-folders-error`} role="alert">{BBW_TEXT['record.logFoldersError']}</p>
      {/if}
    </div>
  {:else if item.id === 'counters'}
    <div class="log-folders">
      <label for={`${id}-counters`}>{BBW_TEXT['record.counters']}</label>
      <textarea
        id={`${id}-counters`}
        rows="4"
        spellcheck="false"
        bind:value={wizard.countersText}
        aria-invalid={countersProblem}
        aria-describedby={`${id}-counters-help${countersProblem ? ` ${id}-counters-error` : ''}`}
      ></textarea>
      <p class="hint" id={`${id}-counters-help`}>{BBW_TEXT['record.countersHelp']}</p>
      {#if countersProblem}
        <p class="error" id={`${id}-counters-error`} role="alert">{BBW_TEXT['record.countersError']}</p>
      {/if}
    </div>
  {/if}
{/snippet}

<div class="record-step">
  <WizardPick bind:wizard area="recorder" extra={lists} />

  <section class="choice" aria-label={BBW_TEXT['record.sampleEvery']}>
    <div onchange={chooseInterval}>
      <SegmentedControl
        legend={BBW_TEXT['record.sampleEvery']}
        options={INTERVAL_OPTIONS}
        bind:value={intervalChoice}
      />
    </div>
    <p class="hint">{BBW_TEXT['record.intervalHelp']}</p>
  </section>
</div>

<style>
  .record-step { display: grid; gap: var(--space-5); }
  .choice { min-width: 0; }
  .hint { margin: var(--space-2) 0 0; color: var(--text-2); }
  .log-folders { display: grid; gap: var(--space-2); margin: var(--space-2) var(--space-4) var(--space-3) calc(var(--space-4) + 32px); }
  .log-folders > label { font-weight: 600; }
  .log-folders .hint, .log-folders .error { margin: 0; }
  textarea { box-sizing: border-box; width: 100%; min-height: 96px; padding: var(--space-2) var(--space-3); resize: vertical; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: var(--bg); color: var(--text); font-family: var(--mono); font-size: var(--fs-4); line-height: 1.45; }
  textarea:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  textarea[aria-invalid='true'] { border-color: var(--bad); }
  .error { color: var(--bad); }
  @media (max-width: 480px) { .log-folders { margin-left: var(--space-3); margin-right: var(--space-3); } }
</style>
