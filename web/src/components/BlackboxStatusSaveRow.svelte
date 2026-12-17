<script lang="ts">
  import type { ConnectionDraft } from '../lib/blackboxStatusConnection';
  import type { WholeKind } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';

  // BBC-03: "Save this connection", one row above the foot buttons of the SQL form and of the whole Redis and MongoDB forms (prototype saveRow).
  // Ticked when the form opens. While a saved connection is picked it is shown ticked and locked: it is already in the list.
  // For SQL with its own login, "Also keep the password" is a sub-option that shows only while the tick is on.
  let { kind, draft, locked = false, onEdit }: {
    kind: WholeKind; draft: ConnectionDraft; locked?: boolean;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
  } = $props();
  const id = $derived(kind === 'sql' ? 'f-save-sql' : kind === 'mongo' ? 'f-save-mongo' : 'f-save-redis');
  const picked = $derived(!!draft.pick);
  const hint = $derived(picked ? T.keepDone : draft.keep ? T.keepOn : T.keepHint);
  const ownLogin = $derived(kind === 'sql' && draft.auth === 'sql');
</script>

<div class="fld save-row" data-save-row={kind}>
  <label class="showpw" for={id}><input {id} type="checkbox" checked={picked || draft.keep} disabled={picked || locked} aria-describedby="h-{id}" onchange={(e) => onEdit('keep', e.currentTarget.checked)} /> {T.keepLabel}</label>
  <span class="hint" id="h-{id}">{hint}</span>
  {#if ownLogin}
    <label class="showpw sub-opt" id="rem-row" for="f-rem" hidden={!(draft.keep || picked)}>
      <input id="f-rem" type="checkbox" checked={draft.remember} disabled={locked} aria-describedby="h-f-rem" onchange={(e) => onEdit('remember', e.currentTarget.checked)} /> {T.remember}
      <span class="hint" id="h-f-rem">{T.rememberHint}</span>
    </label>
  {/if}
</div>

<style>
  .save-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); justify-content: flex-start; text-align: left; }
  .save-row .showpw { min-height: 0; }
  .save-row .showpw.sub-opt { margin-left: var(--space-5); }
  .save-row > .hint { flex: 1 1 12em; min-width: 0; }
</style>
