<script lang="ts">
  import type { Settings } from '../lib/blackbox';
  import { selectionLine, type WholeKind } from '../lib/blackboxWhole';
  import { BBW_TEXT as T } from '../lib/copy/blackboxWholeCopy';

  // THE SEAM for "what is recorded" (BBCK-10). After a save the next step shows this block, right in the pop-up, with Change and Done.
  // Today it only states what the recorder already runs (the set and the port from its own settings). Packet C2 replaces this one
  // component's body with the picker; the props and the place it sits in stay the same.
  let { kind, settings, first }: { kind: WholeKind; settings: Settings | undefined; first: boolean } = $props();
</script>

<section class="seam" data-collect-seam={kind} aria-labelledby="seam-title-{kind}">
  <h3 id="seam-title-{kind}">{T.selectionTitle} <span class="pill">{first ? T.selectionFirst : T.selectionSaved}</span></h3>
  <p>{selectionLine(kind, settings)}</p>
</section>

<style>
  .seam { display: grid; gap: var(--space-2); padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  h3 { margin: 0; font-size: 14px; font-weight: 600; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  p { margin: 0; font-size: 13px; overflow-wrap: anywhere; }
  .pill { padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); }
</style>
