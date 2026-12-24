<script lang="ts">
  import type { Snippet } from 'svelte';
  import { shownBytes, type BlackboxItem, type ThisPc } from '../lib/blackbox';
  import { fetchDrives } from '../lib/blackboxDrives';
  import type { AreaCard } from '../lib/blackboxAreas';
  import { detailSay, statusFacts, isDatabase, type Checked, type Mode, type Next, type RecorderMode, type SessionState } from '../lib/blackboxDetail';
  import { DETAIL as T } from '../lib/copy/blackboxDetailCopy';
  import { mongoRemoteLine } from '../lib/blackboxMongo';
  import Lead from './BlackboxStatusLead.svelte';
  import Icon from './BlackboxStatusIcon.svelte';
  import Keep from './BlackboxStatusKeep.svelte';
  import RecordPick from './BlackboxRecordPick.svelte';
  import DisksList from './BlackboxStatusDisksList.svelte';
  import DisksPicker from './BlackboxStatusDisks.svelte';
  import { DISKS } from '../lib/copy/blackboxDisksCopy';
  import { DOC } from '../lib/copy/blackboxDoctorCopy';
  import type { DisksView, LeavePicker } from '../lib/blackboxDisks';

  let { card, item, pc, mode, rec, zone, when, session, checked, next, guide, fixed, top, ask, dirty = $bindable(false),
    picker = $bindable(), onSaved, openDisk, disks = null, onDisks = async () => {}, onDoctor }: {
    card: AreaCard; item: BlackboxItem; pc: ThisPc; mode: Mode; rec: RecorderMode; zone: string;
    when: (iso?: string) => string; session: SessionState; checked?: Checked; next?: Next;
    guide?: Snippet; fixed?: string; top?: Snippet; ask: boolean; dirty?: boolean; picker?: LeavePicker;
    onSaved: () => Promise<void>; openDisk: () => void;
    /** Opens Check this PC from this card (the recorder when it is not fine, SQL Server when it needs you). This PC only. */
    onDoctor?: () => void;
    /** What the drives route says (this PC only): the saved choice, the drives and the recorder's own rows. null until it is read. */
    disks?: DisksView | null; onDisks?: () => Promise<void>;
  } = $props();

  const id = $derived(card.id);
  const local = $derived(item.thisPc);
  const settings = $derived(local ? pc.settings : undefined);
  const capture = $derived(local && pc.installed && (id === 'recorder' || isDatabase(id) && (!!next || mode === 'ok' || mode === 'saved')));
  let driveFree = $state<number>();
  const facts = $derived(statusFacts(card, item, pc, mode, rec, zone, when, session, driveFree));
  const remoteLine = $derived(mongoRemoteLine(pc, when));
  const say = $derived(detailSay(card, item, pc, mode, rec));
  const drive = $derived(/^([a-z]):/i.exec(settings?.folder ?? (item.kind === 'url' ? '' : item.location))?.[1] ?? '');
  $effect(() => {
    if (id !== 'disk' || !local || !drive || item.facts?.freeGB !== undefined) return;
    const abort = new AbortController();
    void fetchDrives(abort.signal).then((answer) => {
      const current = answer.drives.find((found) => found.letter.toLowerCase() === drive.toLowerCase());
      if (!abort.signal.aborted && current?.freeBytes != null) driveFree = Number((current.freeBytes / 1e9).toFixed(1));
    }).catch(() => {});
    return () => abort.abort();
  });
  const interval = $derived(settings?.intervalSeconds ?? item.facts?.intervalSeconds);
  const used = $derived(item.facts?.bytes === undefined ? '' : shownBytes(item.facts.bytes).replace(/\.0+(?=\s)/, ''));
  const max = $derived(settings?.maxGB ?? item.facts?.maxGB);
</script>

