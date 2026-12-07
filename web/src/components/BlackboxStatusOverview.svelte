<script lang="ts">
  import type { AreaCard, Headline, StatusArea } from '../lib/blackboxAreas';
  import { BBA_TEXT as T } from '../lib/copy/blackboxAreasCopy';
  import Chip from './BlackboxStatusChip.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  let { cards, headline, confirmation = '', onOpen }: { cards: readonly AreaCard[]; headline: Headline; confirmation?: string; onOpen: (id: StatusArea) => void } = $props();
</script>

<div class="headline {headline.tone}" data-area-headline data-tour="recording-status">
  <span class="big-ico"><Icon kind={headline.tone} size={32} /></span>
  <div>
    <h3 id="hl" tabindex="-1">{headline.text}</h3>
    <p id="hsub" role="status" class:ok-line={!!confirmation}>{#if confirmation}<Icon kind="good" size={14} /><span>{confirmation}</span>{:else}{headline.sub}{/if}</p>
  </div>
</div>
<ul class="grid" aria-label={T.areas}>
  {#each cards as card (card.id)}
    <li data-card={card.id}>
      <button type="button" class="card" class:bad={card.tone === 'bad'} class:warn={card.tone === 'warn'} class:off={!!card.off}
        data-act="goto" data-to="detail" data-id={card.id} data-key={'card:' + card.id} onclick={() => onOpen(card.id)}>
        <span class="card-top"><span>{card.title}</span><span class="chev"><Icon kind="chev" /></span></span>
        <Chip tone={card.tone} word={card.word} card />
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
  .big-ico { flex: none; width: 32px; height: 32px; color: var(--text-2); }
  .good .big-ico { color: var(--tone-ok); } .warn .big-ico { color: var(--warn); } .bad .big-ico { color: var(--bad); }
  h3 { margin: 0; font-size: 20px; line-height: 1.25; letter-spacing: normal; color: var(--text); }
  .headline p { margin: 2px 0 0; min-height: 20px; color: var(--text-2); font-size: 13px; }
  .headline p.ok-line { color: var(--tone-ok); font-weight: 600; display: flex; align-items: center; gap: 6px; }
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-3); margin: 0; padding: 0; list-style: none; }
  .card { width: 100%; height: 136px; text-align: left; display: grid; grid-template-rows: auto auto 1fr; gap: 6px; align-content: start; padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); overflow: hidden; }
  .card:hover { border-color: var(--control-line); }
  .card:focus-visible { outline-color: var(--text); }
  .card.bad, .card.warn { border-color: var(--problem); box-shadow: inset 4px 0 0 var(--problem); background: color-mix(in srgb, var(--problem) 9%, var(--surface)); padding-left: calc(var(--space-3) + 4px); }
  .card.off { border-style: dashed; background: transparent; }
  .card.bad { --problem: var(--bad); } .card.warn { --problem: var(--warn); }
  .card-top { display: flex; align-items: center; gap: var(--space-2); color: var(--text); font-size: 14px; font-weight: 600; }
  .card-line { font-size: 12px; line-height: 1.4; color: var(--text-2); display: -webkit-box; -webkit-line-clamp: 4; line-clamp: 4; -webkit-box-orient: vertical; overflow: hidden; align-self: start; }
  .chev { margin-left: auto; display: inline-flex; color: var(--text-2); }
  .card:hover .chev { color: var(--text); }
  @media (max-width: 859px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 600px) {
    .grid { gap: var(--space-2); }
    .card { height: 160px; padding: var(--space-3) 10px; }
    .card.bad, .card.warn { padding-left: 14px; }
    .headline { min-height: 112px; }
    h3 { font-size: 18px; }
  }
</style>
