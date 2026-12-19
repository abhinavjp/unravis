<script lang="ts">
  import type { Snippet } from 'svelte';
  import { trustBoxShown, type ConnectionDraft } from '../lib/blackboxStatusConnection';
  import { isThisPcServer, type WholeProblem } from '../lib/blackboxWhole';
  import { copyStatusText } from '../lib/blackboxStatusActions';
  import { sqlScriptFor } from '../lib/blackboxSql';
  import { capList } from '../lib/blackboxListFolds.svelte';
  import { FORM as T, SQL_FORM as V } from '../lib/copy/blackboxConnectionCopy';
  import Field from './BlackboxStatusField.svelte';
  import Saved from './BlackboxStatusSavedConnection.svelte';

  // The SQL Server form, as the approved prototype draws it (BL-1089): the recorder's own Windows account first on this PC (no password,
  // with the read-only script to copy), "My own SQL login" as the choice to make; on another server the login comes first.
  // "Trust server certificate" lives in More settings and exists only while the server is this PC (BBC-06). For another computer a note stands in its
  // place (HOTFIX-TRUST, BL-1208): a box that is shown but never sent let people tick it and then be told to tick it.
  let { draft, problem, running, results, thisPc = true, pcName = '', ownNames = [], settle, script = '', listVersion = 0, moreOpen = false, onMore, onEdit, onPick, onProblem, onAgain, onCopied }: {
    draft: ConnectionDraft; problem?: WholeProblem; running: boolean; results: Snippet;
    /** The Blackbox is on this PC (not read from another server). */
    thisPc?: boolean;
    /** This PC's own computer name, for the example in the server name hint (prototype "web,1433"). */
    pcName?: string;
    /** The names this PC answers to, from the server. */
    ownNames?: readonly string[];
    /** Waits for that answer for a saved connection's server and gives the names back. */
    settle?: (server: string) => Promise<readonly string[]>;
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
    /** "Copy script": whether it copied, so the form's result line can say so. */
    onCopied?: (ok: boolean) => void;
  } = $props();

  const windows = $derived(draft.auth === 'windows');
  const own = $derived(isThisPcServer(draft.server, ownNames));
  // Always one of the two, never neither: while the server's answer is pending this reads the page rule as it stands, and a yes from the server (it comes in through ownNames) swaps the note for the box.
  const trustShown = $derived(trustBoxShown(draft.server, ownNames));
  // The note is for a server the person typed or picked. The server a form opens with (the card's own) does not get it (prototype: its form opens on a name that is not this PC).
  let touched = $state(false);
  let copied = $state(false);
  // The version choice above the script (prototype g-ver, default 2022 or newer); the shown and copied script follow it.
  let version = $state<'2022' | '2019'>('2022');
  const shown = $derived(sqlScriptFor(script, version));

  function paste(e: ClipboardEvent) {
    if (!/[\r\n]/.test(e.clipboardData?.getData('text') || '')) return;
    e.preventDefault();
    onProblem({ field: 'f-srv', message: T.sqlScript });
  }
  async function copy() {
    copied = await copyStatusText(shown);
    onCopied?.(copied);
  }
</script>

<div class="fields" data-whole-form="sql">
  <Saved kind="sql" id="f-pick" title="SQL Server" {draft} {ownNames} {settle} refresh={listVersion} onPick={(v) => { if (v.pick) touched = true; onPick(v); }} />
  <Field id="f-srv" label={T.server} value={draft.server} hint={thisPc ? T.serverHintPc(pcName) : T.serverHint} error={problem?.all?.['f-srv'] ?? (problem?.field === 'f-srv' ? problem.message : '')} onpaste={paste} onchange={(v) => { touched = true; onEdit('server', v); }} />
  {#if thisPc}<p class="hint" id="f-own" role="status" hidden={!(windows && own && touched && draft.server.trim() !== '')}>{T.ownPcNote}</p>{/if}
  <Field id="f-auth" label={T.auth} value={draft.auth} options={T.auths} hint={windows ? '' : T.ownLoginHint} onchange={(v) => onEdit('auth', v as ConnectionDraft['auth'])} />
  {#if windows}
    <div class="fld" id="f-acct">
      <p class="acct-line">{T.acctBefore}<code class="code-i">{T.recorderLogin}</code>{T.acctAfter}</p>
      <details class="fold"><summary>{T.acctMore}</summary><p class="hint">{T.acctMoreText}</p></details>
    </div>
    <div class="fld" id="f-win">
      {#if !thisPc}<p class="hint">{T.winOtherServer}</p>{/if}
      <details id="f-script" class="cap-grp" data-cl="sqlscript" open={!!capList.sqlscript} ontoggle={(e) => { if (!!capList.sqlscript !== e.currentTarget.open) capList.sqlscript = e.currentTarget.open; }}>
        <summary>{T.scriptSummary}</summary>
        <div class="cap-in">
          <p class="hint">{T.scriptHint}</p>
          <fieldset class="wz-pre g-ver">
            <legend>{V.version}</legend>
            {#each V.versions as [key, label] (key)}
              <label class="pre"><span class="pre-top"><input type="radio" name="gv" value={key} checked={version === key} onchange={() => { version = key; copied = false; }} /> {label}</span></label>
            {/each}
          </fieldset>
          <p class="g-small">{V.versionHelp}</p>
          {#if script}
            <pre class="code" id="g-code" tabindex="0">{shown}</pre>
          {:else}
            <p class="hint" id="g-code-none">{T.scriptNone}</p>
          {/if}
          <div class="g-actions">
            <button type="button" class="btn" data-act="g-copy" data-key="f-copy" disabled={!script} onclick={() => void copy()}>{T.copyScript}</button>
            <!-- Prototype paintCopied(): the "Copied." mark sits right after the Copy button (before Test again), hidden from readers; the result line says it. -->
            {#if copied}<span class="copied" aria-hidden="true">{T.copiedScript}</span>{/if}
            {#if onAgain}<button type="button" class="btn" data-act="sql-again" data-key="sql-again" onclick={onAgain}>{T.testAgain}</button>{/if}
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
      {#if trustShown}
        <Field id="f-trust" label={T.trust} type="checkbox" value={draft.trust} hint={T.trustHint} onchange={(v) => onEdit('trust', v === 'true')} />
      {:else}
        <p class="hint" id="f-trust-note" role="status">{T.trustRemote}</p>
      {/if}
      <Field id="f-db" label={T.database} value={draft.database} hint={T.databaseHint} onchange={(v) => onEdit('database', v)} />
    </div>
  </details>
  <Field id="f-name" label={T.name} value={draft.name} hint={T.nameHint} onchange={(v) => onEdit('name', v)} />
  {@render results()}
</div>
{#if !running}<p class="hint">{T.startHint}</p>{/if}

<style>
  /* Prototype .code-i: the login name in a sentence is 12px (line 18px at the 1.5 body line height), not the 13px of a bare code. */
  .acct-line :global(code.code-i) { font-family: var(--mono); font-size: 12px; }
</style>