<div class="detail-wrap">
  {@render top?.()}
  {#if next}
    <div class="result {next.state === 'ok' ? 'good' : 'idle'}" id="next-step" data-next-kind={next.id} data-next-state={next.state}>
      <span class="r-ico"><Icon kind={next.state === 'ok' ? 'good' : 'warn'} /></span>
      <span><strong>{next.fixed ? T.fixed : T.saved}</strong> {next.text}</span>
    </div>
    {#if next.audit}
      <div class="result warn audit-line" data-testid="bb-audit-line"><span class="r-ico"><Icon kind="warn" /></span><span>{next.audit}</span></div>
    {/if}
    <p class="next-line">
      {#if next.state === 'noaccess'}<strong>{T.nextGrant}</strong> {T.nextDenied}
      {:else if next.state === 'untested'}<strong>{T.nextCheck}</strong> {T.nextUntested}
      {:else}<strong>{T.nextChoose}</strong> {next.first ? T.nextFirst : T.nextCurrent}{/if}
    </p>
  {/if}
  <Lead {card} host={item.name} {mode} {checked}
    chip={id === 'recorder' && item.restarting && card.tone === 'idle' ? { tone: 'busy', word: card.word } : undefined} />
  {#if say && !guide}<p>{say}</p>{/if}
  {#if id === 'recorder' && rec === 'disk'}
    <p><button type="button" class="btn quiet" data-act="goto" data-to="detail" data-id="disk" data-key="goto-disk" onclick={openDisk}>{T.openDisk}</button></p>
  {/if}
  {#if local && onDoctor && ((id === 'recorder' && card.tone !== 'good' && card.tone !== 'idle') || (id === 'sql' && mode !== 'grant' && (card.tone === 'bad' || card.tone === 'warn')))}
    <p><button type="button" class="btn quiet" class:check-link={id === 'recorder'} data-act="doctor" data-key={'doctor-' + id} onclick={onDoctor}>{id === 'sql' ? DOC.notSureSql : DOC.notSureRecorder}</button></p>
  {/if}
  {#if guide}{@render guide()}{:else if fixed}
    <p class="g-fixed" id="g-fixed" tabindex="-1"><Icon kind="good" /><span>{fixed}</span></p>
  {/if}
  {#if local && id === 'mongo' && remoteLine}<p data-testid="bb-mongo-remote">{remoteLine}</p>{/if}
  {#if local && id === 'sql' && mode === 'grant' && card.word === T.noLogin}<p class="hint whole-hint">{T.wholeHint.sql}</p>{/if}
  {#if id === 'disk' && card.disks}
    <DisksList summary={card.disks} local={local && !!disks} onChange={() => void picker?.show?.()} />
  {/if}
  {#if id === 'disk' && card.tone === 'bad'}
    <section class="sec"><h4 class="sec-title">{T.whatToDo}</h4>
      <ol class="steps">
        <li>{T.freeSpace(drive, settings?.minFreePercent ?? item.facts?.minFreePercent)}</li><li>{T.moveFiles}</li><li>{rec === 'service' ? T.thenService : T.thenStart}</li>
      </ol>
    </section>
  {/if}
  {#if facts.length}
    <dl class="facts">{#each facts as [name, value] (name)}<div><dt>{name}</dt><dd>{value}</dd></div>{/each}</dl>
  {/if}
  {#if id === 'disk' && used && max !== undefined}<p class="hint">{card.disks ? DISKS.hintMany(used, max) : T.diskHint(used, max, (item.facts?.freeGB ?? driveFree)?.toString())}</p>{/if}
  {#if id === 'disk' && local && disks && !card.disks}
    <div class="dk-watch">
      {#if disks.recordingDrive}<span class="hint">{DISKS.onlyWatched(disks.recordingDrive.toUpperCase())}</span>{/if}
      <button type="button" class="btn" data-act="dk-open" data-key="dk-open" onclick={() => void picker?.show?.()}>{DISKS.watchOther}</button>
    </div>
  {/if}
  {#if !local}
    {#if id === 'recorder'}<p class="hint">{T.readonlyRecorder}</p>
    {:else if isDatabase(id)}
      <p class="hint">{T.remote}</p>
      {#if card.tone === 'bad' || card.tone === 'warn'}<p class="hint">{T.remoteProblem(id === 'sql' ? 'the server name' : 'the address', mode === 'grant' && card.word !== T.noLogin || card.access === 'denied')}</p>{/if}
    {:else if id === 'disk' || id === 'files'}<p class="hint">{T.readonly}</p>
    {:else if id === 'tz'}<p class="hint">{T.readonlyTz}</p>{/if}
  {/if}
  {#if id === 'gaps' && interval}<p class="hint">{T.gapHint(3 * interval)}</p><p class="hint">{T.gapCause}</p>{/if}
  {#if id === 'disk' && local && disks}
    <DisksPicker view={disks} floor={settings?.minFreePercent ?? item.facts?.minFreePercent} {ask} bind:dirty bind:this={picker} onReload={onDisks} {onSaved} />
  {/if}
  {#if settings && (id === 'disk' || id === 'files')}<Keep area={id} {settings} {onSaved} />{/if}
  {#if capture && (isDatabase(id) || id === 'recorder')}
    <RecordPick area={id} {settings} {ask} initiallyOpen={!!next} remember bind:this={picker} bind:dirty {onSaved} />
  {/if}
</div>

<style>
:global(.bb-status-pop.pop) { display: flex; flex-direction: column; box-sizing: border-box; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); box-shadow: var(--shadow-pop); }
:global(.bb-status-pop:not([open])) { display: none; }
:global(.bb-status-pop h2), :global(.bb-status-pop h3), :global(.bb-status-pop h4) { font-weight: 700; letter-spacing: normal; }
:global(.bb-status-pop .detail-wrap) { max-width: 640px; width: 100%; justify-self: center; display: grid; gap: var(--space-5); min-width: 0; }
:global(.bb-status-pop .chip) { border: 0; }
:global(.bb-status-pop .result.good .r-ico) { color: var(--tone-ok); }
:global(.bb-status-pop .result.bad .r-ico) { color: var(--bad); }
:global(.bb-status-pop .result.idle .r-ico) { color: var(--text-2); }
:global(.bb-status-pop .btn) { user-select: none; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); background: transparent; display: inline-flex; align-items: center; gap: 6px; }
:global(.bb-status-pop .btn:hover) { border-color: var(--accent); }
:global(.bb-status-pop .btn.primary) { background: var(--accent); color: var(--accent-ink); border-color: var(--accent); font-weight: 600; }
:global(.bb-status-pop .btn.quiet) { border-color: transparent; color: var(--text-2); text-decoration: underline; text-underline-offset: 3px; }
:global(.bb-status-pop .btn.danger) { border-color: var(--bad); color: var(--bad); }
:global(.bb-status-pop .btn:disabled), :global(.bb-status-pop .btn[aria-disabled="true"]) { opacity: .55; cursor: not-allowed; }
:global(.bb-status-pop .checked) { font-size: 13px; color: var(--text); padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 4px solid var(--control-line); border-radius: var(--radius-sm); }
:global(.bb-status-pop .showpw) { display: flex; align-items: center; gap: var(--space-2); min-height: 40px; font-size: 13px; color: var(--text-2); cursor: pointer; }
:global(.bb-status-pop .showpw input) { width: 18px; height: 18px; margin: 0; color: inherit; background: transparent; }
/* Prototype has no input:disabled rule: a locked tick keeps full opacity and the browser cursor (app.css input:disabled fades it to .55 and shows not-allowed). */
:global(.bb-status-pop .showpw input:disabled) { opacity: 1; cursor: default; }
  /* The label row wraps at 390 px; the global `input { min-width: 0 }` must not squeeze the tick below its own minimum: like the prototype's, it shrinks to its 13 px min-content (no `flex: none`). */
  :global(.bb-status-pop .showpw input[type="checkbox"]) { min-width: auto; }
:global(.bb-status-pop .copied) { font-size: 13px; font-weight: 600; color: var(--tone-ok); align-self: center; }
:global(.bb-status-pop .result.idle) { border-left-color: var(--pending); }
:global(.bb-status-pop .result.idle .r-ico) { color: var(--text-2); }
:global(.bb-status-pop .pop-head) { flex: none; display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-5); border-bottom: 1px solid var(--line); }
:global(.bb-status-pop .pop-head h2) { font-size: 18px; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
:global(.bb-status-pop .pop-body) { flex: 1; min-height: 0; overflow: auto; position: relative; padding: var(--space-5); display: grid; gap: var(--space-5); align-content: start; }
:global(.bb-status-pop .pop-foot) { flex: none; display: grid; gap: var(--space-2); padding: var(--space-3) var(--space-5); border-top: 1px solid var(--line); background: var(--surface); }
:global(.bb-status-pop .foot-row) { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2); }
:global(.bb-status-pop .foot-r) { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); }
:global(.bb-status-pop .foot-l) { display: flex; gap: var(--space-2); }
:global(.bb-status-pop #warn:empty) { display: none; }
:global(.bb-status-pop #res:empty) { display: none; }
:global(.bb-status-pop .pop-foot #res) { margin-top: var(--space-1); }
:global(.bb-status-pop .pop-foot #res .result) { font-size: 15px; line-height: 1.45; scroll-margin-bottom: var(--space-3); }
:global(.bb-status-pop .pop-foot #res .result .r-ico svg) { width: 22px; height: 22px; }
:global(.bb-status-pop .pop-foot #res .result .next-step) { display: block; margin-top: var(--space-1); font-weight: 600; }
:global(.bb-status-pop .more-set) { border: 1px solid var(--line); border-radius: var(--radius-sm); padding: 0 var(--space-3); }
:global(.bb-status-pop .more-set > summary) { font-weight: 600; color: var(--text); }
:global(.bb-status-pop .more-set > .more-in) { display: grid; gap: var(--space-3); padding-bottom: var(--space-3); }
:global(.bb-status-pop .ask) { font-size: 13px; color: var(--text); margin-right: var(--space-2); }
:global(.bb-status-pop .x) { order: 2; min-width: 40px; min-height: 40px; border: 0; background: transparent; font-size: 24px; line-height: 1; color: var(--text-2); }
:global(.bb-status-pop .pill) { font-size: 12px; font-weight: 500; color: var(--text-2); cursor: default; }
:global(.bb-status-pop #res:focus) { outline: none; }
:global(.bb-status-pop #res:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .foot-hint) { font-size: 12px; color: var(--text-2); }
:global(.bb-status-pop .pop-foot .sec) { gap: var(--space-1); }
:global(.bb-status-pop .pop-foot .notebox) { max-height: 112px; overflow: auto; }
:global(.bb-status-pop .q) { display: inline-grid; place-items: center; width: 40px; height: 40px; border-radius: 50%; border: 1px solid var(--control-line); background: transparent; font-size: 12px; line-height: 1; color: var(--text-2); }
:global(.bb-status-pop .helpbox) { padding: var(--space-2) var(--space-3); background: var(--surface-2); border-radius: var(--radius-sm); font-size: 12px; color: var(--text-2); }
:global(.bb-status-pop .d-title) { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-3); }
:global(.bb-status-pop .d-title h3) { font-size: 20px; }
:global(.bb-status-pop .facts) { display: grid; border: 1px solid var(--line); border-radius: var(--radius-sm); }
:global(.bb-status-pop .facts div) { display: flex; justify-content: space-between; gap: var(--space-4); padding: var(--space-2) var(--space-3); border-bottom: 1px solid var(--line); font-size: 13px; }
:global(.bb-status-pop .facts div:last-child) { border-bottom: 0; }
:global(.bb-status-pop .facts dt) { color: var(--text-2); }
:global(.bb-status-pop .facts dd) { text-align: right; color: var(--text); overflow-wrap: anywhere; }
:global(.bb-status-pop .fields) { display: grid; gap: var(--space-3); }
:global(.bb-status-pop .fld) { display: grid; gap: 4px; font-size: 13px; }
:global(.bb-status-pop .fld input[type="text"]), :global(.bb-status-pop .fld input[type="password"]), :global(.bb-status-pop .fld select) { min-height: 36px; padding: 4px 10px; background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); }
:global(.bb-status-pop .fld input[aria-invalid="true"]) { border-color: var(--bad); }
:global(.bb-status-pop .f-err) { color: var(--bad); font-size: 12px; font-weight: 600; }
:global(.bb-status-pop .hint) { font-size: 13px; color: var(--text-2); }
:global(.bb-status-pop .next-line) { margin: var(--space-2) 0 var(--space-3); font-size: 15px; }
:global(.bb-status-pop .code), :global(.bb-status-pop .notebox) { margin: 0; padding: var(--space-3); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: all; }
:global(.bb-status-pop .steps) { margin: 0; padding-left: 20px; display: grid; gap: var(--space-1); font-size: 13px; }
:global(.bb-status-pop .sec) { display: grid; gap: var(--space-3); }
:global(.bb-status-pop .sec-title) { font-size: 12px; text-transform: uppercase; letter-spacing: .08em; color: var(--text-2); display: flex; align-items: center; gap: var(--space-2); }
:global(.bb-status-pop .sec h4) { margin: 0; }
:global(.bb-status-pop .result) { display: flex; align-items: flex-start; gap: var(--space-2); padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-left-width: 4px; border-radius: var(--radius-sm); font-size: 13px; }
:global(.bb-status-pop .result.good) { border-left-color: var(--tone-ok); }
:global(.bb-status-pop .result.bad) { border-left-color: var(--bad); }
:global(.bb-status-pop .r-ico) { flex: none; display: inline-flex; margin-top: 2px; }
:global(.bb-status-pop .r-ico svg) { width: 16px; height: 16px; }
:global(.bb-status-pop #res .result) { font-size: 14px; padding: var(--space-3); }
:global(.bb-status-pop #res .result strong) { font-weight: 700; }
:global(.bb-status-pop #res .result .r-ico svg) { width: 20px; height: 20px; }
:global(.bb-status-pop #res .result.good) { background: color-mix(in srgb, var(--tone-ok) 12%, transparent); }
:global(.bb-status-pop #res .result.bad) { background: color-mix(in srgb, var(--bad) 12%, transparent); }
:global(.bb-status-pop .result.good .r-ico) { color: var(--tone-ok); }
:global(.bb-status-pop .result.bad .r-ico) { color: var(--bad); }
:global(.bb-status-pop .cap) { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
:global(dialog.bb-status-pop.pop .cap > summary), :global(dialog.bb-status-pop.pop .cap-custom > summary) { list-style: none; cursor: pointer; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); min-height: 40px; padding: 6px var(--space-3); font-size: 14px; font-weight: 600; }
:global(dialog.bb-status-pop.pop .cap > summary::-webkit-details-marker), :global(dialog.bb-status-pop.pop .cap-custom > summary::-webkit-details-marker) { display: none; }
:global(dialog.bb-status-pop.pop .cap > summary::before), :global(dialog.bb-status-pop.pop .cap-custom > summary::before) { content: ""; width: 7px; height: 7px; border-right: 2px solid var(--text-2); border-bottom: 2px solid var(--text-2); transform: rotate(-45deg); flex: none; margin-right: 4px; }
:global(dialog.bb-status-pop.pop .cap[open] > summary::before), :global(dialog.bb-status-pop.pop .cap-custom[open] > summary::before) { transform: rotate(45deg); }
:global(.bb-status-pop .cap-body) { display: grid; gap: var(--space-3); padding: 0 var(--space-3) var(--space-3); }
:global(.bb-status-pop .presets) { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-2); border: 0; margin: 0; padding: 0; min-width: 0; }
:global(.bb-status-pop .presets legend) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
:global(.bb-status-pop .pre) { display: grid; gap: 2px; align-content: start; padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); cursor: pointer; background: var(--surface); }
:global(.bb-status-pop .pre:has(input:checked)) { border-color: var(--accent); background: var(--surface-2); }
:global(.bb-status-pop .pre-top) { display: flex; align-items: center; gap: var(--space-2); font-weight: 600; }
:global(.bb-status-pop .pre small) { color: var(--text-2); font-size: 12px; margin-left: 26px; }
:global(.bb-status-pop .cap-custom) { border-top: 1px solid var(--line); }
:global(dialog.bb-status-pop.pop .cap-custom > summary) { padding-left: 0; font-weight: 500; color: var(--text-2); }
:global(.bb-status-pop .cap-fields) { display: grid; gap: var(--space-3); padding-bottom: var(--space-2); }
:global(.bb-status-pop .cap-actions) { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
:global(.bb-status-pop .cap-status) { font-size: 13px; color: var(--text-2); }
:global(.bb-status-pop .cap-status.good) { color: var(--tone-ok); font-weight: 600; }
:global(.bb-status-pop .cap-status.bad) { color: var(--bad); font-weight: 600; }
:global(.bb-status-pop .cap-status:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
:global(.bb-status-pop .cap-clean:has(.cap-status:empty)) { display: none; }
:global(.bb-status-pop .pbar .cap-status:empty) { display: none; }
:global(.bb-status-pop .pbar) { position: sticky; bottom: calc(-1 * var(--space-5)); z-index: 2; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); margin: 0 calc(-1 * var(--space-3)) calc(-1 * var(--space-3)); padding: var(--space-3); background: var(--surface); border-top: 1px solid var(--line); }
:global(.bb-status-pop .foot-r .any) { display: inline-flex; }
:global(.bb-status-pop .presets.p2) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
:global(.bb-status-pop .sr) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
:global(.bb-status-pop .gd) { display: grid; gap: var(--space-2); }
:global(.bb-status-pop .gd-card) { background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-sm); padding: var(--space-4); }
:global(.bb-status-pop .gd-page) { padding: 0; }
:global(.bb-status-pop .g-count) { margin: 0; font-size: 12px; font-weight: 600; color: var(--text-2); }
:global(.bb-status-pop .g-title) { margin: 0; font-size: 16px; }
:global(.bb-status-pop .g-title:focus) { outline: none; }
:global(.bb-status-pop .g-title:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .g-why), :global(.bb-status-pop .g-do), :global(.bb-status-pop .g-small) { margin: 0; font-size: 14px; }
:global(.bb-status-pop .g-do) { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 6px; }
:global(.bb-status-pop .g-small) { font-size: 12px; color: var(--text-2); }
:global(.bb-status-pop .g-still), :global(.bb-status-pop .g-done), :global(.bb-status-pop .g-fixed) { margin: 0; display: flex; align-items: flex-start; gap: var(--space-2); font-size: 13px; font-weight: 600; }
:global(.bb-status-pop .g-still) { color: var(--bad); }
:global(.bb-status-pop .g-done), :global(.bb-status-pop .g-fixed) { color: var(--tone-ok); }
:global(.bb-status-pop .g-fixed) { padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-left: 4px solid var(--tone-ok); border-radius: var(--radius-sm); }
:global(.bb-status-pop .g-fixed:focus) { outline: none; }
:global(.bb-status-pop .g-fixed:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .g-still svg), :global(.bb-status-pop .g-done svg), :global(.bb-status-pop .g-fixed svg) { flex: none; width: 16px; height: 16px; margin-top: 2px; }
:global(.bb-status-pop .g-actions) { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-2); }
:global(.bb-status-pop .fold > summary) { cursor: pointer; min-height: 36px; display: flex; align-items: center; font-size: 13px; color: var(--text-2); }
:global(.bb-status-pop .fold > summary::before) { content: none; display: none; }
/* The approved prototype leaves radios, the "Show password" style checkboxes and placeholder text at the browser's own colours; the app-wide accent and placeholder colours are not used in this pop-up. */
:global(dialog.bb-status-pop.pop input[type="radio"]), :global(dialog.bb-status-pop.pop .showpw input[type="checkbox"]) { accent-color: auto; }
:global(dialog.bb-status-pop.pop input::placeholder), :global(dialog.bb-status-pop.pop textarea::placeholder) { color: var(--placeholder-native); opacity: 1; }
:global(.bb-status-pop .fold > summary:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .dk-watch) { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
:global(.bb-status-pop .dk-watch .btn) { color: var(--text); border-color: var(--text-2); }
:global(.bb-status-pop .fold.btnfold > summary) { width: fit-content; min-height: 40px; padding: 4px 14px; border: 1px solid var(--control-line); border-radius: var(--radius-sm); color: var(--text); font-weight: 600; gap: 8px; }
:global(.bb-status-pop .fold.btnfold > summary::after) { content: ""; display: block; flex: none; width: 7px; height: 7px; border-right: 2px solid currentColor; border-bottom: 2px solid currentColor; transform: rotate(45deg); margin-top: -3px; }
:global(.bb-status-pop .fold.btnfold[open] > summary::after) { transform: rotate(-135deg); margin-top: 3px; }
:global(.bb-status-pop .fold.btnfold > summary:hover) { border-color: var(--accent); }
:global(.bb-status-pop .fold.btnfold > .code) { margin-top: var(--space-2); }
:global(.bb-status-pop .wz-pre) { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-2); border: 0; margin: 0; padding: 0; min-width: 0; }
:global(.bb-status-pop .wz-pre legend) { padding: 0; margin-bottom: var(--space-2); font-size: 13px; font-weight: 600; color: var(--text); }
:global(.bb-status-pop .wz-pre.p2) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
:global(.bb-status-pop .wz-pre.p4) { grid-template-columns: repeat(4, minmax(0, 1fr)); }
:global(.bb-status-pop .pre:has(input:disabled)) { cursor: default; }
:global(.bb-status-pop .linkbtn) { min-height: 40px; padding: 0 var(--space-2); border: 0; background: none; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; }
:global(.bb-status-pop .linkbtn:hover) { color: var(--text); }
:global(.bb-status-pop .cap textarea), :global(.bb-status-pop .fields textarea) { width: 100%; min-height: 96px; padding: 6px 10px; resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 13px; line-height: 1.45; }
:global(.bb-status-pop .cap textarea[aria-invalid="true"]) { border-color: var(--bad); }
:global(.bb-status-pop .cue) { font-size: 12px; font-weight: 600; color: var(--warn); }
:global(.bb-status-pop .result .at) { color: var(--text-2); font-size: 13px; white-space: nowrap; }
:global(.bb-status-pop .r-acts) { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-2); }
:global(.bb-status-pop .bcap) { display: flex; flex-direction: column; align-items: flex-start; gap: 4px; }
:global(.bb-status-pop .fld .showpw) { min-height: 44px; }
:global(.bb-status-pop .fld select) { max-width: 100%; min-width: auto; } /* app.css `select { min-width: 0 }` removed: the prototype's select keeps its content width and grows the grid track (a long option makes it wider than the column at 390) */

:global(.bb-status-pop) { width: min(980px, calc(100vw - 32px)); max-width: none; min-height: min(616px, calc(100dvh - 32px)); max-height: calc(100dvh - 32px); padding: 0; overflow: hidden; color: var(--text); font-size: 14px; line-height: 1.5; }
:global(.bb-status-pop:not([open])) { display: none; }
:global(.bb-status-pop::backdrop) { background: var(--scrim); }
:global(.bb-status-pop h2), :global(.bb-status-pop h3), :global(.bb-status-pop p), :global(.bb-status-pop dl), :global(.bb-status-pop dd) { margin: 0; }
:global(.bb-status-pop .pop-head h2) { min-width: 0; overflow-wrap: anywhere; letter-spacing: normal; }
:global(dialog.bb-status-pop .chip) { display: inline-flex; align-items: center; gap: 6px; min-height: 0; border: 0; padding: 1px 10px; border-radius: 999px; font-size: 12px; font-weight: 600; background: var(--surface-2); color: var(--text-2); }
:global(.bb-status-pop [hidden]) { display: none !important; }
:global(.bb-status-pop .d-title h3) { letter-spacing: normal; }
:global(.bb-status-pop .detail-wrap) { min-width: 0; }
:global(.bb-status-pop .fld) { min-width: 0; }
:global(.bb-status-pop .fld input[type="text"]), :global(.bb-status-pop .fld input[type="password"]) { box-sizing: border-box; width: 100%; color: var(--text); font: inherit; }
/* No width:100% on the select: the prototype's select stretches in the .fld grid but may grow that track to its longest option (blackbox-status-charts-PROTOTYPE.html:223,387). */
:global(.bb-status-pop .fld select) { box-sizing: border-box; color: var(--text); font: inherit; }
:global(.bb-status-pop .foot-hint) { overflow-wrap: anywhere; }
:global(.bb-status-pop .helpbox), :global(.bb-status-pop .result) { overflow-wrap: anywhere; }
@media (max-width: 859px) {
  :global(.bb-status-pop .presets), :global(.bb-status-pop .presets.p2), :global(.bb-status-pop .wz-pre), :global(.bb-status-pop .wz-pre.p2) { grid-template-columns: 1fr; }
  :global(.bb-status-pop .wz-pre.p4) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 600px) {
  :global(.bb-status-pop .cap textarea), :global(.bb-status-pop .fields textarea) { font-size: 16px; }
  :global(.bb-status-pop .opt), :global(.bb-status-pop .pre) { min-height: 44px; }
  :global(.bb-status-pop .wz-h) { min-height: 48px; }
  :global(.bb-status-pop .wz-figs > summary) { min-height: 44px; }
  :global(.bb-status-pop .fold > summary), :global(.bb-status-pop .fold.btnfold > summary) { min-height: 44px; } /* prototype :417-418 */
  :global(dialog.bb-status-pop.pop .cap summary), :global(dialog.bb-status-pop.pop .cap-custom summary) { min-height: 44px; } /* prototype :412 (descendant: reaches .cap-list/.cap-grp) */
  :global(.bb-status-pop .linkbtn), :global(.bb-status-pop .showpw), :global(.bb-status-pop .fld .showpw) { min-height: 44px; }
  :global(.bb-status-pop .showpw input) { width: 22px; height: 22px; }
  :global(.bb-status-pop .res-acts .btn) { min-height: 44px; }
  :global(.bb-status-pop .pbar) { bottom: calc(-1 * var(--space-8)); }
  :global(.bb-status-pop) { width: 100%; height: 100dvh; max-height: 100dvh; border: 0; }
  :global(dialog.bb-status-pop.pop.pop) { border: 0; max-width: 100%; }
  :global(dialog.bb-status-pop.pop .cap > summary), :global(dialog.bb-status-pop.pop .cap-custom > summary) { min-height: 44px; }
  :global(.bb-status-pop .pop-body) { padding: var(--space-4) var(--space-4) var(--space-8); }
  :global(.bb-status-pop .pop-foot) { padding: var(--space-3) var(--space-4); }
  :global(.bb-status-pop .foot-row) { flex-direction: column-reverse; align-items: stretch; }
  :global(.bb-status-pop .foot-l), :global(.bb-status-pop .foot-r) { width: 100%; }
  :global(.bb-status-pop .foot-r .btn), :global(.bb-status-pop .foot-l .btn) { flex: 1 1 auto; justify-content: center; }
  :global(.bb-status-pop .foot-r .bcap) { flex: 1 1 auto; align-items: stretch; }
  :global(.bb-status-pop .btn) { min-height: 44px; }
  :global(.bb-status-pop .g-actions .btn) { flex: 1 1 100%; justify-content: center; }
  :global(.bb-status-pop .ask) { flex: 1 1 100%; }
  :global(.bb-status-pop .x), :global(.bb-status-pop .q) { min-width: 44px; min-height: 44px; }
  :global(.bb-status-pop .fld input[type="text"]), :global(.bb-status-pop .fld input[type="password"]), :global(.bb-status-pop .fld select) { min-height: 44px; font-size: 16px; }
}
</style>
