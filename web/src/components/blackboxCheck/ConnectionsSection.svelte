<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import type { BlackboxItem, ThisPc } from '../../lib/blackbox';
  import { checks, checkSources, canAsk, sourcesOf } from '../../lib/blackboxCheck.svelte';
  import { CHECK_KINDS, checkKey, requestFor, stateOf, summaryText, type CheckJob } from '../../lib/blackboxCheck';
  import { CHK_TEXT, type CheckKind } from '../../lib/copy/blackboxCheckCopy';
  import { FIX_TEXT, FIX_TITLE, fixSurface } from '../../lib/blackboxFix';
  import { app, openConnectionsStacked, panels } from '../../lib/appState.svelte';
  import type { SavedSqlConnection } from '../../lib/types';
  import Drawer from '../Drawer.svelte';
  import SqlConnectionForm from '../sources/SqlConnectionForm.svelte';
  import CheckConnection from './CheckConnection.svelte';
  import CheckWords from './CheckWords.svelte';

  /**
   * The Connections section of the Blackbox status pop-up: SQL Server, Redis and MongoDB of one Blackbox, each with the shared Check
   * box, and "Check all three". It works for a Blackbox on this PC and on another server, and does not need a recorder installed here.
   * Nothing is asked until a button is pressed.
   *
   * Every failed state, and "Set it up", opens the real form for that database's details right on top of the pop-up (see blackboxFix.ts).
   * This PC's forms belong to the pop-up (onEditThisPc). Another server's forms are here: the SQL Server form and the "nowhere to edit" note
   * in a drawer stacked on top, the MongoDB form in the connections drawer stacked on top, and the Redis boxes in the row itself.
   */
  let { item, thisPc, onEditThisPc }: { item: BlackboxItem; thisPc?: ThisPc; onEditThisPc?: (kind: CheckKind, opener: HTMLElement) => void } = $props();

  const uid = $props.id();
  onMount(() => { void checkSources.load(app.info?.demo === true); });

  const src = $derived(sourcesOf(item, thisPc));
  const states = $derived(CHECK_KINDS.map((k) => stateOf(checks.get(checkKey(item.id, k)), canAsk(src[k]))));
  /** True after "Check all three" was pressed while nothing is set up: the summary then says what to do instead of staying silent. */
  let pressedEmpty = $state(false);
  /** True when at least one of the three can be asked right now (a saved entry, this PC, or a Redis address that is complete). */
  const askable = $derived(CHECK_KINDS.some((k) => typeof requestFor(src[k], '') !== 'string'));
  const summary = $derived(!askable && pressedEmpty ? CHK_TEXT.checkAllEmpty : summaryText(states));
  const typed = $derived(checkSources.typedFor(item.id));

  let root: HTMLElement | undefined = $state();
  /** The Redis password typed in the row. It goes into the one request and is then forgotten; it is never kept in a result. */
  let redisPw = $state('');
  let hostInput: HTMLInputElement | undefined = $state();

  /** The password for one request. Only Redis has a box in the row; the typed one is used once. */
  function password(k: CheckKind, given = ''): string {
    if (k !== 'redis') return given;
    const p = given || redisPw;
    redisPw = '';
    return p;
  }

  function all(): void {
    const jobs: CheckJob[] = [];
    for (const k of CHECK_KINDS) {
      const req = requestFor(src[k], password(k));
      if (typeof req !== 'string') jobs.push({ key: checkKey(item.id, k), body: () => req });
    }
    if (jobs.length) { pressedEmpty = false; void checks.runAll(jobs); return; }
    // Nothing is set up: never a dead end. Say so, and put the cursor on the first "Set it up".
    pressedEmpty = true;
    queueMicrotask(() => root?.querySelector<HTMLButtonElement>('[data-set-it]')?.focus());
  }

  function pick(kind: CheckKind, value: string): void {
    checkSources.pick(item.id, kind, value);
    checks.forget(checkKey(item.id, kind));
  }

  function typeAddr(part: Partial<{ host: string; port: string }>): void {
    checkSources.setTyped(item.id, part);
    checks.forget(checkKey(item.id, 'redis'));
  }

  // ---- The fix editors of another server (this PC's are opened by the pop-up) ----
  let sqlOpen = $state(false);
  let noteKind = $state<CheckKind | null>(null);
  /** The button that opened an editor of this section. Focus goes back to it when the editor closes. */
  let opener: HTMLElement | null = null;
  /** The saved MongoDB connections before the connections drawer opened, so a close without a change keeps the check as it was. */
  let mongoBefore: string[] | null = null;

  const sqlServer = $derived(checkSources.serverOf(item.id)?.host ?? '');

  /** True when this PC has a recorder that can show the form for `kind`. */
  const recorderReady = (k: CheckKind): boolean => !!thisPc?.installed && (k !== 'sql' || !!thisPc.settings);

  let openerKind: CheckKind | null = null;
  // After a save the fix button is replaced by the running check, so focus goes to that row's own Check button (it stays); on cancel the opener gets it back.
  function giveBack(saved = false): void {
    const el = opener;
    const kind = openerKind;
    opener = null;
    void tick().then(() => {
      const rowEl = saved && kind ? root?.querySelector<HTMLElement>('[data-check="' + kind + '"]') ?? null : null;
      const btn = rowEl?.querySelector<HTMLButtonElement>('[data-check-btn]') ?? null;
      // The button is off for a moment after a refused sign-in (the lock), and a disabled button cannot take focus: the row itself does then.
      if (rowEl && (!btn || btn.disabled) && !rowEl.hasAttribute('tabindex')) rowEl.tabIndex = -1;
      const own = btn && !btn.disabled ? btn : rowEl;
      const target = own ?? el;
      if (target && target.isConnected) target.focus();
    });
  }

  function edit(kind: CheckKind, from?: HTMLElement | null): void {
    opener = from ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    openerKind = kind;
    const surface = fixSurface(kind, { thisPc: item.thisPc, recorderReady: recorderReady(kind) });
    if (surface === 'change-step' || surface === 'redis-connect' || surface === 'mongo-connect') {
      if (onEditThisPc && opener) onEditThisPc(kind, opener);
      else noteKind = kind;
    } else if (surface === 'sql-form') {
      sqlOpen = true;
    } else if (surface === 'mongo-drawer') {
      void editMongo();
    } else if (surface === 'redis-inline') {
      void tick().then(() => hostInput?.focus());
    } else {
      noteKind = kind;
    }
  }

  async function editMongo(): Promise<void> {
    mongoBefore = checkSources.mongo.map((c) => c.id);
    await openConnectionsStacked({ uri: checkSources.serverOf(item.id)?.host ?? '' });
    if (!panels.connectionsOpen) mongoBefore = null;
  }

  // The stacked connections drawer closed: when a MongoDB connection was added, pick it and ask again. Otherwise the check stays as it was.
  $effect(() => {
    const open = panels.connectionsOpen;
    if (open || mongoBefore === null) return;
    const before = mongoBefore;
    mongoBefore = null;
    untrack(() => void afterMongoClosed(before));
  });

  async function afterMongoClosed(before: string[]): Promise<void> {
    await checkSources.load(app.info?.demo === true, true);
    const added = checkSources.mongo.find((c) => !before.includes(c.id));
    if (added) { checkSources.pick(item.id, 'mongo', added.id); checkSources.announceFixed('mongo'); }
    giveBack(!!added);
  }

  function sqlSaved(saved: SavedSqlConnection): void {
    sqlOpen = false;
    checkSources.pick(item.id, 'sql', saved.id);
    checkSources.announceFixed('sql');
    giveBack(true);
  }
  function sqlClosed(): void { sqlOpen = false; giveBack(); }
  function noteClosed(): void { noteKind = null; giveBack(); }

  // A form saved something: that one database is asked again, once. n changes each time, so the same kind can ask twice.
  let seen = untrack(() => checkSources.fixed?.n ?? 0);
  $effect(() => {
    const f = checkSources.fixed;
    if (!f || f.n === seen) return;
    seen = f.n;
    untrack(() => void askAgain(f.kind));
  });

  async function askAgain(kind: CheckKind): Promise<void> {
    if (!item.thisPc && kind !== 'redis') await checkSources.load(app.info?.demo === true, true);
    await tick();
    const key = checkKey(item.id, kind);
    const req = requestFor(sourcesOf(item, thisPc)[kind], password(kind));
    if (typeof req === 'string') { checks.forget(key); return; }
    void checks.run(key, req);
  }

