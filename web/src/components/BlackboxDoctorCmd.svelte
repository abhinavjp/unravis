<script lang="ts">
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';

  /** One command in a box with Copy. When the browser blocks the clipboard the text is selected so it can be copied by hand. */
  let { id, text, label = '', rows = 2 }: { id: string; text: string; label?: string; rows?: number } = $props();
  let copied = $state(false);
  let manual = $state(false);
  /** What a screen reader hears after a press of Copy (the prototype's announcement). */
  let said = $state('');
  let box = $state<HTMLTextAreaElement>();

  async function copy() {
    let ok = false;
    try { await navigator.clipboard.writeText(text); ok = true; } catch { /* try the older way below */ }
    if (!ok) {
      try {
        const ta = document.createElement('textarea');
        ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
        document.body.appendChild(ta); ta.select();
        ok = document.execCommand('copy');
        ta.remove();
      } catch { ok = false; }
    }
    copied = ok;
    manual = !ok;
    // Emptied first, so a second press with the same answer is read out again.
    said = '';
    setTimeout(() => { said = ok ? T.copiedSay : T.copyFailed; }, 40);
    if (!ok) queueMicrotask(() => { box?.focus(); box?.select(); });
  }
</script>

<span class="dc-sr" role="status">{said}</span>
<div class="dc-cmd"><code>{text}</code>
  <button type="button" class="dc-cp" data-act="doctor-copy" data-key={'dc-copy-' + id} data-done={copied ? 'true' : 'false'} aria-label={label || T.copyLabel(text)} onclick={copy}>{copied ? T.copied : T.copy}</button>
</div>
{#if manual}
  <p class="dc-see" id={'dc-see-' + id}>{T.copyByHand}</p>
  <textarea class="dc-script" readonly {rows} bind:this={box} aria-describedby={'dc-see-' + id}>{text}</textarea>
{/if}

<style>
  .dc-sr { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
  .dc-cmd { display: flex; align-items: stretch; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: var(--bg); }
  .dc-cmd code { flex: 1; min-width: 0; padding: 8px 12px; font-family: var(--mono); font-size: 13px; overflow-wrap: anywhere; user-select: all; display: flex; align-items: center; white-space: pre-wrap; }
  .dc-cp { border: 0; border-left: 1px solid var(--control-line); background: transparent; padding: 0 14px; font-weight: 600; font-size: 13px; min-width: 76px; min-height: 40px; color: var(--text); }
  @media (min-width: 601px) { .dc-cp { min-height: 0; } }
  .dc-cp:hover { background: var(--surface-2); }
  .dc-cp[data-done='true'] { color: var(--tone-ok); }
  .dc-see { margin: 6px 0 0; font-size: 13px; color: var(--text-2); }
  .dc-script { font-family: var(--mono); font-size: 12px; width: 100%; box-sizing: border-box; resize: vertical; background: var(--surface); color: var(--text); border: 1px solid var(--control-line); padding: 8px; line-height: 1.5; border-radius: var(--radius-sm); }
</style>
