<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { theme } from '../lib/theme.svelte';
  import { app, conn, deleteSource, goHome, goTo, lockCases, navigation, onScopeChange, openCaseHome, openConnections, openCoverage, openGlossary, openSidePanel, panels, scope, startNewConnection } from '../lib/appState.svelte';
  import { CASE_HOME_TEXT } from '../lib/copy/caseHomeCopy';
  import { offersLock } from '../lib/masterKey';
  import { KEY_TEXT } from '../lib/copy/masterKeyCopy';
  import { MCP_TEXT } from '../lib/copy/mcpGrantsCopy';
  import { nextMenuIndex } from '../lib/wayfinding';
  import Breadcrumb from './Breadcrumb.svelte';
  import LedgerCount from './LedgerCount.svelte';
  import { ledger } from '../lib/ledgerStore.svelte';
  import TimeZoneToggle from './TimeZoneToggle.svelte';
  import { timeZone } from '../lib/timeZone.svelte';
  import { formatTime } from '../lib/time';
  import SourcePopover from './SourcePopover.svelte';
  import Eli10Toggle from './Eli10Toggle.svelte';
  import { UPD_TEXT } from '../lib/copy/updatesCopy';
  import { chipState } from '../lib/updatesPage';
  import { updates, openWhatsNew, restart } from '../lib/updateState.svelte';
  import CodeModeBadge from './CodeModeBadge.svelte';

  // The top bar: brand, the mode badge, the Sources popover, the drawer buttons and the theme toggle, on one row while they fit and wrapping to a second row from 721px when they do not.
  // Below 1100px Patterns, Ledger, Export, Import and Glossary fold into a "More" menu, together with the Explain simply switch. The depth breadcrumb sits on its own bar beneath.
  const info = $derived(app.info);
  const crumbs = $derived(navigation.crumbs);
  const referenceTime = $derived(info?.demo ? formatTime(info.now, { zone: timeZone.zone }) : '');

  let compact = $state(false);
  let menuOpen = $state(false);
  let menuWrap = $state<HTMLElement>();
  let moreButton = $state<HTMLButtonElement>();

  const drawers = [
    { id: 'patterns', label: 'Patterns', open: () => openSidePanel('patterns') },
    { id: 'ledger', label: 'Ledger', open: () => openSidePanel('ledger') },
    { id: 'export', label: 'Export', open: () => openSidePanel('export') },
    { id: 'import', label: 'Add files', open: () => openSidePanel('import') },
    { id: 'blackbox', label: 'Blackbox', open: () => openSidePanel('blackbox') },
    { id: 'servers', label: 'Servers', open: () => openSidePanel('servers') },
    { id: 'mcp', label: MCP_TEXT.open, open: () => openSidePanel('mcp') },
    { id: 'updates', label: UPD_TEXT.open, open: () => openSidePanel('updates') },
    { id: 'glossary', label: 'Glossary', open: () => openGlossary() }
  ];
  // Patterns, Ledger, Export and Import are the page's navigation; Glossary sits with the utilities at the far right.
  const navDrawers = drawers.filter(item => item.id !== 'glossary' && item.id !== 'blackbox' && item.id !== 'servers' && item.id !== 'mcp' && item.id !== 'updates');
  // Blackbox is placed before a case exists, so it is a utility: it shows on every screen, beside Glossary.
  const blackbox = drawers.find(item => item.id === 'blackbox')!;
  // Servers gets recordings and logs from a remote server onto this PC. It works before a case exists, so it is a utility beside Blackbox.
  const servers = drawers.find(item => item.id === 'servers')!;
  // AI access sits with the utilities too: approving AI programs has nothing to do with a case or an analysis.
  const mcp = drawers.find(item => item.id === 'mcp')!;
  const glossary = drawers.find(item => item.id === 'glossary')!;
  // Updates is a utility too: the version chip opens it, and the More menu lists it with What's new.
  const updatesEntry = drawers.find(item => item.id === 'updates')!;
  const whatsNewEntry = { id: 'whatsnew', label: UPD_TEXT.openWhatsNew, open: () => openWhatsNew(false) };
  const chip = $derived(chipState(updates.reply, restart.phase === 'newWindow'));
  // The analysis controls belong to the working screen. The start, unlock and set-up screens keep only the brand and the utilities.
  const working = $derived(app.screen === 'running');
  // Home leads to the start screen (the demo has no case list, so no Home there). Lock shows while a master key is set and open.
  const hasCases = $derived(!!info && (!info.demo || !!info.captureCases));
  const showHome = $derived(working && hasCases);
  const showLock = $derived(offersLock(app.lockState));
  // Case home leads back to the page of the case being worked in: its story, theories, health checks and files.
  const showCaseHome = $derived(working && !!app.activeCaseId && hasCases);
  const home = { id: 'home', label: KEY_TEXT.home, open: () => goHome() };
  const caseHome = { id: 'case-home', label: CASE_HOME_TEXT.navButton, open: () => openCaseHome() };
  const lock = { id: 'lock', label: KEY_TEXT.lock, open: () => { void lockCases(); } };
  const menuEntries = $derived([...(showHome ? [home] : []), ...(showCaseHome ? [caseHome] : []), ...(working ? navDrawers : []), blackbox, servers, mcp, updatesEntry, whatsNewEntry, glossary, ...(showLock ? [lock] : [])]);
  const isOpen = (id: string) => id === 'glossary' ? panels.glossaryOpen : panels.sidePanel === id;
  const anyOpen = $derived(drawers.some(item => isOpen(item.id)));
  const ledgerTotal = $derived(ledger.items.length);
  // The folded Ledger count stays on the More button, so it is never hidden inside a closed menu.
  const moreLabel = $derived('More' + (anyOpen ? ': a panel is open' : '') + (ledgerTotal ? ', ' + ledgerTotal + (ledgerTotal === 1 ? ' theory' : ' theories') + ' in the ledger' : ''));

  onMount(() => {
    const query = window.matchMedia('(max-width: 1099px)');
    const sync = () => { compact = query.matches; if (!compact) menuOpen = false; };
    sync();
    query.addEventListener('change', sync);
    return () => query.removeEventListener('change', sync);
  });

  // Skip link: moves focus to the main landmark without touching the address (the page uses it for its own routing).
  function skipToMain(event: MouseEvent) {
    event.preventDefault();
    const main = document.getElementById('main-content') ?? document.querySelector<HTMLElement>('main');
    if (!main) return;
    if (!main.hasAttribute('tabindex')) main.setAttribute('tabindex', '-1');
    main.focus();
    main.scrollIntoView({ block: 'start' });
  }

  const menuItems = () => [...(menuWrap?.querySelectorAll<HTMLElement>('[role="menuitem"], [role="menuitemcheckbox"]') ?? [])];
  async function toggleMenu() {
    menuOpen = !menuOpen;
    if (menuOpen) { await tick(); menuItems()[0]?.focus(); }
  }
  function closeMenu(returnFocus: boolean) { menuOpen = false; if (returnFocus) moreButton?.focus(); }
  // The drawer remembers the focused control to return to, so focus the More button first: the menu item is about to leave the page.
  function chooseDrawer(item: { open: () => void }) { closeMenu(true); item.open(); }
  function onMenuKey(event: KeyboardEvent) {
    if (event.key === 'Tab') { closeMenu(false); return; }
    const list = menuItems();
    const active = document.activeElement;
    // The Explain simply item is a native checkbox, which only Space toggles; Enter toggles it like every other menu item acts.
    if (event.key === 'Enter' && active instanceof HTMLInputElement && active.type === 'checkbox') { event.preventDefault(); active.click(); return; }
    const next = nextMenuIndex(event.key, list.indexOf(document.activeElement as HTMLElement), list.length);
    if (next != null) { event.preventDefault(); list[next].focus(); }
  }
  $effect(() => {
    if (!menuOpen) return;
    const away = (event: PointerEvent) => { if (menuWrap && !menuWrap.contains(event.target as Node)) closeMenu(false); };
    // Esc closes the menu wherever focus is, and does not also step the page up a level.
    const escape = (event: KeyboardEvent) => { if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); closeMenu(true); } };
    window.addEventListener('pointerdown', away);
    window.addEventListener('keydown', escape, true);
    return () => { window.removeEventListener('pointerdown', away); window.removeEventListener('keydown', escape, true); };
  });