</script>

<section class="conns" data-connections={item.id} aria-labelledby={'conns-' + item.id} bind:this={root}>
  <div class="head">
    <h3 id={'conns-' + item.id}>{CHK_TEXT.heading}</h3>
    <button type="button" class="secondary-button" data-check-all disabled={checks.allRunning} onclick={all}>{checks.allRunning ? CHK_TEXT.checkAllRunning : CHK_TEXT.checkAll}</button>
  </div>
  <p class="note">{CHK_TEXT.intro}</p>
  <CheckWords />
  <p class="summary" data-check-summary role="status" aria-live="polite">{summary}</p>
  <div class="rows">
    {#each CHECK_KINDS as k (k)}
      {@const r = src[k]}
      <CheckConnection scope={item.id} kind={k} set={canAsk(r)} addr={r.addr} server={item.name} sqlThisPc={r.thisPc} thisPcRow={!!item.thisPc}
        body={(pw) => requestFor(r, password(k, pw))} onSetIt={() => edit(k)} onEdit={(el) => edit(k, el)}
        fixText={() => (k === 'sql' ? thisPc?.sqlGrantScript : k === 'redis' ? thisPc?.redisAclScript : thisPc?.mongoAclScript) ?? ''}>
        {#if (k === 'sql' || k === 'mongo') && !r.thisPc && r.candidates.length}
          <label class="pick">{CHK_TEXT.pickLabel}
            <select value={r.savedId} onchange={(e) => pick(k, e.currentTarget.value)}>
              <option value="">{CHK_TEXT.pickNone}</option>
              {#each r.candidates as c (c.id)}<option value={c.id}>{c.label}{c.server && c.server !== c.label ? ', ' + c.server : ''}</option>{/each}
            </select>
          </label>
          {#if r.autoPicked}<span class="note">{CHK_TEXT.pickNote(item.name)}</span>{:else if !r.savedId}<span class="note">{CHK_TEXT.pickAny}</span>{/if}
        {/if}
        {#if k === 'redis' && !item.thisPc}
          <div class="redis-edit" data-fix-editor="redis" role="group" aria-label={FIX_TITLE.redis}>
            <span class="note">{r.askAddress ? CHK_TEXT.redisAsk : FIX_TEXT.redisIntro}</span>
            <div class="addr-fields">
              <label>{CHK_TEXT.redisHost}<input type="text" name="redis-host" autocomplete="off" spellcheck="false" bind:this={hostInput} value={typed.host !== '' ? typed.host : (r.knownHost ?? '')} oninput={(e) => typeAddr({ host: e.currentTarget.value })} /></label>
              <label class="port">{CHK_TEXT.redisPort}<input type="text" name="redis-port" inputmode="numeric" autocomplete="off" value={typed.port} oninput={(e) => typeAddr({ port: e.currentTarget.value })} /></label>
              <label>{CHK_TEXT.redisPasswordLabel}<input type="password" name="db-cred-redis" autocomplete="new-password" bind:value={redisPw} aria-describedby={uid + '-pw'} /></label>
            </div>
            <span class="note" id={uid + '-pw'}>{CHK_TEXT.redisPasswordNote}</span>
          </div>
        {/if}
      </CheckConnection>
    {/each}
  </div>
</section>

{#if sqlOpen}
  <Drawer title={FIX_TITLE.sql} titleId={uid + '-sql-title'} intro={FIX_TEXT.sqlIntro(item.name)} closeLabel={FIX_TEXT.closeLabel('sql')} class="blackbox-fix" stacked fixEditor="sql" focusOnOpen onClose={sqlClosed}>
    <SqlConnectionForm prefillServer={sqlServer} onSaved={sqlSaved} onCancel={sqlClosed} />
  </Drawer>
{/if}
{#if noteKind}
  <Drawer title={FIX_TITLE[noteKind]} titleId={uid + '-note-title'} closeLabel={FIX_TEXT.closeLabel(noteKind)} class="blackbox-fix" stacked fixEditor={noteKind} focusOnOpen onClose={noteClosed}>
    <p class="note-body" data-fix-note>{FIX_TEXT.noteThisPc(noteKind)}</p>
    <button type="button" class="secondary-button" data-fix-note-close onclick={noteClosed}>{FIX_TEXT.close}</button>
  </Drawer>
{/if}

<style>
  .conns { display: grid; gap: 10px; margin-top: 18px; padding-top: 14px; border-top: 1px solid var(--line); }
  .head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 10px; }
  .head :global(button) { white-space: nowrap; flex: none; }
  h3 { margin: 0; font-size: var(--fs-5, 15px); font-weight: 600; }
  .note { margin: 0; color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .note-body { margin: 12px 0; line-height: 1.5; }
  .summary { margin: 0; font-size: 13px; font-weight: 600; }
  .summary:empty { display: none; }
  .rows { display: grid; gap: var(--space-3, 12px); }
  .redis-edit { display: grid; gap: 6px; }
  .pick, .addr-fields label { display: grid; gap: 2px; font-size: 12px; color: var(--text-2); }
  .pick select, .addr-fields input { font: inherit; color: var(--text); background: var(--surface); border: 1px solid var(--control-line, var(--line)); border-radius: var(--radius-sm, 6px); padding: 6px 8px; min-height: 34px; max-width: 100%; box-sizing: border-box; }
  .addr-fields { display: flex; flex-wrap: wrap; gap: 8px; }
  .addr-fields label { flex: 1 1 180px; }
  .addr-fields .port { flex: 0 0 90px; }
  .addr-fields input:focus-visible, .pick select:focus-visible { outline: 2px solid var(--focus, var(--accent)); outline-offset: 2px; }
</style>
