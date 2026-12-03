<script lang="ts">
  import FigureRow from './FigureRow.svelte';
  import SetupCheck from '../blackboxCheck/SetupCheck.svelte';
  import SegmentedControl from './SegmentedControl.svelte';
  import { RECORD_GROUPS } from '../../lib/blackboxCatalogue';
  import { SQL_PROFILES, type SqlProfile } from '../../lib/blackboxSql';
  import { setSqlProfile, setSqlText, type WizardState } from '../../lib/blackboxWizard';
  import { BBW_TEXT } from '../../lib/copy/blackboxWizardCopy';

  let { wizard = $bindable() }: { wizard: WizardState } = $props();
  const uid = $props.id();

  const sqlGroups = RECORD_GROUPS.filter((group) => group.sqlHost);
  const total = sqlGroups.reduce((n, group) => n + group.figures.length, 0);
  const options = SQL_PROFILES.map((value) => {
    const key = 'sql.profile' + value[0].toUpperCase() + value.slice(1);
    return { value, label: BBW_TEXT[(key + 'Name') as 'sql.profileStandardName'], hint: BBW_TEXT[(key + 'Hint') as 'sql.profileStandardHint'] };
  });
  // Nothing to choose when there is one starting point or none. With two or more, the choice shows and the line above says so.
  const hasChoice = options.length > 1;
  const deep = $derived(wizard.sqlChoice.profile === 'deep');

  function pick(value: SqlProfile | null): void {
    if (value) wizard = setSqlProfile(wizard, value);
  }
</script>

<div class="sql-step">
  <!-- The header already says these figures are recorded on their own, and that they come from Windows. -->
  <!-- The wireframe's bordered counter list. Every counter is read on its own, so each tick is shown ticked and locked. -->
  <p class="all">{hasChoice ? BBW_TEXT['sql.allRecordedChoose'](total) : BBW_TEXT['sql.allRecorded'](total)}</p>
  <!-- The thirteen figures are one fold: the starting point is the only thing to choose, so it is on screen first. -->
  <details class="fold" data-sql-figures>
    <summary>{BBW_TEXT['sql.showFigures'](total)}</summary>
    <div class="stats">
      {#each sqlGroups as group (group.id)}
        {#each group.figures as figure (figure.id)}
          <FigureRow {figure} checked />
        {/each}
      {/each}
    </div>
  </details>

  {#if hasChoice}
    <SegmentedControl legend={BBW_TEXT['sql.startHeading']} {options} bind:value={() => wizard.sqlChoice.profile, pick} />
    <p class="hint">{BBW_TEXT['sql.startHint']}</p>
  {/if}
  {#if hasChoice && deep}
    <p class="hint">{BBW_TEXT['sql.deepNote']}</p>
    <div class="tick">
      <input id="{uid}-text" type="checkbox" checked={wizard.sqlChoice.text} aria-describedby="{uid}-warn" onchange={(e) => { wizard = setSqlText(wizard, e.currentTarget.checked); }} />
      <span><label for="{uid}-text"><b>{BBW_TEXT['sql.textTick']}</b></label><span class="warn" id="{uid}-warn">{BBW_TEXT['sql.textWarn']}</span></span>
    </div>
  {:else if hasChoice}
    <p class="hint">{BBW_TEXT['sql.textDeepOnly']}</p>
  {/if}

  <div class="notes">
    <p>{BBW_TEXT['sql.singleCounters']}</p>
    <p>{BBW_TEXT['sql.deeperChecks']}</p>
  </div>

  <SetupCheck kind="sql" scope="wizard" thisPc={wizard.where !== 'pack'} />
</div>

<style>
  .sql-step { display: grid; gap: var(--space-3); min-width: 0; }
  p { margin: 0; color: var(--text-2); }
  p.all { color: var(--text); font-weight: 500; }
  .hint { font-size: var(--fs-3); }
  .fold > summary { cursor: pointer; color: var(--accent); font-size: var(--fs-3); min-height: 36px; display: flex; align-items: center; }
  .fold > summary:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
  .fold[open] > summary { margin-bottom: var(--space-2); }
  .stats { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  .notes { display: grid; gap: var(--space-1); }
  .tick { display: grid; grid-template-columns: 20px 1fr; gap: var(--space-3); align-items: start; }
  .tick span { display: grid; gap: 2px; }
  .warn { color: var(--text-2); font-size: var(--fs-3); }
</style>
