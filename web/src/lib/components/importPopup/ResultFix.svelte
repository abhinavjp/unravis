<script lang="ts">
  import { onMount } from 'svelte';
  import { POPUP_TEXT } from '../../copy/importPopupCopy';
  import { labelProblemText, saveFailCode, saveFailText, zoneProblemText } from '../../copy/zoneChoiceCopy';
  import { hostsView, loadHosts, saveHost, saveHostZone } from '../../wizardHosts.svelte';
  import type { SaveHostResult } from '../../wizardHosts.svelte';
  import { COMMON_ZONES, labelProblem, suggestZone, zoneNameProblem } from '../../zoneChoice';
  import { yearProblem } from './popupState.svelte';
  import type { NotImportedRow, ReadAgainInput } from './popupState.svelte';

  // The fix a file left out can be given on the Result step, where the file is listed: a time zone (and the computer it belongs to), a
  // computer, or a year. Each one is saved first, then the same file is read again from the copy the popup holds. Any other file only
  // gets "Read again". The controls reuse the Check step's rules (zoneChoice.ts) and words (importPopupCopy.ts).
  let { row, zone = '', onReadAgain }: { row: NotImportedRow; zone?: string; onReadAgain: (key: string, input: ReadAgainInput) => void } = $props();

  const uid = $props.id();
  let typedName = $state<string | null>(null);
  let typedZone = $state<string | null>(null);
  let typedYear = $state<string | null>(null);
  let saving = $state(false);
  let touched = $state(false);
  let failure = $state('');
  let failureCode = $state('');

  const name = $derived((typedName ?? (row.fix === 'computer' ? row.serverName : row.host)).trim());
  const nameFixed = $derived(row.fix === 'computer' && row.serverName !== '');
  const suggestion = $derived(suggestZone(name, hostsView.entries, zone));
  const zoneValue = $derived(typedZone ?? suggestion.zone);
  const zones = $derived(zoneValue === '' || COMMON_ZONES.includes(zoneValue) ? COMMON_ZONES : [...COMMON_ZONES, zoneValue]);
  const listedEntry = $derived(hostsView.entries?.find((entry) => entry.label.toLowerCase() === name.toLowerCase()) ?? null);
  const zoneSource = $derived(typedZone !== null ? '' : suggestion.source === 'listed' && listedEntry ? POPUP_TEXT.fixZoneFromList(listedEntry.label, zoneValue) : suggestion.source === 'case' ? POPUP_TEXT.fixZoneFromCase(zoneValue) : POPUP_TEXT.fixZoneNone);
  const year = $derived((typedYear ?? row.suggestedYear).trim());
  const disabled = $derived(saving || row.busy);
  const nameBad = $derived(touched && row.fix !== 'year' ? labelProblemText(labelProblem(name, null)) : '');
  const zoneBad = $derived(touched && row.fix === 'zone' ? zoneProblemText(zoneNameProblem(zoneValue)) : '');

  onMount(() => { if (row.fix === 'zone' || row.fix === 'computer') void loadHosts(); });

  async function saveAndRead() {
    touched = true;
    failure = ''; failureCode = '';
    if (row.fix === 'year') {
      if (yearProblem(year)) return;
      onReadAgain(row.key, { year });
      return;
    }
    if (labelProblem(name, null) !== '') return;
    // A computer needs a zone to be saved with one; a computer file in UTC needs none.
    const wantsZone = row.fix === 'zone' || zoneValue !== '';
    if (wantsZone && zoneNameProblem(zoneValue) !== '') return;
    saving = true;
    await loadHosts(true);
    const saved = listedEntry;
    let result: SaveHostResult;
    if (wantsZone && saved && saved.tz.trim() !== '' && saved.tz.trim() !== zoneValue) {
      saving = false;
      failure = POPUP_TEXT.fixZoneDiffers(saved.label, saved.tz.trim());
      return;
    }
    if (wantsZone && saved && saved.tz.trim() === '') result = await saveHostZone(saved.label, zoneValue);
    else if (saved) result = { ok: true, label: saved.label };
    else result = await saveHost(name, wantsZone ? zoneValue : '', !wantsZone);
    saving = false;
    if (!result.ok) {
      failure = saveFailText(result.reason, result);
      failureCode = saveFailCode(result.reason, result);
      return;
    }
    onReadAgain(row.key, { host: result.label });
  }
</script>