</script>

<a class="skip-link" href="#main-content" onclick={skipToMain}>Skip to main content</a>
<header class="topbar">
  <div class="brand-lockup"><div class="brand-mark" aria-hidden="true"><span></span><span></span><span></span></div><span class="brand-name">Unravis</span></div>
  {#if !compact && working}
    <div class="nav-items">
      {#if showHome}<button type="button" class="header-button nav-button" title={KEY_TEXT.homeLabel} onclick={goHome}>{KEY_TEXT.home}</button>{/if}
      {#if showCaseHome}<button type="button" class="header-button nav-button" title={CASE_HOME_TEXT.navLabel} onclick={openCaseHome}>{CASE_HOME_TEXT.navButton}</button>{/if}
      {#each navDrawers as item (item.id)}
        <button type="button" class="header-button nav-button" aria-haspopup="dialog" aria-expanded={isOpen(item.id)} onclick={item.open}>{item.label}{#if item.id === 'ledger'}<LedgerCount />{/if}</button>
      {/each}
    </div>
  {/if}
  <div class="actions">
    <div class="status">
    <CodeModeBadge />
    {#if info}<span class:demo-badge={info.demo} class="mode-badge badge" title={info.demo ? 'Demo data. Reference time ' + referenceTime : 'Live mode'}>{info.demo ? 'Demo data' : 'Live mode'}</span>{/if}
    {#if info?.demo}<span class="updated-label reference"><span class="ref-full">Data reference time</span><span class="ref-short" aria-hidden="true">Ref.</span> <time>{referenceTime}</time></span>{/if}
    {#if info && !app.firstRun && working}
      <SourcePopover groups={app.connectionGroups} selectedIds={scope.query.sourceIds} total={app.sources.length} demo={info.demo} busyDelete={conn.busyDelete} sourceError={conn.sourceError} sourceSuccess={conn.sourceSuccess} savedCount={conn.recentConnections.length}
        onToggle={(id, checked) => { scope.query.sourceIds = checked ? [...scope.query.sourceIds.filter(item => item !== id), id] : scope.query.sourceIds.filter(item => item !== id); onScopeChange(); }}
        onDelete={deleteSource} onManage={() => openConnections('saved')} onAdd={startNewConnection} onCoverage={openCoverage} />
    {/if}
    </div>
    <div class="utilities">
    {#if compact}
      <div class="more" bind:this={menuWrap}>
        <button type="button" class="header-button more-button" bind:this={moreButton} aria-haspopup="menu" aria-expanded={menuOpen} aria-label={moreLabel} onclick={toggleMenu}>
          <svg viewBox="0 0 20 20" width="16" height="16" fill="currentColor" aria-hidden="true"><circle cx="4" cy="10" r="1.7"></circle><circle cx="10" cy="10" r="1.7"></circle><circle cx="16" cy="10" r="1.7"></circle></svg>
          <span class="more-label">More</span><LedgerCount />
        </button>
        {#if menuOpen}
          <ul class="more-menu" role="menu" aria-label="More" tabindex="-1" onkeydown={onMenuKey}>
            {#each menuEntries as item (item.id)}
              <li role="none"><button type="button" role="menuitem" onclick={() => chooseDrawer(item)}>{item.label}{#if item.id === 'ledger'}<LedgerCount />{/if}</button></li>
            {/each}
            <li role="none" class="menu-switch"><Eli10Toggle menu /></li>
          </ul>
        {/if}
      </div>
    {:else}
      <Eli10Toggle />
      <button type="button" class="header-button" data-tour="blackbox-button" aria-haspopup="dialog" aria-expanded={isOpen(blackbox.id)} onclick={blackbox.open}>{blackbox.label}</button>
      <button type="button" class="header-button" aria-haspopup="dialog" aria-expanded={isOpen(servers.id)} onclick={servers.open}>{servers.label}</button>
      <button type="button" class="header-button" aria-haspopup="dialog" aria-expanded={isOpen(mcp.id)} data-testid="open-mcp" onclick={mcp.open}>{mcp.label}</button>
      {#if chip.text}<button type="button" class="header-button version-chip" class:attention={chip.pip !== 'none'} aria-haspopup="dialog" aria-expanded={isOpen(updatesEntry.id)} aria-label={UPD_TEXT.chipLabel(chip.text)} data-testid="version-chip" onclick={updatesEntry.open}>{#if chip.pip !== 'none'}<span class="pip" class:busy={chip.pip === 'busy'} aria-hidden="true"></span>{/if}{chip.text}</button>{/if}
      <button type="button" class="header-button" aria-haspopup="dialog" aria-expanded={isOpen(glossary.id)} onclick={glossary.open}>{glossary.label}</button>
      {#if showLock}<button type="button" class="header-button" aria-label={KEY_TEXT.lockLabel} onclick={() => { void lockCases(); }}>{KEY_TEXT.lock}</button>{/if}
    {/if}
    <TimeZoneToggle />
    <button type="button" class="header-button theme-toggle" onclick={() => theme.cycle()} aria-label={'Theme: ' + theme.choice + '. Change theme'} title={'Theme: ' + theme.choice}>
      {#if theme.choice === 'light'}
        <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><circle cx="10" cy="10" r="3.4"></circle><path d="M10 2.5v2M10 15.5v2M2.5 10h2M15.5 10h2M4.7 4.7l1.4 1.4M13.9 13.9l1.4 1.4M4.7 15.3l1.4-1.4M13.9 6.1l1.4-1.4"></path></svg>
      {:else if theme.choice === 'dark'}
        <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" aria-hidden="true"><path d="M16.5 11.6A6.6 6.6 0 0 1 8.4 3.5a6.6 6.6 0 1 0 8.1 8.1Z"></path></svg>
      {:else}
        <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" aria-hidden="true"><circle cx="10" cy="10" r="6.6"></circle><path d="M10 3.4a6.6 6.6 0 0 1 0 13.2Z" fill="currentColor" stroke="none"></path></svg>
      {/if}
    </button>
    </div>
  </div>
</header>

{#if crumbs.length && working}
  <div class="crumbbar" inert={panels.modalOpen}>
    <Breadcrumb {crumbs} onNavigate={(crumb) => goTo(crumb.depth)} />
    {#if info?.demo}<span class="crumb-reference">Data reference time <time>{referenceTime}</time></span>{/if}
  </div>
{/if}

<style>
  /* Hidden until it has keyboard focus, then it sits over the top bar. */
  .skip-link { position: absolute; z-index: 100; left: 8px; top: -48px; padding: 8px 14px; color: var(--text); background: var(--surface-2); border: 1px solid var(--accent); border-radius: var(--radius-sm); font-size: 14px; text-decoration: none; }
  .skip-link:focus, .skip-link:focus-visible { top: 8px; outline: 2px solid var(--focus); outline-offset: 2px; }
  /* One row while it fits. From 721px a crowded bar wraps its right hand group to a second row (see the media block below) so no button is pushed off screen; at 720px and below it stays one row. */
  .topbar { flex-wrap: nowrap; gap: 12px; }
  .brand-lockup { min-width: 0; }
  .actions { margin-left: auto; display: flex; align-items: center; flex-wrap: nowrap; flex-shrink: 0; gap: 12px; }
  .actions > :global(*) { flex-shrink: 0; }
  /* Status reads as quiet text; the utilities sit apart behind one hairline. */
  .status, .utilities { display: flex; align-items: center; flex-wrap: nowrap; flex-shrink: 0; gap: 8px; }
  .status > :global(*), .utilities > :global(*) { flex-shrink: 0; }
  .utilities { gap: 4px; padding-left: 12px; border-left: 1px solid var(--line); }
  .utilities > :global(.zone-toggle) { margin: 0 4px; }
  .reference { display: none; }
  .ref-short { display: none; }
  /* Between 1200 and 1279px the label shortens to "Ref." so the bar still fits; the full words stay for screen readers. */
  @media (max-width: 1279px) {
    .ref-full { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    .ref-short { display: inline; }
  }
  /* From 721px the bar may wrap: the actions group moves to a second row, right aligned, instead of running past the edge. */
  @media (min-width: 721px) {
    .topbar { flex: 0 0 auto; flex-wrap: wrap; row-gap: 4px; padding-top: 4px; padding-bottom: 4px; }
    .actions { flex-shrink: 1; min-width: 0; flex-wrap: wrap; justify-content: flex-end; row-gap: 4px; }
    .status { flex-shrink: 1; min-width: 0; flex-wrap: wrap; }
  }
  .badge { display: none; }
  .more { position: relative; }
  .more-menu { position: absolute; z-index: 30; right: 0; top: calc(100% + 6px); min-width: 170px; margin: 0; padding: 4px; list-style: none; background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-md); box-shadow: 0 12px 32px color-mix(in srgb, var(--bg) 70%, transparent); }
  .more-menu button { display: flex; align-items: center; width: 100%; min-height: 40px; padding: 8px 12px; color: var(--text); background: transparent; border: 0; border-radius: var(--radius-sm); font-size: 14px; text-align: left; }
  .menu-switch { margin-top: 4px; padding-top: 4px; border-top: 1px solid var(--line); }
  .menu-switch > :global(.eli10-toggle) { width: 100%; min-height: 40px; padding: 8px 12px; box-sizing: border-box; color: var(--text); font-size: 14px; }
  .more-menu button:hover, .more-menu button:focus-visible { background: color-mix(in srgb, var(--text) 8%, transparent); }

  .crumbbar { position: relative; z-index: 11; flex: 0 0 auto; min-height: 36px; padding: 0 24px; display: flex; align-items: center; justify-content: flex-start; gap: 16px; background: var(--surface); border-bottom: 1px solid var(--line); }
  .crumb-reference { display: none; margin-left: auto; flex-shrink: 0; color: var(--text-2); font-size: 12px; white-space: nowrap; }

  @media (min-width: 720px) { .badge { display: inline-block; } .crumb-reference { display: inline; } }
  /* The reference time sits in the header from 1200px (the switch shortens to "Simple" below 1320px to make the room). */
  @media (min-width: 1200px) { .reference { display: inline; } .crumb-reference { display: none; } }
  @media (min-width: 1100px) {
    /* The evidence drawer is fixed at the right; keep the trail clear of it. */
    :global(.app-shell:has(.stage.with-drawer)) .crumbbar { padding-right: calc(var(--drawer-w) + 24px); }
  }
  @media (max-width: 720px) {
    .topbar { padding: 0 14px; gap: 8px; flex-wrap: nowrap; align-content: normal; }
    .actions { gap: 8px; }
    .utilities { padding-left: 8px; }
    /* "Choose sources" is the widest the Sources button gets and pushed the row 23px past a 390px window (BL-472): the group may shrink here, and the Sources label gives way with its "..." (the full text is in the button's name). */
    .actions, .status { flex-shrink: 1; min-width: 0; }
    .status > :global(.popover-wrap) { flex-shrink: 1; min-width: 0; }
    .crumbbar { position: sticky; top: var(--header-h); padding: 2px 14px; }
  }
  @media (max-width: 379px) { .more-label { display: none; } .more-button { padding: 6px 9px; } }
  /* At 320px the single row ran 35px past the edge; tighter gaps keep it inside without hiding anything. */
  @media (max-width: 359px) {
    .topbar { padding: 0 8px; gap: 4px; }
    .actions { gap: 4px; }
    .utilities { padding-left: 4px; gap: 2px; }
    .utilities > :global(.zone-toggle) { margin: 0; }
  }
  @media (max-width: 400px) {
    /* Keeps the brand mark and gives the Sources button the room; the brand name stays for screen readers. */
    .brand-name { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  }
  .version-chip { font-variant-numeric: tabular-nums; }
  .version-chip.attention { color: var(--text); border-color: var(--accent); }
  .pip { width: 8px; height: 8px; border-radius: 50%; background: var(--accent); }
  .pip.busy { animation: chip-pulse 1.2s var(--ease) infinite; }
  @keyframes chip-pulse { 50% { opacity: .35; } }
  @media (prefers-reduced-motion: reduce) { .pip.busy { animation: none; } }
</style>
