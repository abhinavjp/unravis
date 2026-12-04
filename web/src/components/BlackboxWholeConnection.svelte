<script lang="ts">
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { BlackboxError, blackboxApi, refusalText, type ThisPc } from '../lib/blackbox';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { BBW_TEXT as T } from '../lib/copy/blackboxWholeCopy';
  import { CK_TEXT as CK } from '../lib/copy/blackboxChecksCopy';
  import {
    bannerKindOf, bannerText, nextLine, triedText, validateMongo, validateRedis, validateSql, type Outcome, type WholeKind, type WholeProblem
  } from '../lib/blackboxWhole';
  import { runMongo, runRedis, runSql, type Deps, type RunResult } from '../lib/blackboxWholeRun';
  import WizardDialog from './blackboxWizard/WizardDialog.svelte';
  import CollectSeam from './BlackboxCollectSeam.svelte';

  // "Change the whole connection" (BBCK-11): the full form for one database on this PC, in its own pop-up, then the next step that shows
  // what is recorded (BBCK-10). Save and check runs the check first and saves only after it passes (BBST-4).
  // A typed password lives only in this component. It is passed to the one call that needs it, cleared after a pass or a refusal,
  // cleared when the pop-up closes, and never shown in a message, a log line or a copied note.
  let { kind, thisPc, name, open, startedFailed, onClose, onSaved, onChange, seed }: {
    kind: WholeKind;
    thisPc: ThisPc;
    name: string;
    open: boolean;
    /** The card was failed, refused, unanswered or without access when this opened: a pass then says "Fixed". */
    startedFailed: boolean;
    onClose: () => void;
    /** Something was saved: the page reloads what the recorder says. */
    onSaved: () => Promise<void> | void;
    /** Change on the next step: opens that database's own step. */
    onChange: (kind: WholeKind) => void;
    /** A user name typed in the guided steps, carried over so it is not typed twice. A password is never carried. */
    seed?: { user?: string };
  } = $props();
  const uid = $props.id();
  const titleId = `${uid}-title`;
  const label = $derived(kind === 'sql' ? 'SQL Server' : kind === 'redis' ? 'Redis' : 'MongoDB');

  interface Option { id: string; text: string }
  let dialog = $state<ReturnType<typeof WizardDialog> | null>(null);
  let step = $state<'form' | 'next'>('form');
  let busy = $state(false);
  let options = $state<Option[]>([]);
  let picked = $state('');
  let pickNote = $state('');
  let problem = $state<WholeProblem | null>(null);
  let message = $state('');
  let outcome = $state<Outcome | null>(null);
  let untested = $state(false);
  let tried = $state('');
  let showPw = $state(false);
  let token = 0;
  // The what-is-recorded picker on the next step: whether it holds ticks that are not saved, and the ask Done shows when it does.
  let seam = $state<ReturnType<typeof CollectSeam> | null>(null);
  let seamDirty = $state(false);
  let askDone = $state(false);

  // The three forms. Redis' server is not a field: Redis is read on this PC.
  let server = $state('');
  let windows = $state(false);
  let user = $state(untrack(() => seed?.user ?? ''));
  let password = $state('');
  let savedPassword = $state(false);
  let connName = $state('');
  let port = $state(String(untrack(() => thisPc.settings?.redis?.port ?? 6379)));
  let address = $state('');
  let authDb = $state('');
  const recent = $state<Record<string, { uri: string; username: string; authSource: string }>>({});
  const found = $derived<ThisPc>(thisPc);
  const hadCredential = $derived(kind === 'redis' ? !!found.redisHasCredential : !!found.mongoHasCredential);
  const refusedNow = $derived(kind === 'redis' ? found.redisState === 'password-refused' : kind === 'mongo' ? found.mongoState === 'auth-refused' : false);
  const sqlSaved: Record<string, { server: string; username: string; auth: string; hasPassword: boolean }> = {};
  const redisSaved: Record<string, { port: number; username: string }> = {};

  const deps: Deps = {
    checkConnection: (b) => api.checkConnection(b),
    testSql: (b) => api.testSqlConnection(b),
    saveSql: (b) => api.saveSqlConnection(b),
    sqlSetup: (b) => blackboxApi.sqlSetup(b),
    apply: (s) => blackboxApi.apply(s),
    redisCredential: (b) => blackboxApi.redisCredential(b),
    redisClearCredential: () => blackboxApi.redisClearCredential(),
    redisCheck: () => blackboxApi.redisCheck(),
    mongoCredential: (b) => blackboxApi.mongoCredential(b),
    mongoClearCredential: () => blackboxApi.mongoClearCredential(),
    mongoCheck: () => blackboxApi.mongoCheck(),
    say: (e) => (e instanceof BlackboxError ? refusalText(e, BB_REFUSAL) : e instanceof Error ? e.message : ''),
    codeOf: (e) => (e instanceof ApiError ? e.code : undefined),
    reportOf: (e) => (e instanceof BlackboxError ? e.refusal.report : undefined)
  };

  onMount(() => { void loadOptions(); });
  onDestroy(() => { password = ''; token++; });

  /** Names only: host, port and user. A saved password is never sent to this page, so none is shown and none is filled in. */
  async function loadOptions(): Promise<void> {
    try {
      if (kind === 'sql') {
        const rows = await api.sqlConnections();
        options = rows.map((r) => { sqlSaved[r.id] = { server: r.server, username: r.username, auth: r.auth, hasPassword: r.hasPassword }; return { id: r.id, text: r.label + ' (' + r.host + ':' + r.port + (r.username ? ', ' + r.username : '') + ')' }; });
      } else if (kind === 'redis') {
        const rows = await api.redisConnections();
        options = rows.map((r) => { redisSaved[r.id] = { port: r.port, username: r.username }; return { id: r.id, text: r.label + ' (' + r.host + ':' + r.port + (r.username ? ', ' + r.username : '') + ')' }; });
      } else {
        const rows = await api.recentConnections();
        options = rows.map((r) => { recent[r.id] = { uri: r.uri, username: r.username, authSource: r.authSource }; return { id: r.id, text: r.label + (r.username ? ' (' + r.username + ')' : '') }; });
      }
    } catch { options = []; }
  }

  function choose(id: string): void {
    picked = id; pickNote = ''; problem = null; password = ''; savedPassword = false;
    if (id === '') return;
    const text = options.find((o) => o.id === id)?.text ?? '';
    pickNote = T.savedFilled(text);
    if (kind === 'sql') { const r = sqlSaved[id]; server = r.server; user = r.username; windows = r.auth === 'windows'; savedPassword = r.hasPassword; }
    else if (kind === 'redis') { const r = redisSaved[id]; port = String(r.port); user = r.username; pickNote += ' ' + T.savedRedisPassword; }
    else { const r = recent[id]; address = r.uri; user = r.username; authDb = r.authSource; }
  }

  // Done lands on the list. Ticks that were changed and not saved are never dropped without asking.
  function done(): void {
    if (seamDirty) { askDone = true; return; }
    password = ''; onClose();
  }

  async function saveAndClose(): Promise<void> {
    askDone = false;
    if (!(await seam?.save())) return;
    password = ''; onClose();
  }

  function fail(p: WholeProblem | null): boolean {
    problem = p;
    if (p) void tick().then(() => document.getElementById(`${uid}-${p.field}`)?.focus());
    return p !== null;
  }

  async function run(anyway: boolean): Promise<void> {
    if (busy) return;
    message = ''; outcome = null; untested = false;
    const ctx = { refused: refusedNow, picked: picked !== '' };
    const bad = kind === 'sql' ? validateSql({ server, windows, user, password, hasSavedPassword: savedPassword })
      : kind === 'redis' ? validateRedis({ port, user, password, hasSavedPassword: false }, ctx)
      : validateMongo({ address, user, password }, ctx);
    if (fail(bad)) return;
    busy = true;
    const mine = ++token;
    let result: RunResult;
    try {
      result = kind === 'sql' ? await runSql({ server, windows, user, password, hasSavedPassword: savedPassword }, connName, picked, deps, anyway)
        : kind === 'redis' ? await runRedis({ port, user, password, hasSavedPassword: false }, found.settings, hadCredential, deps, anyway)
        : await runMongo({ address, user, password, authDb }, deps, anyway);
    } catch { result = { outcome: { r: 'rejected', why: T.checkFailed } }; }
    if (mine !== token) return;
    busy = false;
    const o = result.outcome;
    outcome = o;
    const at = kind === 'redis' ? '127.0.0.1:' + port : kind === 'mongo' ? address.trim() : windows ? 'this PC' : server.trim();
    tried = triedText(at, windows ? '' : user, password !== '');
    if (o.r === 'rejected') { password = ''; message = result.kept ? o.why : o.why + ' ' + T.notSaved; return; }
    if (o.r === 'unreachable' && !anyway) { message = o.why + ' ' + T.unreachableOffer; return; }
    untested = o.r === 'unreachable';
    password = '';
    await onSaved();
    step = 'next';
    await tick();
    document.getElementById(`${uid}-banner`)?.focus();
  }

  const banner = $derived(outcome ? bannerKindOf(outcome, startedFailed) : 'saved');
  const first = $derived(!startedFailed && (kind === 'sql' ? !found.settings?.sql : kind === 'redis' ? !found.settings?.redis : !found.settings?.mongo));
  const primaryLabel = $derived(busy ? T.checking : T.save);
