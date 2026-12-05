<script lang="ts">
  import type { WholeKind } from '../lib/blackboxWhole';
  import { BBW_TEXT as T } from '../lib/copy/blackboxWholeCopy';
  import RecordPick from './BlackboxRecordPick.svelte';

  // THE SEAM for "what is recorded" (BBCK-10). After a save the next step shows this block, right in the pop-up, with Change and Done.
  // It is the same What to record picker the Open status panels draw (BBCK-1, BBCK-2, BBCK-6): the pop-up keeps the heading and the pill.
  // `dirty` and `save` let the pop-up's Done keep ticks that were changed and not yet saved.
  let { kind, first, dirty = $bindable(false) }: { kind: WholeKind; first: boolean; dirty?: boolean } = $props();
  let pick = $state<ReturnType<typeof RecordPick> | null>(null);

  export function save(): Promise<boolean> { return pick?.save() ?? Promise.resolve(true); }
</script>

<section class="seam" data-collect-seam={kind} aria-labelledby="seam-title-{kind}">
  <h3 id="seam-title-{kind}">{T.selectionTitle} <span class="pill">{first ? T.selectionFirst : T.selectionSaved}</span></h3>
  <RecordPick bind:this={pick} area={kind} bare bind:dirty />
</section>

<style>
  .seam { display: grid; gap: var(--space-2); padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); min-width: 0; }
  h3 { margin: 0; font-size: 14px; font-weight: 600; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .pill { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); }
</style>
