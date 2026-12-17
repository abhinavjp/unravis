<script lang="ts">
  import { onDestroy } from 'svelte';
  import { FORM as T } from '../lib/copy/blackboxConnectionCopy';
  import { BBA_TEXT as A } from '../lib/copy/blackboxAreasCopy';
  import { isFarRedis } from '../lib/blackboxRedis';
  import { radioOf, type ConnectionDraft } from '../lib/blackboxStatusConnection';
  import Icon from './BlackboxStatusIcon.svelte';

  // The warning under the Redis Server field (prototype `farHtml`): shown only when the typed server is not this PC (this server on the
  // another-server view). It says what the Encryption choice means for the password and the data, and offers the two ways on.
  let { draft, ownNames = [], server = false, copied = false, onNote }: {
    draft: ConnectionDraft; ownNames?: readonly string[];
    /** The page is opened on a server: the words say "this server" instead of "this PC". */
    server?: boolean;
    /** The note of "Copy a Redis security note" was just copied. */
    copied?: boolean;
    onNote: () => void;
  } = $props();

  const far = $derived(isFarRedis(draft.host, ownNames));
  const choice = $derived(radioOf(draft.tls));
  const say = $derived(choice === 'off' ? T.farTlsOff : choice === 'insecure' ? T.farTlsInsecure : T.farTlsOn);
  let timer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(timer));

  /** Choose encryption: the focus goes to the checked Encryption choice, it scrolls to the middle, and its group flashes for 2 seconds. */
  function choose(event: MouseEvent) {
    const dialog = (event.currentTarget as HTMLElement).closest('dialog') ?? document;
    const radio = dialog.querySelector<HTMLInputElement>('input[name="r-tls"]:checked');
    const group = radio?.closest('fieldset');
    if (!radio || !group) return;
    group.scrollIntoView({ block: 'center' });
    radio.focus({ preventScroll: true });
    group.classList.add('flash');
    clearTimeout(timer);
    timer = setTimeout(() => group.classList.remove('flash'), 2000);
  }
</script>

<div id="r-far" aria-live="polite">
  {#if far}
    <div class="enc-warn" role="note">
      <Icon kind="warn" />
      <span>{T.farHead(server ? 'this server' : 'this PC') + say}<br />
        {#if choice === 'off' || choice === 'insecure'}<button type="button" class="btn" data-act="far-tls" data-key="far-tls" onclick={choose}>{T.farChoose}</button>{' '}{/if}
        <button type="button" class="btn quiet" data-act="admin" data-note="redis-far" data-key="redis-far" onclick={onNote}>{T.farNote}</button>
        {#if copied}<span class="copied" aria-hidden="true">{A.copied}</span>{/if}
      </span>
    </div>
  {/if}
</div>

<style>
  .enc-warn { display: flex; align-items: flex-start; gap: var(--space-2); margin: 0; padding: 8px 12px; border: 1px solid var(--bad); border-radius: var(--radius-sm); font-size: 13px; color: var(--text); }
  .enc-warn :global(svg) { width: 16px; height: 16px; flex: none; margin-top: 2px; color: var(--bad); }
</style>
