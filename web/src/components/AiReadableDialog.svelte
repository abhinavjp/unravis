<script lang="ts">
  // The steps of one change: 1 the databases, 2 the questions and a check, 3 Windows. Nothing is ticked for a new allowance. Nothing is
  // stored until the administrator says yes in Windows, and "done" is shown only after the key keeper's list says so.
  import { onMount, tick, untrack } from 'svelte';
  import { api } from '../lib/api';
  import { AI_READS, collectionsOf, isAllowed, plainName, plural, scopeWords, type AiCatalog, type AiConnection, type AiDraft, type AiList } from '../lib/aiReadable';
  import { aiReadableView } from '../lib/aiReadableView.svelte';
  import { startNewConnection } from '../lib/appState.svelte';
  import AiReadableIcon from './AiReadableIcon.svelte';

  let { row, mode, generation, drafts, reload, onClose, onDenied, onOff }: {
    row: AiConnection; mode: 'allow' | 'take'; generation: number; drafts: Map<string, AiDraft>; reload: () => Promise<AiList | null>;
    onClose: () => void; onDenied: () => void; onOff: (id: string) => void;
  } = $props();

  type Step = 'pick' | 'ask' | 'take' | 'waiting' | 'cancelled' | 'failed' | 'unknown' | 'done';
  // The connection as it was when the panel opened: a re-read must not move the ticks under the person.
  const at = untrack(() => ({ ...row, generation }));
  let step = $state<Step>(untrack(() => (mode === 'allow' ? 'pick' : 'take')));
  let dbState = $state<'loading' | 'ready' | 'error'>('loading');
  let catalog = $state<AiCatalog>({ databases: [] });
  // Ticks not yet allowed stay while the page is open: closing the panel and opening it again shows them.
  const kept = untrack(() => drafts.get(row.id));
  let col = $state(kept?.collection ?? at.collection ?? '');
  let dbs = $state<string[]>([...(kept?.databases ?? at.databases ?? [])]);
  let reads = $state<string[]>([...(kept?.reads ?? at.reads ?? [])]);
  let dbQuery = $state('');
  let onlyTicked = $state(false);
  let pasting = $state(false);
  let pasted = $state('');
  let names = $state('');
  let colHelp = $state(false);
  let namesShown = $state(false);
  let dbError = $state('');
  let readError = $state('');
  let failText = $state('');
  let dialog = $state<HTMLDialogElement>();
  let last = -1;
  let cursor = $state<string>('');
  let gone = false;

  const has = (name: string) => !!catalog.databases.find((d) => d.database === name)?.collections.includes(col);
  const picked = $derived(dbs.filter(has)); // in the order ticked, as the names are shown
  const sorted = $derived([...picked].sort()); // as stored and compared
  const visible = $derived(catalog.databases.filter((d) => d.database.toLowerCase().includes(dbQuery.toLowerCase()) && (!onlyTicked || dbs.includes(d.database))));
  const tickable = $derived(visible.filter((d) => has(d.database)));
  const cursorName = $derived(tickable.some((d) => d.database === cursor) ? cursor : tickable[0]?.database ?? '');
  const was = $derived(at.status === 'on' ? 'unchanged' : at.status === 'stale' ? 'still blocked' : 'still off');
  const title = $derived('Let the AI agent read ' + plainName(at.label));
  const diff = $derived.by(() => {
    if (!isAllowed(at)) return '';
    const before = at.databases ?? [];
    const add = picked.filter((d) => !before.includes(d)).length;
    const removed = before.filter((d) => !picked.includes(d)).length;
    const words = [add && `Adds ${add}`, removed && `removes ${removed}`].filter(Boolean).join(', ');
    return words ? words[0].toUpperCase() + words.slice(1) + '. ' : '';
  });

  $effect(() => { if (mode === 'allow' && step !== 'done') drafts.set(at.id, { collection: col, databases: [...dbs], reads: [...reads] }); });

  async function focusHeading() {
    await tick();
    const h = dialog?.querySelector<HTMLElement>('h2');
    h?.focus();
    if (dialog) dialog.scrollTop = 0;
  }
  function go(next: Step) { step = next; void focusHeading(); }

  async function loadDatabases() {
    dbState = 'loading';
    try {
      catalog = await api.aiReadableDatabases(at.id);
      if (!collectionsOf(catalog).some(([c]) => c === col)) col = collectionsOf(catalog)[0]?.[0] ?? '';
      dbState = 'ready';
    } catch {
      dbState = 'error';
    }
  }
  onMount(() => {
    dialog?.showModal();
    void focusHeading();
    if (mode === 'allow') void loadDatabases();
    return () => { gone = true; };
  });

  function toggle(name: string, on: boolean, index: number, shift: boolean) {
    const span = shift && last >= 0 ? visible.slice(Math.min(last, index), Math.max(last, index) + 1) : visible.filter((d) => d.database === name);
    const changed = span.map((d) => d.database).filter(has);
    dbs = on ? [...new Set([...dbs, ...changed])] : dbs.filter((d) => !changed.includes(d));
    last = index;
    dbError = '';
  }
  function arrows(event: KeyboardEvent) {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;
    event.preventDefault();
    const boxes = [...dialog!.querySelectorAll<HTMLInputElement>('.list input:not(:disabled)')];
    const i = boxes.indexOf(event.target as HTMLInputElement);
    const n = event.key === 'Home' ? 0 : event.key === 'End' ? boxes.length - 1 : Math.max(0, Math.min(boxes.length - 1, i + (event.key === 'ArrowDown' ? 1 : -1)));
    cursor = boxes[n].value;
    boxes[n].focus();
  }
  function applyPaste() {
    const given = [...new Set(names.split(/[\s,;]+/).filter(Boolean))];
    const good = given.filter(has);
    dbs = [...new Set([...dbs, ...good])];
    const bad = given.filter((n) => !has(n)).map(plainName);
    pasted = given.length ? `Ticked ${good.length}.` + (bad.length ? ` Not found: ${bad.slice(0, 5).join(', ')}${bad.length > 5 ? ` and ${bad.length - 5} more` : ''}.` : '') : 'Paste some names first.';
  }
  async function next() {
    if (picked.length) { go('ask'); return; }
    dbError = 'Tick at least one database';
    await tick();
    dialog?.querySelector<HTMLElement>('.list input:not(:disabled), #ai-dbq')?.focus();
  }
  async function allow() {
    if (!reads.length) { readError = 'Tick at least one question'; dialog?.querySelector<HTMLElement>('.read input')?.focus(); return; }
    await send();
  }

  const matches = (now: AiConnection | undefined) => mode === 'take'
    ? !now || now.status === 'off'
    : now?.status === 'on' && now.collection === col && JSON.stringify([...(now.databases ?? [])].sort()) === JSON.stringify(sorted) && now.reads?.length === reads.length;

  /** Reads what is stored, and says done only when it is what was asked for. */
  async function check(otherwise: Step) {
    const fresh = await reload();
    if (fresh?.state === 'ok' && matches(fresh.connections.find((c) => c.id === at.id))) {
      if (mode === 'take') onOff(at.id);
      go('done');
      drafts.delete(at.id);
    } else go(otherwise);
  }

  async function send() {
    go('waiting');
    let result: string;
    try {
      result = mode === 'take'
        ? (await api.aiReadableOff(at.id)).result
        : (await api.aiReadableAllow(at.id, { databases: sorted, collection: col, reads: AI_READS.map((r) => r[0]).filter((k) => reads.includes(k)), fingerprint: at.fingerprint ?? '', generation: at.generation })).result;
    } catch (error) {
      failText = error instanceof Error ? error.message : '';
      result = 'failed';
    }
    // The person stopped waiting: only the list behind is read again, so it shows what is true.
    if (gone) { void reload(); return; }
    if (result === 'done') await check('unknown');
    else if (result === 'cancelled') go('cancelled');
    else if (result === 'unknown') go('unknown');
    else {
      if (result === 'refused') onDenied();
      if (result === 'changed') failText = 'The saved connection or the choices changed meanwhile. Close this and look again.';
      if (result === 'old') failText = 'The key keeper here is older than this window.';
      if (result === 'refused') failText = 'This account may not change it.';
      if (result === 'full') failText = 'The most connections possible are already allowed.';
      if (result === 'unsafe') failText = 'Windows was not asked: this copy of Unravis can be changed without an administrator. Install Unravis for all users.' + (mode === 'take'
        ? ` To turn it off now, open a terminal with Run as administrator and run: unravis sources ai-readable unmark --source ${at.id}`
        : '');
      await reload();
      go('failed');
    }
  }
