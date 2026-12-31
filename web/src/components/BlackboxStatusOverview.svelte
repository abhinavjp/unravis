<script lang="ts">
  import type { AreaCard, Headline, StatusArea } from '../lib/blackboxAreas';
  import { BBA_TEXT as T } from '../lib/copy/blackboxAreasCopy';
  import { BBY_TEXT as Y } from '../lib/copy/blackboxWhyCopy';
  import Chip from './BlackboxStatusChip.svelte';
  import Icon from './BlackboxStatusIcon.svelte';
  import { RESTART } from '../lib/copy/blackboxRestartCopy';
  import { DOC } from '../lib/copy/blackboxDoctorCopy';

  import { COVERAGE_TEXT } from '../lib/copy/coverageScreenCopy';
  import { SD_TEXT } from '../lib/copy/serverDetailsCopy';
  let { cards, headline, confirmation = '', onOpen, onCharts, onCoverage, onDetails, chartsLabel, chartsReady, chartsCaption, restarting = false, late = false, onCheckAgain, onDoctor }: {
    cards: readonly AreaCard[]; headline: Headline; confirmation?: string; onOpen: (id: StatusArea) => void; onCharts: () => void; onCoverage?: () => void; onDetails?: () => void; chartsLabel: string; chartsReady: boolean; chartsCaption: string;
    /** The recorder is restarting (neutral headline) or, with `late`, did not answer after the grace (red headline with Check again). */
    restarting?: boolean; late?: boolean; onCheckAgain?: () => void;
    /** This PC with something that needs you: the headline offers Find out why (the Check this PC screen). */
    onDoctor?: () => void;
  } = $props();
</script>

