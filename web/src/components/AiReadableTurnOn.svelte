<script lang="ts">
  // "Turn on for this PC" (BL-1007, docs/prototypes/ai-readable-mark/TURN-ON-DESIGN.md): a just-for-me install has no key keeper, so
  // nothing can be allowed yet. The steps say what will happen, wait for Windows, and say how it ended. When it works, setup closes this
  // Unravis and opens the installed one, so the answer never arrives: a lost connection is the sign that it is moving.
  import { onMount, tick } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { UNREACHABLE_CODE } from '../lib/copy/unreachableCopy';
  import { TURN_ON_ENDS, type AiTurnOnResult } from '../lib/aiReadable';
  import AiReadableIcon from './AiReadableIcon.svelte';

  let { onClose }: { onClose: () => void } = $props();
  let step = $state<'turn-ask' | 'turn-waiting' | 'turn-moving' | 'turn-end'>('turn-ask');
  let result = $state<Exclude<AiTurnOnResult, 'done'>>('failed');
  let refusal = $state('');
  let dialog = $state<HTMLDialogElement>();
  const end = $derived(TURN_ON_ENDS[result] ?? TURN_ON_ENDS.failed);

  async function go(next: typeof step) {
    step = next;
    await tick();
    dialog?.querySelector<HTMLElement>('h2')?.focus();
  }
  onMount(() => { dialog?.showModal(); void go('turn-ask'); });

  async function send() {
    refusal = '';
    void go('turn-waiting');
    try {
      const answer = (await api.aiReadableTurnOn()).result;
      if (answer === 'done') { void go('turn-moving'); return; }
      result = answer;
    } catch (error) {
      if (error instanceof ApiError && error.code === UNREACHABLE_CODE) { void go('turn-moving'); return; }
      result = 'failed';
      refusal = error instanceof Error ? error.message : '';
    }
    void go('turn-end');
  }
</script>

<dialog bind:this={dialog} aria-labelledby="ai-turn-title" onclose={onClose} data-step={step} data-result={step === 'turn-end' ? result : undefined}>
  {#if step === 'turn-ask'}
    <h2 id="ai-turn-title" tabindex="-1">Turn on for this PC</h2>
    <p>Windows asks once for an administrator. Then:</p>
    <ul>
      <li>Unravis and its key keeper are installed in a protected folder.</li>
      <li>Unravis closes and opens again from there.</li>
      <li>Your cases and saved connections stay. Unravis then offers to move the connections to the key keeper.</li>
    </ul>
    <p><b>Good to know</b></p>
    <ul>
      <li>Anyone who signs in to this PC can use moved connections and see new cases. They cannot read the passwords.</li>
      <li>Windows asks for later updates too.</li>
      <li>Windows may say "Unknown publisher". Unravis checks the file against its signed release list first.</li>
    </ul>
    <p class="note">The AI agent still reads nothing until you flip a switch.</p>
    <div class="acts"><button type="button" class="primary" onclick={() => void send()}>Turn on (Windows will ask)</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Cancel</button></div>
  {:else if step === 'turn-waiting'}
    <h2 id="ai-turn-title" tabindex="-1">Answer the Windows box</h2>
    <div class="big" role="status"><AiReadableIcon name="unk" /><div><p>The setup program is downloaded and checked first, so the box can take a few minutes.</p><p class="note">It may be behind this window. Then Unravis closes and opens again.</p></div></div>
    <div class="acts"><button type="button" class="btn end" onclick={() => dialog?.close()}>Close this</button></div>
  {:else if step === 'turn-moving'}
    <h2 id="ai-turn-title" tabindex="-1">Unravis is opening again</h2>
    <div class="big" role="status"><AiReadableIcon name="ok" /><div><p>It opens in a new tab. You can close this one.</p><p class="note">Nothing after a minute? Open Unravis from the Start menu.</p></div></div>
  {:else}
    <h2 id="ai-turn-title" tabindex="-1">{end.title}</h2>
    <div class="big" role="alert"><AiReadableIcon name={result === 'cancelled' ? 'off' : 'stale'} /><div><p>{refusal || end.text}</p><p class="note">{end.note}</p></div></div>
    <div class="acts">{#if end.again}<button type="button" class="primary" onclick={() => void send()}>{end.again}</button>{/if}<button type="button" class="btn end" onclick={() => dialog?.close()}>Close</button></div>
  {/if}
</dialog>

<style>
  dialog { width: min(600px, calc(100vw - 16px)); max-height: calc(100dvh - 16px); overflow: auto; background: var(--surface); color: var(--text); border: 1px solid var(--control-line); border-radius: 8px; padding: 22px; font-size: 14px; line-height: 1.45; }
  dialog::backdrop { background: var(--scrim); }
  h2 { font-size: 18px; margin: 0 0 12px; line-height: 1.3; }
  h2:focus { outline: none; }
  p { margin: 0 0 6px; }
  ul { margin: 0 0 12px; padding-left: 18px; }
  .btn, .primary { min-height: 36px; padding: 6px 14px; border-radius: 4px; background: transparent; border: 1px solid var(--control-line); }
  .btn:hover { background: var(--surface-2); }
  .primary { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 600; }
  .note { color: var(--text-2); font-size: 12px; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 10px; }
  .acts .end { margin-left: auto; }
  .big { display: flex; gap: 14px; align-items: flex-start; }
  .big :global(svg.ic) { width: 32px; height: 32px; }
  @media (max-width: 560px) {
    dialog { padding: 16px; }
    .acts > button { flex: 1 1 auto; }
    .acts .end { margin-left: 0; }
  }
</style>
