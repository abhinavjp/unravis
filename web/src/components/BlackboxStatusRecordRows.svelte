<script lang="ts">
  import type { Snippet } from 'svelte';
  import { counterState, lockedIds, QUERY_TEXT_SIZES, type Area, type Catalog, type CatalogItem, type Selection } from '../lib/blackboxChecks';
  import type { PickAction, Tie } from '../lib/blackboxPicker';
  import { CK_TEXT as T } from '../lib/copy/blackboxChecksCopy';
  import { iisRecordNote } from '../lib/blackboxIisLog';
  import { CAPTURE } from '../lib/copy/blackboxCaptureCopy';
  import { capList, listFold } from '../lib/blackboxListFolds.svelte';
  import { DEFAULT_LEVEL, LEVELS, LV, levelLabel, levelOf } from '../lib/blackboxLevels';

  let { catalog, area, selection, held, tie, onAction, onConsent, extra, counters, counterLines, savedScope, scopeOld = false, onUpdateRecorder, updateNote = '', loadWarning = '' }: {
    catalog: Catalog; area: Area; selection: Selection; held: readonly string[]; tie?: Tie | null;
    onAction: (action: PickAction) => void; onConsent?: (given: boolean) => void; extra?: Snippet<[CatalogItem]>; counters?: readonly string[];
    counterLines: boolean;
    /** Recorder area: the level that is saved now (the draft is selection.processScope). */
    savedScope?: string;
    /** Recorder area: the recorder is too old to read the level. */
    scopeOld?: boolean;
    onUpdateRecorder?: () => void;
    updateNote?: string;
    loadWarning?: string;
  } = $props();
  let foldOpen = $state(false);
  const lvBlocked = $derived(!selection.ticks.processes ? 'pl' : scopeOld ? 'old' : '');
  const options = $derived(catalog.areas[area]);
  const sql = $derived(area === 'sql');
  const host = $derived(options.items.filter((i) => i.kind === 'counter'));
  const parentState = $derived(counterState(catalog, area, selection));
  const always = $derived(options.items.filter((i) => i.kind === 'always'));
  const groups = $derived(options.groups.filter((g) => g.id !== 'counters').map((g) => ({ ...g, rows: options.items.filter((i) => i.group === g.id && i.kind !== 'counter') })));
  let parent = $state<HTMLInputElement>();
  $effect(() => { if (parent) parent.indeterminate = parentState.state === 'some'; });

  const on = (item: CatalogItem) => item.kind === 'always' || !!selection.ticks[item.id];
  const split = (item: CatalogItem): [string, string] => {
    if (!sql || (item.kind !== 'check' && item.kind !== 'always') || !item.figures.length) return [item.plain, ''];
    const parts = /^(.*?[.?!])\s+(.+)$/.exec(item.plain);
    return parts ? [parts[1], parts[2]] : [item.plain, ''];
  };
</script>

