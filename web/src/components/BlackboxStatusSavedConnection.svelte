<script lang="ts">
  import { onMount } from 'svelte';
  import { chooseConnection, savedConnections, type ConnectionDraft } from '../lib/blackboxStatusConnection';
  import type { WholeKind } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';

  let { kind, id, title, draft, initial = '', disabled = false, onPick }: {
    kind: WholeKind; id: string; title: string; draft: ConnectionDraft; initial?: string; disabled?: boolean; onPick: (value: ConnectionDraft) => void;
  } = $props();
  let rows = $state<Awaited<ReturnType<typeof savedConnections>>>([]);
  let loaded = $state(false);

  onMount(() => {
    let mounted = true;
    void savedConnections(kind).then((answer) => {
      if (!mounted) return;
      rows = answer;
      const initialRow = rows.find((r) => r.id === initial && !r.disabled);
      if (initialRow && !draft.pick) onPick(chooseConnection(kind, draft, initialRow));
    }).catch(() => {}).finally(() => { if (mounted) loaded = true; });
    return () => { mounted = false; };
  });

  const note = $derived(draft.fresh ? T.fresh : draft.replaced ? T.replaced(draft.replaced) : loaded && !rows.length ? T.emptySaved(title) : '');
</script>

<div class="fld">
  <label for={id}>{T.savedLabel}</label>
  <select {id} value={draft.pick} {disabled} aria-describedby="h-{id}" onchange={(e) => onPick(chooseConnection(kind, draft, rows.find((r) => r.id === e.currentTarget.value && !r.disabled)))}>
    <option value="">{T.newConnection}</option>
    {#each rows as row (row.id)}<option value={row.id} disabled={row.disabled}>{row.name}{row.disabled ? T.remote : ''}{row.values.savedPassword ? T.hasPassword : ''}</option>{/each}
  </select>
  <span class="hint" id="h-{id}" role="status">{note}</span>
</div>
