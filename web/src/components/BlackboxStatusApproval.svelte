<script lang="ts">
  import { APPROVAL as T } from '../lib/copy/blackboxApprovalCopy';

  /** The note under the password of the MongoDB and Redis forms: Windows will ask once, and how the password is handled.
   *  While Windows is being asked the note is hidden, but the How link stays usable. */
  let { kind, server = false, waiting = false }: { kind: 'mongo' | 'redis'; server?: boolean; waiting?: boolean } = $props();
  let open = $state(false);
  const lines = $derived(T.howLines(server));
</script>

<div class="approve" data-testid="bb-approve-{kind}">
  <p class="hint approve-line">
    {#if !waiting}
      <span class="approve-note" data-testid="bb-approve-note">
        <svg class="approve-ico" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3 4.5 6v5.5c0 4.6 3.1 8.2 7.5 9.5 4.4-1.3 7.5-4.9 7.5-9.5V6z" /><path d="m9 12 2.2 2.2L15 10" /></svg>
        {T.note}
      </span>{' '}
    {/if}
    <button type="button" class="linkbtn" data-act="how-handled" data-key="how-handled" data-testid="bb-approve-how" aria-expanded={open} aria-controls="approve-how-{kind}" onclick={() => { open = !open; }}>{T.how}</button>
  </p>
  <ul class="approve-how" id="approve-how-{kind}" data-testid="bb-approve-how-list" hidden={!open}>
    {#each lines as line (line)}<li>{line}</li>{/each}
  </ul>
</div>

<style>
  .approve { display: grid; gap: var(--space-1); }
  .approve-line { margin: 0; }
  .approve-ico { vertical-align: -2px; margin-right: 4px; color: var(--text-2); }
  .approve-how { margin: 0; padding: var(--space-2) var(--space-3) var(--space-2) 28px; display: grid; gap: var(--space-1); background: var(--surface-2); border-radius: var(--radius-sm); font-size: 12px; color: var(--text-2); }
  .approve-how[hidden] { display: none; }
</style>
