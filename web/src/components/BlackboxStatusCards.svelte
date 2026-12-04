<script lang="ts">
  import { shownTime, type BlackboxItem, type HelpScripts, type ThisPc } from '../lib/blackbox';
  import { stripParts } from '../lib/blackboxStatus';
  import { areaCards, headlineOf } from '../lib/blackboxAreas';
  import { BBS_TEXT as T } from '../lib/copy/blackboxStatusCopy';
  import { BBY_TEXT as Y } from '../lib/copy/blackboxWhyCopy';
  import CardHelp from './BlackboxCardHelp.svelte';
  import { timeZone } from '../lib/timeZone.svelte';
  import { TOUR_TEXT as TT } from '../lib/copy/blackboxTourCopy';
  import { startFullTour } from '../lib/blackboxTourRun.svelte';
  import { connectStepFromCards, firstAccessCard } from '../lib/blackboxTour';
  import { adminNote, offersWhole, type WholeKind } from '../lib/blackboxWhole';
  import { BBW_TEXT as W } from '../lib/copy/blackboxWholeCopy';
  import { fixHelpFor } from '../lib/blackboxFixHelp';
  import FixHelp from './BlackboxFixHelp.svelte';
  import RecordPick from './BlackboxRecordPick.svelte';
  import { statusPickArea } from '../lib/blackboxPicker';

  // The summary line and the cards of the Blackbox status screen: how much is recorded and, for each part it looks at, what Unravis could read.
  // Every figure comes from the recorder's own files and status page or from its settings. A part with nothing read has no card.
  let { item, thisPc, onRedis, onMongo, onChange, onWhole, onChecked, onSaved, helpScripts }: { item: BlackboxItem; thisPc: ThisPc; onRedis?: (opener: HTMLElement) => void; onMongo?: (opener: HTMLElement) => void; onChange?: (db: 'sql' | 'redis', opener: HTMLElement) => void; onWhole?: (kind: WholeKind, opener: HTMLElement) => void; onChecked?: () => void; onSaved?: () => void; helpScripts?: HelpScripts } = $props();

  const when = (iso: string) => shownTime(iso, timeZone.zone);
  const parts = $derived(stripParts(item, item.facts?.firstSample ? when(item.facts.firstSample) : ''));
  const cards = $derived(areaCards(item, thisPc, when, timeZone.named()));
  const headline = $derived(headlineOf(cards, item));
  // The first part that needs access carries the tour's target; the tutorial button then runs only that step.
  const connectCard = $derived(firstAccessCard(cards)?.id ?? null);
  const connectStep = $derived(connectStepFromCards(cards));
  // A Blackbox on another server cannot be changed from here: its cards are view-only and offer a note for whoever runs that server.
  const viewOnly = (c: { id: string; tone: string }) => !item.thisPc && (c.id === 'sql' || c.id === 'redis' || c.id === 'mongo') && c.tone !== 'good';
  const pickOf = (c: { id: string; tone: string; word: string }) => statusPickArea(c, item.thisPc && thisPc.installed, { redis: T.redisSet, mongo: T.mongoSet });
  let noteSaid = $state('');
  async function copyNote(c: { title: string; note: string }): Promise<void> {
    try { await navigator.clipboard.writeText(adminNote(item.name, [{ title: c.title, note: c.note }])); noteSaid = W.copiedNote; } catch { noteSaid = W.copyNoteFailed; }
  }
</script>

