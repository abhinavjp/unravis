<script lang="ts">
  import type { Snippet } from 'svelte';
  import { counterState, lockedIds, QUERY_TEXT_SIZES, type Area, type Catalog, type CatalogItem, type Selection } from '../../lib/blackboxChecks';
  import type { PickAction, Tie } from '../../lib/blackboxPicker';
  import { CK_TEXT as T } from '../../lib/copy/blackboxChecksCopy';

  // The list of checks of every What to record picker (BBCK-1, BBCK-2, BBCK-6): the always-on checks locked on, the 13 Windows counters as one
  // parent tick with a mixed state, and every other check as one tick with its cost word and what it needs. It draws what it is given and reports
  // what was pressed; RecordPicker decides what that means. Nothing here waits for a hover: every word and tag is on the screen.
  let { catalog, area, selection, held = [], tie = null, onAction, onConsent, extra, loadWarning = '' }: {
    catalog: Catalog;
    area: Area;
    selection: Selection;
    /** Ids shown but not changeable on this screen; each has a plain line saying where it is changed. */
    held?: readonly string[];
    /** The sentence about the box that was just ticked or unticked because of another one. */
    tie?: Tie | null;
    onAction: (action: PickAction) => void;
    /** The person pressed Keep query text (true) or took it back (false). The screen stores it with withTextConsent and sends it as confirmQueryText. */
    onConsent?: (given: boolean) => void;
    /** Extra content for a ticked row (the Recorder's folder and counter lists). */
    extra?: Snippet<[CatalogItem]>;
    loadWarning?: string;
  } = $props();
  const uid = $props.id();

  const a = $derived(catalog.areas[area]);
  const isSql = $derived(area === 'sql');
  const always = $derived(a.items.filter((i) => i.kind === 'always'));
  const counters = $derived(a.items.filter((i) => i.kind === 'counter'));
  const counter = $derived(counterState(catalog, area, selection));
  const labelOf = (id: string): string => a.items.find((i) => i.id === id)?.label ?? id;
  const on = (item: CatalogItem): boolean => !!selection.ticks[item.id];
  // SQL: the always-on checks are one box, the counters another, and the rest sit under their theme. Elsewhere: one list in catalog order.
  const themes = $derived(a.groups.filter((g) => g.id !== 'counters').map((g) => ({ ...g, rows: a.items.filter((i) => i.group === g.id && i.kind !== 'counter') })).filter((g) => g.rows.length > 0));
  const flat = $derived(a.items);
  // The first sentence of a check's words sits on the row; the rest opens under What is recorded.
  const split = (item: CatalogItem): [string, string] => {
    if (!isSql || item.kind !== 'check') return [item.plain, ''];
    const m = /^(.*?[.?!])\s+(.+)$/.exec(item.plain);
    return m ? [m[1], m[2]] : [item.plain, ''];
  };
  const tagOf = (item: CatalogItem): string => (item.tag && !(item.tag === 'off unless ticked' && on(item)) ? item.tag : '');

  let parent = $state<HTMLInputElement | null>(null);
  $effect(() => { if (parent) parent.indeterminate = counter.state === 'some'; });
</script>

