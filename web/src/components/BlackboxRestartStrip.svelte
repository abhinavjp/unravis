<script lang="ts">
  import { restartHead, type RestartView } from '../lib/blackboxRestart';
  import { RESTART } from '../lib/copy/blackboxRestartCopy';
  import Icon from './BlackboxStatusIcon.svelte';

  // The restart state at the top of a detail screen. It stays in view while the body scrolls (prototype: .rst-strip).
  let { view, again = false, onCheckAgain }: { view: RestartView; again?: boolean; onCheckAgain: () => void } = $props();
  const head = $derived(restartHead(view, again));
</script>

<div class="result {head.tone === 'bad' ? 'bad' : 'idle'} rst-strip" id="rst-strip" data-restart-strip={view.kind} role="status">
  <span class="r-ico"><Icon kind={head.tone === 'bad' ? 'bad' : 'busy'} /></span>
  <span><strong>{head.text}.</strong> {head.sub}{#if head.counter}{' '}<span class="rst-count">{head.counter}</span>{/if}</span>
  {#if view.kind === 'late'}<button type="button" class="btn" data-act="rst-check" data-key="rst-check" onclick={onCheckAgain}>{RESTART.checkAgain}</button>{/if}
</div>

<style>
  .rst-strip { position: sticky; top: calc(var(--space-5) * -1); z-index: 2; display: flex; align-items: center; gap: var(--space-3); background: var(--surface); }
  .rst-strip .btn { margin-left: auto; flex: none; }
  .rst-strip :global(.r-ico) { flex: none; display: inline-flex; }
  .rst-count { margin-left: 6px; color: var(--text-2); font-variant-numeric: tabular-nums; }
</style>
