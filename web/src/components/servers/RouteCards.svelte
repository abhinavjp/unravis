<script lang="ts">
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import type { ServerOs } from '../../lib/servers';

  let { os = $bindable() }: { os: ServerOs } = $props();
</script>

<div class="routes" role="group" aria-label={T.fieldType}>
  <button type="button" aria-pressed={os === 'linux'} onclick={() => os = 'linux'}>
    <strong>{T.routeLinux}</strong><span>{T.routeLinuxHelp}</span>
  </button>
  <button type="button" aria-pressed={os === 'windows'} onclick={() => os = 'windows'}>
    <strong>{T.routeWindows}</strong><span>{T.routeWindowsHelp}</span>
  </button>
  <button type="button" disabled><strong>{T.routeDirect}</strong></button>
</div>

<style>
  .routes { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-3); }
  button { display: grid; align-content: start; gap: var(--space-1); text-align: start; padding: var(--space-3) var(--space-4); color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  button:hover:not(:disabled) { border-color: var(--control-line); }
  [aria-pressed='true'] { border-color: var(--accent); box-shadow: inset 3px 0 var(--accent); background: var(--surface-2); }
  button:disabled { color: var(--text-2); opacity: .55; }
  strong { font-size: var(--fs-4); }
  span { color: var(--text-2); font-size: var(--fs-2); }
  @media (max-width: 760px) { .routes { grid-template-columns: minmax(0, 1fr); } }
</style>