<div class="bbs-tutorial"><button type="button" class="secondary-button" title={TT.startHint} onclick={(e) => startFullTour(e.currentTarget, connectStep !== null)}>{TT.start}</button></div>
{#if parts.length}
  <p class="bbs-strip" data-tour="recording-status" role="group" aria-label={T.stripLabel}>{#each parts as p, i (i)}{#if i > 0}<span class="bbs-dot" aria-hidden="true">·</span>{/if}<span>{p}</span>{/each}</p>
{/if}
{#if cards.length}
  <section class="bbs-cards" data-tour="recording-status" aria-labelledby="bbs-cards-title">
    <h3 id="bbs-cards-title">{T.cardsTitle}</h3>
    <p class="bbs-headline {headline.tone}" data-area-headline role="status"><strong>{headline.text}</strong>{#if headline.sub}<span> {headline.sub}</span>{/if}</p>
    <p class="bbs-intro">{T.cardsIntro}</p>
    <ul>
      {#each cards as c (c.id)}
        <li data-card={c.id}>
          <div class="bbs-head"><strong>{c.title}</strong><span class="bbs-word {c.tone}">{c.word}</span></div>
          {#if c.sub}<p class="bbs-sub">{c.sub}</p>{/if}
          <p>{c.note}</p>
          {#if c.action && onRedis && c.id === 'redis'}
            <div class="bbs-action"><button type="button" class={c.tone === 'good' ? 'quiet-button' : 'secondary-button'} data-card-action="redis" data-tour={connectCard === 'redis' ? 'connect-access' : undefined} onclick={(e) => onRedis(e.currentTarget)}>{c.action.label}</button></div>
          {/if}
          {#if c.action && onMongo && c.id === 'mongo'}
            <div class="bbs-action"><button type="button" class={c.tone === 'good' ? 'quiet-button' : 'secondary-button'} data-card-action="mongo" data-tour={connectCard === 'mongo' ? 'connect-access' : undefined} onclick={(e) => onMongo(e.currentTarget)}>{c.action.label}</button></div>
          {/if}
          {#if c.change}
            <div class="bbs-action"><button type="button" class="quiet-button" data-card-change={c.change} aria-label={Y.change + ' ' + c.title} onclick={(e) => (c.change === 'mongo' ? onMongo?.(e.currentTarget) : onChange?.(c.change === 'sql' ? 'sql' : 'redis', e.currentTarget))}>{Y.change}</button></div>
          {/if}
          {#if onWhole && item.thisPc && thisPc.installed && offersWhole(c)}
            <div class="bbs-action"><button type="button" class="secondary-button" data-card-whole={c.id} aria-label={W.buttonAria(c.title)} onclick={(e) => onWhole(c.id, e.currentTarget)}>{W.button}</button></div>
          {/if}
          {#if item.thisPc && thisPc.installed}{@const guide = fixHelpFor(c, thisPc)}{#if guide}<FixHelp help={guide} {onChecked} />{/if}{/if}
          {#if viewOnly(c)}
            <p class="bbs-sub" data-view-only>{W.viewOnly}</p>
            <div class="bbs-action"><button type="button" class="secondary-button" data-card-note={c.id} onclick={() => void copyNote(c)}>{W.copyNote}</button></div>
          {/if}
          {#if pickOf(c)}<RecordPick area={pickOf(c)!} {onSaved} />{/if}
          {#if c.help}<CardHelp db={c.help} scripts={helpScripts} />{/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}
{#if noteSaid}<p class="bbs-sub" role="status">{noteSaid}</p>{/if}

<style>
  .bbs-strip { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 8px; margin: 0; font-size: 13px; color: var(--text-2); }
  .bbs-tutorial { display: flex; }
  @media (max-width: 600px) { .bbs-tutorial button { min-height: 44px; } }
  .bbs-dot { color: var(--text-2); }
  .bbs-cards { display: grid; gap: var(--space-2); }
  .bbs-cards h3 { margin: 0; font-size: var(--fs-5); font-weight: 600; }
  .bbs-headline { margin: 0; font-size: 14px; }
  .bbs-headline.bad strong { color: var(--bad); }
  .bbs-headline.warn strong { color: var(--warn); }
  .bbs-headline.good strong { color: var(--tone-ok); }
  .bbs-intro { margin: 0; font-size: 12px; color: var(--text-2); }
  ul { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: var(--space-3); margin: 0; padding: 0; list-style: none; }
  li { display: grid; align-content: start; gap: 4px; padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); min-width: 0; }
  li p { margin: 0; font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
  .bbs-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: 13px; }
  .bbs-action { display: flex; margin-top: 4px; }
  @media (max-width: 600px) { .bbs-action button { min-height: 44px; } }
  .bbs-sub { color: var(--text-2); }
  .bbs-word { padding: 2px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; line-height: 1.5; white-space: nowrap; color: var(--text-2); background: var(--surface-2); }
  .bbs-word.good { color: var(--tone-ok); background: color-mix(in srgb, var(--tone-ok) 10%, var(--surface)); }
  .bbs-word.warn { color: var(--warn); background: color-mix(in srgb, var(--warn) 10%, var(--surface)); }
  .bbs-word.bad { color: var(--bad); background: color-mix(in srgb, var(--bad) 10%, var(--surface)); }
</style>
