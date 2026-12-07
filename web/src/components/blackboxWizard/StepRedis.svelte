<script lang="ts">
  // The Redis step of the Place a Blackbox pop-up (B4 settings). Every choice is written to settings.redis by
  // buildSettings; the password is never here (it is typed on the PC that runs Redis, with set-redis-password).
  import SetupCheck from '../blackboxCheck/SetupCheck.svelte';
  import WizardPick from './WizardPick.svelte';
  import type { WizardState } from '../../lib/blackboxWizard';
  import { BBW_TEXT as W } from '../../lib/copy/blackboxWizardCopy';

  let { wizard = $bindable() }: { wizard: WizardState } = $props();
</script>

<div class="redis-step">
  {#if wizard.where === 'pack'}
    <p class="note">{W['redis.packNote']}</p>
  {:else}
    <p class="note ok">{W['redis.found']}</p>
  {/if}

  <WizardPick bind:wizard area="redis" />

  {#if wizard.where === 'pc'}<p class="hint">{W['redis.passwordNote']}</p>{/if}

  <SetupCheck kind="redis" scope="wizard" defaultHost={wizard.where === 'pack' ? '' : '127.0.0.1'} />
</div>

<style>
  .redis-step { display: grid; gap: var(--space-3); min-width: 0; }
  p { margin: 0; color: var(--text-2); }
  .note { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: var(--space-2) var(--space-3); background: var(--surface-2); }
  .note.ok { border-color: var(--setup-ok); }
  .hint { font-size: var(--fs-3); }
</style>
