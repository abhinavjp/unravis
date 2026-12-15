<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Button, Result } from '../lib/blackboxDetail';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import Icon from './BlackboxStatusIcon.svelte';
  let { result, control, counter = '' }: { result: Result; control: Snippet<[Button]>; counter?: string } = $props();
</script>

<div class="result {result.tone}">
  <span class="r-ico"><Icon kind={result.tone} /></span>
  <span>
    {#if result.lead}<strong>{result.lead}</strong>{' '}{/if}{result.text}{#if result.next}<span class="next-step">{result.next}</span>{/if}
    {#if result.at}{' '}<span class="at">{DETAIL.checked(result.at)}</span>{/if}
    {#if counter}{' '}<span class="at" data-testid="bb-approve-counter" aria-hidden="true">{counter}</span>{/if}
    {#if result.actions}<span class="r-acts">{#each result.actions as b (b.key)}{@render control(b)}{/each}</span>{/if}
  </span>
</div>
{#if result.audit}
  <div class="result warn audit-line" data-testid="bb-audit-line">
    <span class="r-ico"><Icon kind="warn" /></span>
    <span>{result.audit}</span>
  </div>
{/if}
