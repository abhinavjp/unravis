<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { ConnectionDraft } from '../lib/blackboxStatusConnection';
  import { isThisPcServer, type WholeProblem } from '../lib/blackboxWhole';
  import { copyStatusText } from '../lib/blackboxStatusActions';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import Field from './BlackboxStatusField.svelte';
  import Saved from './BlackboxStatusSavedConnection.svelte';

  // The SQL Server form, as the approved prototype draws it (BL-1089): the recorder's own Windows account first on this PC (no password,
  // with the read-only script to copy), "My own SQL login" as the choice to make; on another server the login comes first.
  // "Trust server certificate" lives in More settings and exists only while the server is this PC (BBC-06).
  let { draft, problem, running, results, thisPc = true, ownNames = [], script = '', listVersion = 0, moreOpen = false, onMore, onEdit, onPick, onProblem, onAgain }: {
    draft: ConnectionDraft; problem?: WholeProblem; running: boolean; results: Snippet;
    /** The Blackbox is on this PC (not read from another server). */
    thisPc?: boolean;
    /** The names this PC answers to, from the server. */
    ownNames?: readonly string[];
    /** The read-only grant script the recorder gave for this PC. Empty until the recorder has been asked. */
    script?: string;
    /** Counts up when a connection was added to the saved list, so the picker reads it again. */
    listVersion?: number;
    /** The More settings fold is open only when the person opened it; the dialog keeps that for the visit (prototype data-cl="sqlmore"). */
    moreOpen?: boolean; onMore?: (open: boolean) => void;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
    onPick: (value: ConnectionDraft) => void; onProblem: (p: WholeProblem) => void;
    /** "Test again" under the script. */
    onAgain?: () => void;
  } = $props();

  const windows = $derived(draft.auth === 'windows');
  const own = $derived(isThisPcServer(draft.server, ownNames));
  const trustShown = $derived(thisPc && own);
  let copied = $state(false);

  function paste(e: ClipboardEvent) {
    if (!/[\r\n]/.test(e.clipboardData?.getData('text') || '')) return;
    e.preventDefault();
    onProblem({ field: 'f-srv', message: T.sqlScript });
  }
  async function copy() {
    copied = await copyStatusText(script);
  }
</script>

<div class="fields" data-whole-form="sql">
  <Saved kind="sql" id="f-pick" title="SQL Server" {draft} {ownNames} refresh={listVersion} {onPick} />
  <Field id="f-srv" label={T.server} value={draft.server} hint={thisPc ? T.serverHintPc : T.serverHint} error={problem?.all?.['f-srv'] ?? (problem?.field === 'f-srv' ? problem.message : '')} onpaste={paste} onchange={(v) => onEdit('server', v)} />
  {#if thisPc}<p class="hint" id="f-own" role="status" hidden={!(windows && own && draft.server.trim() !== '')}>{T.ownPcNote}</p>{/if}
  <Field id="f-auth" label={T.auth} value={draft.auth} options={T.auths} hint={windows ? '' : T.ownLoginHint} onchange={(v) => onEdit('auth', v as ConnectionDraft['auth'])} />
  {#if windows}
    <div class="fld" id="f-acct">
      <p class="acct-line">{T.acctBefore}<code class="code-i">{T.recorderLogin}</code>{T.acctAfter}</p>
      <details class="fold"><summary>{T.acctMore}</summary><p class="hint">{T.acctMoreText}</p></details>
    </div>
    <div class="fld" id="f-win">
      {#if !thisPc}<p class="hint">{T.winOtherServer}</p>{/if}
      <details id="f-script" class="cap-grp">
        <summary>{T.scriptSummary}</summary>
        <div class="cap-in">
          <p class="hint">{T.scriptHint}</p>
          {#if script}
            <pre class="code" id="g-code" tabindex="0">{script}</pre>
          {:else}
            <p class="hint" id="g-code-none">{T.scriptNone}</p>
          {/if}
          <div class="g-actions">
            <button type="button" class="btn" data-act="g-copy" data-key="f-copy" disabled={!script} onclick={() => void copy()}>{T.copyScript}</button>
            {#if onAgain}<button type="button" class="btn" data-act="sql-again" data-key="sql-again" onclick={onAgain}>{T.testAgain}</button>{/if}
            <span class="copied" role="status" aria-live="polite">{copied ? T.copiedScript : ''}</span>
          </div>
        </div>
      </details>
    </div>
  {:else}
    <Field id="f-usr" label={T.user} value={draft.user} error={problem?.all?.['f-usr'] ?? (problem?.field === 'f-usr' ? problem.message : '')} onchange={(v) => onEdit('user', v)} />
    <Field id="f-pw" label={T.password} type="password" value={draft.password} placeholder={draft.savedPassword ? T.keepPassword : ''} hint={draft.savedPassword ? T.keptPassword : draft.fresh ? T.notUsed : ''}
      error={problem?.all?.['f-pw'] ?? (problem?.field === 'f-pw' ? problem.message : '')} onchange={(v) => onEdit('password', v)} />
  {/if}
  <details class="fold more-set" id="f-more" open={moreOpen} ontoggle={(e) => onMore?.(e.currentTarget.open)}>
    <summary>{T.moreSettings}</summary>
    <div class="more-in">
      <Field id="f-enc" label={T.encrypt} value={draft.encrypt} options={T.encryption} hint={T.encryptHint} onchange={(v) => onEdit('encrypt', v as ConnectionDraft['encrypt'])} />
      {#if trustShown}<Field id="f-trust" label={T.trust} type="checkbox" value={draft.trust} hint={T.trustHint} onchange={(v) => onEdit('trust', v === 'true')} />{/if}
      <Field id="f-db" label={T.database} value={draft.database} hint={T.databaseHint} onchange={(v) => onEdit('database', v)} />
    </div>
  </details>
  <Field id="f-name" label={T.name} value={draft.name} hint={T.nameHint} onchange={(v) => onEdit('name', v)} />
  {@render results()}
</div>
{#if !running}<p class="hint">{T.startHint}</p>{/if}
