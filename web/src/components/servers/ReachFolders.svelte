<script lang="ts">
  import type { ServersFlow } from '../../lib/serversFlow.svelte';
  import { SV_TEXT as T } from '../../lib/copy/serversCopy';
  import { FOLDER_KINDS, missingQuickFolders, folderProblem, folderLine, type CheckLevel } from '../../lib/servers';

  let { flow, folderCount }: { flow: ServersFlow; folderCount: number } = $props();
  let drafts = $state<Record<string, string>>({});
  let draftNote = $state<Record<string, string>>({});
  const server = $derived(flow.server);
  const machines = $derived(server?.minionIds ?? []);

  const MARK: Record<CheckLevel, string> = { ok: '✓', warn: '!', bad: '✕' };
  const WORD: Record<CheckLevel, string> = { ok: T.reachPassed, warn: T.reachWarnMark, bad: T.reachNotPassed };
  const RANK: Record<CheckLevel, number> = { ok: 0, warn: 1, bad: 2 };

  /** What the checks found in one allowed folder, worst case across the machines checked. `null` until a check has run. */
  function folderState(kind: string, path: string): { level: CheckLevel; files: number; note: string } | null {
    let worst: { level: CheckLevel; files: number; note: string } | null = null;
    let files = 0;
    for (const m of machines) {
      const t = flow.tests[m];
      const f = t?.state === 'done' ? t.result?.folders?.find((x) => x.kind === kind && x.path === path) : undefined;
      if (!f) continue;
      const line = folderLine(f);
      files += f.ok ? f.files : 0;
      if (!worst || RANK[line.level] > RANK[worst.level]) worst = { level: line.level, files: 0, note: line.note ?? '' };
    }
    if (worst) worst.files = files;
    return worst;
  }

  async function add(kind: string, path?: string) {
    const value = (path ?? drafts[kind] ?? '').trim();
    const problem = folderProblem(value);
    draftNote[kind] = problem;
    if (problem) return;
    if (await flow.addFolder(kind, value)) { drafts[kind] = ''; draftNote[kind] = ''; }
  }
</script>

<details class="sv-folders">
  <summary><strong>{T.reachChangeFolders}</strong> <span class="sv-note">{T.folderSummary(folderCount)}</span></summary>
  <div class="folder-editor">
    {#if folderCount === 0}
      <div class="notice">
        <p>{T.foldersWhy}</p>
        <button type="button" class="secondary-button" disabled={!!flow.busy} onclick={() => flow.addFolders(missingQuickFolders(server?.folders))}>{T.foldersAddSuggested}</button>
      </div>
    {:else}
      <div class="sv-folderlist">
        <h4>{T.reachFolderList}</h4>
        {#each FOLDER_KINDS as info (info.kind)}
          {@const list = server?.folders?.[info.kind] ?? []}
          {#if list.length > 0}
            <div class="sv-folder-kind">
              <div class="sv-folder-head"><strong>{info.label}</strong> <span class="sv-note">{info.hint}</span></div>
              <ul class="sv-paths">
                {#each list as path (path)}
                  {@const st = folderState(info.kind, path)}
                  <li>
                    {#if st}<span class="sv-mark sv-lvl-{st.level}" aria-hidden="true">{MARK[st.level]}</span><span class="sv-sr">{WORD[st.level]}</span>
                    {:else}<span class="sv-mark sv-lvl-none" aria-hidden="true">–</span><span class="sv-sr">{T.reachFolderUnchecked}. </span>{/if}
                    <code>{path}</code>
                    <span class="sv-note">{st ? (st.level === 'ok' ? T.reachFolderFiles(st.files) : st.note) : T.reachFolderUnchecked}</span>
                    <button type="button" class="quiet-button" disabled={!!flow.busy} aria-label={T.foldersRemove + ' ' + path} onclick={() => flow.removeFolder(info.kind, path)}>{T.foldersRemove}</button>
                  </li>
                {/each}
              </ul>
            </div>
          {/if}
        {/each}
      </div>
    {/if}


    <p class="sv-note">{T.foldersWhyShort}</p>
    {#each FOLDER_KINDS as info (info.kind)}
      {@const list = server?.folders?.[info.kind] ?? []}
      <div class="sv-folder-kind">
        <div class="sv-folder-head"><strong>{info.label}</strong> <span class="sv-note">{info.hint}</span></div>
        <div class="sv-add">
          <input type="text" aria-label={info.label + ': ' + T.foldersPath} placeholder={T.foldersPath} spellcheck="false" autocomplete="off" bind:value={drafts[info.kind]} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(info.kind); } }} />
          <button type="button" class="secondary-button" disabled={!!flow.busy || !(drafts[info.kind] ?? '').trim()} onclick={() => add(info.kind)}>{T.foldersAdd}</button>
        </div>
        {#if draftNote[info.kind]}<p class="sv-bad" role="alert">{draftNote[info.kind]}</p>{/if}
        {#if info.suggestions.some((s) => !list.includes(s))}
          <p class="sv-suggest"><span class="sv-note">{T.foldersSuggest}</span>
            {#each info.suggestions.filter((s) => !list.includes(s)) as s (s)}<button type="button" class="quiet-button" disabled={!!flow.busy} onclick={() => add(info.kind, s)}><code>{s}</code></button>{/each}</p>
        {/if}
      </div>
    {/each}
    {#if flow.busy === 'folders'}<p class="sv-note" role="status">{T.foldersSaving}</p>{/if}
  </div>
</details>

<style>
  .sv-folders { display: grid; gap: var(--space-3); }
  .sv-folderlist { display: grid; gap: var(--space-2); }
  .sv-folderlist h4 { margin: 0; }
  .sv-folder-kind { display: grid; gap: var(--space-2); padding-top: var(--space-2); border-top: 1px solid var(--line); min-width: 0; }
  .sv-folder-head { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: baseline; }
  .sv-paths { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--space-2); }
  .sv-paths li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2); min-width: 0; }
  .sv-paths code { font-family: var(--mono); font-size: 12px; overflow-wrap: anywhere; }
  .sv-add { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .sv-add input { flex: 1 1 240px; min-width: 0; padding: 6px 8px; font: inherit; font-family: var(--mono); font-size: 12px; color: var(--text); background: var(--surface); border: 1px solid var(--control-line); border-radius: var(--radius-sm); box-sizing: border-box; }
  .sv-suggest { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); margin: 0; }
  .sv-suggest code { font-family: var(--mono); font-size: 12px; }
  .folder-editor { display: grid; gap: var(--space-3); }
  .sv-mark { display: inline-block; min-width: 1.2ch; font-weight: 700; }
  .sv-lvl-ok { color: var(--tone-ok); }
  .sv-lvl-warn { color: var(--warn); }
  .sv-lvl-bad { color: var(--bad); }
  .sv-lvl-none { color: var(--text-2); }
  .sv-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
</style>
