<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { openSidePanel } from '../../lib/appState.svelte';
  import { blackboxApi, type BlackboxItem, type ThisPc } from '../../lib/blackbox';
  import { recordedBy, type DatabaseKind } from '../../lib/blackboxCaseCard';
  import { addGuard } from '../../lib/wizardGuards.svelte';
  import { holdsUnsavedInput, snapshotFields } from '../../lib/wizardGuards';
  import ConfirmAsk from './ConfirmAsk.svelte';
  import { wizard } from '../../lib/wizard.svelte';
  import { sourcesView, removeChosen } from '../../lib/wizardSources.svelte';
  import { sourceKey, FILE_KINDS } from '../../lib/wizardSources';
  import { groupOf } from '../../lib/discover';
  import { releaseOrphanFiles } from '../../lib/wizardFiles.svelte';
  import { railGroups, connectPrefill, addedLine } from '../../lib/sourceWizard';
  import { DISCOVER_TEXT } from '../../lib/copy/discoverCopy';
  import { kindLabel } from '../../lib/copy/wizardSourcesCopy';
  import { WIZ } from '../../lib/copy/sourceWizardCopy';
  import { FILES_TEXT, dropUnreadableText } from '../../lib/copy/fileKindsCopy';
  import { filesFromDrop } from '../../lib/dropEntries';
  import MongoClassify from '../wizard/MongoClassify.svelte';
  import SqlServerForm from '../wizard/SqlServerForm.svelte';
  import ReachableCheck from '../wizard/ReachableCheck.svelte';
  import ImportFilesPanel from '../wizard/ImportFilesPanel.svelte';
  import SourceTagRow from '../wizard/SourceTagRow.svelte';
  import AddAnotherDay from '../sources/AddAnotherDay.svelte';
  import FindOnPc from './FindOnPc.svelte';
  import { setImportSeed } from '../../lib/components/importPopup/importSeed';
  import BlackboxCard from './BlackboxCard.svelte';

  // The one "Add sources" step, for a new case and for an open one. Left: what is already chosen, grouped by type. Right: pick a kind, fill
  // its short card, come back to the list. Nothing is read here: the last button of the wizard does the reading.
  let { adding = false, caseId = '', closed = false, closedNote = WIZ.closedCase, existing = [], onFiles }: { adding?: boolean; caseId?: string; closed?: boolean; closedNote?: string; existing?: Array<{ kind: string; label: string }>; onFiles?: () => void } = $props();

  type Card = '' | 'pc' | 'mongo' | 'sql' | 'redis' | 'files' | 'blackbox' | 'another';
  let card = $state<Card>('');
  let heading = $state<HTMLHeadingElement>();
  let dropNote = $state('');
  let cardEl = $state<HTMLDivElement>();
  let seed = $state<{ files: File[]; folder: boolean; says: string[] } | undefined>();
  let from = $state('');
  let connected = $state<string[]>([]);
  // Typed or ticked input of the open card that is not added yet. Only the fact that it exists is kept (addGuard.entryDirty), never what it holds.
  let touched = new WeakSet<Element>();
  let askLeave = $state(false);
  // The Files card is left out: what it stages is kept for the whole draft (wizardStaging), so leaving it loses nothing.
  const holdsInput = (): boolean => card !== '' && card !== 'files' && !!cardEl && holdsUnsavedInput(snapshotFields(cardEl, touched));
  function track(event: Event) {
    if (event.target instanceof Element) touched.add(event.target);
    addGuard.entryDirty = holdsInput();
  }
  function clearEntry() { touched = new WeakSet(); addGuard.entryDirty = false; askLeave = false; }
  $effect(() => () => { addGuard.entryDirty = false; });

  // Which Blackbox, if any, records the same kind of database the tile adds to the case (BBFLOW-4). A failed look just shows no line.
  let recorders = $state<BlackboxItem[]>([]);
  let recorderPc = $state<ThisPc | null>(null);
  onMount(() => {
    void (async () => {
      try { recorders = (await blackboxApi.list()).items; } catch { /* the tile line is optional */ }
      try { recorderPc = await blackboxApi.thisPc(); } catch { /* the tile line is optional */ }
    })();
  });
  const alsoBy = (kind: DatabaseKind): string | null => recordedBy(kind, recorders, recorderPc);

  const tiles: Array<{ id: Exclude<Card, ''>; name: string; sub: string; line?: string; also?: string | null; badge?: string }> = $derived([
    { id: 'pc', ...WIZ.tiles.pc }, { id: 'mongo', ...WIZ.tiles.mongo, also: alsoBy('mongo') }, { id: 'sql', ...WIZ.tiles.sql, also: alsoBy('sql') }, { id: 'redis', ...WIZ.tiles.redis, also: alsoBy('redis') },
    { id: 'files', ...WIZ.tiles.files }, { id: 'blackbox', ...WIZ.tiles.blackbox },
    ...(adding ? [{ id: 'another' as const, ...WIZ.tiles.another }] : [])
  ]);

  // "N added" on a tile: how many of the chosen sources came from that kind of card.
  const addedOf = (id: Exclude<Card, ''>): number => {
    const kinds: Record<string, string[]> = { mongo: ['mongo-database'], sql: ['sql-server'], redis: ['redis'], files: [...FILE_KINDS], blackbox: ['blackbox'] };
    return wizard.sources.filter((s) => (kinds[id] ?? []).includes(s.kind)).length;
  };
  const titleOf = (s: { kind: string; ref: string }): string => {
    if (s.kind !== 'discover') return kindLabel(s.kind);
    const f = sourcesView.findings.find((x) => x.id === s.ref);
    return f ? DISCOVER_TEXT.groups[groupOf(f)] : kindLabel('discover');
  };
  const groups = $derived(railGroups(wizard.sources, titleOf));
  // One confirmation line after any add, whatever the kind. It stays until the list changes again; a removal clears it.
  let addedNote = $state('');
  let seenKeys: string[] = wizard.sources.map((s) => sourceKey(s));
  $effect(() => {
    const now = wizard.sources.map((s) => ({ key: sourceKey(s), kind: s.kind, label: s.label || s.ref }));
    const line = addedLine(seenKeys, now, WIZ.added);
    addedNote = line;
    // What was typed in the open card has just been added: it is saved, not lost. (The local, not addedNote: reading it back would re-run this effect.)
    if (line !== '') clearEntry();
    seenKeys = now.map((n) => n.key);
  });
  const existingGroups = $derived(railGroups(existing.map((e) => ({ ...e, ref: e.label })), (e) => kindLabel(e.kind)));

  async function back() { clearEntry(); card = ''; dropNote = ''; seed = undefined; await tick(); heading?.focus(); }
  // The person's own "Back to the list" asks first when the card holds typed input; a card that finished by itself goes back without asking.
  function askBack() { if (holdsInput()) askLeave = true; else void back(); }
  async function open(c: Card, finding = '', dropped?: { files: File[]; folder: boolean; says: string[] }) {
    // On a case that exists, files go through the one Add files pop-up (it checks them with the server first). The new-case wizard has no case yet, so it stages them here.
    if (c === 'files' && adding && onFiles) { if (dropped) setImportSeed(dropped.files); onFiles(); return; }
    clearEntry(); seed = dropped; card = c; dropNote = ''; from = finding; await tick(); cardEl?.focus(); }
  function leaveForm() { clearEntry(); from = ''; card = 'pc'; }
  function markConnected() { if (from !== '' && !connected.includes(from)) connected = [...connected, from]; }
  function connectedDone() { if (from !== '' && !connected.includes(from)) connected = [...connected, from]; clearEntry(); from = ''; card = 'pc'; }
  async function drop(event: DragEvent) {
    event.preventDefault();
    if (closed) return;
    const transfer = event.dataTransfer;
    if (!transfer) return;
    // Taken now: the browser clears the drop's items as soon as this handler yields.
    const items = Array.from(transfer.items ?? []);
    const plain = Array.from(transfer.files ?? []);
    const dropped = await filesFromDrop(items, plain);
    // A slow folder read must not override a card the person opened meanwhile, or a case that closed.
    if (closed || card !== '') return;
    if (dropped.files.length === 0) { dropNote = dropped.unreadable > 0 ? dropUnreadableText(dropped.unreadable) : FILES_TEXT.dropNoFiles; return; }
    const says: string[] = [];
    if (dropped.tooMany) says.push(FILES_TEXT.dropTruncated);
    if (dropped.tooDeep) says.push(FILES_TEXT.dropTooDeep);
    if (dropped.unreadable > 0) says.push(dropUnreadableText(dropped.unreadable));
    await open('files', '', { files: dropped.files, folder: dropped.folder, says });
  }
  async function remove(key: string) { removeChosen(key); releaseOrphanFiles(); await tick(); heading?.focus({ preventScroll: true }); }
