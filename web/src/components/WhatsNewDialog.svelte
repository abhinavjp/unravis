<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { UPD_TEXT as T } from '../lib/copy/updatesCopy';
  import { buildSlides, compareVersions, listedReleases, listLinkKind, loadNotes, shortVersion, versionsSince, type ReleaseNotes } from '../lib/updateNotes';
  import { formatNoteDate } from '../lib/updatesPage';
  import { closeWhatsNew, whatsNew } from '../lib/updateState.svelte';

  let { current, onOpenHistory, onOpenUpdates }: { current: string; onOpenHistory: () => void; onOpenUpdates?: () => void } = $props();

  let dialog = $state<HTMLDialogElement>();
  let notes = $state<ReleaseNotes[] | null>(null);
  let index = $state(0);
  let list = $state(false);
  let broken = $state<Record<string, boolean>>({});
  let moreBelow = $state(false);

  const covered = $derived(notes ? versionsSince(notes, whatsNew.seen, current) : []);
  const slides = $derived(buildSlides(covered));
  const slide = $derived(slides[Math.min(index, Math.max(0, slides.length - 1))]);
  const last = $derived(index >= slides.length - 1);
  // The list view: the covered versions; with only one covered, that one and the four before it.
  const listed = $derived(notes ? listedReleases(notes, covered) : covered);
  const older = $derived(notes && listed.length ? notes.filter((r) => compareVersions(r.version, listed[listed.length - 1].version) < 0).length : 0);

  onMount(() => {
    dialog?.showModal();
    void tick().then(() => dialog?.querySelector<HTMLElement>('[data-primary]')?.focus());
    void loadNotes().then((all) => { notes = all; });
  });

  // Close the native dialog first so focus returns to its opener before the component unmounts.
  function close() { dialog?.close(); closeWhatsNew(current); }
  function openHistory() { close(); onOpenHistory(); }
  function openUpdates() { close(); (onOpenUpdates ?? onOpenHistory)(); }
  function go(by: number) { if (slides.length) index = Math.max(0, Math.min(slides.length - 1, index + by)); }
  function onKey(event: KeyboardEvent) {
    event.stopPropagation();
    if (event.key === 'Escape') { event.preventDefault(); close(); }
    else if (!list && (event.key === 'ArrowRight' || event.key === 'ArrowLeft') && !(event.target instanceof HTMLSelectElement)) { event.preventDefault(); go(event.key === 'ArrowRight' ? 1 : -1); }
  }

  // Only the active pane drives the footer cue. Observe both its viewport and the content
  // so the cue also follows font loads and content reflow.
  function trackScroll(pane: HTMLElement) {
    const area = pane.parentElement!;
    function sync() {
      const { clientHeight, scrollHeight, scrollTop } = pane;
      const range = scrollHeight - clientHeight;
      const overflow = clientHeight > 0 && range > 0;
      const more = overflow && range - scrollTop > 1;
      moreBelow = more;
      area.classList.toggle('has-overflow', overflow);
      area.classList.toggle('more-below', more);
      if (overflow) {
        const thumbHeight = Math.min(clientHeight, Math.max(16, clientHeight ** 2 / scrollHeight));
        area.style.setProperty('--thumb-height', thumbHeight + 'px');
        area.style.setProperty('--thumb-top', scrollTop / range * (clientHeight - thumbHeight) + 'px');
      }
    }
    const observer = new ResizeObserver(sync);
    observer.observe(pane);
    if (pane.firstElementChild) observer.observe(pane.firstElementChild);
    pane.addEventListener('scroll', sync, { passive: true });
    sync();
    return () => {
      observer.disconnect();
      pane.removeEventListener('scroll', sync);
    };
  }

  function versionLabel(version: string) {
    return (version === covered[0]?.version ? T.tourNew : T.tourFrom)(shortVersion(version));
  }
  const title = $derived(list ? T.tourListTitle(listed.length) : (whatsNew.after ? T.tourTitleUpdated : T.tourTitleOpen)(shortVersion(current)));
  const sub = $derived(covered.length > 1 ? T.tourSubSince(shortVersion(whatsNew.seen), covered.length) : T.tourSubOne);
  const listLink = $derived({ tour: T.tourTour, earlier: T.tourEarlier, list: T.tourList }[listLinkKind(covered.length, list)]);
</script>

