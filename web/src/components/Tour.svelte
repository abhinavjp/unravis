<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { TOUR_TARGET, tourOpened, type TourStep } from '../lib/blackboxTour';
  import { TOUR_TEXT as T } from '../lib/copy/blackboxTourCopy';

  // The guided tour: it dims the page around one place, says "look over here" in a small popover beside it, and Next goes to the next place.
  // It is a shared piece with no app state of its own: the host passes the steps and is told how the tour ended. Esc closes it for later
  // (onLater), Done and Skip tour call onDone and onSkip (the host saves "seen" there). Listeners exist only while it is open.
  // Where it draws: a popover="manual" element is in the browser's top layer, above the side panel. A native modal <dialog> (the charts pop-up) makes everything
  // outside it unclickable, so the tour moves itself inside the topmost open dialog (still a top-layer popover, shown after it) and back to <body> when none is open.
  let { steps, onDone, onSkip, onLater, launcher = null, fallbackFocus, prepare }: {
    steps: TourStep[];
    onDone: () => void | Promise<void>;
    onSkip: () => void | Promise<void>;
    /** Esc: close for later, without saving anything. */
    onLater: () => void | Promise<void>;
    /** The control that started the tour. Focus goes back to it on exit. */
    launcher?: HTMLElement | null;
    /** Where focus goes when the launcher is gone (for example the view that was open). */
    fallbackFocus?: () => HTMLElement | null;
    /** Puts the screen layer a step needs in place (opens a panel, a disclosure) before its target is looked up. */
    prepare?: (step: TourStep) => void | Promise<void>;
  } = $props();

  const uid = $props.id();
  const titleId = 'tour-title-' + uid;

  // svelte-ignore state_referenced_locally
  let live = $state.raw<TourStep[]>([...steps]);
  let index = $state(0);
  let ring = $state<{ left: number; top: number; width: number; height: number } | null>(null);
  let pos = $state({ left: 12, top: 12 });
  let said = $state('');
  // Hidden until the first step is placed, so the words never flash in the wrong place.
  let ready = $state(false);
  let root = $state<HTMLElement>();
  let pop = $state<HTMLElement>();
  let backButton = $state<HTMLButtonElement>();
  let nextButton = $state<HTMLButtonElement>();
  let skipButton = $state<HTMLButtonElement>();
  let target: HTMLElement | null = null;
  let run = 0;
  let closing = false;
  let frame = 0;
  // The place can still be growing when the step shows (a chart sized after it loads): watch it, and place again when it changes size.
  let watcher: ResizeObserver | null = null;
  let startScroll: { x: number; y: number } = { x: 0, y: 0 };
  const scrolls = new Map<Element, number>();

  const current = $derived(live[index]);
  const last = $derived(index === live.length - 1);

  // A selector comes from the step table only; one that is not of the table's shape is never used.
  function locate(step: TourStep): HTMLElement | null {
    if (!TOUR_TARGET.test(step.target)) return null;
    try { return document.querySelector<HTMLElement>(step.target); } catch { return null; }
  }

  // ---- Where the tour element lives ----
  const hidePopover = () => { try { if (root?.matches(':popover-open')) root.hidePopover(); } catch { /* nothing to hide */ } };
  const showPopover = () => { try { if (root && !root.matches(':popover-open')) root.showPopover(); } catch { /* no top layer here: the fixed position and the high z-index still apply */ } };
  function home(el: HTMLElement | null): HTMLElement {
    const inside = el?.closest<HTMLElement>('dialog[open]');
    if (inside) return inside;
    try {
      const modals = document.querySelectorAll<HTMLElement>('dialog:modal');
      if (modals.length) return modals[modals.length - 1];
    } catch { /* an old browser: fall through to the page */ }
    return document.body;
  }
  function moveInto(parent: HTMLElement) {
    if (!root) return;
    if (root.parentElement !== parent) { hidePopover(); parent.appendChild(root); }
    showPopover();
  }
  // Before a step puts another layer in place (which can remove the dialog the tour sits in), park the tour on the page.
  function park() { if (root && root.parentElement !== document.body) moveInto(document.body); }

  // ---- Scroll: remembered once per container, put back on exit ----
  function remember(el: HTMLElement) {
    for (let p = el.parentElement; p; p = p.parentElement) {
      if (p.scrollHeight > p.clientHeight && !scrolls.has(p)) scrolls.set(p, p.scrollTop);
    }
  }
  function restoreScroll() {
    for (const [el, top] of scrolls) { if (el.isConnected) el.scrollTop = top; }
    scrolls.clear();
    try { window.scrollTo(startScroll.x, startScroll.y); } catch { /* nothing to do */ }
  }

  // ---- Placement: beside or above the place, never over it, inside the screen ----
  function place(): boolean {
    if (!pop) return false;
    const vw = window.innerWidth, vh = window.innerHeight;
    const width = pop.offsetWidth, height = pop.offsetHeight;
    const margin = 12, gap = 10, pad = 4;
    if (!target || !target.isConnected) {
      ring = null;
      pos = { left: Math.max(margin, (vw - width) / 2), top: Math.max(margin, (vh - height) / 2) };
      return true;
    }
    const r = target.getBoundingClientRect();
    const left = Math.max(0, r.left - pad), top = Math.max(0, r.top - pad);
    const right = Math.min(vw, r.right + pad);
    let bottom = Math.min(vh, r.bottom + pad);
    // A very tall place keeps its top part lit, so the words have room under it.
    const room = vh - height - gap - 2 * margin;
    if (bottom - top > room && room > 80) bottom = top + room;
    ring = { left, top, width: Math.max(0, right - left), height: Math.max(0, bottom - top) };
    const maxX = vw - width - margin, maxY = vh - height - margin;
    const alignedX = Math.max(margin, Math.min(left, maxX));
    const alignedY = Math.max(margin, Math.min(top, maxY));
    const below: [number, number] = [alignedX, bottom + gap];
    const above: [number, number] = [alignedX, top - gap - height];
    const sides: Array<[number, number]> = [[right + gap, alignedY], [left - gap - width, alignedY]];
    // A held-back row is wide: beside it first, then above it.
    const candidates = current?.id === 'held-example' ? [...sides, above, below] : [below, above, ...sides];
    const fit = candidates.find(([x, y]) => x >= margin && x <= maxX && y >= margin && y <= maxY);
    const [x, y] = fit ?? [alignedX, Math.max(margin, Math.min(below[1], maxY))];
    pos = { left: x, top: y };
    return !!fit;
  }
  function reveal() {
    if (!target) { place(); return; }
    remember(target);
    const tall = target.getBoundingClientRect().height > window.innerHeight * 0.5;
    try { target.scrollIntoView({ block: tall ? 'start' : 'center', inline: 'nearest', behavior: 'auto' }); } catch { /* the place stays where it is */ }
    if (place()) return;
    // Still no room for the words: scroll the nearest scrolling box a little further.
    const need = target.getBoundingClientRect().bottom + (pop?.offsetHeight ?? 0) + 26 - window.innerHeight;
    if (need > 0) {
      for (let p = target.parentElement; p; p = p.parentElement) {
        if (!/^(auto|scroll)$/.test(getComputedStyle(p).overflowY) || p.scrollHeight - p.clientHeight <= p.scrollTop) continue;
        remember(target);
        p.scrollTop += Math.ceil(need);
        break;
      }
    }
    place();
  }
  // One placement per frame at most, and only while the tour is open.
  function schedule() {
    if (frame) return;
    frame = requestAnimationFrame(() => { frame = 0; place(); });
  }

  // ---- Steps ----
  function keepFocus() {
    if (nextButton && !(pop && pop.contains(document.activeElement))) nextButton.focus({ preventScroll: true });
  }
  // A tour that opens by itself can be placed while the page is still settling (the popover is just shown, a chart is still drawing), and a
  // browser can refuse the first focus() while the box is still being shown: look again on the next frames (at most 12) until Next holds the focus.
  function keepFocusSoon(left = 12) {
    keepFocus();
    if (closing || left <= 0 || (pop && pop.contains(document.activeElement))) return;
    requestAnimationFrame(() => keepFocusSoon(left - 1));
  }
  // A pop-up that is still sliding in has not reached its place yet: wait for the finite animations to end (no timer, no polling).
  async function settle() {
    try {
      const waits = document.getAnimations().filter((a) => a.playState === 'running' && Number.isFinite(a.effect?.getComputedTiming().endTime ?? Infinity)).map((a) => a.finished.catch(() => undefined));
      if (waits.length) await Promise.all(waits);
    } catch { /* an old browser: place at once */ }
  }
  async function show(from: number, dir: 1 | -1) {
    const token = ++run;
    let at = from;
    for (;;) {
      if (at < 0) { at = 0; dir = 1; }
      const step = live[at];
      if (!step) { void finish(live.length ? 'done' : 'later'); return; }
      if (step.layer !== current?.layer || !root?.isConnected) park();
      try { await prepare?.(step); } catch { /* a layer that would not open: its target is missing below */ }
      await tick();
      await settle();
      if (token !== run || closing) return;
      const el = locate(step);
      if (!el && step.optional) {
        live = live.filter((_, k) => k !== at);
        if (dir === -1) at--;
        continue;
      }
      target = el;
      index = at;
      watcher?.disconnect();
      if (el && typeof ResizeObserver !== 'undefined') { watcher = new ResizeObserver(schedule); watcher.observe(el); }
      moveInto(home(el));
      said = '';
      await tick();
      if (token !== run || closing) return;
      reveal();
      ready = true;
      await tick();
      said = T.counter(at + 1, live.length) + '. ' + step.title + '. ' + step.body;
      keepFocusSoon();
      return;
    }
  }
  function go(delta: 1 | -1) {
    const to = index + delta;
    if (to < 0) return;
    if (to >= live.length) { void finish('done'); return; }
    void show(to, delta);
  }
  async function finish(kind: 'done' | 'skip' | 'later') {
    if (closing) return;
    closing = true;
    run++;
    const back = launcher, fallback = fallbackFocus;
    try { await (kind === 'done' ? onDone() : kind === 'skip' ? onSkip() : onLater()); } catch { /* the host's own failure is the host's to show */ }
    await tick();
    restoreScroll();
    const to = back && back.isConnected ? back : fallback?.() ?? null;
    to?.focus({ preventScroll: true });
  }

  // ---- Keys ----
  function onKey(event: KeyboardEvent) {
    if (closing) { if (event.key === 'Escape' || event.key === 'ArrowLeft' || event.key === 'ArrowRight' || event.key === 'Tab') { event.preventDefault(); event.stopPropagation(); event.stopImmediatePropagation(); } return; }
    if (event.key === 'Escape') {
      event.preventDefault(); event.stopPropagation(); event.stopImmediatePropagation();
      void finish('later');
    } else if (event.key === 'ArrowRight') { event.preventDefault(); go(1); }
    else if (event.key === 'ArrowLeft') { event.preventDefault(); go(-1); }
    else if (event.key === 'Enter' && document.activeElement === pop) { event.preventDefault(); go(1); }
    else if (event.key === 'Tab') {
      // Tab cycles Back, Next, Skip tour. Back is left out while it is off.
      const stops = [backButton, nextButton, skipButton].filter((b): b is HTMLButtonElement => !!b && !b.disabled);
      const i = stops.indexOf(document.activeElement as HTMLButtonElement);
      if (i < 0 || (event.shiftKey ? i === 0 : i === stops.length - 1)) {
        event.preventDefault();
        stops[event.shiftKey ? stops.length - 1 : 0]?.focus({ preventScroll: true });
      }
    }
  }

  onMount(() => {
    const release = tourOpened();
    startScroll = { x: window.scrollX, y: window.scrollY };
    window.addEventListener('keydown', onKey, true);
    window.addEventListener('resize', schedule);
    window.addEventListener('scroll', schedule, true);
    void show(0, 1);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      window.removeEventListener('resize', schedule);
      window.removeEventListener('scroll', schedule, true);
      if (frame) cancelAnimationFrame(frame);
      frame = 0;
      watcher?.disconnect();
      run++;
      release();
      hidePopover();
      root?.remove();
    };
  });