</script>

{#snippet pwField(id: string, labelText: string, hint: string)}
  <div class="field">
    <label for={id}>{labelText}</label>
    <div class="pwrow">
      <input {id} type={showPw ? 'text' : 'password'} bind:value={password} autocomplete="new-password" spellcheck={false} oninput={() => { problem = null; }} />
      <button type="button" class="secondary-button" data-whole-show aria-pressed={showPw} onclick={() => { showPw = !showPw; }}>{showPw ? T.hidePassword : T.showPassword}</button>
    </div>
    {#if hint}<p class="hint">{hint}</p>{/if}
    {#if problem?.field === 'password'}<p class="hint bad" role="alert">{problem.message}</p>{/if}
  </div>
{/snippet}

<WizardDialog
  bind:this={dialog}
  {open}
  {titleId}
  fixEditor={'whole-' + kind}
  {busy}
  finished={!(step === 'next' && seamDirty)}
  enterNeedsButton
  flat
  labels={{ close: T.closeLabel, leaveTitle: T.leaveTitle, leaveBody: step === 'next' && seamDirty ? CK.leaveUnsaved : T.leaveBody, keepGoing: T.keepGoing, leave: T.leave, busyNote: T.busyNote }}
  onLeave={() => { password = ''; onClose(); }}
  onPrimary={() => {}}
>
  {#snippet rail()}{/snippet}

  {#snippet header()}
    <h2 id={titleId} class="title" tabindex="-1">{T.title(label)}</h2>
    <p class="sub">{name}</p>
  {/snippet}

  {#snippet body()}
    {#if step === 'form'}
      <p class="note">{T.intro}</p>
      {#if refusedNow}<p class="hint bad">{T.refusedPasswordHint(label)}</p>{/if}
      <div class="form" data-whole-form={kind}>
        <div class="field">
          <label for="{uid}-saved">{T.savedLabel}</label>
          <select id="{uid}-saved" value={picked} onchange={(e) => choose(e.currentTarget.value)} disabled={busy}>
            <option value="">{options.length ? T.savedNew : T.savedNone(label)}</option>
            {#each options as o (o.id)}<option value={o.id}>{o.text}</option>{/each}
          </select>
          {#if pickNote}<p class="hint" role="status">{pickNote}</p>{/if}
        </div>

        {#if kind === 'sql'}
          <div class="field">
            <label for="{uid}-auth">{T.sqlAuth}</label>
            <select id="{uid}-auth" value={windows ? 'windows' : 'sql'} onchange={(e) => { windows = e.currentTarget.value === 'windows'; problem = null; }} disabled={busy}>
              <option value="sql">{T.sqlLogin}</option>
              <option value="windows">{T.sqlWindows}</option>
            </select>
            {#if windows}<p class="hint">{T.sqlWindowsHint}</p>{/if}
          </div>
          {#if !windows}
            <div class="field">
              <label for="{uid}-server">{T.sqlServer}</label>
              <input id="{uid}-server" type="text" bind:value={server} autocomplete="off" spellcheck={false} oninput={() => { picked = ''; problem = null; savedPassword = false; }} />
              <p class="hint">{T.sqlServerHint}</p>
              {#if problem?.field === 'server'}<p class="hint bad" role="alert">{problem.message}</p>{/if}
              <p class="hint">{T.wrongAddress}</p>
            </div>
            <div class="field">
              <label for="{uid}-user">{T.sqlUser}</label>
              <input id="{uid}-user" type="text" bind:value={user} autocomplete="off" spellcheck={false} oninput={() => { picked = ''; problem = null; savedPassword = false; }} />
              {#if problem?.field === 'user'}<p class="hint bad" role="alert">{problem.message}</p>{/if}
            </div>
            {@render pwField(`${uid}-password`, T.sqlPassword, savedPassword ? T.savedPassword : '')}
            <div class="field">
              <label for="{uid}-name">{T.connectionName}</label>
              <input id="{uid}-name" type="text" bind:value={connName} autocomplete="off" />
              <p class="hint">{T.connectionNameHint}</p>
            </div>
          {/if}
        {:else if kind === 'redis'}
          <div class="field">
            <label for="{uid}-host">{T.redisServer}</label>
            <input id="{uid}-host" type="text" value="127.0.0.1" disabled />
            <p class="hint">{T.redisOtherServer}</p>
          </div>
          <div class="field">
            <label for="{uid}-port">{T.redisPort}</label>
            <input id="{uid}-port" type="text" inputmode="numeric" bind:value={port} autocomplete="off" oninput={() => { problem = null; }} />
            <p class="hint">{T.redisPortHint}</p>
            {#if problem?.field === 'port'}<p class="hint bad" role="alert">{problem.message}</p>{/if}
            <p class="hint">{T.wrongPort}</p>
          </div>
          <div class="field">
            <label for="{uid}-user">{T.redisUser}</label>
            <input id="{uid}-user" type="text" bind:value={user} autocomplete="off" spellcheck={false} oninput={() => { problem = null; }} />
            <p class="hint">{T.redisUserHint}</p>
          </div>
          {@render pwField(`${uid}-password`, T.redisPassword, T.redisPasswordHint)}
        {:else}
          <div class="field">
            <label for="{uid}-address">{T.mongoAddress}</label>
            <input id="{uid}-address" type="text" bind:value={address} autocomplete="off" spellcheck={false} oninput={() => { picked = ''; problem = null; savedPassword = false; }} />
            <p class="hint">{T.mongoAddressHint}</p>
            {#if problem?.field === 'address'}<p class="hint bad" role="alert">{problem.message}</p>{/if}
            <p class="hint">{T.wrongAddress}</p>
          </div>
          <div class="field">
            <label for="{uid}-user">{T.mongoUser}</label>
            <input id="{uid}-user" type="text" bind:value={user} autocomplete="off" spellcheck={false} oninput={() => { problem = null; }} />
          </div>
          {@render pwField(`${uid}-password`, T.mongoPassword, '')}
          {#if hadCredential}<p class="hint" data-whole-saved-warning>{T.mongoSavedLoginWarning}</p>{/if}
          <div class="field">
            <label for="{uid}-authdb">{T.mongoAuthDb}</label>
            <input id="{uid}-authdb" type="text" bind:value={authDb} autocomplete="off" spellcheck={false} />
          </div>
        {/if}
      </div>
      {#if message}
        <p class="result bad" role="alert" data-whole-result={outcome?.r ?? ''}>{message}</p>
        <p class="hint">{tried}</p>
      {/if}
    {:else}
      <p id="{uid}-banner" class="banner {banner}" tabindex="-1" role="status" data-whole-banner={banner}>{bannerText(banner)}</p>
      {#if outcome && outcome.r !== 'ok' && outcome.why}<p class="hint">{outcome.why}</p>{/if}
      <p class="note">{nextLine(banner, untested, first)}</p>
      {#if banner !== 'noaccess' && !untested}<CollectSeam bind:this={seam} bind:dirty={seamDirty} {kind} {first} />{/if}
    {/if}
  {/snippet}

  {#snippet footer()}
    {#if step === 'form'}
      <button type="button" class="quiet-button" data-whole-back disabled={busy} onclick={() => dialog?.requestLeave()}>{T.back}</button>
      {#if outcome?.r === 'unreachable' && !busy && message}<button type="button" class="secondary-button" data-whole-anyway onclick={() => void run(true)}>{T.saveAnyway}</button>{/if}
      <button type="button" class="primary-button" disabled={busy} data-whole-save onclick={() => void run(false)}>{primaryLabel}</button>
    {:else}
      {#if banner !== 'noaccess' && !untested}<button type="button" class="secondary-button" data-whole-change onclick={() => onChange(kind)}>{T.selectionChange}</button>{/if}
      {#if askDone}
        <span class="ask" role="status" data-whole-ask>{CK.doneAsk}</span>
        <button type="button" class="secondary-button" data-whole-keep onclick={() => { askDone = false; }}>{CK.keepEditing}</button>
        <button type="button" class="secondary-button" data-whole-leave onclick={() => { password = ''; onClose(); }}>{CK.doneLeave}</button>
        <button type="button" class="primary-button" data-whole-save-close onclick={() => void saveAndClose()}>{CK.doneSave}</button>
      {:else}
        <button type="button" class="primary-button" data-whole-done onclick={done}>{T.selectionDone}</button>
      {/if}
    {/if}
  {/snippet}
</WizardDialog>

<style>
  .title { margin: 0; font-size: 20px; font-weight: 600; line-height: 1.3; overflow-wrap: anywhere; }
  .title:focus { outline: none; }
  .sub { margin: 0; font-size: 13px; color: var(--text-2); }
  p { margin: 0; overflow-wrap: anywhere; }
  .form { display: grid; gap: var(--space-4); min-width: 0; margin-top: var(--space-3); }
  .field { display: grid; gap: 6px; min-width: 0; }
  .field label { font-size: 13px; font-weight: 500; }
  .hint { font-size: 12px; color: var(--text-2); }
  .hint.bad { color: var(--bad); }
  .note { font-size: 13px; color: var(--text-2); }
  input[type="text"], input[type="password"], select { width: 100%; min-height: 40px; padding: 6px 10px; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-sizing: border-box; }
  .pwrow { display: flex; gap: var(--space-2); }
  .pwrow input { flex: 1 1 auto; min-width: 0; }
  .pwrow button { flex: none; min-width: 64px; min-height: 40px; }
  .result { margin-top: var(--space-3); padding: var(--space-2) var(--space-3); font-size: 14px; font-weight: 600; }
  .result.bad { color: var(--bad); border: 1px solid var(--bad); border-radius: var(--radius-sm); background: color-mix(in srgb, var(--bad) 10%, var(--surface)); }
  .banner { margin-bottom: var(--space-3); padding: var(--space-2) var(--space-3); font-size: 15px; font-weight: 600; border-radius: var(--radius-sm); }
  .banner:focus { outline: 2px solid var(--focus); outline-offset: 2px; }
  .banner.fixed, .banner.saved { color: color-mix(in srgb, var(--tone-ok) 76%, var(--text)); background: color-mix(in srgb, var(--tone-ok) 10%, var(--surface)); }
  .banner.noaccess { color: var(--warn); background: color-mix(in srgb, var(--warn) 10%, var(--surface)); }
  .primary-button { margin-left: auto; }
  .ask { flex: 1 1 100%; font-size: 13px; font-weight: 600; }
  .secondary-button, .primary-button, .quiet-button { min-height: 40px; }
  @media (max-width: 600px) { .secondary-button, .primary-button, .quiet-button { min-height: 44px; } }
</style>