<div class="headline {headline.tone}" data-area-headline data-restart={restarting ? (late ? 'late' : 'on') : undefined} data-tour="recording-status">
  <span class="big-ico"><Icon kind={restarting && !late ? 'busy' : headline.tone} size={32} /></span>
  <div class="hl-txt">
    <h3 id="hl" tabindex="-1">{headline.text}</h3>
    <p id="hsub" role="status" class:ok-line={!!confirmation}>{#if confirmation}<Icon kind="good" size={14} /><span>{confirmation}</span>{:else}{headline.sub}{/if}</p>
  </div>
  <div class="hl-act">
    {#if late}<button type="button" class="btn primary" data-act="rst-check" data-key="rst-check" onclick={onCheckAgain}>{RESTART.checkAgain}</button>{' '}{/if}
    {#if onDoctor}<button type="button" class="btn strong" data-act="doctor" data-from="status" data-key="doctor-why" onclick={onDoctor}>{DOC.findWhy}</button>{/if}
    <button type="button" class="btn" data-act="open-charts" data-where="banner" aria-label={chartsLabel} disabled={!chartsReady} title={chartsReady ? undefined : chartsCaption} aria-describedby={chartsReady ? undefined : 'cc-banner'} onclick={onCharts}><Icon kind="chart" />{T.charts}</button>
    {#if onDetails}<button type="button" class="btn" data-act="open-details" title={SD_TEXT.openHint} onclick={onDetails}>{SD_TEXT.open}</button>{/if}
    {#if onCoverage}<button type="button" class="btn" data-act="open-coverage" title={COVERAGE_TEXT.openHint} onclick={onCoverage}>{COVERAGE_TEXT.open}</button>{/if}
    <span class="cc-note" id="cc-banner">{chartsReady ? '' : chartsCaption}</span>
  </div>
</div>
{#if restarting}<p class="rst-note">{RESTART.note}</p>{/if}
<ul class="grid" aria-label={T.areas}>
  {#each cards as card (card.id)}
    <li data-card={card.id}>
      <button type="button" class="card" class:bad={card.tone === 'bad'} class:warn={card.tone === 'warn'} class:off={!!card.off || card.word === Y.notKnown} class:stale={card.stale}
        data-act="goto" data-to="detail" data-id={card.id} data-key={'card:' + card.id} onclick={() => onOpen(card.id)}>
        <span class="card-top"><span>{card.title}</span>{#if card.mark}<span class="mark">{card.mark}</span>{/if}<span class="chev"><Icon kind="chev" /></span></span>
        {#if card.unknown}<Chip tone="idle" word={card.word} card />
        {:else if card.stale}<Chip tone="idle" word={RESTART.lastKnown(card.word)} card />
        {:else}<Chip tone={card.tone} word={card.word} card />{/if}
        <span class="card-line">{card.note}</span>
      </button>
    </li>
  {/each}
</ul>

<style>
  .headline { display: flex; align-items: center; gap: var(--space-4); min-height: 84px; padding: var(--space-4) var(--space-5); border: 1px solid var(--line); border-left-width: 6px; border-left-color: var(--pending); border-radius: var(--radius-sm); background: var(--surface-2); }
  .headline.good { border-left-color: var(--tone-ok); }
  .headline.warn { border-left-color: var(--warn); }
  .headline.bad { border-left-color: var(--bad); }
  .hl-txt { flex: 1 1 0; min-width: 0; }
  .hl-act { position: relative; flex: none; margin-left: auto; display: flex; gap: var(--space-2); align-items: center; }
  .btn.strong { font-weight: 600; border-color: var(--text-2); }
  .btn { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; gap: 6px; font-size: 14px; line-height: 1.5; color: var(--text); }
  .btn:hover:not(:disabled) { border-color: var(--accent); }
  .btn:disabled { opacity: .45; border-style: dashed; cursor: not-allowed; }
  .cc-note { position: absolute; top: calc(100% + 2px); right: 0; width: max-content; max-width: 400px; text-align: right; font-size: 12px; line-height: 16px; color: var(--text); }
  .big-ico { flex: none; width: 32px; height: 32px; color: var(--text-2); }
  .good .big-ico { color: var(--tone-ok); } .warn .big-ico { color: var(--warn); } .bad .big-ico { color: var(--bad); }
  h3 { margin: 0; font-size: 20px; line-height: 1.25; letter-spacing: normal; color: var(--text); }
  .headline p { margin: 2px 0 0; min-height: 20px; color: var(--text-2); font-size: 13px; }
  .headline p.ok-line { color: var(--tone-ok); font-weight: 600; display: flex; align-items: center; gap: 6px; }
  .headline p.ok-line :global(svg) { width: 14px; height: 14px; flex: none; }
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-3); margin: 0; padding: 0; list-style: none; }
  .card { width: 100%; height: auto; min-height: 136px; text-align: left; display: grid; grid-template-rows: auto auto 1fr; gap: 6px; align-content: start; padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); overflow: visible; overflow-wrap: anywhere; }
  .card:hover { border-color: var(--control-line); }
  .card:focus-visible { outline-color: var(--text); }
  .card.bad, .card.warn { border-color: var(--problem); box-shadow: inset 4px 0 0 var(--problem); background: color-mix(in srgb, var(--problem) 9%, var(--surface)); padding-left: calc(var(--space-3) + 4px); }
  .card.stale { filter: saturate(.5); }
  .rst-note { margin: calc(var(--space-2) * -1) 0 0; font-size: 12px; color: var(--text-2); }
  .hl-act { display: flex; align-items: center; gap: var(--space-2); }
  .card.off { border-style: dashed; background: transparent; }
  .card.bad { --problem: var(--bad); } .card.warn { --problem: var(--warn); }
  .card-top { display: flex; align-items: center; gap: var(--space-2); color: var(--text); font-size: 14px; font-weight: 600; }
  .card-line { font-size: 12px; line-height: 1.4; color: var(--text-2); align-self: start; overflow-wrap: anywhere; }
  .mark { flex: none; padding: 0 8px; border: 1px solid var(--line); border-radius: 999px; font-size: 11px; font-weight: 400; line-height: 1.6; color: var(--text-2); white-space: nowrap; }
  .chev { margin-left: auto; display: inline-flex; color: var(--text-2); }
  .card:hover .chev { color: var(--text); }
  /* The wizard-wide chip rule (min-height:0, Detail) lets the fixed-height phone card squeeze the chip row; the prototype chip has no min-height (:111,182). */
  :global(dialog.bb-status-pop.pop .card .chip) { min-height: auto; }
  @media (max-width: 859px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) {
    .grid { gap: var(--space-2); }
    .card { min-height: 160px; height: 100%; padding: var(--space-3) 10px; }
    .card.bad, .card.warn { padding-left: 14px; }
    .headline { display: grid; grid-template-columns: auto minmax(0, 1fr); min-height: 112px; }
    .hl-act { grid-column: 1 / -1; margin-left: 0; flex-wrap: wrap; }
    .hl-act .btn { width: 100%; justify-content: center; min-height: 44px; }
    .cc-note { position: static; display: block; width: auto; max-width: none; min-height: 16px; margin-top: 4px; text-align: left; }
    :global(.pop-body:has(> .headline, > .bbt-panel > .headline)) { grid-auto-rows: max-content; }
    h3 { font-size: 18px; }
  }
</style>
