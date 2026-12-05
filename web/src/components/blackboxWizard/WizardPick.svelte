<script lang="ts">
  import type { Snippet } from 'svelte';
  import CatalogGate from '../blackboxChecks/CatalogGate.svelte';
  import RecordPicker from '../blackboxChecks/RecordPicker.svelte';
  import type { Catalog, CatalogItem, Selection } from '../../lib/blackboxChecks';
  import { wizardSelection, withWizardSelection, type PickArea, type WizardState } from '../../lib/blackboxWizard';

  // The What to record picker inside the Place a Blackbox pop-up and the Change on a card pop-up (BBCK-1, BBCK-2, BBCK-6). It draws the same
  // RecordPicker the Open status panels draw; the only difference is where the ticks are kept: here in the wizard's settings, there in the record route.
  let { wizard = $bindable(), area, extra }: { wizard: WizardState; area: PickArea; extra?: Snippet<[CatalogItem]> } = $props();

  // The ticks as the person left them. Kept here so a Custom with no change yet, and what it is measured against, survive until the step closes.
  let kept = $state<Selection | null>(null);
</script>

{#snippet picker(catalog: Catalog)}
  <RecordPicker
    {catalog}
    {area}
    selection={kept ?? wizardSelection(catalog, wizard, area)}
    onChange={(next) => { kept = next; wizard = withWizardSelection(catalog, wizard, area, next); }}
    {extra}
  />
{/snippet}

<CatalogGate children={picker} />