{#snippet tick(enabled: boolean)}
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d={enabled ? 'm5 12.5 4.5 4.5L19 7.5' : 'M7 12h10'} />
  </svg>
{/snippet}

{#snippet explain(d: NonNullable<CatalogItem['details']>[number] | undefined, key: string, name: string)}
  {#if d}
    <details class="one" data-figure-details={key}>
      <summary>{T.details}<span class="sr"> for {name}</span></summary>
      <dl>
        <dt>{T.detailWhat}</dt><dd>{d.what}</dd>
        <dt>{T.detailWhy}</dt><dd>{d.why}</dd>
        <dt>{T.detailWatch}</dt><dd>{d.watch}</dd>
        <dt>{T.detailStored}</dt><dd>{d.stored}</dd>
      </dl>
    </details>
  {/if}
{/snippet}

{#snippet figures(list: string[], enabled: boolean, own: boolean, item: CatalogItem, mask?: boolean[])}
  <ul class="figs">
    {#each list as label, i (i)}
      {@const recorded = mask?.[i] ?? enabled}
      <li class="fig" class:off={!recorded}>
        <span class="m">{@render tick(recorded)}</span><span>{label}</span>
        <span class="fm">{!recorded ? CAPTURE.notRecorded : own && !mask ? CAPTURE.recordedOnItsOwn : ''}</span>
        {@render explain(item.details?.[i], item.id + ':' + i, label)}
      </li>
    {/each}
  </ul>
{/snippet}

{#snippet levels()}
  {@const now = levelOf(selection)}
  {@const reason = lvBlocked === 'old' ? LV.tooOld : lvBlocked === 'pl' ? LV.needsList : LV.reasonFor(now)}
  <div class="lv-wrap" data-levels>
    {#if lvBlocked !== 'pl'}<p class="lv-saved" data-levels-saved>{LV.saved(savedScope ?? DEFAULT_LEVEL)}</p>{/if}
    <fieldset class="lv" data-levels-group disabled={!!lvBlocked}>
      <legend>{LV.legend}</legend>
      {#each LEVELS as l (l.v)}
        <label class="lv-o" class:all={l.v === 'all'} class:off={!!lvBlocked} class:sel={!lvBlocked && now === l.v}>
          <input type="radio" name="scope-level" value={l.v} data-level={l.v} checked={!lvBlocked && now === l.v} disabled={!!lvBlocked}
            onchange={() => onAction({ type: 'scope', level: l.v })} />
          <span class="lv-n">{levelLabel(l.v)}</span><span class="lv-c">{l.day} MB a day</span>
        </label>
      {/each}
    </fieldset>
    {#if reason}<p class="lv-reason" data-levels-reason>{reason}</p>{/if}
    {#if lvBlocked === 'old' || updateNote}
      <div class="lv-act">{#if lvBlocked === 'old'}<button type="button" class="btn" data-act="levels-update" data-key="levels-update" data-levels-update onclick={() => onUpdateRecorder?.()}>{LV.updateButton}</button>{/if}
        <span class="hint" role="status" aria-live="polite" data-levels-update-note>{updateNote}</span></div>
    {/if}
    <p class="lv-say" class:pend={!lvBlocked && !!LV.pending(savedScope ?? DEFAULT_LEVEL, now)} role="status" aria-live="polite" data-levels-pending>{lvBlocked ? '' : LV.pending(savedScope ?? DEFAULT_LEVEL, now)}</p>
    <details class="lv-more" data-levels-fold bind:open={foldOpen}>
      <summary>{foldOpen ? LV.foldLess : LV.fold}</summary>
      <div class="lv-more-body">
        <table class="lv-cmp">
          <caption class="sr">{LV.foldTable}</caption>
          <thead><tr><th scope="col">{LV.headLevel}</th><th scope="col">{LV.headRows}</th><th scope="col">{LV.headDisk}</th><th scope="col">{LV.headKept}</th></tr></thead>
          <tbody>{#each LEVELS as l (l.v)}<tr><th scope="row">{levelLabel(l.v)}</th><td>{LV.rowsOf(l)}</td><td>{l.day} MB</td><td>{LV.daysOf(l)}</td></tr>{/each}</tbody>
        </table>
        {#each LV.foldParas as para (para)}<p>{para}</p>{/each}
        <p class="hint">{LV.foldHint}</p>
        <pre class="lv-code">{LV.foldCommand}</pre>
      </div>
    </details>
  </div>
{/snippet}

{#snippet rowWords(item: CatalogItem, first: string)}
  <span class="wz-t">
    <span class="wz-name">
      <b>{item.label}</b>
      {#if item.kind === 'always' && item.tag !== T.alwaysTag}<span class="tag on">{T.alwaysTag}</span>{/if}
      {#if item.tag && !(item.tag === 'off unless ticked' && on(item))}<span class="tag" class:on={item.kind === 'always' && item.tag === T.alwaysTag}>{item.tag}</span>{/if}
      {#if sql && item.kind !== 'always'}<span class="tag cost-{item.cost[0].toLowerCase()}">{item.cost}</span>{/if}
      {#each item.needs as need (need)}<span class="tag">{T.needs(options.items.find((i) => i.id === need)?.label ?? need)}</span>{/each}
    </span>
    <span class="wz-d">{first}</span>
  </span>
{/snippet}

{#snippet row(item: CatalogItem)}
  {@const [first, rest] = split(item)}
  {@const locked = item.kind === 'always'}
  {@const live = on(item) && (item.id !== 'counters' || counterLines)}
  {@const sqlCounters = item.id === 'sqlHost' && counters ? catalog.areas.sql.items.filter((c) => c.kind === 'counter').map((c) => counters?.includes(c.id) ?? false) : undefined}
  {@const count = sqlCounters?.filter(Boolean).length ?? (live ? item.figures.length : 0)}
  {@const isHeld = lockedIds(held).includes(item.id)}
  <div class="wz-row" data-row={item.id}>
    {#if locked}
      <div class="wz-h lock">
        <span class="lockok" role="img" aria-label={T.lockedLabel}>{@render tick(true)}</span>
        {@render rowWords(item, first)}
        {#if item.figures.length}<span class="cnt">{T.countOf(count, item.figures.length)}</span>{:else}<span></span>{/if}
      </div>
    {:else}
      <label class="wz-h">
        <input type="checkbox" data-tick={item.id} checked={on(item)} disabled={isHeld}
          onchange={(e) => onAction({ type: 'toggle', id: item.id, on: e.currentTarget.checked })} />
        {@render rowWords(item, first)}
        {#if item.figures.length}<span class="cnt">{T.countOf(count, item.figures.length)}</span>{:else}<span></span>{/if}
      </label>
    {/if}
    {#if isHeld}<p class="hint wz-extra" data-held={item.id}>{T.heldNote[item.id]}</p>{/if}
    {#if item.id === 'iisLog' && area === 'recorder'}<p class="hint wz-extra" data-iislog-state={on(item) ? 'on' : 'off'}>{iisRecordNote(on(item), item.cadence)}</p>{/if}
    {#if item.id === 'qhash' && on(item) && loadWarning}<p class="hint wz-extra" data-load-warning>{loadWarning}</p>{/if}
    {#if item.id === 'qtext' && on(item)}
      <div class="wz-extra"><div class="fld">
        <label for="p-size">{T.textSize}</label>
        <select id="p-size" data-text-size value={selection.textSize} disabled={isHeld}
          onchange={(e) => onAction({ type: 'textSize', size: Number(e.currentTarget.value) })}>
          {#each QUERY_TEXT_SIZES as size (size)}<option value={size}>{T.textChars(size)}</option>{/each}
        </select>
      </div></div>
      {#if selection.textConsent}
        <p class="hint wz-extra" data-text-kept role="status">{T.textKept}</p>
      {:else}
        <div class="wz-extra" data-text-consent>
          <p class="hint">{T.textConsent}</p>
          <div class="pk-bar">
            <button type="button" class="linkbtn" data-act="text-keep" data-key="text-keep" data-text-keep onclick={() => onConsent?.(true)}>{T.textConsentKeep}</button>
            <button type="button" class="linkbtn" data-act="text-cancel" data-key="text-cancel" data-text-cancel onclick={() => onAction({ type: 'toggle', id: 'qtext', on: false })}>{T.textConsentCancel}</button>
          </div>
        </div>
      {/if}
    {/if}
    {#if extra && !locked && on(item) && (item.id === 'logsCatalogue' || item.id === 'counters')}
      <div class="wz-extra">{@render extra(item)}</div>
    {/if}
    {#if item.id === 'processes' && area === 'recorder'}{@render levels()}{/if}
    {#if item.figures.length || item.details?.length}
      <details class="wz-figs" data-k={item.id} data-figures={item.id}>
        <summary>{T.whatIsRecorded}</summary>
        {#if rest}<p class="hint">{rest}</p>{/if}
        {#if item.mergedNote}<p class="hint">{item.mergedNote}</p>{/if}
        {#if item.figures.length}{@render figures(item.figures, live, locked, item, sqlCounters)}{:else}{@render explain(item.details?.[0], item.id + ':0', item.label)}{/if}
      </details>
    {/if}
    {#if tie?.key === item.id}<p class="tie-note" data-picker-tie aria-hidden="true">{tie.text}</p>{/if}
  </div>
{/snippet}

<h4 class="wz-h2">{T.chooseHeading}</h4>
{#if sql}
  <div class="wz-groups">
    <div class="wz-list">
      {@render row({ ...always[0], id: 'always', label: T.alwaysTitle, plain: T.alwaysPlain, tag: T.alwaysTag, figures: always.map((item) => item.label), details: always.every((item) => item.details?.[0]) ? always.map((item) => item.details![0]) : undefined, mergedNote: '' })}
    </div>
    <div class="wz-list">
      <h5 class="wz-h3">{options.groups.find((g) => g.id === 'counters')?.label}</h5>
      <div class="wz-row">
        <label class="wz-h">
          <input type="checkbox" data-master="counters" bind:this={parent} checked={parentState.state === 'all'}
            onchange={(e) => onAction({ type: e.currentTarget.checked ? 'tickAll' : 'untickAll' })} />
          <span class="wz-t"><span class="wz-name"><b>{T.countersTitle}</b><span class="tag cost-l">{host[0]?.cost}</span></span><span class="wz-d">{T.countersPlain}</span></span>
          <span class="cnt" data-counter-count>{parentState.label}</span>
        </label>
        <details class="wz-figs" data-k="host" data-figures="counters">
          <summary>{T.chooseCounters}</summary>
          <div class="pk-bar">
            <button type="button" class="linkbtn" data-act="p-all" data-key="p-all" data-picker-all onclick={() => onAction({ type: 'tickAll' })}>{T.tickAll}</button>
            <button type="button" class="linkbtn" data-act="p-none" data-key="p-none" data-picker-none onclick={() => onAction({ type: 'untickAll' })}>{T.untickAll}</button>
          </div>
          <ul class="figs pk">
            {#each host as item (item.id)}
              <li><label class="fig pkf"><input type="checkbox" data-tick={item.id} checked={on(item)} onchange={(e) => onAction({ type: 'toggle', id: item.id, on: e.currentTarget.checked })} /><span>{item.label}</span></label>{@render explain(item.details?.[0], item.id + ':0', item.label)}</li>
            {/each}
          </ul>
        </details>
      </div>
    </div>
    <p class="hint">{T.sqlRights}</p>
    {#each groups as group, i (group.id)}
      {@const n = group.rows.filter(on).length}
      <details class="cap-grp" data-cl="{area}.{i}" use:listFold={{ key: area + '.' + i, initial: !!capList[area + '.' + i] }}>
        <summary>{group.label} <span class="chip" data-chip="g{i}">{T.groupOn(n, group.rows.length)}</span></summary>
        <div class="wz-list">{#each group.rows as item (item.id)}{@render row(item)}{/each}</div>
      </details>
    {/each}
  </div>
{:else}
  <div class="wz-list">{#each options.items as item (item.id)}{@render row(item)}{/each}</div>
  {#if area === 'mongo' || area === 'redis'}<p class="hint">{area === 'mongo' ? T.mongoNote : T.redisNote}</p>{/if}
{/if}

<style>
:global(.bb-status-pop .wz-h2) { margin: 0; letter-spacing: normal; font-size: 14px; font-weight: 500; color: var(--text); }
:global(.bb-status-pop .wz-list) { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); min-width: 0; }
:global(.bb-status-pop .wz-row + .wz-row) { border-top: 1px solid var(--line); }
:global(.bb-status-pop .wz-h) { display: grid; grid-template-columns: 24px minmax(0, 1fr) auto; gap: var(--space-3); align-items: start; min-height: 48px; padding: var(--space-3); cursor: pointer; }
:global(.bb-status-pop .wz-h.lock) { cursor: default; }
:global(.bb-status-pop .wz-h:hover:not(.lock)) { background: var(--surface-2); }
:global(.bb-status-pop .wz-h input[type="checkbox"]) { width: 18px; height: 18px; margin: 2px 0 0; accent-color: var(--accent); }
:global(.bb-status-pop .lockok) { display: inline-flex; color: var(--tone-ok); margin-top: 1px; }
:global(.bb-status-pop .lockok svg) { width: 18px; height: 18px; }
:global(.bb-status-pop .wz-t) { display: grid; min-width: 0; }
:global(.bb-status-pop .wz-name) { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
:global(.bb-status-pop .wz-name b) { font-weight: 600; }
:global(.bb-status-pop .wz-d) { font-size: 12px; color: var(--text-2); }
:global(.bb-status-pop .tag) { padding: 0 8px; border: 1px solid var(--line); border-radius: var(--radius-sm); color: var(--text-2); font-size: 11px; line-height: 16px; white-space: nowrap; }
:global(.bb-status-pop .tag.on) { border-color: var(--tone-ok); color: var(--tone-ok); }
:global(.bb-status-pop .tag.warn) { border-color: var(--warn); color: var(--warn); }
:global(.bb-status-pop .cnt) { color: var(--text-2); font-size: 12px; font-variant-numeric: tabular-nums; white-space: nowrap; }
:global(.bb-status-pop .wz-groups) { display: grid; gap: var(--space-3); min-width: 0; }
:global(.bb-status-pop .wz-h3) { margin: 0; padding: 6px var(--space-3); font-size: 12px; font-weight: 600; color: var(--text-2); background: var(--surface-2); border-bottom: 1px solid var(--line); border-radius: var(--radius-sm) var(--radius-sm) 0 0; }
:global(.bb-status-pop .tag.cost-m) { border-color: var(--warn); color: var(--text); }
:global(.bb-status-pop .tag.cost-h) { border-color: var(--warn); background: var(--surface-2); color: var(--text); font-weight: 600; }
:global(.bb-status-pop .pk-bar) { display: flex; gap: var(--space-3); margin-bottom: var(--space-2); }
:global(.bb-status-pop .figs.pk .fig) { grid-template-columns: minmax(0, 1fr); padding: 0; }
:global(.bb-status-pop .fig.pkf) { display: flex; align-items: center; gap: 8px; min-height: 32px; cursor: pointer; font-size: 13px; }
:global(.bb-status-pop .fig.pkf input) { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); }
:global(.bb-status-pop .wz-extra) { display: grid; gap: 6px; margin: 0 var(--space-3) var(--space-3) calc(var(--space-3) + 36px); }
:global(.bb-status-pop .wz-extra > label) { font-weight: 600; font-size: 13px; }
:global(.bb-status-pop .wz-figs) { margin: 0; padding: 0 var(--space-3) var(--space-3) calc(var(--space-3) + 36px); }
:global(dialog.bb-status-pop.pop .wz-figs > summary) { cursor: pointer; display: flex; align-items: center; width: fit-content; min-height: 32px; font-size: 13px; color: var(--text-2); text-decoration: underline; text-underline-offset: 3px; }
:global(dialog.bb-status-pop.pop .wz-figs > summary::before) { content: none; display: none; }
:global(dialog.bb-status-pop.pop .wz-figs > summary:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .figs) { display: grid; gap: 0; margin: 0; padding: 0; list-style: none; }
:global(.bb-status-pop .fig) { display: grid; grid-template-columns: 16px minmax(0, 1fr) auto; gap: 8px; padding: 4px 0; font-size: 12px; border-top: 1px solid var(--line); }
:global(.bb-status-pop .fig:first-child) { border-top: 0; }
:global(.bb-status-pop .fig .m) { color: var(--tone-ok); font-weight: 700; }
:global(.bb-status-pop .fig .m svg) { width: 14px; height: 14px; display: block; }
:global(.bb-status-pop .wz-fold) { margin: 0; }
:global(.bb-status-pop .wz-fold > .figs) { padding-top: var(--space-2); }
:global(.bb-status-pop .fig.off .m), :global(.bb-status-pop .fig.off .fm) { color: var(--text-2); }
:global(.bb-status-pop .fig .fm) { color: var(--text-2); text-align: right; }
:global(.bb-status-pop .cap textarea), :global(.bb-status-pop .fields textarea) { width: 100%; min-height: 96px; padding: 6px 10px; resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--control-line); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 13px; line-height: 1.45; }
:global(.bb-status-pop .cap textarea[aria-invalid="true"]) { border-color: var(--bad); }
:global(.bb-status-pop .lv-wrap) { display: grid; gap: 2px; margin: 0 var(--space-3) var(--space-3) calc(var(--space-3) + 36px); padding-left: var(--space-3); border-left: 2px solid var(--line); min-width: 0; }
:global(.bb-status-pop .lv-saved) { margin: 0; font-size: 12px; font-weight: 600; color: var(--text); }
:global(.bb-status-pop .lv) { margin: 0; padding: 0; border: 0; min-width: 0; }
:global(.bb-status-pop .lv legend) { padding: 0 0 var(--space-1) 0; font-weight: 600; font-size: 13px; }
:global(.bb-status-pop .lv-o) { display: grid; grid-template-columns: 24px minmax(0, 1fr) auto; gap: var(--space-3); align-items: center; min-height: 32px; padding: 2px 6px 2px 0; cursor: pointer; font-size: 13px; }
:global(.bb-status-pop .lv-o.off) { color: var(--text-2); cursor: default; }
:global(.bb-status-pop .lv-o.sel .lv-n) { font-weight: 600; }
:global(.bb-status-pop .lv-o input[type="radio"]) { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); }
:global(.bb-status-pop .lv-c) { font-size: 13px; color: var(--text-2); font-variant-numeric: tabular-nums; }
:global(.bb-status-pop .lv-o.all .lv-c) { color: var(--warn); font-weight: 600; }
:global(.bb-status-pop .lv-reason) { margin: 0; font-size: 13px; color: var(--text-2); }
:global(.bb-status-pop .lv-act) { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
:global(.bb-status-pop .lv-say) { margin: 0; font-size: 13px; color: var(--text); }
:global(.bb-status-pop .lv-say.pend) { margin-top: var(--space-1); padding: 6px 10px; border-left: 3px solid var(--line-strong, var(--line)); }
:global(.bb-status-pop .lv-more > summary) { box-sizing: border-box; height: 32px; cursor: pointer; display: flex; align-items: center; width: fit-content; min-height: 32px; font-size: 13px; color: var(--text-2); text-decoration: underline; text-underline-offset: 3px; }
:global(.bb-status-pop .lv-more > summary::before) { content: none; display: none; }
:global(.bb-status-pop .lv-more > summary:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .lv-more-body) { display: grid; gap: var(--space-2); padding: var(--space-1) 0 var(--space-2); font-size: 13px; }
:global(.bb-status-pop .lv-more-body p) { margin: 0; }
:global(.bb-status-pop .lv-cmp) { width: 100%; border-collapse: collapse; font-family: var(--font); font-size: 13px; white-space: normal; }
:global(.bb-status-pop .lv-cmp th), :global(.bb-status-pop .lv-cmp td) { padding: 6px 8px; border-top: 1px solid var(--line); border-bottom: 0; background: transparent; box-shadow: none; text-align: left; font: inherit; font-variant-numeric: tabular-nums; vertical-align: top; }
:global(.bb-status-pop .lv-cmp thead th) { border-top: 0; font-size: 12px; font-weight: 600; color: var(--text-2); }
:global(.bb-status-pop .lv-cmp tbody th) { font-weight: 400; color: var(--text-2); }
:global(.bb-status-pop .lv-cmp td) { font-weight: 600; }
:global(.bb-status-pop .lv-code) { margin: 0; padding: var(--space-3); background: var(--bg); border: 1px solid var(--control-line, var(--line)); border-radius: var(--radius-sm); font-family: var(--mono); font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: all; }
@media (max-width: 600px) { :global(dialog.bb-status-pop.pop .wz-figs > summary) { min-height: 44px; } :global(.bb-status-pop .lv-wrap) { margin-left: 0; } :global(.bb-status-pop .lv-o) { min-height: 44px; } :global(.bb-status-pop .lv-o input[type="radio"]) { width: 22px; height: 22px; } :global(dialog.bb-status-pop.pop .lv-more > summary) { min-height: 44px; } }
:global(.bb-status-pop .one) { grid-column: 1 / -1; min-width: 0; font-size: 12px; }
:global(dialog.bb-status-pop.pop .one > summary) { cursor: pointer; display: flex; align-items: center; width: fit-content; min-height: 32px; color: var(--text-2); text-decoration: underline; text-underline-offset: 3px; }
:global(dialog.bb-status-pop.pop .one > summary::before) { content: none; display: none; }
:global(dialog.bb-status-pop.pop .one > summary:focus-visible) { outline: 2px solid var(--focus); outline-offset: 2px; }
:global(.bb-status-pop .one dl) { margin: 0 0 var(--space-2); padding-left: var(--space-3); border-left: 1px solid var(--line); }
:global(.bb-status-pop .one dt) { font-weight: 600; }
:global(.bb-status-pop .one dd) { margin: 0 0 var(--space-1); color: var(--text-2); overflow-wrap: anywhere; }
:global(.bb-status-pop .one .sr) { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }
@media (max-width: 600px) { :global(dialog.bb-status-pop.pop .one > summary) { min-height: 44px; } }
</style>
