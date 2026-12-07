<script lang="ts">
  import { untrack } from 'svelte';
  import { blackboxApi, refusalText, type Settings } from '../lib/blackbox';
  import { sameSettings, settingsWithStep, wizardFromSettings, type WizardState } from '../lib/blackboxWizard';
  import { BB_REFUSAL, BB_TEXT as BT } from '../lib/copy/blackboxCopy';
  import { BBY_TEXT as Y } from '../lib/copy/blackboxWhyCopy';
  import StepSql from './blackboxWizard/StepSql.svelte';
  import StepRedis from './blackboxWizard/StepRedis.svelte';
  import WizardDialog from './blackboxWizard/WizardDialog.svelte';
  import WhyLine from './BlackboxWhyLine.svelte';

  // "Change" on a database card of a Blackbox on this PC (BBFLOW-13): the same SQL or Redis step the Place a Blackbox wizard uses, with what the
  // recorder runs today filled in. Save applies the whole settings with only this step's answer changed. The recorder restarts to use it.
  // The port and the address are shown, locked, with the one line that says why.
  let { db, found, name, open, fixNote = '', onClose, onSaved }: {
    db: 'sql' | 'redis';
    found: Settings;
    name: string;
    open: boolean;
    /** Opened from a failed Check connection: one plain line that says what this window changes. */
    fixNote?: string;
    onClose: () => void;
    onSaved: (answer: { restarted: boolean; sqlWarning?: string }) => void;
  } = $props();
  const uid = $props.id();
  const titleId = `${uid}-title`;

  let wizard = $state<WizardState>(untrack(() => wizardFromSettings(found)));
  let dialog = $state<ReturnType<typeof WizardDialog> | null>(null);
  let busy = $state(false);
  let problem = $state('');
  let saved = $state('');

  const next = $derived(settingsWithStep(found, wizard, db));
  const changed = $derived(!sameSettings(next, found));

  async function save(): Promise<void> {
    if (busy || !changed) return;
    busy = true; problem = ''; saved = '';
    try {
      const answer = await blackboxApi.apply(JSON.parse(JSON.stringify(next)) as Settings);
      saved = (answer.restarted ? Y.changeSaved : BT.appliedNoRestart) + (answer.sqlWarning ? ' ' + answer.sqlWarning : '');
      onSaved(answer);
    } catch (error) {
      problem = refusalText(error, BB_REFUSAL);
    } finally {
      busy = false;
    }
  }
</script>

<WizardDialog
  bind:this={dialog}
  {open}
  {titleId}
  fixEditor={db}
  {busy}
  finished={!changed}
  enterNeedsButton
  flat
  labels={{ close: Y.changeCloseLabel, leaveTitle: Y.changeLeaveTitle, leaveBody: Y.changeLeaveBody, keepGoing: Y.changeKeepGoing, leave: Y.changeLeave, busyNote: Y.changeBusy }}
  onLeave={onClose}
  onPrimary={() => void save()}
>
  {#snippet rail()}{/snippet}

  {#snippet header()}
    <h2 id={titleId} class="title" tabindex="-1">{db === 'sql' ? Y.changeTitleSql : Y.changeTitleRedis}</h2>
    <p class="sub">{Y.changeSub(name)}</p>
    <p class="sub">{Y.changeIntro}</p>
    {#if fixNote}<p class="sub" data-fix-note>{fixNote}</p>{/if}
  {/snippet}

  {#snippet body()}
    <div class="change" data-change-step={db}>
      <WhyLine thisPc={true} surface="change" />
      {#if db === 'sql'}<StepSql bind:wizard />{:else}<StepRedis bind:wizard />{/if}
      <section class="locked" data-change-locked aria-label={Y.changeLockedHead}>
        <h3>{Y.changeLockedHead}</h3>
        <dl>
          <div><dt>{Y.changeLockedPort}</dt><dd data-locked="port">{found.port}</dd></div>
          <div><dt>{Y.changeLockedBind}</dt><dd data-locked="bind">{found.bind}</dd></div>
        </dl>
        <p data-locked-why>{BT.applyLocked}</p>
      </section>
      <p class="state" role="status" data-change-state>{#if busy}{Y.changeSaving}{:else if saved}{saved}{:else if !changed}{Y.changeNoChange}{/if}</p>
      {#if problem}<div class="inline-error" role="alert" data-change-problem>{problem}</div>{/if}
    </div>
  {/snippet}

  {#snippet footer()}
    <button type="button" class="secondary-button" disabled={busy} data-change-close onclick={() => dialog?.requestLeave()}>{Y.changeCancel}</button>
    <button type="button" class="primary-button" disabled={busy || !changed} data-change-save onclick={() => void save()}>{busy ? Y.changeSaving : Y.changeSave}</button>
  {/snippet}
</WizardDialog>

<style>
  .title { margin: 0; font-size: 20px; font-weight: 600; line-height: 1.3; overflow-wrap: anywhere; }
  .title:focus { outline: none; }
  .sub { margin: 0; font-size: 13px; color: var(--text-2); }
  .change { display: grid; gap: var(--space-4); min-width: 0; }
  .locked { display: grid; gap: var(--space-2); padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-2); }
  h3 { margin: 0; font-size: 13px; font-weight: 600; }
  dl { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-6); margin: 0; font-size: 13px; }
  dl div { display: flex; gap: var(--space-2); }
  dt { color: var(--text-2); }
  dd { margin: 0; font-family: var(--mono, ui-monospace, monospace); }
  .locked p, .state { margin: 0; font-size: 12px; color: var(--text-2); }
  .state:empty { display: none; }
</style>
