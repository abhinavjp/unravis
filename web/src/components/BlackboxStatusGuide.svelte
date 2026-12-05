<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { Button } from '../lib/blackboxDetail';
  import { guideWords, type GuideId, type GuideKind, type GuideState } from '../lib/blackboxStatusGuide';
  import { GUIDE as G } from '../lib/copy/blackboxGuideCopy';
  import { FORM } from '../lib/copy/blackboxConnectionCopy';
  import Field from './BlackboxStatusField.svelte';
  import Icon from './BlackboxStatusIcon.svelte';

  let { id, kind, progress, words, user, password, problem, onUser, onPassword, onVersion, buttons, control }: {
    id: GuideId; kind: GuideKind; progress: GuideState; words: ReturnType<typeof guideWords>;
    user: string; password: string; problem?: { field: string; message: string; all?: Record<string, string> };
    onUser: (value: string) => void; onPassword: (value: string) => void; onVersion: (value: string) => void;
    buttons: Button[]; control: Snippet<[Button]>;
  } = $props();
  let help = $state(false);
</script>

<section class="gd" class:gd-page={id === 'sql'} class:gd-card={id !== 'sql'} id="guide" data-guide={id} data-step={kind === 'rights' ? 2 : progress.step} data-kind={kind} aria-labelledby="g-h">
  {#if words.done}<p class="g-done"><Icon kind="good" /><span>{words.done}</span></p>{/if}
  {#if words.undone}<p class="g-still"><Icon kind="bad" /><span>{words.undone}</span></p>{/if}
  {#if words.count}<p class="g-count">{words.count}</p>{/if}
  <h4 class="g-title" id="g-h" tabindex="-1">{words.title}</h4>
  {#if progress.still}<p class="g-still"><Icon kind="bad" /><span>{#if progress.lead}<strong>{progress.lead}</strong>{' '}{/if}{progress.still}</span></p>
  {:else if words.why}<p class="g-why">{words.why}</p>{/if}
  <p class="g-do">{words.instruction}</p>
  {#if words.help}
    <p class="g-do"><button type="button" class="linkbtn" data-act="help" data-id="g" aria-expanded={help} aria-controls="help-g" onclick={() => { help = !help; }}>{words.help}</button></p>
    <div class="helpbox" id="help-g" hidden={!help}>{words.helpText}</div>
  {/if}
  {#if id === 'sql' && progress.step === 1}
    <fieldset class="wz-pre g-ver">
      <legend>{G.version}</legend>
      {#each G.versions as [key, label] (key)}
        <label class="pre"><span class="pre-top"><input type="radio" name="gv" value={key} checked={progress.version === key} onchange={() => onVersion(key)} /> {label}</span></label>
      {/each}
    </fieldset>
    <p class="g-small">{G.versionHelp}</p>
  {/if}
  {#if words.password}
    <div class="fields">
      {#if words.user}<Field id="g-usr" label={FORM.user} value={user} error={problem?.field === 'g-usr' ? problem.message : ''} onchange={onUser} />{/if}
      <Field id="g-pw" label={FORM.password} type="password" value={password} hint={id === 'mongo' ? G.mongoPassword : ''} error={problem?.field === 'g-pw' ? problem.message : ''} invalid={problem?.all?.['g-pw'] !== undefined} onchange={onPassword} />
    </div>
  {/if}
  {#if words.script}
    {#if words.fold}<details class="fold btnfold" open={words.open}><summary>{G.show}</summary><pre class="code" id="g-code">{words.script}</pre></details>
    {:else}<pre class="code" id="g-code">{words.script}</pre>{/if}
  {/if}
  {#if words.small}<p class="g-small">{words.small}</p>{/if}
  {#if words.wrong}<p class="g-small whole-hint">{words.wrong}</p>{/if}
  {#if id !== 'sql'}<div class="g-actions">{#each buttons as b (b.key)}{@render control(b)}{/each}</div>{/if}
</section>
