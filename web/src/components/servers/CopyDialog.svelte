<script lang="ts">
  import type { Snippet } from 'svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';

  let { title, dialog = $bindable(), sheet = false, busy = false, children, onclose }: {
    title: string; dialog?: HTMLDialogElement; sheet?: boolean; busy?: boolean; children: Snippet; onclose?: () => void;
  } = $props();
  const id = $props.id();
</script>

<dialog bind:this={dialog} aria-labelledby={id} class:sheet {onclose} oncancel={(event) => { if (busy) event.preventDefault(); }}>
  <header>
    <h2 {id}>{title}</h2>
    <form method="dialog"><button class="secondary-button" disabled={busy}>{T.closeButton}</button></form>
  </header>
  {@render children()}
</dialog>

<style>
  dialog { box-sizing: border-box; width: min(620px, calc(100% - 32px)); max-height: 80dvh; padding: var(--space-4); background: var(--surface); color: var(--text); border: 1px solid var(--control-line); overflow-wrap: anywhere; }
  dialog::backdrop { background: var(--scrim); }
  dialog.sheet { inset: 0 0 0 auto; margin: 0; width: min(480px, 100%); max-width: 100%; height: 100dvh; max-height: none; }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); }
  h2 { margin: 0; font-size: var(--fs-5); }
</style>
