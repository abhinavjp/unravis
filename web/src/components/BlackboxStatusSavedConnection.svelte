<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { chooseConnection, savedConnections, type ConnectionDraft } from '../lib/blackboxStatusConnection';
  import type { WholeKind } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';

  let { kind, id, title, draft, initial = '', disabled = false, ownNames = [], refresh = 0, onPick }: {
    kind: WholeKind; id: string; title: string; draft: ConnectionDraft; initial?: string; disabled?: boolean;
    /** The names this PC answers to: a saved Redis connection on one of them is this PC and is not marked "(not this PC)" (BBC-12). */
    ownNames?: readonly string[];
    /** Counts up when a connection was added to a saved list: the list is read again. */
    refresh?: number;
    onPick: (value: ConnectionDraft) => void;
  } = $props();
  let rows = $state<Awaited<ReturnType<typeof savedConnections>>>([]);
  let loaded = $state(false);
  let mounted = false;
  let shown = untrack(() => refresh);

  function read(first: boolean) {
    void savedConnections(kind, ownNames).then((answer) => {
      if (!mounted) return;
      rows = answer;
      if (!first) return;
      const initialRow = rows.find((r) => r.id === initial);
      if (initialRow && !draft.pick) onPick(chooseConnection(kind, draft, initialRow, ownNames));
    }).catch(() => {}).finally(() => { if (mounted) loaded = true; });
  }
  onMount(() => {
    mounted = true;
    read(true);
    return () => { mounted = false; };
  });
  // BBC-03: a connection was just added, so the picker shows it without the form being opened again.
  $effect(() => {
    const now = refresh;
    if (!mounted || now === shown) return;
    shown = now;
    read(false);
  });

  const note = $derived(draft.fresh ? T.fresh : draft.replaced ? T.replaced(draft.replaced) : loaded && !rows.length ? T.emptySaved(title) : '');
</script>

<div class="fld">
  <label for={id}>{T.savedLabel}</label>
  <!-- HOTFIX-TRUST: a saved SQL connection that cannot be used as it is (it holds the tick for another computer) is not kept as a pick, so the list goes back to "Type a new connection". -->
  <select {id} value={draft.pick} {disabled} aria-describedby="h-{id}" onchange={(e) => { const next = chooseConnection(kind, draft, rows.find((r) => r.id === e.currentTarget.value), ownNames); onPick(next); e.currentTarget.value = next.pick; }}>
    <option value="">{T.newConnection}</option>
    {#each rows as row (row.id)}<option value={row.id}>{row.name}{row.remote ? T.remote : ''}{row.values.savedPassword ? T.hasPassword : ''}</option>{/each}
  </select>
  <span class="hint" id="h-{id}" role="status">{note}</span>
</div>
