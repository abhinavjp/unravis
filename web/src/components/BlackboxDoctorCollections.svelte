<script lang="ts">
  import { tick } from 'svelte';
  import { areasOf, countsOf, markOf, nameOf, problemsOf, splitStep, wordOf, type Collection, type Mark } from '../lib/blackboxDoctorCollections';
  import { COLLECT as T } from '../lib/copy/blackboxDoctorCopy';

  /** What this PC records, under the doctor's verdict and steps: the broken things with their fix, then one tile per area. */
  let { list, onArea }: { list: Collection[]; onArea: (id: 'redis' | 'mongo') => void } = $props();
  const problems = $derived(problemsOf(list));
  const areas = $derived(areasOf(list));
  const counts = $derived(countsOf(list));
  let open = $state('');
  let copied = $state('');
  let root = $state<HTMLElement>();
  // The approved prototype's own four glyphs (docs/prototypes/blackbox-doctor-collections).
  const GLYPH: Record<Mark, string> = { part: 'M7 2v7M7 11v2', ok: 'M2 7.5l3 3 7-7', bad: 'M3 3l8 8M11 3l-8 8', quiet: 'M3 7h8' };

  async function toggle(id: string) {
    open = open === id ? '' : id;
    await tick();
    root?.querySelector('[data-collect-panel]')?.scrollIntoView({ block: 'nearest' });
  }
  function seeFix(group: string, reason: string) {
    const key = reason.startsWith('recorder-') ? 'recorder' : reason === 'source-failed' && group === 'mongoOps' ? 'mongo' : group;
    const card = root?.querySelector<HTMLElement>(`[data-collect-card="${CSS.escape(key)}"]`);
    if (!card) return;
    card.querySelector('details')?.setAttribute('open', '');
    card.focus({ preventScroll: true });
    card.scrollIntoView({ block: 'center' });
  }
  async function copy(command: string) {
    try { await navigator.clipboard.writeText(command); copied = command; } catch { copied = ''; }
  }
</script>