</script>

<div class="step">
  <div class="nutshell"><b>{WIZ.nutshell}</b><p>{WIZ.nutshellText}</p></div>
  {#if closed}<p class="inline-error" role="alert">{closedNote}</p>{/if}

  <div class="layout">
    <section class="rail" aria-label={WIZ.railHeading}>
      {#if adding && existing.length > 0}
        <h4>{WIZ.alreadyHeading}</h4>
        {#each existingGroups as g (g.title)}
          <p class="gtitle">{g.title}</p>
          <ul>{#each g.items as e, i (i)}<li class="ro">{e.label}</li>{/each}</ul>
        {/each}
      {/if}
      <div class="railtop"><h4 tabindex="-1" bind:this={heading}>{adding ? WIZ.toAddHeading : WIZ.railHeading}</h4><span class="count" aria-hidden="true">{wizard.sources.length}</span></div>
      {#if wizard.sources.length === 0}<p class="empty">{WIZ.railEmpty}</p>{/if}
      {#each groups as g (g.title)}
        <p class="gtitle">{g.title}</p>
        <ul>
          {#each g.items as s (sourceKey(s))}
            <li class="item"><span class="lbl">{s.label || s.ref}</span><button type="button" class="quiet-button" aria-label="{WIZ.remove} {s.label || s.ref}" onclick={() => void remove(sourceKey(s))}>{WIZ.remove}</button></li>
          {/each}
        </ul>
      {/each}
      <p class="tray" role="status">{WIZ.tray(wizard.sources.length)}</p>
      <p class="added-note" role="status" data-added-note>{addedNote}{#if addedNote.includes(WIZ.added.recorder)} <button type="button" class="quiet-button" data-testid="open-bb-list" onclick={() => openSidePanel('blackbox')}>{WIZ.blackbox.openList}</button>{/if}</p>
    </section>

    <section class="main">
      {#if card === ''}
        <h3>{adding ? WIZ.askAdd : WIZ.askNew}</h3>
        <ul class="tiles">
          {#each tiles as t (t.id)}
            <li><button type="button" class="tile" class:start={t.id === 'pc'} disabled={closed} onclick={() => void open(t.id)}>
              <span class="tname">{t.name}{#if t.badge}<span class="badge">{t.badge}</span>{/if}{#if addedOf(t.id) > 0}<span class="added">{WIZ.addedBadge(addedOf(t.id))}</span>{/if}</span><span class="tsub">{t.sub}</span>{#if t.line}<span class="tline" data-testid="tile-line">{t.line}</span>{/if}{#if t.also}<span class="tline" data-testid="tile-also">{WIZ.blackbox.alsoRecorded(t.also)}</span>{/if}</button></li>
          {/each}
        </ul>
        <p class="hint">{WIZ.hint}</p>
        {#if dropNote}<p class="hint" role="status">{dropNote}</p>{/if}
        <div class="dropzone" class:off={closed} role="button" tabindex={closed ? -1 : 0} aria-disabled={closed} ondragover={(e) => e.preventDefault()} ondrop={(e) => void drop(e)} onclick={() => { if (!closed) void open('files'); }} onkeydown={(e) => { if (!closed && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); void open('files'); } }}>{WIZ.drop}</div>
        {#if wizard.sources.length > 0}
          <details class="names">
            <summary>{WIZ.namesHeading}</summary>
            <ul class="mine">{#each wizard.sources as s (sourceKey(s))}<SourceTagRow source={s} onRemoved={() => void remove(sourceKey(s))} />{/each}</ul>
          </details>
        {/if}
      {:else}
        <!-- Typing or ticking anywhere in the card bubbles up here, so the card can tell whether leaving would lose something. -->
        <div class="cardwrap" tabindex="-1" bind:this={cardEl} oninput={track} onchange={track}>
        <div class="cardbar"><button type="button" class="secondary-button" onclick={askBack}>{WIZ.back}</button></div>
        {#if dropNote}<p class="hint" role="status">{dropNote}</p>{/if}
        {#if card === 'pc'}<FindOnPc {connected} onCard={(c, f) => void open(c, f ?? '')} onDone={() => void back()} />
        {:else if card === 'mongo'}{#if from !== ''}<p class="hint">{WIZ.find.mongoPrefill} <code>{connectPrefill('mongo')}</code></p>{/if}<MongoClassify prefill={from !== '' ? connectPrefill('mongo') : ''} onTested={markConnected} onDone={() => (from !== '' ? leaveForm() : void back())} />
        {:else if card === 'sql'}{#if from !== ''}<p class="hint">{WIZ.find.sqlPrefill} <code>{connectPrefill('sql')}</code></p>{/if}<SqlServerForm prefill={from !== '' ? connectPrefill('sql') : ''} onDone={() => (from !== '' ? connectedDone() : void back())} />
        {:else if card === 'redis'}<ReachableCheck kind="redis" onDone={() => void back()} />
        {:else if card === 'files'}<ImportFilesPanel {seed} onCancel={() => void back()} />
        {:else if card === 'blackbox'}<BlackboxCard onDone={() => void back()} />
        {:else if card === 'another' && caseId !== ''}<AddAnotherDay {caseId} readOnly={closed} onDone={() => void back()} onCancel={() => void back()} />{/if}
        </div>
      {/if}
      <p class="hint foot">{adding ? WIZ.footerAdd : WIZ.footer}</p>
    </section>
  </div>
  {#if askLeave}
    <ConfirmAsk id="leave-form" title={WIZ.guard.leaveFormTitle} text={WIZ.guard.leaveFormText} keepLabel={WIZ.guard.leaveFormKeep} leaveLabel={WIZ.guard.leaveFormLeave} onKeep={() => { askLeave = false; }} onLeave={() => void back()} />
  {/if}
</div>

<style>
  .step { display: grid; gap: var(--space-4); min-width: 0; max-width: none; }
  /* The same boxed "In a nutshell" as the Sources hub (CASES-21): accent edge, small capital label, full width. */
  .nutshell { display: grid; gap: var(--space-1); padding: var(--space-3) var(--space-4); background: var(--surface); border: var(--hairline-width) solid var(--line); border-left: 3px solid var(--accent); border-radius: var(--radius-sm); }
  .nutshell b { font-size: var(--fs-2); letter-spacing: .04em; text-transform: uppercase; color: var(--text-2); }
  .nutshell p { margin: 0; color: var(--text); font-size: var(--fs-3); max-width: 70ch; }
  .layout { display: grid; grid-template-columns: minmax(180px, 260px) minmax(0, 1fr); gap: var(--space-5); align-items: start; }
  @media (max-width: 720px) { .layout { grid-template-columns: minmax(0, 1fr); } .rail { position: static; } }
  .rail { position: sticky; top: 8px; display: grid; gap: var(--space-2); align-content: start; min-width: 0; padding: var(--space-4); background: var(--surface); border: var(--hairline-width) solid var(--line); border-radius: var(--radius-sm); }
  .railtop { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); }
  .count { min-width: 22px; padding: 0 var(--space-2); text-align: center; color: var(--text-2); background: var(--surface-2); border: var(--hairline-width) solid var(--line); border-radius: var(--radius-sm); font-size: var(--fs-2); font-weight: 600; }
  .empty { margin: 0; padding: var(--space-3); color: var(--text-2); font-size: var(--fs-3); border: var(--hairline-width) dashed var(--control-line); border-radius: var(--radius-sm); }
  .rail h4, h3 { margin: 0; font-size: var(--fs-5); font-weight: 600; }
  .rail h4:focus { outline: none; } .rail h4:focus-visible { outline: 2px solid var(--focus); outline-offset: 4px; }
  .gtitle { margin: var(--space-3) 0 0; color: var(--text-2); font-weight: 600; font-size: var(--fs-3); }
  .rail ul { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--space-1); max-height: 28vh; overflow-y: auto; }
  .rail li { display: flex; gap: var(--space-2); align-items: center; justify-content: space-between; min-width: 0; }
  .item { padding: var(--space-2) var(--space-3); background: var(--bg); border: var(--hairline-width) solid var(--line); border-radius: var(--radius-sm); }
  .item .quiet-button { flex-shrink: 0; font-size: var(--fs-2); }
  .lbl { overflow-wrap: anywhere; min-width: 0; }
  .ro { color: var(--text-2); }
  .tray { margin: var(--space-2) 0 0; font-weight: 600; }
  .added-note { margin: var(--space-1) 0 0; color: var(--text-2); font-size: var(--fs-3); }
  .added-note:empty { display: none; }
  .main { display: grid; gap: var(--space-3); min-width: 0; align-content: start; }
  .tiles { margin: 0; padding: 0; list-style: none; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); grid-auto-rows: 1fr; gap: var(--space-3); }
  @media (max-width: 900px) { .tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
  @media (max-width: 520px) { .tiles { grid-template-columns: minmax(0, 1fr); } }
  .tiles li { display: grid; min-width: 0; }
  .tile { box-sizing: border-box; width: 100%; height: 100%; display: grid; align-content: start; gap: var(--space-1); text-align: left; padding: var(--space-3) var(--space-4); min-height: 84px; background: var(--surface); border: var(--hairline-width) solid var(--control-line); border-radius: var(--radius-sm); cursor: pointer; font: inherit; color: inherit; }
  .tile:hover:not(:disabled) { background: var(--surface-2); }
  .tile:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .tile.start { border-color: var(--accent); box-shadow: inset 0 0 0 1px var(--accent); }
  .tile:disabled { opacity: .55; cursor: not-allowed; }
  .tname { font-weight: 600; font-size: var(--fs-4); display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; justify-content: space-between; }
  .badge { padding: 0 var(--space-2); font-size: var(--fs-2); border: var(--hairline-width) solid var(--accent); border-radius: var(--radius-sm); }
  .added { padding: 0 var(--space-2); font-size: var(--fs-2); color: var(--accent-ink); background: var(--accent); border-radius: var(--radius-sm); }
  .tsub { color: var(--text-2); font-size: var(--fs-3); }
  .tline { color: var(--text-2); font-size: var(--fs-2); }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
  .dropzone { padding: var(--space-4); text-align: center; color: var(--text-2); border: 2px dashed var(--control-line); border-radius: var(--radius-sm); cursor: pointer; }
  .dropzone:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .names summary { cursor: pointer; font-weight: 600; padding: var(--space-2) 0; }
  .mine { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--space-3); }
  .cardwrap { display: grid; gap: var(--space-3); min-width: 0; padding: var(--space-4); background: var(--surface); border: var(--hairline-width) solid var(--line); border-radius: var(--radius-sm); }
  .cardbar { display: flex; justify-content: flex-end; } .cardwrap:focus { outline: none; }
  .dropzone.off { opacity: .55; cursor: not-allowed; }
  .foot { margin-top: var(--space-2); }
</style>
