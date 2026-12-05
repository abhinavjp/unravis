<script lang="ts">
  import { onMount, tick, type Snippet } from 'svelte';
  import type { BlackboxItem } from '../lib/blackbox';
  import { needsYou, type AreaCard, type Headline, type StatusArea } from '../lib/blackboxAreas';
  import { adminNote } from '../lib/blackboxWhole';
  import { BBA_TEXT as T } from '../lib/copy/blackboxAreasCopy';
  import { BB_TEXT } from '../lib/copy/blackboxCopy';
  import { BBW_TEXT } from '../lib/copy/blackboxWholeCopy';
  import Chip from './BlackboxStatusChip.svelte';
  import Icon from './BlackboxStatusIcon.svelte';
  import Overview from './BlackboxStatusOverview.svelte';

  let { item, cards, headline, area, onOpen, onClose, detail, actions, busy }: {
    item: BlackboxItem; cards: AreaCard[]; headline: Headline; area: StatusArea | null;
    onOpen: (id: StatusArea | null) => void; onClose: () => void;
    detail: Snippet<[StatusArea]>; actions: Snippet<[StatusArea]>; busy: boolean;
  } = $props();
  let dialog: HTMLDialogElement;
  let body: HTMLElement;
  let result: HTMLElement | undefined = $state();
  let returningTo: StatusArea | null = null;
  let pressedBackdrop = false;
  let note = $state('');
  let copied = $state(false);
  let noteRequest = 0;
  const weight = (card: AreaCard) => card.id === 'recorder' ? 3 : card.id === 'disk' && card.tone === 'bad' ? 2 : card.tone === 'bad' ? 1 : 0;
  const needs = $derived(cards.filter(needsYou).sort((a, b) => weight(b) - weight(a)));

  onMount(() => {
    const opener = document.activeElement;
    dialog.showModal();
    return () => {
      noteRequest++;
      dialog.close();
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
    };
  });

  $effect(() => {
    const current = area;
    void tick().then(() => {
      if (!dialog.open || area !== current) return;
      body.scrollTop = 0;
      const target = current ? '#dt' : returningTo ? `[data-key="card:${returningTo}"]` : '#hl';
      dialog.querySelector<HTMLElement>(target)?.focus({ preventScroll: true });
    });
  });

  function navigate(id: StatusArea | null) {
    if (busy) return;
    returningTo = area;
    note = '';
    noteRequest++;
    onOpen(id);
  }

  function close() { if (!busy) onClose(); }

  function onCancel(event: Event) {
    event.preventDefault();
    event.stopPropagation();
    if (area) navigate(null);
    else close();
  }

  function onKey(event: KeyboardEvent) {
    // The surrounding drawer has its own Escape and Tab handling.
    if (event.key === 'Tab' || event.key === 'Escape') event.stopPropagation();
    if (event.key !== 'Tab') return;
    const controls = [...dialog.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [tabindex="0"]')].filter((control) => control.getClientRects().length);
    const first = controls[0], last = controls.at(-1);
    if (event.shiftKey ? document.activeElement === first : document.activeElement === last) {
      event.preventDefault();
      (event.shiftKey ? last : first)?.focus();
    }
  }

  async function copyAdminNote() {
    const request = ++noteRequest;
    const text = adminNote(item.name, area ? cards.filter((card) => card.id === area) : needs);
    let ok = false;
    try { await navigator.clipboard.writeText(text); ok = true; } catch { /* The visible note can be copied by hand. */ }
    if (request !== noteRequest) return;
    copied = ok;
    note = text;
    await tick();
    result?.focus();
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog class="pop" bind:this={dialog} aria-labelledby="pt" oncancel={onCancel} onkeydown={onKey}
  onpointerdown={(e) => { pressedBackdrop = e.target === dialog; }}
  onpointerup={(e) => { if (pressedBackdrop && e.target === dialog) close(); pressedBackdrop = false; }}>
  <div class="pop-head">
    <button type="button" class="x" data-act="close" aria-label={BB_TEXT.popClose} disabled={busy} onclick={close}>&times;</button>
    <h2 id="pt">{item.name} <span class="pill">{item.thisPc ? T.thisPc : T.another}</span>{#if !item.thisPc}<Chip word={T.viewOnly} />{/if}</h2>
  </div>
  <div class="pop-body" bind:this={body}>
    {#if area}{@render detail(area)}{:else}<Overview {cards} {headline} onOpen={navigate} />{/if}
  </div>
  <div class="pop-foot">
    <div class="foot-row">
      <div class="foot-l">
        <button type="button" class="btn" data-act={area ? 'back' : 'close'} disabled={busy} onclick={() => area ? navigate(null) : close()}>{area ? BBW_TEXT.back : BB_TEXT.popClose}</button>
      </div>
      <div class="foot-r">
        {#if area}{@render actions(area)}{/if}
        {#if !item.thisPc && (area || needs.length)}
          <button type="button" class="btn primary" data-act="admin" onclick={copyAdminNote}>{T.copyAdmin}</button>
        {/if}
      </div>
    </div>
    {#if note}
      <div id="res" role="status" aria-live="polite" tabindex="-1" bind:this={result}>
        <div class="result" class:good={copied}>
          <Icon kind={copied ? 'good' : 'bad'} />
          <span><strong>{copied ? T.copied : T.copyFailed}</strong> {copied ? T.sendNote : T.selectNote}</span>
        </div>
      </div>
      <section class="note">
        <h4>{T.adminTitle}</h4>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <pre tabindex="0" class="notebox">{note}</pre>
      </section>
    {/if}
  </div>
</dialog>

<style>
  .pop { width: min(980px, calc(100vw - 32px)); max-width: none; min-height: min(616px, calc(100dvh - 32px)); max-height: calc(100dvh - 32px); padding: 0; overflow: hidden; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); box-shadow: 0 18px 60px rgb(0 0 0 / 40%); font-size: 14px; line-height: 1.5; }
  .pop[open] { display: flex; flex-direction: column; }
  .pop::backdrop { background: var(--scrim); }
  .pop-head { flex: none; display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-5); border-bottom: 1px solid var(--line); }
  h2 { margin: 0; font-size: 18px; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); letter-spacing: normal; overflow-wrap: anywhere; min-width: 0; }
  .pill { font-size: 12px; font-weight: 500; color: var(--text-2); }
  .x { order: 2; min-width: 40px; min-height: 40px; border: 0; background: transparent; font-size: 24px; line-height: 1; color: var(--text-2); }
  .pop-body { flex: 1; min-height: 0; overflow: auto; padding: var(--space-5); display: grid; gap: var(--space-5); align-content: start; }
  .pop-foot { flex: none; display: grid; gap: var(--space-2); padding: var(--space-3) var(--space-5); border-top: 1px solid var(--line); background: var(--surface); }
  .foot-row, .foot-r { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .foot-row { justify-content: space-between; }
  .foot-r { justify-content: flex-end; }
  .foot-l { display: flex; gap: var(--space-2); }
  .btn { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; gap: 6px; }
  .btn:hover { border-color: var(--accent); }
  .btn.primary { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); font-weight: 600; }
  .result { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-left: 4px solid var(--bad); border-radius: var(--radius-sm); font-size: 13px; }
  .result.good { border-left-color: var(--tone-ok); }
  .note { display: grid; gap: var(--space-1); }
  .note h4 { margin: 0; font-size: 12px; text-transform: uppercase; letter-spacing: .08em; color: var(--text-2); }
  .notebox { margin: 0; padding: var(--space-3); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 112px; overflow: auto; user-select: all; }
  @media (prefers-reduced-motion: no-preference) { .pop[open] { animation: up .18s var(--ease); } @keyframes up { from { transform: translateY(8px); opacity: 0; } } }
  @media (max-width: 600px) {
    .pop { width: 100%; height: 100dvh; max-height: 100dvh; border: 0; }
    .pop-body { padding: var(--space-4) var(--space-4) var(--space-8); }
    .pop-foot { padding: var(--space-3) var(--space-4); }
    .foot-row { flex-direction: column-reverse; align-items: stretch; }
    .foot-l, .foot-r { width: 100%; }
    .btn { flex: 1 1 auto; justify-content: center; min-height: 44px; }
    .x { min-width: 44px; min-height: 44px; }
  }
</style>
