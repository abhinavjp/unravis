<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ConnectionDraft } from '../lib/blackboxStatusConnection';
  import type { WholeProblem } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import Field from './BlackboxStatusField.svelte';
  import Saved from './BlackboxStatusSavedConnection.svelte';

  let { draft, problem, running, results, onEdit, onPick, onProblem }: {
    draft: ConnectionDraft; problem?: WholeProblem; running: boolean; results: Snippet;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
    onPick: (value: ConnectionDraft) => void; onProblem: (p: WholeProblem) => void;
  } = $props();

  function paste(e: ClipboardEvent) {
    if (!/[\r\n]/.test(e.clipboardData?.getData('text') || '')) return;
    e.preventDefault();
    onProblem({ field: 'f-srv', message: T.sqlScript });
  }
</script>

<div class="fields" data-whole-form="sql">
  <Saved kind="sql" id="f-pick" title="SQL Server" {draft} {onPick} />
  <Field id="f-srv" label={T.server} value={draft.server} hint={T.serverHint} error={problem?.all?.['f-srv'] ?? (problem?.field === 'f-srv' ? problem.message : '')} onpaste={paste} onchange={(v) => onEdit('server', v)} />
  <Field id="f-auth" label={T.auth} value={draft.auth} options={T.auths} hint={draft.auth === 'windows' ? T.windows : ''} onchange={(v) => onEdit('auth', v as ConnectionDraft['auth'])} />
  <Field id="f-enc" label={T.encrypt} value={draft.encrypt} options={T.encryption} onchange={(v) => onEdit('encrypt', v as ConnectionDraft['encrypt'])} />
  <Field id="f-trust" label={T.trust} type="checkbox" value={draft.trust} onchange={(v) => onEdit('trust', v === 'true')} />
  {#if draft.auth === 'sql'}
    <Field id="f-usr" label={T.user} value={draft.user} error={problem?.all?.['f-usr'] ?? (problem?.field === 'f-usr' ? problem.message : '')} onchange={(v) => onEdit('user', v)} />
    <Field id="f-pw" label={T.password} type="password" value={draft.password} placeholder={draft.savedPassword ? T.keepPassword : ''} hint={draft.savedPassword ? T.keptPassword : draft.fresh ? T.notUsed : ''}
      error={problem?.all?.['f-pw'] ?? (problem?.field === 'f-pw' ? problem.message : '')} onchange={(v) => onEdit('password', v)} />
    <Field id="f-rem" label={T.remember} type="checkbox" value={draft.remember} hint={T.rememberHint} onchange={(v) => onEdit('remember', v === 'true')} />
  {/if}
  <Field id="f-db" label={T.database} value={draft.database} hint={T.databaseHint} onchange={(v) => onEdit('database', v)} />
  <Field id="f-name" label={T.name} value={draft.name} hint={T.nameHint} onchange={(v) => onEdit('name', v)} />
  {@render results()}
</div>
{#if !running}<p class="hint">{T.startHint}</p>{/if}
