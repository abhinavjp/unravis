<script lang="ts">
  import type { HelpScripts, ThisPc } from '../lib/blackbox';
  import type { AreaCard } from '../lib/blackboxAreas';
  import type { TechCard } from '../lib/blackboxStatus';
  import { BBS_TEXT as T } from '../lib/copy/blackboxStatusCopy';
  import { BBY_TEXT as Y } from '../lib/copy/blackboxWhyCopy';
  import { BBW_TEXT as W } from '../lib/copy/blackboxWholeCopy';
  import CardHelp from './BlackboxCardHelp.svelte';
  import Chip from './BlackboxStatusChip.svelte';
  import { offersWhole, type WholeKind } from '../lib/blackboxWhole';
  import { fixHelpFor } from '../lib/blackboxFixHelp';
  import FixHelp from './BlackboxFixHelp.svelte';
  import RecordPick from './BlackboxRecordPick.svelte';
  import { statusPickArea } from '../lib/blackboxPicker';

  let { card, c, local, thisPc, connectCard, onRedis, onMongo, onChange, onWhole, onChecked, onSaved, helpScripts }: {
    card: AreaCard; c: TechCard; local: boolean; thisPc: ThisPc; connectCard?: string;
    onRedis: (opener: HTMLElement) => void; onMongo: (opener: HTMLElement) => void;
    onChange: (db: 'sql' | 'redis', opener: HTMLElement) => void;
    onWhole: (kind: WholeKind, opener: HTMLElement) => void;
    onChecked: () => void; onSaved: () => void; helpScripts?: HelpScripts;
  } = $props();

  const pick = $derived(statusPickArea(c, local && thisPc.installed, { redis: T.redisSet, mongo: T.mongoSet }));
</script>

<section class="detail-wrap" aria-labelledby="dt">
  <div class="d-title"><h3 id="dt" tabindex="-1">{card.title}</h3><Chip tone={card.tone} word={card.word} /></div>
  {#if c.sub}<p>{c.sub}</p>{/if}
  <p>{card.note}</p>
  {#if c.action && onRedis && c.id === 'redis'}
    <div class="bbs-action"><button type="button" class={c.tone === 'good' ? 'quiet-button' : 'secondary-button'} data-card-action="redis" data-tour={connectCard === 'redis' ? 'connect-access' : undefined} onclick={(e) => onRedis(e.currentTarget)}>{c.action.label}</button></div>
  {/if}
  {#if c.action && onMongo && c.id === 'mongo'}
    <div class="bbs-action"><button type="button" class={c.tone === 'good' ? 'quiet-button' : 'secondary-button'} data-card-action="mongo" data-tour={connectCard === 'mongo' ? 'connect-access' : undefined} onclick={(e) => onMongo(e.currentTarget)}>{c.action.label}</button></div>
  {/if}
  {#if c.change}
    <div class="bbs-action"><button type="button" class="quiet-button" data-card-change={c.change} aria-label={Y.change + ' ' + c.title} onclick={(e) => (c.change === 'mongo' ? onMongo?.(e.currentTarget) : onChange?.(c.change === 'sql' ? 'sql' : 'redis', e.currentTarget))}>{Y.change}</button></div>
  {/if}
  {#if onWhole && local && thisPc.installed && offersWhole(c)}
    <div class="bbs-action"><button type="button" class="secondary-button" data-card-whole={c.id} aria-label={W.buttonAria(c.title)} onclick={(e) => onWhole(c.id, e.currentTarget)}>{W.button}</button></div>
  {/if}
  {#if local && thisPc.installed}{@const guide = fixHelpFor(c, thisPc)}{#if guide}<FixHelp help={guide} {onChecked} />{/if}{/if}
  {#if pick}<RecordPick area={pick} {onSaved} />{/if}
  {#if c.help}<CardHelp db={c.help} scripts={helpScripts} />{/if}
</section>

<style>
  .detail-wrap { max-width: 640px; width: 100%; justify-self: center; display: grid; gap: var(--space-3); }
  .d-title { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); }
  h3 { margin: 0; font-size: 20px; letter-spacing: normal; }
  p { margin: 0; }
  .bbs-action { display: flex; }
</style>
