// The "How much to keep" summary line: which numbers it shows, and whether it starts with "Custom. ".

export interface KeepField<K extends string = string> { key: K; min: number; max: number; whole: boolean }
export type KeepPreset = readonly [id: string, label: string, gb: number, days: number];

/** A typed box is usable when it is a number inside min..max (and whole where required). */
export function keepNumberOk(f: KeepField, text: string): boolean {
  const t = String(text).trim();
  const n = Number(t);
  return !(t === '' || !Number.isFinite(n) || n < f.min || n > f.max || f.whole && !Number.isInteger(n));
}

/** The numbers the sentence shows: the typed value, or the last saved one while the box is not valid yet. */
export function keepShownValues<K extends string>(fields: readonly KeepField<K>[], draft: Record<K, string>, saved: Record<K, number | string>): Record<K, string> {
  const out = {} as Record<K, string>;
  for (const f of fields) out[f.key] = keepNumberOk(f, draft[f.key]) ? String(Number(draft[f.key])) : String(saved[f.key]);
  return out;
}

/** The preset whose values equal the shown ones (the picked one first, then the first that fits), else undefined. */
export function keepMatch(presets: readonly KeepPreset[], disk: boolean, shown: Record<string, string>, picked?: string): string | undefined {
  const fits = ([, , gb, days]: KeepPreset) => +shown.keepDays === days && (!disk || +shown.maxGB === gb && +shown.minFreePercent === 10);
  const pick = picked === undefined ? undefined : presets.find((p) => p[0] === picked);
  if (pick && fits(pick)) return pick[0];
  return presets.find(fits)?.[0];
}