</script>

<dialog bind:this={dialog} aria-labelledby="ai-dlg-title" onclose={onClose} data-step={step}>
  {#snippet stepper(n: number)}
    <ol class="steps" aria-label="Steps">{#each ['1. Databases', '2. Questions', '3. Windows asks'] as label, i (label)}<li aria-current={i === n ? 'step' : undefined} class:was={i < n}>{label}</li>{/each}</ol>
  {/snippet}
  {#if step === 'pick'}
    <h2 id="ai-dlg-title" tabindex="-1">{title}</h2>
    {@render stepper(0)}
    {#if dbState === 'loading'}
      <div role="status"><p>Asking the server for its databases…</p><div class="list" aria-hidden="true"><div class="skel"></div><div class="skel"></div><div class="skel"></div></div></div>
      <div class="acts"><button type="button" class="btn end" onclick={() => dialog?.close()}>Cancel</button></div>
    {:else if dbState === 'error'}
      <div class="big" role="alert"><AiReadableIcon name="stale" /><div><p><b>Could not list the databases.</b></p><p>Nothing changed. Check the server is reachable.</p><p class="note">This could also be the wrong address or port.</p></div></div>
      <div class="acts"><button type="button" class="primary" onclick={() => void loadDatabases()}>Try again</button><button type="button" class="btn" onclick={() => { dialog?.close(); aiReadableView.close(); startNewConnection(); }}>Change the whole connection</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Cancel</button></div>
    {:else}
      <fieldset>
        <legend>Collection to read <button type="button" class="q" aria-label="What is a collection?" aria-expanded={colHelp} onclick={() => (colHelp = !colHelp)}>?</button></legend>
        {#if colHelp}<div class="help">Like one table inside each database. Audit records live in it.</div>{/if}
        <div class="pills">{#each collectionsOf(catalog) as [c, n] (c)}<label class="pill"><input type="radio" name="ai-col" value={c} bind:group={col} /><bdi>{plainName(c)}</bdi> <span class="sub">in {n}</span></label>{/each}</div>
      </fieldset>
      <fieldset aria-describedby="ai-edbs">
        <legend>Databases it may read</legend>
        <input type="search" id="ai-dbq" placeholder="Find a database" aria-label="Find a database" autocomplete="off" bind:value={dbQuery} oninput={() => (last = -1)} onkeydown={(e) => { if (e.key === 'Enter') e.preventDefault(); }} />
        <div class="bulk">
          <b aria-live="polite">{picked.length} of {catalog.databases.length} ticked</b>
          <button type="button" class="link" disabled={!tickable.length} onclick={() => { dbs = [...new Set([...dbs, ...tickable.map((d) => d.database)])]; dbError = ''; }}>Tick all {tickable.length}{dbQuery || onlyTicked ? ' shown' : ''}</button>
          <button type="button" class="link" onclick={() => (dbs = [])}>Clear</button>
          <button type="button" class="link" onclick={() => (onlyTicked = !onlyTicked)}>{onlyTicked ? 'Show all' : 'Show ticked'}</button>
          <button type="button" class="link" aria-expanded={pasting} onclick={() => (pasting = !pasting)}>Paste names</button>
        </div>
        {#if pasting}<div><textarea rows="3" aria-label="Database names, one per line or comma" placeholder="One per line, or commas" bind:value={names}></textarea><button type="button" class="btn" onclick={applyPaste}>Tick these</button> <span class="note" role="status">{pasted}</span></div>{/if}
        <ul class="list" aria-label="Databases. Arrow keys move, Space ticks.">
          {#each visible as d, i (d.database)}
            {@const ok = has(d.database)}
            <li><label><input type="checkbox" value={d.database} checked={ok && dbs.includes(d.database)} disabled={!ok} tabindex={d.database === cursorName ? 0 : -1}
              onkeydown={arrows} onclick={(e) => { cursor = d.database; toggle(d.database, e.currentTarget.checked, i, e.shiftKey); }} /><bdi>{plainName(d.database)}</bdi>{#if !ok}<small>no <bdi>{plainName(col)}</bdi></small>{/if}</label></li>
          {:else}<li class="none">No database matches.</li>{/each}
        </ul>
        <span class="err" id="ai-edbs" role="alert">{dbError}</span>
      </fieldset>
      <div class="dock"><div class="acts"><button type="button" class="primary" onclick={() => void next()}>Next: questions</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Cancel</button></div></div>
    {/if}
  {:else if step === 'ask'}
    <h2 id="ai-dlg-title" tabindex="-1">{title}</h2>
    {@render stepper(1)}
    <fieldset aria-describedby="ai-ereads">
      <legend>Questions it may ask</legend>
      <div class="bulk"><button type="button" class="link" onclick={() => { reads = AI_READS.map((r) => r[0]); readError = ''; }}>Tick all eight</button><button type="button" class="link" onclick={() => (reads = [])}>Clear</button></div>
      {#each [false, true] as single (single)}
        <div class="group">{single ? 'Shows single requests' : 'Summaries'}</div>
        {#each AI_READS.filter((r) => r[2] === single) as [key, label] (key)}<label class="read"><input type="checkbox" value={key} bind:group={reads} onchange={() => (readError = '')} />{label}</label>{/each}
      {/each}
      <span class="err" id="ai-ereads" role="alert">{readError}</span>
    </fieldset>
    <div class="dock">
      <div class="sum">{plural(picked.length, 'database')} · {reads.length} of 8 questions</div>
      <div class="note">{diff}From <bdi>{plainName(col)}</bdi> only. <button type="button" class="link" aria-expanded={namesShown} onclick={() => (namesShown = !namesShown)}>Check the names</button></div>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      {#if namesShown}<div class="help"><ul class="tags" tabindex="0" aria-label="Databases you ticked">{#each picked as d (d)}<li><bdi>{plainName(d)}</bdi></li>{/each}</ul></div>{/if}
      <div class="acts"><button type="button" class="primary" onclick={() => void allow()}><AiReadableIcon name="shield" /> Allow (Windows will ask)</button><button type="button" class="btn" onclick={() => go('pick')}>Back</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Cancel</button></div>
    </div>
  {:else if step === 'take'}
    <h2 id="ai-dlg-title" tabindex="-1">Stop the AI agent reading <bdi>{plainName(at.label || 'A connection that was removed')}</bdi>?</h2>
    <p>{plural(at.databases?.length ?? 0, 'database')} closed from its next question. Your saved connection stays.</p>
    <div class="acts"><button type="button" class="primary" onclick={() => void send()}><AiReadableIcon name="shield" /> Turn off (Windows will ask)</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Keep it</button></div>
  {:else if step === 'waiting'}
    <h2 id="ai-dlg-title" tabindex="-1">Waiting for Windows</h2>
    {#if mode === 'allow'}{@render stepper(2)}{/if}
    <div class="big" role="status"><AiReadableIcon name="shield" /><div><p>Say <b>Yes</b> in the Windows box.</p><p class="note">No box? Look for a flashing icon on the taskbar.</p></div></div>
    <div class="acts"><button type="button" class="btn" onclick={() => dialog?.close()}>Stop waiting</button></div>
  {:else if step === 'cancelled' || step === 'failed'}
    <h2 id="ai-dlg-title" tabindex="-1">{step === 'cancelled' ? 'Nothing changed' : 'Not saved'}</h2>
    <div class="big" role="alert"><AiReadableIcon name={step === 'cancelled' ? 'off' : 'stale'} /><div>
      {#if step === 'cancelled'}<p>Windows did not get a yes. Access is {was}.</p><p class="note">It needs an administrator's approval or password.</p>
      {:else}<p>{failText || 'The key keeper could not save.'} Access is {was}.</p><p class="note">Your ticks are kept.</p>{/if}
    </div></div>
    <div class="acts"><button type="button" class="primary" onclick={() => void send()}>{step === 'cancelled' ? 'Ask Windows again' : 'Try again'}</button>{#if mode === 'allow'}<button type="button" class="btn" onclick={() => go('ask')}>Back to the choices</button>{/if}<button type="button" class="btn end" onclick={() => dialog?.close()}>Close</button></div>
  {:else if step === 'unknown'}
    <h2 id="ai-dlg-title" tabindex="-1">Not sure it was saved</h2>
    <div class="big" role="alert"><AiReadableIcon name="unk" /><div><p>The helper stopped before answering. Check what was stored.</p></div></div>
    <div class="acts"><button type="button" class="primary" onclick={() => void check('failed')}>Check again</button><button type="button" class="btn end" onclick={() => dialog?.close()}>Close</button></div>
  {:else}
    <h2 id="ai-dlg-title" tabindex="-1">{mode === 'allow' ? 'The AI agent can read it' : 'The AI agent cannot read it'}</h2>
    <div class="big" role="status"><AiReadableIcon name="ok" /><div><p data-ai-scope={mode === 'allow' ? '' : undefined}>{mode === 'allow' ? scopeWords(row) : 'Turned off'}</p><p class="note">{(mode === 'allow' ? row.change : generation) ? `Change ${mode === 'allow' ? row.change : generation} · ` : ''}just now. Read back from the key keeper.</p></div></div>
    <div class="acts"><button type="button" class="primary" onclick={() => dialog?.close()}>Done</button></div>
  {/if}
</dialog>

<style>
  dialog { width: min(600px, calc(100vw - 16px)); max-height: calc(100dvh - 16px); overflow: auto; background: var(--surface); color: var(--text); border: 1px solid var(--control-line); border-radius: 8px; box-shadow: var(--ai-lift); padding: 22px; font-size: 14px; line-height: 1.45; }
  dialog::backdrop { background: var(--ai-scrim); }
  h2 { font-size: 18px; margin: 0 0 12px; line-height: 1.3; letter-spacing: normal; }
  h2:focus { outline: none; }
  bdi { overflow-wrap: anywhere; }
  .btn, .primary, .link { min-height: 36px; padding: 6px 14px; border-radius: 4px; background: transparent; border: 1px solid var(--control-line); }
  .btn:hover:not(:disabled) { background: var(--surface-2); }
  .primary { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 600; display: inline-flex; gap: 8px; align-items: center; justify-content: center; }
  .link { border-color: transparent; color: var(--accent); padding: 6px 2px; text-decoration: underline; text-underline-offset: 3px; }
  .q { width: 24px; height: 24px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; font-size: 12px; padding: 0; vertical-align: middle; }
  .help { background: var(--surface-2); border: 1px solid var(--line); border-radius: 4px; padding: 10px 14px; margin: 8px 0; font-weight: 400; font-size: 13px; }
  .help ul { margin: 6px 0 0; padding-left: 18px; }
  .help ul.tags { padding: 0; }
  .tags { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0; list-style: none; max-height: 120px; overflow: auto; }
  .tags li { border: 1px solid var(--line); border-radius: 3px; padding: 0 6px; font-size: 12px; }
  .steps { display: flex; gap: 8px; margin: 0 0 14px; padding: 0; list-style: none; font-size: 12px; color: var(--text-2); }
  .steps li { flex: 1; border-top: 3px solid var(--line); padding-top: 6px; }
  .steps li[aria-current] { border-color: var(--accent); color: var(--text); font-weight: 600; }
  .steps li.was { border-color: var(--accent); }
  input[type="search"], textarea { width: 100%; background: var(--bg); color: var(--text); font: inherit; border: 1px solid var(--control-line); border-radius: 4px; padding: 7px 10px; min-height: 36px; }
  input[type="checkbox"], input[type="radio"] { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); flex: none; }
  input[type="checkbox"]:disabled { opacity: 1; }
  .err { color: var(--bad); font-size: 13px; display: block; margin: 4px 0; }
  .err:empty { display: none; }
  fieldset { border: 0; margin: 0 0 12px; padding: 0; min-width: 0; }
  legend { font-weight: 600; padding: 0; margin-bottom: 6px; }
  .pills { display: flex; flex-wrap: wrap; gap: 6px; }
  .pill { display: flex; gap: 8px; align-items: center; border: 1px solid var(--line); border-radius: 4px; padding: 6px 10px; min-height: 36px; cursor: pointer; }
  .pill:has(:checked) { border-color: var(--accent); background: var(--ai-tint); }
  .sub, .note { color: var(--text-2); font-size: 12px; }
  .note { margin: 8px 0; }
  .bulk { display: flex; flex-wrap: wrap; gap: 2px 12px; align-items: center; margin: 4px 0; }
  .bulk b { margin-right: auto; font-variant-numeric: tabular-nums; }
  .list { border: 1px solid var(--line); border-radius: 4px; max-height: min(280px, 34dvh); overflow: auto; margin: 0; padding: 0; list-style: none; }
  .list label { display: flex; gap: 10px; align-items: center; min-height: 36px; padding: 4px 10px; border-bottom: 1px solid var(--line); cursor: pointer; user-select: none; }
  .list li:last-child label { border: 0; }
  .list label:has(:checked) { background: var(--ai-tint); }
  .list label:has(:disabled) { color: var(--text-2); cursor: not-allowed; }
  .list small { margin-left: auto; color: var(--text-2); white-space: nowrap; }
  .list .none { padding: 14px; color: var(--text-2); }
  .skel { height: 36px; border-bottom: 1px solid var(--line); background: var(--surface-2); }
  .group { font-size: 12px; color: var(--text-2); margin: 10px 0 4px; }
  .read { display: flex; gap: 10px; align-items: center; min-height: 36px; padding: 4px 10px; border: 1px solid var(--line); border-radius: 4px; margin-bottom: 4px; cursor: pointer; }
  .read:has(:checked) { border-color: var(--accent); background: var(--ai-tint); }
  .dock { position: sticky; bottom: -22px; background: var(--surface); border-top: 1px solid var(--line); margin: 12px -22px -22px; padding: 10px 22px 16px; }
  .sum { font-weight: 600; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 10px; }
  .acts .end { margin-left: auto; }
  .big { display: flex; gap: 14px; align-items: flex-start; }
  .big :global(svg.ic) { width: 32px; height: 32px; }
  .big p { margin: 0 0 6px; }
  @media (max-width: 560px) {
    dialog { padding: 16px; }
    .dock { margin: 12px -16px -16px; padding: 10px 16px 12px; bottom: -16px; }
    .acts > button { flex: 1 1 auto; }
    .acts .end { margin-left: 0; }
  }
</style>
