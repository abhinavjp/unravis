<script lang="ts">
  import { FORM } from '../lib/copy/blackboxConnectionCopy';
  let { id, label, value = '', onchange, type = 'text', hint = '', placeholder = '', readonly = false, error = '', invalid = false, options, onpaste, disabled = false, resetKey = '' }: {
    id: string; label: string; value?: string | boolean; onchange?: (value: string) => void;
    type?: 'text' | 'password' | 'checkbox'; hint?: string; placeholder?: string; readonly?: boolean; error?: string; invalid?: boolean;
    options?: readonly (readonly [string, string])[]; onpaste?: (e: ClipboardEvent) => void;
    /** Locked while Windows is being asked. */
    disabled?: boolean;
    /** When this changes (another saved connection was picked) the Show password tick is cleared. */
    resetKey?: string;
  } = $props();
  let show = $state(false);
  $effect(() => { void resetKey; show = false; });
  const desc = $derived(`e-${id}${hint ? ' h-' + id : ''}`);
  // BBC-15: the browser must not offer to save a database password. The box is a password box with a neutral name (never "password" or "user"),
  // and the box beside it that holds a login name says "off" and is named db-account. The ids are the prototype's (f-pw, m-usr, ...), which carry neither word.
  const secretName = $derived(type === 'password' ? 'db-secret-' + id : undefined);
  const accountName = $derived(type === 'text' && /-usr$/.test(id) ? 'db-account' : undefined);
</script>

<div class="fld">
  {#if type === 'checkbox'}
    <label class="showpw" for={id}><input {id} type="checkbox" checked={value === true} {disabled} aria-describedby={desc} onchange={(e) => onchange?.(String(e.currentTarget.checked))} /> {label}</label>
  {:else}
    <label for={id}>{label}</label>
    {#if options}
      <select {id} value={String(value)} {disabled} aria-describedby={hint ? `h-${id}` : undefined} onchange={(e) => onchange?.(e.currentTarget.value)}>
        {#each options as [key, name] (key)}<option value={key}>{name}</option>{/each}
      </select>
    {:else}
      <input {id} name={secretName ?? accountName} type={show ? 'text' : type} value={String(value)} {readonly} {disabled} {placeholder} {onpaste}
        aria-invalid={error || invalid ? 'true' : undefined} aria-describedby={desc} autocomplete={type === 'password' ? 'new-password' : 'off'}
        data-1p-ignore data-lpignore="true" spellcheck={false} oninput={(e) => onchange?.(e.currentTarget.value)} />
    {/if}
  {/if}
  {#if hint}<span class="hint" id="h-{id}">{hint}</span>{/if}
  {#if !options}<span class="f-err" id="e-{id}" hidden={!error}>{error}</span>{/if}
  {#if type === 'password'}<label class="showpw"><input type="checkbox" bind:checked={show} {disabled} /> {FORM.showPassword}</label>{/if}
</div>