<div class="fix" data-fix={row.fix ?? 'plain'}>
  {#if row.fix === 'zone' || row.fix === 'computer'}
    <p class="help">{row.fix === 'zone' ? POPUP_TEXT.resultFixZoneHelp : POPUP_TEXT.resultFixComputerHelp}</p>
    <div class="fields">
      <div class="field">
        <label for={uid + '-name'}>{POPUP_TEXT.fixNameLabel}</label>
        <input type="text" id={uid + '-name'} value={name} readonly={nameFixed} {disabled} aria-invalid={nameBad !== ''} oninput={(event) => (typedName = event.currentTarget.value)} />
        {#if nameBad}<span class="fail" role="alert">{nameBad}</span>{/if}
      </div>
      <div class="field">
        <label for={uid + '-zone'}>{POPUP_TEXT.fixZoneLabel}</label>
        <select id={uid + '-zone'} value={zoneValue} {disabled} aria-invalid={zoneBad !== ''} onchange={(event) => (typedZone = event.currentTarget.value)}>
          {#if zoneValue === ''}<option value="">{POPUP_TEXT.fixZonePick}</option>{/if}
          {#each zones as option (option)}<option value={option}>{option}</option>{/each}
        </select>
        {#if zoneBad}<span class="fail" role="alert">{zoneBad}</span>{/if}
      </div>
    </div>
    <p class="help">{POPUP_TEXT.fixZoneHelp} {zoneSource}</p>
  {:else if row.fix === 'year'}
    <p class="help">{POPUP_TEXT.resultFixYearHelp}</p>
    <div class="fields">
      <div class="field">
        <label for={uid + '-year'}>{POPUP_TEXT.resultFixYearLabel}</label>
        <input type="text" id={uid + '-year'} inputmode="numeric" value={year} {disabled} aria-invalid={touched && yearProblem(year)} oninput={(event) => (typedYear = event.currentTarget.value)} />
        {#if touched && yearProblem(year)}<span class="fail" role="alert">{POPUP_TEXT.yearProblem}</span>{/if}
      </div>
    </div>
  {/if}
  {#if failure}<p class="fail" role="alert">{failure}{#if failureCode} <small class="code">{failureCode}</small>{/if}</p>{/if}
  <div class="actions">
    {#if row.fix !== null}
      <button type="button" class="btn btn-primary" {disabled} onclick={saveAndRead}>{row.busy ? POPUP_TEXT.resultReadingAgain : row.fix === 'zone' ? POPUP_TEXT.resultFixZoneButton : row.fix === 'computer' ? POPUP_TEXT.resultFixComputerButton(name) : POPUP_TEXT.resultFixYearButton(year)}</button>
    {/if}
    {#if row.again}
      <button type="button" class={row.fix === null ? 'btn btn-secondary' : 'linkbtn'} {disabled} onclick={() => onReadAgain(row.key, {})}>{row.busy && row.fix === null ? POPUP_TEXT.resultReadingAgain : POPUP_TEXT.resultReadAgain}</button>
    {/if}
  </div>
  {#if row.again && row.fix === null}<p class="help">{POPUP_TEXT.resultReadAgainHelp}</p>{/if}
</div>

<style>
  .fix { display: grid; gap: 8px; padding: 8px 0 4px; }
  .help { margin: 0; color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .fields { display: grid; grid-template-columns: 1fr; gap: 8px; }
  @media (min-width: 560px) { .fields { grid-template-columns: 1fr 1fr; gap: 10px; } }
  .field { display: grid; gap: 4px; }
  .field label { color: var(--text-2); font-size: 12px; font-weight: 500; }
  input[type='text'], select { width: 100%; min-width: 0; color: var(--text); background: var(--bg); border: 1px solid var(--control-line); border-radius: var(--radius); padding: 7px 9px; font-size: 13px; }
  input[type='text']:hover:not(:disabled), select:hover:not(:disabled) { border-color: var(--text-2); }
  input[readonly] { color: var(--text-2); }
  select { appearance: auto; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
  .fail { margin: 0; color: var(--bad); font-size: 12px; }
  .fail .code { color: var(--text-2); font-size: 11px; font-family: var(--mono); }
  .btn { display: inline-flex; align-items: center; justify-content: center; gap: 8px; border-radius: var(--radius); padding: 8px 14px; font-size: 13px; font-weight: 600; min-height: 33px; cursor: pointer; }
  .btn-primary { color: var(--accent-ink); background: var(--accent); border: 1px solid var(--accent); }
  .btn-primary:hover:not(:disabled) { background: color-mix(in srgb, var(--accent) 88%, var(--text)); }
  .btn-primary:disabled { color: var(--text-2); background: var(--surface-2); border-color: var(--control-line); cursor: default; }
  .btn-secondary { color: var(--text); background: transparent; border: 1px solid var(--control-line); }
  .btn-secondary:hover:not(:disabled) { border-color: var(--text-2); background: var(--surface-2); }
  .btn-secondary:disabled { color: var(--text-2); cursor: default; }
  .linkbtn { background: none; border: 0; color: var(--accent); font: inherit; font-size: 13px; padding: 0; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .linkbtn:hover:not(:disabled) { color: var(--text); }
  .linkbtn:disabled { color: var(--text-2); cursor: default; }
  @media (pointer: coarse), (max-width: 720px) { .btn { min-height: 44px; } }
</style>
