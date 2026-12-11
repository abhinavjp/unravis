<script lang="ts">
  import { restartGate } from '../lib/blackboxRestartGate.svelte';
  import RestartWhy from './BlackboxRestartWhy.svelte';
  import { tick, untrack } from 'svelte';
  import { blackboxApi, refusalText, type Settings } from '../lib/blackbox';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { DETAIL, KEEP as T } from '../lib/copy/blackboxDetailCopy';
  import { keepMatch, keepShownValues } from '../lib/blackboxKeep';
  import Field from './BlackboxStatusField.svelte';

  let { area, settings, onSaved }: {
    area: 'disk' | 'files'; settings: Settings; onSaved: () => Promise<void>;
  } = $props();

  const disk = $derived(area === 'disk');
  const fields = $derived(disk ? [
    { key: 'minFreePercent', id: 'c-floor', label: T.floor, min: 1, max: 50, whole: true, message: T.badFloor },
    { key: 'maxGB', id: 'c-gb', label: T.gb, min: 0.1, max: 10000, whole: false, message: T.badGb },
    { key: 'keepDays', id: 'c-days', label: T.days, min: 1, max: 365, whole: true, message: T.badDays }
  ] as const : [{ key: 'keepDays', id: 'c-days', label: T.days, min: 1, max: 365, whole: true, message: T.badDays }] as const);
  type Key = typeof fields[number]['key'];
  const valuesOf = (s: Settings): Record<Key, string> => ({ minFreePercent: String(s.minFreePercent), maxGB: String(s.maxGB), keepDays: String(s.keepDays) });
  let draft = $state(untrack(() => valuesOf(settings)));
  let edited = $state(false);
  let custom = $state(false);
  let errors = $state<Partial<Record<Key, string>>>({});
  let status = $state('');
  let bad = $state(false);
  let busy = $state(false);
  const choice = $derived(T.presets.find(([, , gb, days]) => +draft.keepDays === days && (!disk || +draft.maxGB === gb && +draft.minFreePercent === 10))?.[0]);
  const short = (s: Settings) => T.short(s.keepDays, disk ? s.maxGB : undefined);
  const shown = $derived(keepShownValues(fields, draft, settings));
  const lead = $derived(keepMatch(T.presets, disk, shown) ? '' : T.customLead);

  $effect(() => { if (!edited) draft = valuesOf(settings); });

  function preset(gb: number, days: number) {
    edited = true;
    draft = { minFreePercent: '10', maxGB: String(gb), keepDays: String(days) };
    status = '';
    errors = {};
  }

  async function save() {
    if (busy) return;
    const problem = fields.find((f) => {
      const n = Number(draft[f.key]);
      return !draft[f.key].trim() || !Number.isFinite(n) || n < f.min || n > f.max || f.whole && !Number.isInteger(n);
    });
    if (problem) {
      errors = { [problem.key]: problem.message };
      custom = true;
      await tick();
      document.getElementById(problem.id)?.focus();
      return;
    }
    busy = true;
    status = '';
    try {
      const found = await blackboxApi.thisPc();
      if (!found.settings) throw new Error(DETAIL.unknown);
      const next: Settings = { ...found.settings };
      for (const f of fields) next[f.key] = Number(draft[f.key]);
      await blackboxApi.apply(next);
      await onSaved();
      status = T.saved(short(next));
      bad = false;
      edited = false;
    } catch (error) {
      status = refusalText(error, BB_REFUSAL);
      bad = true;
    } finally { busy = false; }
  }
</script>

<details class="cap" id="cap" data-cap={area}>
  <summary>{T.title} <span class="chip">{T.now(short(settings))}</span></summary>
  <div class="cap-body">
    <fieldset class="presets">
      <legend>{T.title}</legend>
      {#each T.presets as [id, label, gb, days] (id)}
        <label class="pre"><span class="pre-top"><input type="radio" name="cp" value={id} checked={choice === id} onchange={() => preset(gb, days)} /> {label}</span>
          <small>{T.short(days, disk ? gb : undefined)}{id === 'normal' ? T.recommend : ''}</small>
        </label>
      {/each}
    </fieldset>
    <p class="hint" id="cap-say">{lead}{disk ? T.say(shown.minFreePercent, shown.maxGB, shown.keepDays) : T.fileSay(shown.keepDays)}</p>
    <details class="cap-custom" id="cap-custom" bind:open={custom}>
      <summary>{T.custom}</summary>
      <div class="cap-fields">
        {#each fields as f (f.key)}
          <Field id={f.id} label={f.label} value={draft[f.key]} error={errors[f.key]} onchange={(value) => { edited = true; draft[f.key] = value; errors[f.key] = ''; status = ''; }} />
        {/each}
      </div>
    </details>
    <p class="hint">{T.cost}</p>
    <div class="cap-actions">
      <button type="button" class="btn primary" data-act="cap-save" data-key="cap-save" disabled={busy || !!restartGate.reason} aria-describedby={restartGate.reason ? 'rst-why-keep' : undefined} onclick={save}>{DETAIL.saveRestart}</button>
      <span class="cap-status" class:bad class:good={!bad && !!status} id="cap-status" role="status">{status}</span>
      <RestartWhy id="rst-why-keep" />
    </div>
  </div>
</details>
