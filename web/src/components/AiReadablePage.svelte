<script lang="ts">
  // "Let the AI agent read this" (BL-1007), after docs/prototypes/ai-readable-mark. Every saved MongoDB connection with a switch. The switch
  // changes nothing until Windows says yes: the app starts its elevated helper, and what is shown afterwards is read back from the key keeper.
  // Every name from outside is drawn as plain text.
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api';
  import { AI_STATUS_WORDS, ageWords, atWords, isAllowed, needsYou, plainName, plural, readLabel, scopeWords, type AiDraft, type AiList } from '../lib/aiReadable';
  import { aiReadableView } from '../lib/aiReadableView.svelte';
  import { startNewConnection } from '../lib/appState.svelte';
  import AiReadableDialog from './AiReadableDialog.svelte';
  import AiReadableTurnOn from './AiReadableTurnOn.svelte';
  import AiReadableIcon from './AiReadableIcon.svelte';

  let list = $state<AiList | null>(null);
  let loadError = $state('');
  let denied = $state(false);
  let justOff = $state('');
  let filter = $state<'all' | 'on' | 'need' | 'off'>('all');
  let query = $state('');
  let help = $state<Record<string, boolean>>({});
  let detail = $state<Record<string, boolean>>({});
  let dialog = $state<{ id: string; mode: 'allow' | 'take' } | null>(null);
  let turningOn = $state(false);
  let opener: HTMLElement | null = null;
  const drafts = new Map<string, AiDraft>();
  let root = $state<HTMLElement>();

  async function load() {
    try {
      list = await api.aiReadable();
      loadError = '';
    } catch (error) {
      loadError = error instanceof Error ? error.message : 'The list could not be read.';
    }
    return list;
  }
  onMount(() => { void load().then(() => tick()).then(() => root?.querySelector<HTMLElement>('h1')?.focus()); });

  const rows = $derived(list?.connections ?? []);
  // "busy" may carry what was read a moment ago: it is shown, and nothing can be changed.
  const known = $derived(list?.state === 'ok' || (list?.state === 'busy' && rows.some((r) => r.status !== 'unk')));
  const onCount = $derived(rows.filter((r) => r.status === 'on').length);
  const needing = $derived(rows.filter(needsYou));
  const full = $derived(!!list && rows.filter(isAllowed).length >= list.limit);
  const locked = $derived(list?.state !== 'ok' || denied || !!list?.turnOn);

  const TURN_ON = 'Turn on for this PC';
  type Banner = { tone: 'bad' | 'warn'; title: string; text: string; action?: string };
  const banner = $derived.by<Banner | null>(() => {
    if (!list) return null;
    switch (list.state) {
      case 'down': return { tone: 'bad', title: 'The key keeper is not running', text: 'Nobody can see or change these. The AI agent is refused meanwhile.', action: 'Check again' };
      case 'unreadable': return { tone: 'bad', title: 'The stored choices cannot be read', text: 'The AI agent is refused for everything.', action: 'Check again' };
      case 'old': return { tone: 'warn', title: 'Update Unravis to use this', text: 'The key keeper here is older than this window. Nothing changed.', action: 'Check again' };
      case 'nokeeper': if (list.turnOn) return { tone: 'warn', title: 'Not turned on for this PC', text: 'Unravis is installed just for you, so the AI agent reads nothing.', action: TURN_ON };
        return { tone: 'warn', title: 'Needs the install for everyone', text: 'This install has no key keeper, so the AI agent reads nothing.' };
      case 'busy': return { tone: 'warn', title: 'Wait a few seconds', text: 'The choices were read a moment ago.', action: 'Refresh' };
      case 'demo': return { tone: 'warn', title: 'Demo data', text: 'Allowing is off in the demo.' };
    }
    if (list.turnOn) return { tone: 'warn', title: 'This is your own copy of Unravis', text: 'Make changes in the copy installed for this PC.', action: TURN_ON };
    if (denied) return { tone: 'warn', title: 'Your account cannot change this', text: 'Ask an administrator of this PC. You can still look.' };
    if (full) return { tone: 'warn', title: `${list.limit} connections are allowed, the most possible`, text: 'Turn one off before allowing another.' };
    if (!rows.length) return { tone: 'warn', title: 'No MongoDB connections saved', text: 'Add one first. It will appear here.', action: '+ MongoDB' };
    return null;
  });

  const shown = $derived(rows.filter((r) => (filter === 'all' || (filter === 'on' && r.status === 'on') || (filter === 'need' && needsYou(r)) || (filter === 'off' && r.status === 'off'))
    && r.label.toLowerCase().includes(query.toLowerCase())));
  const filters = $derived([['all', 'All', rows.length], ['on', 'AI can read', onCount], ['need', 'Needs you', needing.length], ['off', 'Off', rows.filter((r) => r.status === 'off').length]] as const);

  function open(id: string, mode: 'allow' | 'take', event: Event) {
    opener = event.currentTarget as HTMLElement;
    justOff = '';
    dialog = { id, mode };
  }
  async function closed() {
    const id = dialog?.id;
    dialog = null;
    await tick();
    const back = opener?.isConnected ? opener : root?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id ?? '')}"] button`) ?? root?.querySelector<HTMLElement>('h1');
    back?.focus();
  }
  function bannerAction(action: string) {
    if (action === TURN_ON) turningOn = true;
    else if (action === '+ MongoDB') { aiReadableView.close(); startNewConnection(); }
    else void load();
  }
