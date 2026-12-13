<script lang="ts">
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import { radioOf, type ConnectionDraft } from '../lib/blackboxStatusConnection';
  import type { WholeProblem } from '../lib/blackboxWhole';
  import Field from './BlackboxStatusField.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  // The Encryption choice of the MongoDB and Redis forms: four radios, one helper line, then what the choice needs (BL-1040).
  // A click counts as the person's choice even when it is the one already shown, so Off on purpose is a choice too.
  let { kind = 'mongo', draft, problem, locked = false, onEdit }: {
    kind?: 'mongo' | 'redis'; draft: ConnectionDraft; problem?: WholeProblem; locked?: boolean;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
  } = $props();

  // The ids follow the prototype: m-tls-off/system/ca/insecure, m-ca for MongoDB; r-tls-off, r-ca, r-sn for Redis.
  const p = $derived(kind === 'redis' ? 'r' : 'm');
  const choice = $derived(radioOf(draft.tls));
  const options = $derived([
    ['off', T.encryptionOff], ['system', T.encryptionSystem], ['custom', T.encryptionCustom], ['insecure', T.encryptionInsecure]
  ] as const);
</script>

<div class="encw">
  <fieldset class="enc" aria-describedby="h-{p}-enc" id="{p}-enc">
    <legend>{T.encryptionLegend}</legend>
    {#each options as [key, label] (key)}
      <label class="enc-opt">
        <input type="radio" name="{p}-tls" data-testid="bb-enc-{p}-{key}" id="{p}-tls-{key === 'custom' ? 'ca' : key}" value={key} checked={choice === key} disabled={locked} onclick={() => onEdit('tls', key)} />
        <span>{label}{#if key === 'off'}<span class="enc-sub">{T.encryptionOffHint}</span>{/if}</span>
      </label>
    {/each}
  </fieldset>
  <span class="hint" id="h-{p}-enc">{T.encryptionHint}</span>
</div>
{#if choice === 'custom'}
  <Field id="{p}-ca" label={T.caPath} value={draft.caPath} placeholder={T.caPathPlaceholder} hint={T.caPathHint} error={problem?.field === p + '-ca' ? problem.message : ''} disabled={locked} onchange={(v) => onEdit('caPath', v)} />
{/if}
{#if choice === 'insecure'}
  <p class="enc-warn" role="note"><Icon kind="warn" /><span>{T.insecureNote} {T.insecureAudit}</span></p>
{/if}
{#if kind === 'redis' && (choice === 'system' || choice === 'custom')}
  <Field id="r-sn" label={T.serverName} value={draft.serverName} hint={T.serverNameHint} error={problem?.field === 'r-sn' ? problem.message : ''} disabled={locked} onchange={(v) => onEdit('serverName', v)} />
{/if}

<style>
  .encw { display: block; }
  .encw .hint { display: inline; font-size: 13px; color: var(--text-2); }
  .enc { border: 0; margin: 0; padding: 0; min-width: 0; display: grid; gap: var(--space-1); }
  .enc legend { padding: 0; margin-bottom: 4px; font-size: 13px; font-weight: 600; color: var(--text); }
  .enc-opt { display: flex; align-items: flex-start; gap: var(--space-2); padding: 8px 12px; min-height: 36px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); cursor: pointer; font-size: 13px; }
  .enc-opt:has(input:checked) { border-color: var(--accent); background: var(--surface-2); }
  .enc-opt:has(input:disabled) { cursor: default; }
  .enc-opt input { margin-top: 2px; flex: none; background: transparent; }
  .enc-sub { display: block; font-size: 12px; color: var(--text-2); }
  .enc-warn { display: flex; align-items: flex-start; gap: var(--space-2); margin: 0; padding: 8px 12px; border: 1px solid var(--bad); border-radius: var(--radius-sm); font-size: 13px; color: var(--text); }
  .enc-warn :global(svg) { width: 16px; height: 16px; flex: none; margin-top: 2px; color: var(--bad); }
  :global(.bb-status-pop .enc.flash) { outline: 2px solid var(--focus); outline-offset: 4px; border-radius: var(--radius-sm); }
  @media (max-width: 640px) { .enc-opt { min-height: 44px; } }
</style>