</script>

<div class="tour" class:plain={!ring || !ready} popover="manual" bind:this={root}>
  {#if ring && ready}<div class="tour-ring" aria-hidden="true" style:left={ring.left + 'px'} style:top={ring.top + 'px'} style:width={ring.width + 'px'} style:height={ring.height + 'px'}></div>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
  <section class="tour-pop" role="dialog" aria-modal="true" aria-labelledby={titleId} tabindex="-1" bind:this={pop} style:left={pos.left + 'px'} style:top={pos.top + 'px'} style:visibility={ready && current ? 'visible' : 'hidden'}>
    {#if current}
      <div class="tour-text">
        <p class="tour-count">{T.counter(index + 1, live.length)}</p>
        <h2 id={titleId}>{current.title}</h2>
        <p>{current.body}</p>
      </div>
    {/if}
    <div class="tour-actions">
      <button type="button" class="secondary-button tour-btn" bind:this={backButton} disabled={index === 0} onclick={() => go(-1)}>{T.back}</button>
      <button type="button" class="primary-button tour-btn" bind:this={nextButton} onclick={() => go(1)}>{last ? T.done : T.next}</button>
      <button type="button" class="quiet-button tour-btn tour-skip" bind:this={skipButton} title={T.skipHint} onclick={() => { void finish('skip'); }}>{T.skip}</button>
    </div>
    <p class="tour-sr" aria-live="polite" aria-atomic="true">{said}</p>
  </section>
</div>

<style>
  /* A popover has browser styles (a box in the middle, hidden until shown). This one fills the screen and draws its own parts. */
  .tour { position: fixed; inset: 0; z-index: 2147483000; display: block; width: 100vw; height: 100vh; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; overflow: visible; color: var(--text); background: transparent; }
  .tour.plain { background: var(--scrim, color-mix(in srgb, var(--bg) 62%, transparent)); }
  .tour::backdrop { background: transparent; }
  .tour-ring { position: fixed; pointer-events: none; border: 2px solid var(--focus); border-radius: var(--radius-sm); box-shadow: 0 0 0 200vmax var(--scrim, color-mix(in srgb, var(--bg) 62%, transparent)); }
  .tour-pop { position: fixed; display: grid; gap: var(--space-3); box-sizing: border-box; width: min(340px, calc(100vw - 24px)); max-height: calc(100vh - 24px); overflow: auto; padding: var(--space-3); font-size: 13px; line-height: 1.45; text-align: left; background: var(--surface-2); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-shadow: 0 12px 32px color-mix(in srgb, var(--bg) 70%, transparent); }
  .tour-pop:focus { outline: none; }
  .tour-text { display: grid; gap: 4px; }
  .tour-text p { margin: 0; }
  .tour-pop h2 { margin: 2px 0; font-size: 15px; font-weight: 600; }
  .tour-count { font-size: 12px; color: var(--text-2); }
  .tour-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .tour-skip { margin-left: auto; }
  .tour-btn:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .tour-sr { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @keyframes tour-in { from { opacity: 0; } to { opacity: 1; } }
  @media (prefers-reduced-motion: no-preference) {
    .tour-pop { animation: tour-in 120ms ease-out; }
  }
  @media (max-width: 600px) {
    .tour-btn { min-height: 44px; min-width: 44px; }
  }
</style>
