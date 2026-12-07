<script lang="ts">
  import type { AreaCard } from '../lib/blackboxAreas';
  import type { Checked, Mode } from '../lib/blackboxDetail';
  import { DETAIL as T } from '../lib/copy/blackboxDetailCopy';
  import Chip from './BlackboxStatusChip.svelte';

  let { card, host, mode, checked }: { card: AreaCard; host: string; mode: Mode; checked?: Checked } = $props();
  let help = $state(false);
  const words = $derived(card.id === 'recorder' ? T.help.recorder(host) : T.help[card.id] + (mode === 'setup' && (card.id === 'redis' || card.id === 'mongo') ? ' ' + T.unused : ''));
</script>

<div class="d-title">
  <h3 id="dt" tabindex="-1">{card.title}</h3>
  <Chip tone={card.tone} word={card.word} />
  <button type="button" class="q" data-act="help" data-id={card.id} aria-expanded={help} aria-controls="help-{card.id}" aria-label={T.helpLabel(card.title)} onclick={() => { help = !help; }}>?</button>
</div>
<div class="helpbox" id="help-{card.id}" hidden={!help}>{words}</div>
{#if checked}<p class="checked" role="status">{T.checkedLine(checked.at, checked.text)}</p>{/if}
