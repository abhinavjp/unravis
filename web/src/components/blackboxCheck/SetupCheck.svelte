<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../lib/appState.svelte';
  import { checks, checkSources } from '../../lib/blackboxCheck.svelte';
  import { checkKey, matchingBy, requestFor, resolveSources } from '../../lib/blackboxCheck';
  import { CHK_TEXT, type CheckKind } from '../../lib/copy/blackboxCheckCopy';
  import CheckConnection from './CheckConnection.svelte';

  /**
   * The Check box of a setup screen: the wizard's SQL and Redis steps and the Redis and MongoDB Connect pop-ups. It is the same
   * CheckConnection component as in the status pop-up; this wrapper only supplies the fields of the screen it is on.
   * SQL Server on this PC asks the recorder's own Windows login. Redis takes a server, a port and a password typed here, used for
   * the one call and cleared. MongoDB and SQL Server on another server check a saved connection that the person picks.
   */
  interface Props {
    kind: CheckKind;
    /** Where the result is kept; two screens of the same kind use different scopes. */
    scope: string;
    /** True when the database is on this PC (SQL: the recorder's own login; MongoDB: a saved connection to this PC is chosen for you). */
    thisPc?: boolean;
    defaultHost?: string;
    defaultPort?: string;
    /** The server's name for the notes after a next-step button. */
    server?: string;
    fixText?: () => string;
    /** A screen that already has its own password box gives it here; then no second box is drawn and the password is not cleared. */
    getPassword?: () => string;
  }
  let { kind, scope, thisPc = false, defaultHost = '', defaultPort = '6379', server = '', fixText, getPassword }: Props = $props();

  onMount(() => { void checkSources.load(app.info?.demo === true); });

  let host = $state('');
  let port = $state('');
  let pw = $state('');
  let pickId = $state('');
  let pwInput: HTMLInputElement | undefined = $state();
  let seeded = false;
  $effect(() => { if (!seeded) { seeded = true; host = defaultHost; port = defaultPort; } });

  const r = $derived(resolveSources({
    thisPc,
    pc: thisPc ? { sqlInstalled: true } : undefined,
    serverHost: '',
    sql: checkSources.sql,
    mongo: checkSources.mongo,
    picks: { sql: pickId, mongo: pickId },
    typed: { host, port }
  })[kind]);
  const key = $derived(checkKey(scope, kind));
  const intro = $derived(kind === 'sql' ? (thisPc ? CHK_TEXT.setupSql : CHK_TEXT.setupSqlLogin) : kind === 'redis' ? CHK_TEXT.setupRedis : CHK_TEXT.setupMongo);
  const matches = $derived(matchingBy(r.candidates, thisPc ? 'localhost' : '', (c) => c.server));

  function body(): ReturnType<typeof requestFor> {
    const q = requestFor(r, getPassword ? getPassword() : pw);
    // The password was typed for this one call. It is gone from this page as soon as the request is built.
    if (!getPassword && typeof q !== 'string') queueMicrotask(() => { pw = ''; });
    return q;
  }
  function changed(): void { checks.forget(key); }
  /** The step this box sits in already is the editor: the fix button takes the person to the field to change, right here (nothing opens behind). */
  function edit(opener: HTMLElement): void {
    const box = opener.closest('[data-check]');
    const mine = box?.querySelector<HTMLElement>('input[name="check-host"], select');
    const field = mine ?? [...(box?.closest('dialog, [role="dialog"], main')?.querySelectorAll<HTMLElement>('input:not([type="hidden"]):not([type="checkbox"]):not([disabled]), select:not([disabled])') ?? [])].find((el) => !box?.contains(el));
    field?.focus();
    field?.scrollIntoView?.({ block: 'center' });
  }
</script>

<CheckConnection {scope} {kind} set={true} setup {intro} {server} sqlThisPc={r.thisPc} addr={r.addr}
  body={() => body()} {fixText} focusPassword={() => pwInput?.focus()} onEdit={edit}>
  {#if kind === 'redis'}
    <div class="fields">
      <label>{CHK_TEXT.redisHost}<input type="text" name="check-host" autocomplete="off" spellcheck="false" bind:value={host} oninput={changed} /></label>
      <label class="port">{CHK_TEXT.redisPort}<input type="text" name="check-port" inputmode="numeric" autocomplete="off" bind:value={port} oninput={changed} /></label>
      {#if !getPassword}
      <label class="wide">{CHK_TEXT.redisPasswordLabel}<input type="password" name="db-secret-setup" autocomplete="new-password" bind:value={pw} bind:this={pwInput} aria-describedby={'cpw-' + scope} /></label>
      <span class="note wide" id={'cpw-' + scope}>{CHK_TEXT.redisPasswordNote}</span>
      {/if}
    </div>
  {:else if r.candidates.length || !r.thisPc}
    {#if !r.thisPc}
      <label class="pick">{CHK_TEXT.pickLabel}
        <select value={r.savedId} onchange={(e) => { pickId = e.currentTarget.value; changed(); }}>
          <option value="">{CHK_TEXT.pickNone}</option>
          {#each r.candidates as c (c.id)}<option value={c.id}>{c.label}{c.server && c.server !== c.label ? ', ' + c.server : ''}</option>{/each}
        </select>
      </label>
      {#if r.autoPicked && matches.length === 1}<span class="note">{CHK_TEXT.pickNote('this PC')}</span>{:else if !r.savedId}<span class="note">{CHK_TEXT.pickAny}</span>{/if}
    {/if}
  {/if}
</CheckConnection>

<style>
  .fields { display: flex; flex-wrap: wrap; gap: 8px; }
  .fields label, .pick { display: grid; gap: 2px; font-size: 12px; color: var(--text-2); }
  .fields label { flex: 1 1 180px; }
  .fields .port { flex: 0 0 90px; }
  .fields .wide { flex: 1 1 100%; max-width: 360px; }
  .note { font-size: 12px; color: var(--text-2); }
  input, select { font: inherit; color: var(--text); background: var(--surface); border: 1px solid var(--control-line, var(--line)); border-radius: var(--radius-sm, 6px); padding: 6px 8px; min-height: 34px; max-width: 100%; box-sizing: border-box; }
  input:focus-visible, select:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
</style>