</script>

<div class="ai-page" bind:this={root} data-testid="ai-readable-page">
  <button type="button" class="link" data-ai-close onclick={() => aiReadableView.close()}>Close</button>
  <h1 tabindex="-1">Saved connections <button type="button" class="q" aria-label="Who can change this?" aria-expanded={!!help.who} onclick={() => (help.who = !help.who)}>?</button></h1>
  {#if help.who}<div class="help">Only an administrator of this PC can change it. Windows asks each time, on and off. A background service, the key keeper, keeps the choice and passwords. The AI agent cannot switch itself on.</div>{/if}

  {#if loadError}<div class="banner bad" role="alert"><AiReadableIcon name="off" /><div><p><b>{loadError}</b></p><button type="button" class="btn" onclick={() => void load()}>Check again</button></div></div>{/if}
  {#if !list && !loadError}<p class="note" role="status">Reading the saved connections…</p>{/if}
  {#if banner}
    <div class="banner {banner.tone}" role={banner.tone === 'bad' ? 'alert' : 'status'} data-state={list?.state}>
      <AiReadableIcon name={banner.tone === 'bad' ? 'off' : 'stale'} />
      <div><p><b>{banner.title}</b></p><p>{banner.text}</p>{#if banner.action}<button type="button" class="btn" onclick={() => bannerAction(banner.action!)}>{banner.action}</button>{/if}</div>
    </div>
  {/if}

  {#if rows.length}
    <section class="hero" aria-label="Summary">
      {#if !known}<div class="count"><strong>?</strong><span>What the AI agent can read is not known.</span></div>
      {:else}
        <div class="count"><strong>{onCount}</strong><span>of {plural(rows.length, 'connection')}: AI can read</span></div>
        <div class="bar" aria-hidden="true">{#each rows as r (r.id)}<i class={r.status}></i>{/each}</div>
        {#if needing.length === 1 && !locked}
          <div class="next need"><AiReadableIcon name="stale" /><span><bdi>{plainName(needing[0].label || 'A connection that was removed')}</bdi> needs you.</span>
            <button type="button" class="primary" onclick={(e) => open(needing[0].id, needing[0].status === 'orphan' ? 'take' : 'allow', e)}>{needing[0].status === 'orphan' ? 'Take it away' : 'Allow again'}</button></div>
        {:else if needing.length}<div class="next need"><AiReadableIcon name="stale" /><span>{needing.length} {needing.length === 1 ? 'needs' : 'need'} you.</span></div>
        {:else}<div class="next"><AiReadableIcon name={onCount ? 'ok' : 'off'} /><span>{onCount ? 'Nothing needs you.' : locked ? 'Nothing is shared.' : 'Nothing is shared. Flip a switch to start.'}</span></div>{/if}
      {/if}
    </section>
  {/if}

  {#if rows.length >= 7}
    <div class="tools">
      <input type="search" placeholder="Find a connection" aria-label="Find a connection" autocomplete="off" bind:value={query} />
      <div class="seg" role="group" aria-label="Show">{#each filters as [key, label, n] (key)}<button type="button" aria-pressed={filter === key} onclick={() => (filter = key)}>{label} {n}</button>{/each}</div>
    </div>
  {/if}

  <ul class="rows" aria-label="Saved connections">
    {#each shown as r (r.id)}
      {@const off = locked || (full && r.status !== 'on')}
      {@const name = plainName(r.label || 'A connection that was removed')}
      <li class="row {r.status}" data-row={r.id}>
        <div>
          <div class="name"><bdi>{name}</bdi></div>
          <div class="sub">MongoDB{#if r.user}{' · user '}<bdi>{plainName(r.user)}</bdi>{/if}</div>
          <div class="meta"><span class="chip {r.status}"><AiReadableIcon name={r.status} />{AI_STATUS_WORDS[r.status]}</span>{#if isAllowed(r)}<span class="sub" data-ai-scope>{scopeWords(r)}</span>{/if}</div>
        </div>
        <div>
          {#if r.status === 'orphan'}<button type="button" class="btn" disabled={locked} onclick={(e) => open(r.id, 'take', e)}>Take it away</button>
          {:else if r.status !== 'unk'}
            <button type="button" role="switch" class="sw" aria-checked={r.status === 'on'} disabled={off} aria-label={'Let the AI agent read this: ' + name} onclick={(e) => open(r.id, r.status === 'on' ? 'take' : 'allow', e)}><span>Let the AI agent read this</span><span class="track" aria-hidden="true"></span></button>
          {/if}
          {#if denied && r.status !== 'unk'}<div class="why">Administrators only</div>{:else if full && r.status === 'off'}<div class="why">Limit reached</div>{/if}
        </div>
        {#if isAllowed(r)}
          <div class="full foot">
            <span>{r.change ? `Change ${r.change} · ` : ''}{ageWords(r.markedAt)}</span><span class="grow"></span>
            {#if r.status === 'stale'}<span class="why">The saved sign-in changed.</span><button type="button" class="btn" disabled={off} onclick={(e) => open(r.id, 'allow', e)}>Allow again</button><button type="button" class="link" disabled={off} onclick={(e) => open(r.id, 'take', e)}>Take it away</button>{/if}
            {#if r.status === 'on'}<button type="button" class="link" disabled={locked} aria-label={'Change what the AI agent reads in ' + name} onclick={(e) => open(r.id, 'allow', e)}>Change</button>{/if}
            <button type="button" class="link" aria-expanded={!!detail[r.id]} onclick={() => (detail[r.id] = !detail[r.id])}>Details</button>
          </div>
          {#if detail[r.id]}
            <div class="full help">
              <b>{plural(r.databases?.length ?? 0, 'database')}</b>, collection <bdi>{plainName(r.collection ?? '')}</bdi>
              <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
              <ul class="tags" tabindex="0" aria-label="Allowed databases">{#each r.databases ?? [] as d (d)}<li><bdi>{plainName(d)}</bdi></li>{/each}</ul>
              Questions it may ask:<ul>{#each r.reads ?? [] as q (q)}<li>{readLabel(q)}</li>{/each}</ul>
              {#if r.markedAt}Allowed {atWords(r.markedAt)}.{/if}
            </div>
          {/if}
        {:else if justOff === r.id}
          <div class="full foot" role="status"><span>Turned off just now{list?.generation ? ` · change ${list.generation}` : ''}</span></div>
        {/if}
      </li>
    {/each}
    {#if !shown.length && rows.length}<li class="row"><div>Nothing matches. <button type="button" class="link" onclick={() => { filter = 'all'; query = ''; }}>Show all</button></div></li>{/if}
    {#if filter === 'all' && !query}{#each list?.notForAi ?? [] as label, i (i)}<li class="row"><div><div class="name"><bdi>{plainName(label)}</bdi></div><div class="sub">SQL Server · not for AI yet</div></div></li>{/each}{/if}
  </ul>

  <button type="button" class="link" aria-expanded={!!help.what} onclick={() => (help.what = !help.what)}>What can the agent read?</button>
  {#if help.what}
    <div class="help">
      <b>Only the questions you tick, about the databases you tick.</b>
      <ul>
        <li>It cannot write its own queries or change data.</li>
        <li>It never gets passwords, addresses, user names, message contents or raw records.</li>
        <li>It does see controller and action names, results, times and sizes.</li>
        <li>New databases are never added by themselves.</li>
        <li>At most 12 questions a minute, one at a time.</li>
        <li>The saved sign-in must be read only.</li>
        <li>MongoDB only for now.</li>
      </ul>
    </div>
  {/if}
</div>

{#if dialog && list}
  {@const target = rows.find((r) => r.id === dialog!.id)}
  {#if target}
    <AiReadableDialog row={target} mode={dialog.mode} generation={list.generation} {drafts} reload={load} onClose={() => void closed()}
      onDenied={() => (denied = true)} onOff={(id) => (justOff = id)} />
  {/if}
{/if}

{#if turningOn}
  <AiReadableTurnOn onClose={() => { turningOn = false; void load().then(() => tick()).then(() => root?.querySelector<HTMLElement>('.banner button')?.focus()); }} />
{/if}

<style>
  /* The page brings its own margins, as its prototype does. */
  :global(.stage:has(> .stage-inner > .ai-page)) { padding: 0; }
  .ai-page { width: 100%; max-width: 800px; box-sizing: border-box; margin: 0 auto; padding: 28px 16px 56px; font-size: 14px; line-height: 1.45; }
  h1 { font-size: 13px; margin: 0 0 10px; color: var(--text-2); font-weight: 600; letter-spacing: .08em; text-transform: uppercase; }
  .btn, .primary, .link { min-height: 36px; padding: 6px 14px; border-radius: 4px; background: transparent; border: 1px solid var(--control-line); }
  .btn:hover:not(:disabled) { background: var(--surface-2); }
  .primary { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); font-weight: 600; display: inline-flex; gap: 8px; align-items: center; justify-content: center; }
  .link { border-color: transparent; color: var(--accent); padding: 6px 2px; text-decoration: underline; text-underline-offset: 3px; }
  .q { width: 24px; height: 24px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; font-size: 12px; padding: 0; vertical-align: middle; }
  .help { background: var(--surface-2); border: 1px solid var(--line); border-radius: 4px; padding: 10px 14px; margin: 8px 0; font-size: 13px; }
  .help ul { margin: 6px 0 0; padding-left: 18px; }
  .help ul.tags { padding: 0; }
  .tags { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0; list-style: none; max-height: 120px; overflow: auto; }
  .tags li { border: 1px solid var(--line); border-radius: 3px; padding: 0 6px; font-size: 12px; }
  .hero { background: linear-gradient(135deg, var(--ai-tint), transparent 60%), var(--surface); border: 1px solid var(--line); border-radius: 8px; box-shadow: var(--ai-lift); padding: 22px 24px; margin-bottom: 14px; }
  .count { display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; }
  .count strong { font-size: 44px; line-height: 1; font-weight: 600; color: var(--accent); font-variant-numeric: tabular-nums; }
  .count span { font-size: 17px; }
  .bar { display: flex; gap: 3px; margin: 16px 0 0; height: 6px; }
  .bar i { flex: 1; border-radius: 3px; background: var(--line); }
  .bar i.on { background: var(--accent); }
  .bar i.stale { background: repeating-linear-gradient(90deg, var(--ai-warn) 0 6px, transparent 6px 9px); }
  .next { display: flex; flex-wrap: wrap; gap: 8px 14px; align-items: center; margin-top: 14px; color: var(--text-2); }
  .next.need { color: var(--ai-warn); }
  .banner { display: flex; gap: 12px; border: 1px solid var(--control-line); border-left-width: 4px; border-radius: 4px; background: var(--surface); padding: 12px 14px; margin: 0 0 14px; }
  /* The app's own ".banner" rules (wrap, baseline, 13px) do not apply here. */
  .banner { flex-wrap: nowrap; align-items: normal; font-size: 14px; line-height: 1.45; }
  .banner .btn { font-size: 14px; }
  .banner p:last-child { margin: 0; }
  .banner.bad { border-color: var(--bad); }
  .banner.warn { border-color: var(--ai-warn); }
  .banner p { margin: 0 0 6px; }
  .note { color: var(--text-2); }
  .tools { display: flex; flex-wrap: wrap; gap: 8px; margin: 0 0 4px; }
  .tools input { flex: 1 1 220px; font-size: 14px; background: var(--bg); border: 1px solid var(--control-line); border-radius: 4px; padding: 7px 10px; min-height: 36px; }
  .seg { display: flex; flex-wrap: wrap; gap: 4px; }
  .seg button { min-height: 36px; padding: 4px 12px; border: 1px solid var(--line); background: var(--surface); border-radius: 18px; }
  .seg button[aria-pressed="true"] { border-color: var(--accent); background: var(--ai-tint); font-weight: 600; }
  .rows { list-style: none; margin: 10px 0 18px; padding: 0; display: grid; gap: 10px; }
  .row { background: var(--surface); border: 1px solid var(--line); border-radius: 8px; padding: 16px 18px; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 16px; align-items: center; }
  .row.on { box-shadow: inset 3px 0 0 var(--accent); }
  .row.stale, .row.orphan { box-shadow: inset 3px 0 0 var(--ai-warn); }
  .name { font-weight: 600; font-size: 16px; overflow-wrap: anywhere; }
  .sub { color: var(--text-2); font-size: 12px; overflow-wrap: anywhere; }
  bdi { overflow-wrap: anywhere; }
  .meta { display: flex; flex-wrap: wrap; gap: 6px 10px; align-items: center; margin-top: 8px; }
  .chip { display: inline-flex; align-items: center; gap: 6px; border: 1px solid var(--control-line); border-radius: 12px; padding: 1px 10px; font-size: 12px; font-weight: 600; min-height: 0; color: var(--text-2); }
  .chip.on { color: var(--accent); border-color: var(--accent); background: transparent; }
  .chip.stale, .chip.orphan { color: var(--ai-warn); border-color: var(--ai-warn); border-style: dashed; }
  .chip.unk { border-style: dotted; }
  .sw { display: flex; align-items: center; gap: 12px; background: none; border: 0; padding: 6px 0; min-height: 44px; text-align: right; font-size: 13px; }
  .track { width: 52px; height: 30px; border-radius: 15px; border: 2px solid var(--control-line); position: relative; flex: none; }
  .track::after { content: ""; position: absolute; width: 18px; height: 18px; border-radius: 50%; background: var(--control-line); top: 4px; left: 4px; }
  .sw[aria-checked="true"] .track { background: var(--accent); border-color: var(--accent); }
  .sw[aria-checked="true"] .track::after { left: 26px; background: var(--accent-ink); }
  .full { grid-column: 1 / -1; }
  .foot { border-top: 1px solid var(--line); padding-top: 8px; margin-top: 6px; font-size: 12px; color: var(--text-2); display: flex; flex-wrap: wrap; gap: 4px 14px; align-items: center; }
  .grow { flex: 1; }
  .why { font-size: 12px; color: var(--ai-warn); }
  @media (max-width: 560px) {
    .ai-page { padding-top: 18px; }
    .hero { padding: 16px; }
    .count strong { font-size: 36px; }
    .row { grid-template-columns: 1fr; padding: 14px; }
    .sw { flex-direction: row-reverse; justify-content: flex-end; text-align: left; }
  }
</style>
