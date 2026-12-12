<script lang="ts">
  import { foundPort, portOk, type PortAnswer } from '../lib/blackboxDoctor';
  import { DOC as T } from '../lib/copy/blackboxDoctorCopy';

  /** The SQL Server port box: filled with the port Unravis read from this PC, or empty with one sentence when it could not. */
  let { value, answer, reading, say, onInput, onFound }: { value: string; answer?: PortAnswer; reading: boolean; say: string; onInput: (v: string) => void; onFound: () => void } = $props();
  const found = $derived(foundPort(answer));
  const isFound = $derived(found !== undefined && value === String(found));
  const ok = $derived(portOk(value));
  const label = $derived(reading ? T.portLabelNone : isFound ? T.portLabelFound(found as number) : found !== undefined ? T.portLabelOther(found) : T.portLabelNone);
  const listening = $derived(answer?.candidates[0]?.listening);
</script>

<div class="dc-port" data-doctor>
  <label for="dc-portin">{label}</label>
  <div class="dc-portrow">
    <input id="dc-portin" data-key="dc-port" inputmode="numeric" maxlength="5" autocomplete="off" spellcheck="false" {value} aria-invalid={value !== '' && !ok} aria-describedby="dc-portmsg" oninput={(e) => onInput(e.currentTarget.value)} />
    {#if found !== undefined}
      {#if isFound}<button type="button" class="dc-link" data-act="doctor-port-edit" data-key="dc-port-edit" onclick={() => document.getElementById('dc-portin')?.focus()}>{T.portDifferent}</button>
      {:else}<button type="button" class="dc-link" data-act="doctor-port-found" data-key="dc-port-found" onclick={onFound}>{T.portUseFound(found)}</button>{/if}
    {/if}
  </div>
  <div id="dc-portmsg" role="status">
    {#if reading}<p class="dc-see">{T.portReading}</p>
    {:else if found === undefined}<p class="dc-see">{T.portNone}</p>
    {:else if listening === false && isFound}<p class="dc-see">{T.portNotListening}</p>{/if}
    {#if !reading && value && !ok}<p class="dc-see">{T.portBad}</p>{/if}
    {#if !reading && found === undefined && say && !/^Could not read/.test(say)}<p class="dc-see">{say}</p>{/if}
  </div>
</div>

<style>
  .dc-port { display: grid; gap: 6px; margin-top: 8px; }
  .dc-port label { font-size: 13px; font-weight: 600; }
  .dc-portrow { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  #dc-portin { width: 8em; min-height: 36px; font-family: var(--mono); font-size: 15px; padding: 6px 8px; border: 1px solid var(--control-line); background: var(--surface); color: var(--text); border-radius: var(--radius-sm); box-sizing: border-box; }
  #dc-portin[aria-invalid='true'] { border-color: var(--bad); }
  .dc-link { border: 0; background: transparent; padding: 6px 4px; min-height: 36px; color: var(--accent); text-decoration: underline; text-underline-offset: 3px; font-size: 13px; }
  .dc-see { margin: 0; font-size: 13px; color: var(--text-2); }
</style>
