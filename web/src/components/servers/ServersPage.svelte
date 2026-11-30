<script lang="ts">
  import { tick, type Snippet } from 'svelte';
  import type { Step } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import Stepper from './Stepper.svelte';

  let { inCase, step, running, onStep, onClose, children }: {
    inCase: boolean; step: Step; running: boolean; onStep: (step: Step) => void;
    onClose: () => void; children: Snippet;
  } = $props();
  let page = $state<HTMLElement>();

  $effect(() => {
    const current = step;
    void tick().then(() => {
      if (step !== current || !page?.isConnected) return;
      page.scrollTop = 0;
      (page.querySelector<HTMLElement>('[data-step-heading]') ?? page).focus({ preventScroll: true });
    });
  });

  function onKey(event: KeyboardEvent) {
    if (event.target instanceof Element && event.target.closest('dialog[open]')) {
      event.stopPropagation();
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (event.key !== 'Tab' || !page) return;
    const items = [...page.querySelectorAll<HTMLElement>(
      'button, input, select, textarea, details > summary:first-of-type, [href], [tabindex]'
    )].filter((element) => element.tabIndex >= 0 && !element.matches(':disabled') &&
      !element.closest('[inert]') && element.getClientRects().length);
    if (!items.length) return;
    if (event.shiftKey && document.activeElement === items[0]) {
      event.preventDefault();
      items.at(-1)?.focus();
    } else if (!event.shiftKey && document.activeElement === items.at(-1)) {
      event.preventDefault();
      items[0].focus();
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="servers-page" role="dialog" aria-modal="true" aria-labelledby="servers-title" tabindex="-1" bind:this={page} onkeydown={onKey}>
  <header class="page-header">
    <nav aria-label={T.breadcrumb}>
      {#if inCase}<span>{T.caseCrumb}</span><span aria-hidden="true"> / </span>{/if}
      <span>{T.title}</span><span aria-hidden="true"> / </span>
      <strong id="servers-title" aria-current="page">{T.pageTitle}</strong>
    </nav>
    <button type="button" class="secondary-button" onclick={onClose}>{T.closeButton}</button>
  </header>
  <main class="servers-content">
    <Stepper {step} {running} {onStep} />
    {@render children()}
  </main>
</div>

<style>
  .servers-page { position: fixed; inset: 0; z-index: 100; overflow: auto; scroll-padding-bottom: var(--space-10); overscroll-behavior: contain; background: var(--bg); color: var(--text); }
  .page-header { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-5); background: var(--surface); border-bottom: 1px solid var(--line); color: var(--text-2); font-size: var(--fs-3); }
  .page-header strong { color: var(--text); font-weight: 600; }
  .servers-content { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-4); box-sizing: border-box; min-width: 0; max-width: 1100px; margin-inline: auto; padding: var(--space-5) var(--space-6) var(--space-4); }
  @media (max-width: 600px) {
    .page-header, .servers-content { padding: var(--space-3); }
    .servers-content :global(.sv-tbl th), .servers-content :global(.sv-tbl td) { padding-inline: var(--space-1); }
    .servers-content :global(.sv-kv) { grid-template-columns: 1fr; }
    .servers-content :global(.segmented button) { white-space: normal; }
  }

  /* shared by the step components */
  .servers-content :global(.sv-block) { display: grid; gap: var(--space-3); min-width: 0; }
  .servers-content :global(.sv-block h3) { margin: 0; font-size: var(--fs-5); font-weight: 600; }
  .servers-content :global(.sv-lead) { margin: 0; color: var(--text); font-size: var(--fs-3); max-width: 62ch; }
  .servers-content :global(.sv-note) { margin: 0; color: var(--text-2); font-size: var(--fs-2); overflow-wrap: anywhere; }
  .servers-content :global(.sv-bad) { margin: 0; color: var(--bad); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .servers-content :global(.sv-actions) { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .servers-content :global(.sv-form) { display: grid; gap: var(--space-3); }
  .servers-content :global(.sv-field) { position: relative; display: grid; gap: 4px; min-width: 0; margin: 0; padding: 0; border: 0; }
  .servers-content :global(.sv-field > span), .servers-content :global(.sv-field > legend) { color: var(--text); font-size: var(--fs-3); font-weight: 500; padding: 0; }
  .servers-content :global(.sv-field small) { color: var(--text-2); font-size: var(--fs-2); }
  .servers-content :global(.sv-field input[type='text']), .servers-content :global(.sv-field input[type='password']), .servers-content :global(.sv-field input[type='number']), .servers-content :global(.sv-field input[type='file']), .servers-content :global(.sv-field select) {
    width: 100%; min-width: 0; padding: 6px 8px; font: inherit; font-size: var(--fs-3); color: var(--text); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-sizing: border-box;
  }
  .servers-content :global(.sv-field.sv-inline select) { width: auto; max-width: 100%; }
  .servers-content :global(.sv-check) { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; font-size: var(--fs-3); min-width: 0; overflow-wrap: anywhere; }
  .servers-content :global(.sv-row) { display: grid; gap: var(--space-2); padding: var(--space-3) 0; border-top: 1px solid var(--line); min-width: 0; }
  .servers-content :global(.sv-row-main) { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); min-width: 0; overflow-wrap: anywhere; }
  .servers-content :global(.sv-chip) { display: inline-flex; align-items: center; min-height: 22px; padding: 1px 8px; color: var(--text-2); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-size: var(--fs-2); font-weight: 500; }
  .servers-content :global(.sv-tone-ok) { color: var(--tone-ok); border-color: var(--tone-ok); }
  .servers-content :global(.sv-tone-bad) { color: var(--bad); border-color: var(--bad); }
  .servers-content :global(.sv-tone-pending) { color: var(--pending); border-color: var(--pending); }
  /* panels, tables and status markers shared by steps 4 to 7 (the prototype's .panel, .tbl, .st, .bar) */
  .servers-content :global(.sv-panel) { border:1px solid var(--line); background:var(--surface); min-width:0; }
  .servers-content :global(.sv-panel > header) { display:flex; flex-wrap:wrap; align-items:center; gap:4px 12px; padding:10px 14px; border-bottom:1px solid var(--line); }
  .servers-content :global(.sv-panel > header h4) { margin:0; font-size:var(--fs-4); font-weight:700; overflow-wrap:anywhere; }
  .servers-content :global(.sv-sp) { flex:1 1 0; }
  .servers-content :global(.sv-sub) { color:var(--text-2); font-size:var(--fs-2); }
  .servers-content :global(.sv-in) { padding:12px 14px; display:grid; gap:var(--space-2); }
  .servers-content :global(.sv-tbl) { width:100%; border-collapse:collapse; text-align:left; font-size:var(--fs-3); font-family:inherit; }
  .servers-content :global(.sv-tbl th) { padding:8px 14px; font-family:inherit; text-transform:none; letter-spacing:normal; color:var(--text-2); font-size:var(--fs-2); font-weight:600; border-bottom:1px solid var(--line); }
  .servers-content :global(.sv-tbl td) { font-family:inherit; padding:9px 14px; border-bottom:1px solid var(--line); vertical-align:top; }
  .servers-content :global(.sv-tbl tr:last-child td) { border-bottom:0; }
  .servers-content :global(.sv-tbl .r) { text-align:right; }
  .servers-content :global(.sv-tbl tr.sv-dim td) { color:var(--text-2); }
  .servers-content :global(.sv-mono) { font-family:var(--mono); font-size:12px; overflow-wrap:anywhere; }
  .servers-content :global(.sv-meter) { height:6px; background:var(--surface-2); border:1px solid var(--line); overflow:hidden; }
  .servers-content :global(.sv-meter > i) { display:block; height:100%; background:var(--accent); transition:width .3s ease; }
  .servers-content :global(.segmented button[aria-pressed='true']) { background: var(--accent); color: var(--accent-ink); box-shadow: none; }
  .servers-content :global(.sv-kv) { display:grid; grid-template-columns:max-content 1fr; gap:6px 16px; margin:0; font-size:var(--fs-3); }
  .servers-content :global(.sv-kv dt) { color:var(--text-2); }
  .servers-content :global(.sv-kv dd) { margin:0; display:grid; }
  @media (prefers-reduced-motion: reduce) { .servers-content :global(.sv-meter > i) { transition:none; } }
  .servers-content :global(h4) { margin: 0; }
</style>
