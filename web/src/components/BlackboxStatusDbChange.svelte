<script lang="ts">
  import type { ConnectionDraft, PartialConnection } from '../lib/blackboxStatusConnection';
  import type { WholeProblem } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import Field from './BlackboxStatusField.svelte';
  import Saved from './BlackboxStatusSavedConnection.svelte';

  let { kind, partial, draft, problem, refused, initial, onEdit, onPick, onProblem, onWhole }: {
    kind: 'redis' | 'mongo'; partial: PartialConnection; draft: ConnectionDraft; problem?: WholeProblem; refused: boolean; initial?: string;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
    onPick: (value: ConnectionDraft) => void; onProblem: (p: WholeProblem) => void; onWhole: () => void;
  } = $props();

  // Once a saved connection is picked the refusal is no longer about what is typed, so neither the label nor the hint speaks of it.
  const refusedHere = $derived(refused && !draft.pick);
  const password = $derived(refusedHere ? T.password : T.passwordOptional);
  const pwHint = $derived(draft.savedPassword ? kind === 'redis' ? T.keptPassword : T.retypePassword : kind === 'redis' ? refusedHere ? T.redisRefused : T.redisPasswordHint : refusedHere ? T.mongoRefused : '');
  function paste(e: ClipboardEvent) {
    if (!/[\r\n]/.test(e.clipboardData?.getData('text') || '')) return;
    e.preventDefault();
    onProblem({ field: 'm-uri', message: T.mongoScript });
  }
</script>

<div class="fields" data-whole-form={kind}>
  {#if partial === 'full'}<Saved {kind} id={kind === 'redis' ? 'r-pick' : 'm-pick'} title={kind === 'redis' ? 'Redis' : 'MongoDB'} {draft} {initial} {onPick} />{/if}
  {#if kind === 'mongo'}
    {#if partial !== 'signin'}
      <Field id="m-uri" label={T.address} value={draft.address} hint={T.addressHint} error={problem?.field === 'm-uri' ? problem.message : ''} onpaste={paste} onchange={(v) => onEdit('address', v)} />
      <Field id="m-tls" label={T.tls} value={draft.tls} hint={T.tlsHint} options={T.tlsOptions} onchange={(v) => onEdit('tls', v as ConnectionDraft['tls'])} />
    {/if}
    {#if partial !== 'address'}
      <Field id="m-usr" label={T.userOptional} value={draft.user} onchange={(v) => onEdit('user', v)} />
      <Field id="m-pw" label={password} type="password" value={draft.password} hint={pwHint} error={problem?.field === 'm-pw' ? problem.message : ''} onchange={(v) => onEdit('password', v)} />
      <Field id="m-auth" label={T.loginDb} value={draft.authDb} onchange={(v) => onEdit('authDb', v)} />
    {/if}
  {:else}
    {#if partial !== 'signin'}
      <Field id="r-host" label={T.redisServer} value="127.0.0.1" readonly hint={T.redisServerHint} />
      <Field id="r-port" label={T.port} value={draft.port} hint={T.portHint} error={problem?.field === 'r-port' ? problem.message : ''} onchange={(v) => onEdit('port', v)} />
    {/if}
    {#if partial !== 'address'}
      <Field id="r-usr" label={T.userOptional} value={draft.user} placeholder={T.redisUser} hint={T.redisUserHint} onchange={(v) => onEdit('user', v)} />
      <Field id="r-pw" label={password} type="password" value={draft.password} placeholder={draft.savedPassword ? T.keepPassword : ''} hint={pwHint} error={problem?.field === 'r-pw' ? problem.message : ''} onchange={(v) => onEdit('password', v)} />
    {/if}
  {/if}
</div>
{#if partial !== 'full'}
  <p class="hint">{T.partial(partial === 'signin' ? 'sign-in' : 'address')} <button type="button" class="linkbtn" data-act="whole-swap" data-key="whole-swap" onclick={onWhole}>{DETAIL.whole}</button></p>
{/if}
