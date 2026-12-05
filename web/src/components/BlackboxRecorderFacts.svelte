<script lang="ts">
  import { shownTime, wholePercent, type BlackboxItem } from '../lib/blackbox';
  import { timeZone } from '../lib/timeZone.svelte';
  import { BB_TEXT as T, ageWords, intervalWords } from '../lib/copy/blackboxCopy';

  let { item, checkedAt }: { item: BlackboxItem; checkedAt: string } = $props();
  const facts = $derived(item.facts);
  const kind = $derived(item.kind === 'url' ? T.kindUrl : item.kind === 'share' ? T.kindShare : T.kindFolder);
  const foot = $derived([checkedAt ? T.checkedFootnote(checkedAt) : '', item.thisPc ? '' : T.statusReadOnly].filter(Boolean).join(' '));
  const age = $derived(ageWords(facts?.lastSample));
  const time = $derived(shownTime(facts?.lastSample, timeZone.zone));
  const key = $derived(item.kind !== 'url' ? T.readKeyNone : `${item.hasKey ? T.readKeySaved : T.readKeyMissing} ${item.thisPc ? T.readKeyNoteThisPc : T.readKeyNote}`);
</script>

<p class="bb-ready"><span class="bb-fact-state">{item.state.label}</span> <strong>{item.state.readiness}</strong> {item.state.detail}</p>
{#if foot}<p class="bb-note">{foot}</p>{/if}
<dl>
  <div><dt>{T.rowReachedBy}</dt><dd>{kind}: {item.location}</dd></div>
  {#if facts}
    <div><dt>{T.lastSample}</dt><dd>{age ? `${age} (${time})` : time}</dd></div>
    <div><dt>{T.samplesEvery}</dt><dd>{intervalWords(facts.intervalSeconds, facts.effectiveIntervalSeconds)}</dd></div>
    <div><dt>{T.recorded}</dt><dd>{T.filesAndSamples(facts.files, facts.samples)}</dd></div>
    <div><dt>{T.gaps}</dt><dd>{T.gapsText(facts.gaps, facts.unread ?? 0, facts.longestGapSeconds ?? 0)}</dd></div>
    {#if facts.freePercent != null}<div><dt>{T.diskFree}</dt><dd>{wholePercent(facts.freePercent)}</dd></div>{/if}
    {#if facts.update}<div><dt>{T.updates}</dt><dd>{T.updateLine(facts.update)}</dd></div>{/if}
    <div><dt>{T.host}</dt><dd>{facts.host}{#if facts.version}, {T.version} {facts.version}{/if}</dd></div>
  {:else}
    <div><dt>{T.lastSample}</dt><dd>{T.noRecordingYet}</dd></div>
  {/if}
</dl>
{#if facts && facts.gaps > 0}<p class="bb-note" data-gaps-help>{T.gapsHelp}</p>{/if}
{#if (facts?.unread ?? 0) > 0}<p class="bb-note" data-unread-help>{T.unreadHelp}</p>{/if}
{#if facts?.effectiveIntervalSeconds && facts.effectiveIntervalSeconds !== facts.intervalSeconds}<p class="bb-note">{T.intervalHelp}</p>{/if}
<p class="bb-note">{key}</p>

<style>
  p { margin: 0; }
  dl { display: grid; gap: 4px; margin: 0; font-size: 13px; }
  dl div { display: flex; gap: 10px; min-width: 0; }
  dt { flex: 0 0 100px; color: var(--text-2); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
</style>