{#snippet tags(item: CatalogItem)}
  {#if item.kind === 'always' && item.tag !== 'always on'}<span class="tag good">{T.alwaysTag}</span>{/if}
  {#if tagOf(item)}<span class="tag" class:good={item.kind === 'always' && item.tag === 'always on'}>{tagOf(item)}</span>{/if}
  {#if isSql && item.kind !== 'always'}<span class="tag cost-{item.cost.toLowerCase()}">{item.cost}</span>{/if}
  {#each item.needs as need (need)}<span class="tag">{T.needs(labelOf(need))}</span>{/each}
{/snippet}

{#snippet explain(item: CatalogItem, index: number, name: string)}
  {@const d = item.details?.[index]}
  {#if d}
    <details class="one" data-figure-details="{item.id}:{index}">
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

{#snippet figures(item: CatalogItem, rest: string, recorded: boolean)}
  {#if item.figures.length > 0 || rest || item.details?.length}
    <details class="figs" data-figures={item.id}>
      <summary>{T.whatIsRecorded}<span class="sr"> for {item.label}</span></summary>
      {#if rest}<p class="hint">{rest}</p>{/if}
      {#if item.figures.length > 1 && item.mergedNote && item.kind !== 'always'}<p class="hint">{item.mergedNote}</p>{/if}
      <ul>{#each item.figures as figure, i (figure)}<li class:off={!recorded}><span aria-hidden="true">{recorded ? '✓' : '–'}</span> {figure}{#if !recorded}<span class="not"> (not recorded)</span>{/if}{@render explain(item, i, figure)}</li>{/each}</ul>
      {#if item.figures.length === 0}{@render explain(item, 0, item.label)}{/if}
    </details>
  {/if}
{/snippet}

{#snippet row(item: CatalogItem)}
  {@const [first, rest] = split(item)}
  {@const locked = item.kind === 'always'}
  {@const isHeld = lockedIds(held).includes(item.id)}
  <div class="row" data-row={item.id}>
    {#if locked}
      <div class="head lock">
        <span class="lockok" role="img" aria-label={T.lockedLabel}>✓</span>
        <span class="text"><span class="name"><b>{item.label}</b>{@render tags(item)}</span><span class="plain">{first}</span></span>
        {#if item.figures.length > 0}<span class="cnt">{T.countOf(item.figures.length, item.figures.length)}</span>{:else}<span></span>{/if}
      </div>
    {:else}
      <label class="head">
        <input type="checkbox" data-tick={item.id} checked={on(item)} disabled={isHeld} aria-describedby={isHeld ? uid + '-held-' + item.id : undefined} onchange={(e) => onAction({ type: 'toggle', id: item.id, on: e.currentTarget.checked })} />
        <span class="text"><span class="name"><b>{item.label}</b>{@render tags(item)}</span><span class="plain">{first}</span></span>
        {#if item.figures.length > 0}<span class="cnt">{T.countOf(on(item) ? item.figures.length : 0, item.figures.length)}</span>{:else}<span></span>{/if}
      </label>
    {/if}
    {#if isHeld}<p class="held" id="{uid}-held-{item.id}" data-held={item.id}>{T.heldNote[item.id]}</p>{/if}
    {#if item.id === 'qhash' && on(item) && loadWarning}<p class="held" data-load-warning>{loadWarning}</p>{/if}
    {#if item.id === 'qtext' && on(item)}
      <div class="extra"><label for="{uid}-size">{T.textSize}</label>
        <select id="{uid}-size" data-text-size value={selection.textSize} disabled={isHeld} onchange={(e) => onAction({ type: 'textSize', size: Number(e.currentTarget.value) })}>
          {#each QUERY_TEXT_SIZES as size (size)}<option value={size}>{T.textChars(size)}</option>{/each}
        </select>
      </div>
      {#if selection.textConsent}
        <p class="tie" data-text-kept role="status">{T.textKept}</p>
      {:else}
        <div class="held" data-text-consent>
          <p class="consent">{T.textConsent}</p>
          <div class="bar">
            <button type="button" class="link" data-text-keep onclick={() => onConsent?.(true)}>{T.textConsentKeep}</button>
            <button type="button" class="link" data-text-cancel onclick={() => onAction({ type: 'toggle', id: 'qtext', on: false })}>{T.textConsentCancel}</button>
          </div>
        </div>
      {/if}
    {/if}
    {#if extra && !locked && on(item)}{@render extra(item)}{/if}
    {@render figures(item, rest, locked || on(item))}
    {#if tie && tie.key === item.id}<p class="tie" data-picker-tie aria-hidden="true">{tie.text}</p>{/if}
  </div>
{/snippet}

<div class="picker" data-check-picker={area}>
  <h4 class="h2">{T.chooseHeading}</h4>
  {#if isSql}
    <div class="groups">
      <div class="list">
        <div class="row" data-row="always">
          <div class="head lock">
            <span class="lockok" role="img" aria-label={T.lockedLabel}>✓</span>
            <span class="text"><span class="name"><b>{T.alwaysTitle}</b><span class="tag good">{T.alwaysTag}</span></span><span class="plain">{T.alwaysPlain}</span></span>
            <span class="cnt">{T.countOf(always.length, always.length)}</span>
          </div>
          <details class="figs" data-figures="always">
            <summary>{T.whatIsRecorded}<span class="sr"> for {T.alwaysTitle}</span></summary>
            <ul>{#each always as item (item.id)}<li><span aria-hidden="true">✓</span> {item.label}{@render explain(item, 0, item.label)}</li>{/each}</ul>
          </details>
        </div>
      </div>
      <div class="list">
        <h5 class="h3">{a.groups.find((g) => g.id === 'counters')?.label}</h5>
        <div class="row" data-row="counters">
          <label class="head">
            <input type="checkbox" data-master="counters" bind:this={parent} checked={counter.state === 'all'} onchange={(e) => onAction({ type: e.currentTarget.checked ? 'tickAll' : 'untickAll' })} />
            <span class="text"><span class="name"><b>{T.countersTitle}</b><span class="tag cost-light">{counters[0]?.cost}</span></span><span class="plain">{T.countersPlain}</span></span>
            <span class="cnt" data-counter-count>{counter.label}</span>
          </label>
          <details class="figs" data-figures="counters">
            <summary>{T.chooseCounters}</summary>
            <div class="bar">
              <button type="button" class="link" data-picker-all onclick={() => onAction({ type: 'tickAll' })}>{T.tickAll}</button>
              <button type="button" class="link" data-picker-none onclick={() => onAction({ type: 'untickAll' })}>{T.untickAll}</button>
            </div>
            <ul class="pick">
              {#each counters as item (item.id)}
                <li><label class="fig"><input type="checkbox" data-tick={item.id} checked={on(item)} onchange={(e) => onAction({ type: 'toggle', id: item.id, on: e.currentTarget.checked })} /><span>{item.label}</span></label>{@render explain(item, 0, item.label)}</li>
              {/each}
            </ul>
          </details>
        </div>
      </div>
      <p class="hint">{T.sqlRights}</p>
      {#each themes as theme (theme.id)}
        <div class="list">
          <h5 class="h3">{T.theme(theme.label)}</h5>
          {#each theme.rows as item (item.id)}{@render row(item)}{/each}
        </div>
      {/each}
    </div>
  {:else}
    <div class="list">
      {#each flat as item (item.id)}{@render row(item)}{/each}
    </div>
    {#if area === 'mongo'}<p class="hint">{T.mongoNote}</p>{/if}
    {#if area === 'redis'}<p class="hint">{T.redisNote}</p>{/if}
  {/if}
</div>

<style>
  .picker, .groups { display: grid; gap: var(--space-3); min-width: 0; }
  .h2 { margin: 0; font-size: var(--fs-4); font-weight: 500; }
  .h3 { margin: 0; padding: var(--space-2) var(--space-3); font-size: var(--fs-3); font-weight: 600; color: var(--text-2); }
  .list { min-width: 0; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); }
  .row { min-width: 0; }
  .row + .row, .h3 + .row { border-top: 1px solid var(--line); }
  .head { display: grid; grid-template-columns: 20px minmax(0, 1fr) auto; gap: var(--space-3); align-items: start; min-height: 48px; padding: var(--space-3) var(--space-4); }
  label.head { cursor: pointer; }
  label.head:hover { background: var(--surface-2); }
  .head input { width: 18px; height: 18px; margin: 2px 0 0; accent-color: var(--accent); }
  .head input:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .lockok { display: grid; place-items: center; width: 18px; height: 18px; margin: 2px 0 0; color: var(--tone-ok); font-weight: 700; line-height: 1; }
  .text { display: grid; gap: 2px; min-width: 0; }
  .name { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); }
  .name b { font-weight: 600; overflow-wrap: anywhere; }
  .plain { color: var(--text-2); font-size: var(--fs-3); overflow-wrap: anywhere; }
  .tag { padding: 1px var(--space-2); border: 1px solid var(--line); border-radius: var(--radius-sm); color: var(--text-2); font-size: var(--fs-2); line-height: 16px; white-space: nowrap; }
  .tag.good { border-color: var(--tone-ok); color: var(--tone-ok); }
  .tag.cost-medium { border-color: var(--warn); }
  .tag.cost-heavier { border-color: var(--warn); color: var(--warn); font-weight: 600; }
  .cnt { color: var(--text-2); font-size: var(--fs-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
  .hint { margin: 0; color: var(--text-2); font-size: var(--fs-3); }
  .figs { margin: 0; padding: 0 var(--space-4) var(--space-3) calc(var(--space-4) + 32px); }
  .figs > summary { display: flex; align-items: center; width: fit-content; min-height: 32px; color: var(--text-2); font-size: var(--fs-3); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  .figs > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
  .figs ul { display: grid; gap: 2px; margin: var(--space-1) 0 0; padding: 0; list-style: none; font-size: var(--fs-3); }
  .figs li.off { color: var(--text-2); }
  .not { color: var(--text-2); }
  .one > summary { display: flex; align-items: center; width: fit-content; min-height: 32px; color: var(--text-2); cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  .one > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
  .one dl { margin: 0 0 var(--space-2); padding-left: var(--space-3); border-left: 1px solid var(--line); }
  .one dt { font-weight: 600; }
  .one dd { margin: 0 0 var(--space-1); color: var(--text-2); overflow-wrap: anywhere; }
  .fig { display: flex; align-items: center; gap: var(--space-2); min-height: 32px; cursor: pointer; }
  .fig input { width: 18px; height: 18px; margin: 0; accent-color: var(--accent); }
  ul.pick { grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 0 var(--space-3); }
  .bar { display: flex; flex-wrap: wrap; gap: var(--space-3); }
  .link { min-width: 40px; min-height: 32px; padding: 0 var(--space-1); border: 0; background: none; color: var(--accent); font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .link:hover { color: var(--text); }
  .link:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: var(--radius-sm); }
  .extra { display: grid; gap: var(--space-1); margin: 0 var(--space-4) var(--space-3) calc(var(--space-4) + 32px); font-size: var(--fs-3); }
  .extra select { max-width: 260px; min-height: 36px; padding: 0 var(--space-2); font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius-sm); }
  .held { margin: 0 var(--space-4) var(--space-3) calc(var(--space-4) + 32px); padding-left: var(--space-2); border-left: 3px solid var(--warn); color: var(--text-2); font-size: var(--fs-3); }
  .tie { margin: 0 var(--space-4) var(--space-3) calc(var(--space-4) + 32px); padding-left: var(--space-2); border-left: 3px solid var(--accent); color: var(--text-2); font-size: var(--fs-3); }
  .consent { margin: 0 0 var(--space-1); }
  .sr { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; border: 0; }
  @media (max-width: 480px) {
    .head { padding: var(--space-3); gap: var(--space-2); }
    .figs, .extra, .held, .tie { margin-left: calc(var(--space-3) + 28px); padding-left: 0; }
    .figs { margin-left: 0; padding-left: calc(var(--space-3) + 28px); }
  }
</style>