{#snippet glyph(m: Mark)}<svg width="14" height="14" viewBox="0 0 14 14" aria-hidden="true" data-glyph={m}><path d={GLYPH[m]} fill="none" stroke="currentColor" stroke-width="2" /></svg>{/snippet}

{#snippet steps(fix: string[])}
  {#if fix.some((l) => splitStep(l).command)}<p class="dcc-note">{T.where}</p>{/if}
  {#if fix.some((l) => l.includes('<'))}<p class="dcc-note">{T.replace}</p>{/if}
  <ol class="dcc-steps">
    {#each fix as line (line)}
      {@const s = splitStep(line)}
      <li>{#if s.text}<span>{s.text}</span>{/if}{#if s.command}<span class="dcc-cmd"><code>{s.command}</code><button type="button" class="btn" data-act="doctor-copy" onclick={() => copy(s.command)}>{copied === s.command ? T.copied : T.copy}</button></span>{/if}</li>
    {/each}
  </ol>
{/snippet}

<section class="dcc" bind:this={root} data-doctor-collections>
  <div class="dcc-head"><h4>{T.heading}</h4><span>{T.counts(counts.on, counts.off, counts.broken)}</span></div>
  {#each problems as p (p.key)}
    <div class="dcc-card {p.mark}" data-collect-card={p.key} tabindex="-1">
      <span class="dcc-mark {p.mark}">{@render glyph(p.mark)}{p.word}</span>
      <b>{p.name}</b>
      <p>{p.say}</p>
      {#if p.area}{@const area = p.area}<div><button type="button" class="btn primary" data-act="doctor-area" data-area={area} onclick={() => onArea(area)}>{area === 'redis' ? T.openRedis : T.openMongo}</button></div>{/if}
      {#if p.fix.length}<details><summary>{p.action ? T.yourself(p.fix.length) : p.area ? T.byHand(p.fix.length) : T.howTo(p.fix.length)}</summary>{@render steps(p.fix)}</details>{/if}
    </div>
  {/each}
  <h4>{T.byArea}</h4>
  <div class="dcc-tiles">
    {#each areas as a (a.id)}
      <button type="button" class="dcc-tile {a.mark}" data-act="doctor-tile" data-area={a.id} aria-expanded={open === a.id} onclick={() => toggle(a.id)}>
        <span class="dcc-mark {a.mark}">{@render glyph(a.mark)}{a.word}</span>
        <b>{a.name}</b>
        <span class="dcc-n">{a.on}/{a.total}{a.off ? ` · ${a.off} off` : ''}</span>
      </button>
    {/each}
  </div>
  {#each areas.filter((a) => a.id === open) as a (a.id)}
    <div class="dcc-card" data-collect-panel>
      <b>{a.name}</b>
      {#each a.rows as c (c.group)}
        <div class="dcc-row">
          <span>{nameOf(c)}</span>
          <span class="dcc-end"><span class="dcc-mark {markOf(c)}">{@render glyph(markOf(c))}{wordOf(c)}</span>
            {#if markOf(c) === 'bad' || markOf(c) === 'part'}<button type="button" class="btn" data-act="doctor-seefix" onclick={() => seeFix(c.group, c.reason)}>{T.seeFix}</button>{/if}</span>
        </div>
        {#if markOf(c) === 'quiet' && c.fix.length}<details><summary>{c.reason === 'not-set-up' ? T.checkFor : T.turnOn}</summary>{@render steps(c.fix)}</details>{/if}
      {/each}
    </div>
  {/each}
</section>

<style>
  .dcc { display: grid; gap: var(--space-3); min-width: 0; }
  .dcc h4 { margin: 0; font-size: 15px; }
  .dcc p { margin: 0; font-size: 13px; color: var(--text-2); }
  .dcc b { font-size: 14px; font-weight: 600; }
  .dcc-head { display: flex; align-items: baseline; gap: 10px; flex-wrap: wrap; }
  .dcc-head span { font-size: 13px; color: var(--text-2); }
  .dcc-card { border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); padding: 12px 16px; display: grid; gap: 8px; min-width: 0; }
  .dcc-card.bad { border-left: 4px solid var(--bad); }
  .dcc-card.part { border-left: 4px solid var(--warn); }
  .dcc-mark { display: inline-flex; gap: 6px; align-items: center; font-size: 12px; font-weight: 600; color: var(--text-2); }
  .dcc-mark.ok { color: var(--tone-ok); } .dcc-mark.part { color: var(--warn); } .dcc-mark.bad { color: var(--bad); }
  .dcc-tiles { display: grid; grid-template-columns: repeat(auto-fill, minmax(160px, 1fr)); gap: 10px; }
  .dcc-tile { display: grid; gap: 4px; align-content: start; justify-items: start; text-align: left; min-height: 76px; padding: 10px 12px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .dcc-tile[aria-expanded='true'] { border-color: var(--accent); box-shadow: inset 0 -3px 0 var(--accent); }
  .dcc-tile.bad { border-color: var(--bad); background: color-mix(in srgb, var(--bad) 9%, var(--surface)); } .dcc-tile.part { border-color: var(--warn); }
  .dcc-tile.quiet { border-style: dashed; background: transparent; }
  .dcc-n { font-family: var(--mono); font-size: 12px; color: var(--text-2); }
  .dcc-row { display: flex; justify-content: space-between; align-items: center; gap: 10px; flex-wrap: wrap; border-top: 1px solid var(--line-soft); padding-top: 8px; font-size: 13px; }
  .dcc-end { display: inline-flex; gap: 8px; align-items: center; }
  /* The prototype keeps the browser's own fold marker here, not the chevron of the other folds. */
  .dcc summary { display: list-item; list-style: revert; cursor: pointer; font-size: 13px; color: var(--text-2); line-height: 24px; }
  .dcc summary::before { content: none; }
  .dcc summary::-webkit-details-marker { display: inline-block; }
  .dcc-note { margin: 4px 0; }
  .dcc-steps { margin: 4px 0 0; padding-left: 20px; display: grid; gap: 8px; font-size: 13px; }
  .dcc-cmd { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .dcc-cmd code { flex: 1 1 200px; min-width: 0; overflow-wrap: anywhere; font-family: var(--mono); font-size: 12px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--bg); padding: 6px 8px; }
</style>
