<script lang="ts">
  import type { Snippet } from 'svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';

  let { back, backLabel = T.back, backDisabled = false, summary = '', primary, extra, reason = '', sticky = false }: {
    back?: () => void; backLabel?: string; backDisabled?: boolean; summary?: string;
    primary?: { label: string; onclick?: () => void; disabled?: boolean; busyLabel?: string; form?: string; danger?: boolean };
    extra?: Snippet; reason?: string; sticky?: boolean;
  } = $props();
</script>

<footer class:sticky>
  {#if back}<button type="button" class="secondary-button" disabled={backDisabled} onclick={back}>{backLabel}</button>{/if}
  <div class="summary">
    {#if summary}<strong>{summary}</strong>{/if}
    {#if primary?.disabled && reason}<span>{reason}</span>{/if}
  </div>
  {#if extra}{@render extra()}{/if}
  {#if primary}
    <button type={primary.form ? 'submit' : 'button'} form={primary.form} class="primary-button" class:danger={primary.danger} disabled={primary.disabled} onclick={primary.onclick}>{primary.busyLabel || primary.label}</button>
  {/if}
</footer>

<style>
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding-block: var(--space-3); border-top: 1px solid var(--line); background: var(--bg); }
  .summary { flex: 1 1 0; min-width: 0; color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .summary strong { color: var(--text); }
  .summary span { display: block; }
  .danger { background: var(--surface); color: var(--bad); border-color: var(--bad); }
  .sticky { position: sticky; bottom: 0; z-index: 2; }
  @media (max-width: 600px) {
    footer { gap: var(--space-2); }
    .summary:empty { padding: 0; }
  }
</style>