{#snippet note(label: string | undefined, body: string)}
  {#if label}<span class="lab">{label}</span>{/if}{body}
{/snippet}

{#snippet picture(src: string, alt: string)}
  {#if broken[src]}<p class="gone">{T.imageMissing}</p>
  {:else}<img {src} {alt} onerror={() => { broken[src] = true; }} />
  {/if}
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} class="wn" aria-labelledby="wn-title" onkeydown={onKey} oncancel={(event) => { event.preventDefault(); close(); }} data-testid="whatsnew">
  <header>
    <div><h2 id="wn-title">{title}</h2><p>{sub}</p></div>
    <button type="button" class="x" aria-label={T.tourClose} onclick={close}>×</button>
  </header>

  {#if notes === null}
    <div class="empty loading" role="status"><span class="spin" aria-hidden="true"></span>{T.historyLoading}</div>
  {:else if !slide}
    <div class="empty">
      <p>{T.tourEmpty}</p>
      <p>{T.tourEmptyAction}</p>
      <button type="button" class="secondary-button" data-testid="whatsnew-open-updates" onclick={openUpdates}>{T.tourOpenUpdates}</button>
    </div>
  {:else}
    {#if !list}
      <div class="meta">
        <span class="tag">{versionLabel(slide.version)}</span>
        {#if slides.length > 1}<span class="count" aria-live="polite">{T.tourCount(index + 1, slides.length)}</span>{/if}
      </div>
    {/if}
    <div class="stack">
      {#each slides as item, n (n)}
        {@const active = n === index && !list}
        <section class="slide" data-kind={item.kind} aria-hidden={!active} inert={!active}>
          {#if item.headline}<h3 class="head">{item.headline}</h3>{/if}
          {#if item.kind !== 'note' && item.image}
            <div class="stage" data-kind={item.kind} data-testid="whatsnew-stage">
              {#if item.kind === 'before-after' && item.before}
                <figure><figcaption>{T.before}</figcaption>{@render picture(item.before, T.before + ': ' + (item.alt ?? ''))}</figure>
                <figure><figcaption>{T.after}</figcaption>{@render picture(item.image, T.after + ': ' + (item.alt ?? ''))}</figure>
              {:else}
                {@render picture(item.image, item.alt ?? '')}
              {/if}
            </div>
          {/if}
          <div class="scroll-area">
            <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
            <div class="txt" tabindex="0" role="group" aria-label={item.label || versionLabel(item.version)} {@attach active ? trackScroll : undefined}>
              <div class="reading">
                {#if item.kind !== 'note'}
                  <p class="cap">{@render note(item.label, item.text)}</p>
                {:else}
                  {#if item.also}<h4>{T.tourAlso(shortVersion(item.version))}</h4>{/if}
                  {#if item.lines?.length}
                    <ul>{#each item.lines as line, i (i)}<li>{@render note(line.label, line.text)}</li>{/each}</ul>
                  {:else}
                    <p>{item.text}</p>
                  {/if}
                {/if}
              </div>
            </div>
          </div>
        </section>
      {/each}
      {#if list}
        <div class="scroll-area list-area">
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div class="listing" tabindex="0" role="region" aria-labelledby="wn-title" data-testid="whatsnew-list" {@attach trackScroll}>
            <div>
              {#each listed as release (release.version)}
                <section>
                  <h3>{shortVersion(release.version)}{#if release.date}<span>{formatNoteDate(release.date)}</span>{/if}</h3>
                  {#if release.headline}<p class="hl">{release.headline}</p>{/if}
                  {#if release.highlights.length}
                    <ul>{#each release.highlights as item, n (n)}<li>{@render note(item.label, item.text)}</li>{/each}</ul>
                  {/if}
                </section>
              {/each}
              {#if older > 0}<p class="older"><button type="button" class="link" onclick={openHistory}>{T.tourOlder(older)}</button></p>{/if}
            </div>
          </div>
        </div>
      {/if}
    </div>
    {#if slides.length > 1}<div class="progress" class:concealed={list} aria-hidden="true"><i style:width="{((index + 1) / slides.length) * 100}%"></i></div>{/if}
  {/if}

  <footer>
    {#if slides.length}
      <div class="footer-links">
        <button type="button" class="link" onclick={() => { list = !list; }}>{listLink}</button>
        <span class="scroll-caption" class:concealed={!moreBelow} aria-hidden={!moreBelow}>{T.tourScrollMore}</span>
      </div>
    {:else}<span></span>{/if}
    <div class="acts">
      {#if slides.length > 1 && !list}
        <button type="button" class="secondary-button" disabled={index === 0} onclick={() => go(-1)}>{T.tourBack}</button>
      {/if}
      <!-- Keep the primary button mounted so its focus survives loading and navigation. -->
      <button type="button" class="primary-button" data-primary data-testid={last || list ? 'whatsnew-done' : 'whatsnew-next'} onclick={() => { if (last || list) close(); else go(1); }}>{last || list ? T.tourDone : T.tourNext}</button>
    </div>
  </footer>
</dialog>

<style>
  .wn { position: fixed; inset: 0; margin: auto; width: min(920px, 94vw); max-width: 94vw; height: fit-content; max-height: 90vh; padding: 0; color: var(--text); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); overflow: hidden; font-size: 14px; line-height: 1.45; }
  .wn[open] { display: flex; flex-direction: column; }
  .wn::backdrop { background: color-mix(in srgb, var(--bg) 62%, black); }
  header { flex: 0 0 auto; display: flex; justify-content: space-between; gap: var(--space-3); padding: var(--space-4) var(--space-5, 22px) var(--space-3); border-bottom: 1px solid var(--hairline, var(--line-soft)); }
  h2 { margin: 0; font-size: 19px; font-weight: 650; letter-spacing: -.01em; }
  header p { margin: 2px 0 0; color: var(--text-2); font-size: 13px; }
  .x { flex: none; align-self: flex-start; width: 34px; height: 34px; font-size: 22px; line-height: 1; color: var(--text-2); border: 0; border-radius: var(--radius-sm); background: transparent; }
  .x:hover { background: var(--surface-2); color: var(--text); }
  .meta { flex: 0 0 auto; display: flex; align-items: center; gap: var(--space-3); padding: var(--space-4) var(--space-5, 22px) 0; }
  .tag { flex: none; white-space: nowrap; padding: 2px 10px; font-size: 12px; font-weight: 600; border: 1px solid var(--accent); border-radius: 999px; background: color-mix(in srgb, var(--accent) 10%, transparent); }
  .count { flex: none; white-space: nowrap; margin-left: auto; min-width: 7ch; text-align: right; color: var(--text-2); font-size: 12.5px; font-variant-numeric: tabular-nums; }

  /* Inactive slides still size the shared grid cell on load and reflow. Only the active slide is interactive. */
  .stack { flex: 0 1 auto; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); }
  .slide { grid-area: 1 / 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; padding: var(--space-2) var(--space-5, 22px) var(--space-4); }
  .slide[aria-hidden="true"] { visibility: hidden; }
  .head { flex: 0 0 auto; margin: 0 0 var(--space-3); font-size: 22px; line-height: 1.25; font-weight: 700; letter-spacing: -.01em; overflow-wrap: break-word; }

  .scroll-area { --scrollbar-size: 12px; position: relative; display: grid; grid-template-rows: minmax(0, 1fr); min-height: 0; }
  .slide .scroll-area { flex: 1 1 auto; }
  .scroll-area:global(.more-below)::after { content: ""; position: absolute; inset: auto var(--scrollbar-size) 0 0; height: 16px; background: linear-gradient(transparent, var(--surface)); pointer-events: none; }
  .txt, .listing { position: relative; overflow-y: auto; scrollbar-width: auto; scrollbar-gutter: stable; }
  .txt::-webkit-scrollbar, .listing::-webkit-scrollbar { width: var(--scrollbar-size); }
  .txt::-webkit-scrollbar-track, .listing::-webkit-scrollbar-track { background: var(--surface-2); }
  .txt::-webkit-scrollbar-thumb, .listing::-webkit-scrollbar-thumb { background: var(--text-2); border: 2px solid var(--surface-2); border-radius: 6px; }
  @supports selector(::-webkit-scrollbar) {
    /* Keep the thumb visible when Chromium reserves the gutter but hides its native scrollbar. */
    .scroll-area:global(.has-overflow) { background: linear-gradient(var(--surface-2), var(--surface-2)) right / var(--scrollbar-size) 100% no-repeat; }
    .scroll-area:global(.has-overflow)::before { content: ""; position: absolute; top: var(--thumb-top, 0px); right: 2px; width: calc(var(--scrollbar-size) - 4px); height: var(--thumb-height, 16px); background: var(--text-2); border-radius: 4px; pointer-events: none; }
  }
  @supports not selector(::-webkit-scrollbar) {
    .txt, .listing { scrollbar-color: var(--text-2) var(--surface-2); }
  }

  .reading h4 { margin: 0 0 var(--space-2); font-size: 15px; }
  .reading ul { margin: 0; padding-left: 20px; max-width: 800px; font-size: 16px; line-height: 1.6; }
  .reading li { margin: 0 0 var(--space-3); overflow-wrap: anywhere; }
  .reading li:last-child { margin-bottom: 0; }
  .lab { margin-right: 6px; padding: 0; border: 0; background: none; color: var(--text-2); font-size: 12px; font-weight: 650; letter-spacing: .05em; text-transform: uppercase; white-space: nowrap; }
  .reading p { margin: 0; }
  .slide[data-kind="note"] .reading p { max-width: 800px; font-size: 16px; line-height: 1.6; }
  .reading .cap { margin: var(--space-3) 0 0; max-width: 78ch; font-size: 15px; line-height: 1.55; overflow-wrap: anywhere; }

  .stage { flex: 0 0 auto; height: clamp(160px, 32vh, 290px); display: flex; gap: var(--space-3); padding: var(--space-3); background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .stage > img { flex: 1 1 0; min-width: 0; min-height: 0; width: 100%; height: 100%; object-fit: contain; }
  .stage figure { flex: 1 1 0; min-width: 0; min-height: 0; display: flex; flex-direction: column; gap: var(--space-2); margin: 0; }
  .stage figcaption { flex: 0 0 auto; color: var(--text-2); font-size: 12px; font-weight: 600; }
  .stage figure > img { flex: 1 1 0; min-height: 0; width: 100%; object-fit: contain; }
  .gone { margin: auto; color: var(--text-2); font-size: 13px; }

  .list-area { grid-area: 1 / 1; contain: size; }
  .listing { padding: var(--space-4) var(--space-5, 22px); }
  .listing section { padding: var(--space-3) 0; border-top: 1px solid var(--hairline, var(--line-soft)); }
  .listing section:first-child { border-top: 0; padding-top: 0; }
  .listing h3 { display: flex; gap: var(--space-3); align-items: baseline; margin: 0; font-size: 15px; }
  .listing h3 span { margin-left: auto; color: var(--text-2); font-size: 12.5px; font-weight: 400; white-space: nowrap; }
  .listing .hl { margin: 2px 0 var(--space-2); font-size: 17px; line-height: 1.3; font-weight: 700; overflow-wrap: break-word; }
  .listing ul { margin: 0; padding-left: 20px; max-width: 800px; font-size: 14px; line-height: 1.55; }
  .listing li { margin: 4px 0; overflow-wrap: anywhere; }
  .listing .lab { font-size: 11.5px; }
  .older { margin: 0; padding-top: var(--space-3); border-top: 1px solid var(--hairline, var(--line-soft)); color: var(--text-2); font-size: 13px; }

  .empty { flex: 0 0 auto; display: flex; flex-direction: column; align-items: center; gap: var(--space-2); padding: var(--space-5, 22px); color: var(--text-2); font-size: 14px; text-align: center; }
  .empty.loading { flex-direction: row; justify-content: center; }
  .empty p { margin: 0; }
  .empty button { margin-top: var(--space-2); }
  .spin { display: inline-block; width: 14px; height: 14px; border: 2px solid var(--line); border-top-color: var(--text-2); border-radius: 50%; animation: wn-spin 900ms linear infinite; }
  @keyframes wn-spin { to { transform: rotate(360deg); } }
  @media (prefers-reduced-motion: reduce) { .spin { animation-duration: 3s; } }
  .progress { flex: 0 0 auto; height: 3px; margin: 0 var(--space-5, 22px); background: var(--hairline, var(--line-soft)); border-radius: 2px; overflow: hidden; }
  .concealed { visibility: hidden; }
  .progress i { display: block; height: 100%; background: var(--accent); transition: width var(--dur) var(--ease); }
  footer { flex: 0 0 auto; display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-5, 22px) var(--space-4); }
  .footer-links { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-1) var(--space-3); }
  .scroll-caption { color: var(--text); font-size: 13px; }
  .acts { display: flex; gap: var(--space-2); }
  .link { padding: 0; border: 0; background: none; color: var(--accent); font-size: 13px; font-weight: 500; text-decoration: underline; }
  .primary-button, .secondary-button { min-width: 84px; padding: 7px 16px; font-size: 14px; font-weight: 600; }
  .txt:focus-visible, .listing:focus-visible { outline-offset: -2px; }

  @media (max-width: 720px) {
    .stage { flex-direction: column; }
    .stage[data-kind="before-after"] { height: clamp(160px, 40vh, 290px); }
  }
  @media (max-height: 480px) {
    .stage, .stage[data-kind="before-after"] { height: 26vh; }
  }
</style>
