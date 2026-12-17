<script lang="ts">
  import type { ConnectionDraft, PartialConnection } from '../lib/blackboxStatusConnection';
  import type { WholeProblem } from '../lib/blackboxWhole';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import { passwordWords } from '../lib/blackboxDbChangeWords';
  import Field from './BlackboxStatusField.svelte';
  import Saved from './BlackboxStatusSavedConnection.svelte';
  import Approval from './BlackboxStatusApproval.svelte';
  import Encryption from './BlackboxStatusEncryption.svelte';
  import RedisFar from './BlackboxStatusRedisFar.svelte';
  import type { Snippet } from 'svelte';
  import { addressHasLogin } from '../lib/blackboxApproval';
  import { APPROVAL } from '../lib/copy/blackboxApprovalCopy';

  let { kind, partial, draft, problem, refused, initial, locked = false, local = true, server = false, ownNames = [], listVersion = 0, results, copied = false, onEdit, onPick, onProblem, onWhole, onNote }: {
    kind: 'redis' | 'mongo'; partial: PartialConnection; draft: ConnectionDraft; problem?: WholeProblem; refused: boolean; initial?: string;
    /** Windows is being asked: the boxes are locked. */
    locked?: boolean;
    /** This PC is the target, so Windows will ask once before the password is used. */
    local?: boolean;
    /** The page is opened on a server (the note says "this server"). */
    server?: boolean;
    /** The names this PC answers to (BBC-12), and the count that says a connection was just added to the saved list (BBC-03). */
    ownNames?: readonly string[]; listVersion?: number;
    /** The other-server warning and the result lines. They sit under Encryption, inside the scrolled form. */
    results?: Snippet;
    /** "Copy a Redis security note" was just copied (Redis on another server). */
    copied?: boolean;
    onEdit: <K extends keyof ConnectionDraft>(key: K, value: ConnectionDraft[K]) => void;
    onPick: (value: ConnectionDraft) => void; onProblem: (p: WholeProblem) => void; onWhole: () => void;
    /** "Copy a Redis security note": copies the note and shows it. */
    onNote?: () => void;
  } = $props();

  // A saved connection that is picked or typed over is not about the refusal any more, so neither the label nor the hint speaks of it.
  const words = $derived(passwordWords(kind, refused, draft));
  const password = $derived(words.label);
  const pwHint = $derived(words.hint);
  const addressError = $derived(addressHasLogin(draft.address) ? APPROVAL.addressHasLogin : problem?.field === 'm-uri' ? problem.message : '');
  // A pasted script is refused before it lands in the box: the address and the Redis server take one line only.
  function paste(field: 'm-uri' | 'r-host', message: string) {
    return (e: ClipboardEvent) => {
      if (!/[\r\n]/.test(e.clipboardData?.getData('text') || '')) return;
      e.preventDefault();
      onProblem({ field, message });
    };
  }
</script>

<div class="fields" data-whole-form={kind}>
  {#if partial === 'full'}<Saved {kind} id={kind === 'redis' ? 'r-pick' : 'm-pick'} title={kind === 'redis' ? 'Redis' : 'MongoDB'} {draft} {initial} disabled={locked} {ownNames} refresh={listVersion} {onPick} />{/if}
  {#if kind === 'mongo'}
    {#if partial !== 'signin'}
      <Field id="m-uri" label={T.address} value={draft.address} hint={T.addressHint} error={addressError} disabled={locked} onpaste={paste('m-uri', T.mongoScript)} onchange={(v) => onEdit('address', v)} />
      <Encryption {draft} {problem} {locked} {onEdit} />
      {@render results?.()}
    {/if}
    {#if partial !== 'address'}
      <Field id="m-usr" label={T.userOptional} value={draft.user} disabled={locked} onchange={(v) => onEdit('user', v)} />
      <Field id="m-pw" label={password} type="password" value={draft.password} placeholder={draft.savedPassword ? T.keepPassword : ''} hint={pwHint} error={problem?.field === 'm-pw' ? problem.message : ''} disabled={locked} resetKey={draft.pick} onchange={(v) => onEdit('password', v)} />
      {#if local}<Approval kind="mongo" {server} waiting={locked} />{/if}
      <Field id="m-auth" label={T.loginDb} value={draft.authDb} hint={T.loginDbHint} disabled={locked} onchange={(v) => onEdit('authDb', v)} />
      {#if partial === 'signin'}{@render results?.()}{/if}
    {/if}
  {:else}
    {#if partial !== 'signin'}
      <Field id="r-host" label={T.redisServer} value={draft.host} hint={T.redisServerHint} error={problem?.field === 'r-host' ? problem.message : ''} disabled={locked} onpaste={paste('r-host', T.redisHostScript)} onchange={(v) => onEdit('host', v)} />
      <RedisFar {draft} {ownNames} {server} {copied} onNote={() => onNote?.()} />
      <Field id="r-port" label={T.port} value={draft.port} hint={T.portHint} error={problem?.field === 'r-port' ? problem.message : ''} disabled={locked} onchange={(v) => onEdit('port', v)} />
      <Encryption kind="redis" {draft} {problem} {locked} {onEdit} />
      {@render results?.()}
    {/if}
    {#if partial !== 'address'}
      <Field id="r-usr" label={T.userOptional} value={draft.user} placeholder={T.redisUser} hint={T.redisUserHint} disabled={locked} onchange={(v) => onEdit('user', v)} />
      <Field id="r-pw" label={password} type="password" value={draft.password} placeholder={draft.savedPassword ? T.keepPassword : ''} hint={pwHint} error={problem?.field === 'r-pw' ? problem.message : ''} disabled={locked} resetKey={draft.pick} onchange={(v) => onEdit('password', v)} />
      {#if local}<Approval kind="redis" {server} waiting={locked} />{/if}
      {#if partial === 'signin'}{@render results?.()}{/if}
    {/if}
  {/if}
</div>
{#if partial !== 'full'}
  <p class="hint">{T.partial(partial === 'signin' ? 'sign-in' : 'address')} <button type="button" class="linkbtn" data-act="whole-swap" data-key="whole-swap" onclick={onWhole}>{DETAIL.whole}</button></p>
{/if}
