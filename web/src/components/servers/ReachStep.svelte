<script lang="ts">
  import { untrack } from 'svelte';
  import ReachFolders from './ReachFolders.svelte';
  import StepHeading from './StepHeading.svelte';
  import ReachChecks from './ReachChecks.svelte';
  import StepFooter from './StepFooter.svelte';
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { accessCommands, testVerdict, suggestionsFrom, failureText, formatBytes } from '../../lib/servers';
  import CommandBlock from './CommandBlock.svelte';

  // Step 4. The folders Unravis may read on this server, each with what the last check found, then a check per machine. A machine's
  // check lists only what the server answered. The recorder on the machine can say where its folders are, and each can be added in one click.
  let { flow }: { flow: ServersFlow } = $props();

  let asked = $state<Record<string, boolean>>({});

  const server = $derived(flow.server);
  const machines = $derived(server?.minionIds ?? []);
  const folderCount = $derived(Object.values(server?.folders ?? {}).reduce((n, list) => n + list.length, 0));
  const anyReady = $derived(flow.readable.length > 0);
  const commandInput = $derived(server ? { os: server.os, host: server.host, port: server.port, user: server.user, machines, folders: server.folders, sudo: !!server.saltSudo } : null);

  const checking = $derived(machines.some((machine) => !flow.tests[machine] || flow.tests[machine].state === 'running'));

  const checked = $derived(machines.filter((machine) => flow.tests[machine]?.state === 'done' || flow.tests[machine]?.state === 'failed').length);

  $effect(() => {
    const tests = flow.tests;
    if (machines.length && !flow.busy) untrack(() => { void flow.testAll(tests); });
  });

  function find(machine: string) { asked[machine] = true; void flow.discover(machine); }
</script>

<section class="sv-block" aria-labelledby="sv-reach-title">
  <StepHeading id="sv-reach-title" title={T.reachTitle} purpose={T.reachLead} />

  {#if machines.length > 1}<p class="sv-sub" role="status">{T.reachProgress(checked, machines.length)}</p>{/if}

  <div class="sv-machines">
    {#each machines as m (m)}
      {@const t = flow.tests[m]}
      {@const verdict = t?.state === 'done' ? testVerdict(t.result ?? null) : null}
      {@const d = flow.discoveries[m]}
      {@const found = suggestionsFrom(d?.discovery, server?.folders)}
      <div class="sv-panel">
        <header><h4>{m}</h4>{#if t?.state === 'done' && t.result?.host.description}<span class="sv-sub">{t.result.host.description}</span>{/if}<span class="sv-sp"></span>
          {#if verdict}
            <span class="sv-chip sv-tone-{verdict === 'ready' ? 'ok' : verdict === 'none' ? 'bad' : 'pending'}">{verdict === 'ready' ? T.reachOkLine : verdict === 'partial' ? T.reachPartLine : verdict === 'empty' ? T.reachEmptyLine : T.reachNoneLine}</span>
          {:else if !t || t.state === 'running'}<span class="sv-sub" role="status">{flow.rateWaiting[m] ? T.reachRateWait : T.reachChecking}</span>{:else if t?.state === 'failed'}<span class="sv-chip sv-tone-bad">{T.reachNoAnswer}</span>{/if}
          <button type="button" class="secondary-button sv-small" disabled={d?.state === 'running' || t?.state === 'running' || !!flow.busy} onclick={() => find(m)}>{T.reachFind}</button>
          <button type="button" class="secondary-button sv-small" disabled={!t || t.state === 'running' || !!flow.busy} onclick={() => flow.testMachine(m)}>{T.reachRecheck}</button>
        </header>
        <ReachChecks test={t} {folderCount} limited={!!flow.rateWaiting[m]} />
        {#if t?.state === 'failed' && t.failure}
          <p class="sv-in sv-bad" role="alert">{failureText(t.failure)}</p>
        {/if}

        {#if d && (found.length > 0 || asked[m] || (verdict && verdict !== 'ready'))}
          <div class="sv-found" aria-live="polite">
            {#if d.state === 'running'}<p class="sv-sub" role="status">{flow.rateWaiting[m] ? T.reachRateWait : T.reachFinding}</p>
            {:else if d.state === 'failed'}<p class="sv-bad" role="alert">{T.reachFoundFailed}{#if d.failure} {failureText(d.failure)}{/if}</p>
            {:else if found.length > 0}
              <h5>{T.reachFoundHeading}</h5>
              <ul class="sv-checks">
                {#each found as s (s.kind + '|' + s.path)}
                  <li><span class="sv-mark" aria-hidden="true">+</span>
                    <span><strong>{s.label}</strong> <code>{s.path}</code><span class="sv-sub"> {T.reachFolderFiles(s.files)}, {formatBytes(s.bytes)}</span></span>
                    <button type="button" class="secondary-button sv-small" disabled={!!flow.busy} onclick={() => flow.addSuggestions(m, [s])}>{T.reachAddOne}</button></li>
                {/each}
              </ul>
              {#if found.length > 1}<div class="sv-actions"><button type="button" class="secondary-button sv-small" disabled={!!flow.busy} onclick={() => flow.addSuggestions(m, found)}>{T.reachAddAll(found.length)}</button></div>{/if}
            {:else if d.discovery && !d.discovery.found}<p class="sv-note">{d.discovery.note || T.reachFoundNotPublished}</p>
            {:else}<p class="sv-note">{T.reachFoundNone}</p>{/if}
          </div>
        {/if}
      </div>
    {/each}
    {#if folderCount === 0}<p class="sv-note">{T.reachNoFolders}</p>{/if}
  </div>

  <ReachFolders {flow} {folderCount} />

  {#if commandInput}
    <details class="sv-help"><summary>{T.pickHelp}</summary>
      <CommandBlock label={T.reachCommands} textLabel={T.commandsToRun} copyLabel={T.copyCommands} text={accessCommands('salt', commandInput)} />
      <CommandBlock label={T.reachAdmin} textLabel={T.adminNote} copyLabel={T.copyAdminNote} text={accessCommands('admin-salt', commandInput)} />
    </details>
  {/if}

  <StepFooter back={() => flow.go("pick")} primary={{ label: T.reachGo, onclick: () => flow.openHas(), disabled: !anyReady || checking || !!flow.busy, busyLabel: checking ? T.reachChecking : undefined }} reason={!checking && !anyReady ? T.reachNeed : ''} />
</section>

<style>
  .sv-machines { display: grid; gap: var(--space-3); }
  .sv-small { padding: 4px 10px; }
  .sv-checks { margin: 0; padding: 0 14px; list-style: none; font-size: var(--fs-3); }
  .sv-checks li { display: flex; gap: 10px; padding: 9px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; align-items: baseline; }
  .sv-checks li:last-child { border-bottom: 0; }
  .sv-checks li button { margin-left: auto; flex: none; }
  .sv-found { display: grid; gap: var(--space-2); padding: 0 14px 12px; }
  .sv-mark { display: inline-block; min-width: 1.2ch; font-weight: 700; color: var(--tone-ok); }
  .sv-help { display: grid; gap: var(--space-2); }
</style>
