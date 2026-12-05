<script lang="ts">
  import SetupCheck from '../blackboxCheck/SetupCheck.svelte';
  import WizardPick from './WizardPick.svelte';
  import { CK_TEXT } from '../../lib/copy/blackboxChecksCopy';
  import type { WizardState } from '../../lib/blackboxWizard';

  // The SQL step of the Place a Blackbox pop-up: the shared What to record picker (counters, always-on checks, extra checks), then the check
  // that the login works. The picks are written to settings.sql by buildSettings; no server, login or password is kept here.
  let { wizard = $bindable() }: { wizard: WizardState } = $props();
</script>

<div class="sql-step">
  <p class="gloss">{CK_TEXT.sqlGloss}</p>
  <WizardPick bind:wizard area="sql" />
  <SetupCheck kind="sql" scope="wizard" thisPc={wizard.where !== 'pack'} />
</div>

<style>
  .sql-step { display: grid; gap: var(--space-4); min-width: 0; }
  .gloss { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
</style>
