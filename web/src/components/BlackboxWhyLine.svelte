<script lang="ts">
  import { whyText, ruleRows } from '../lib/blackboxWhy';
  import { BBY_TEXT as Y, type WhySurface } from '../lib/copy/blackboxWhyCopy';

  // The one "Why you see this" line of every Blackbox pop-up: is this Blackbox on this PC or on another server, and what does that allow.
  // The rule table behind it is the same list the docs hold (docs/ui/blackbox-flows.md), shown here so a first-time investigator needs no other page.
  let { thisPc, surface }: { thisPc: boolean; surface: WhySurface } = $props();
  const uid = $props.id();
  let open = $state(false);
</script>

<div class="why" data-why={thisPc ? 'this-pc' : 'another-server'} data-why-surface={surface}>
  <p class="line"><strong>{Y.whyLabel}.</strong> {whyText(thisPc, surface)}
    <button type="button" class="link" aria-expanded={open} aria-controls="{uid}-rules" data-why-toggle onclick={() => { open = !open; }}>{open ? Y.ruleHide : Y.ruleLink}</button>
  </p>
  {#if open}
    <div class="rules" id="{uid}-rules" data-why-rules>
      <h4>{Y.ruleTitle}</h4>
      <p>{Y.ruleIntro}</p>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="scroll" tabindex="0" role="region" aria-label={Y.ruleTitle}>
        <table>
          <thead><tr><th scope="col">{Y.ruleColThing}</th><th scope="col" class:me={thisPc}>{Y.ruleColPc}</th><th scope="col" class:me={!thisPc}>{Y.ruleColRemote}</th></tr></thead>
          <tbody>
            {#each ruleRows() as row (row[0])}
              <tr><th scope="row">{row[0]}</th><td class:me={thisPc}>{row[1]}</td><td class:me={!thisPc}>{row[2]}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </div>
  {/if}
</div>

<style>
  .why { display: grid; gap: var(--space-2); min-width: 0; padding: var(--space-2) var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-2); }
  p { margin: 0; font-size: 12px; line-height: 1.5; color: var(--text-2); overflow-wrap: anywhere; }
  .line strong { color: var(--text); font-weight: 600; }
  .link { display: inline; padding: 0; margin-left: 4px; border: 0; background: none; color: var(--accent); font: inherit; text-decoration: underline; cursor: pointer; }
  @media (max-width: 600px) { .link { display: block; margin: 0; min-height: 44px; } }
  .rules { display: grid; gap: var(--space-2); min-width: 0; }
  h4 { margin: 0; font-size: 13px; font-weight: 600; }
  .scroll { overflow-x: auto; max-width: 100%; }
  table { border-collapse: collapse; width: 100%; min-width: 460px; font-size: 12px; }
  th, td { padding: 6px 8px; border-top: 1px solid var(--line); text-align: left; vertical-align: top; overflow-wrap: anywhere; }
  thead th { border-top: 0; color: var(--text-2); font-weight: 600; }
  tbody th { font-weight: 500; }
  .me { background: color-mix(in srgb, var(--accent) 8%, var(--surface)); }
</style>
