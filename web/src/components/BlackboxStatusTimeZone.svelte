<script lang="ts">
  import { timeZone, TIME_ZONE_OPTIONS, type TimeZoneChoice } from '../lib/timeZone.svelte';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import Field from './BlackboxStatusField.svelte';

  let { value = $bindable<TimeZoneChoice>() }: { value: TimeZoneChoice } = $props();
  const options = DETAIL.zones.flatMap(([zone, label]): [string, string][] => {
    const option = TIME_ZONE_OPTIONS.find((o) => o.zone === zone);
    return option ? [[option.id, label]] : [];
  });
  // The list is the five zones the recorder offers. "This computer" that is one of the five shows as that zone; a saved choice outside the list is still shown, so the screen never hides what is set.
  const current = $derived.by(() => {
    const choice = value ?? timeZone.choice;
    if (choice !== 'local') return choice;
    return TIME_ZONE_OPTIONS.find((o) => o.id !== 'local' && o.zone === timeZone.browserZone && options.some(([id]) => id === o.id))?.id ?? choice;
  });
  const shown = $derived.by(() => {
    const extra = TIME_ZONE_OPTIONS.find((o) => o.id === current && !options.some(([id]) => id === o.id));
    return extra ? [...options, [extra.id, extra.label] as [string, string]] : options;
  });
</script>

<Field id="z-sel" label={DETAIL.showZone} value={current} options={shown} onchange={(v) => { value = v as TimeZoneChoice; }} />
