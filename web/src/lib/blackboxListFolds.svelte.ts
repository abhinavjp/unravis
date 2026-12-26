/**
 * Which "Pick items one by one" disclosure and which SQL check groups the person opened (BL-1089, prototype `ui.capList`).
 * Kept per picker and for the whole visit, like the other folds, so a save, a discard or a repaint does not close them.
 * Keys: the area ("sql"), or "sql.<n>" for the n-th check group. No entry means the person has not touched it, so the screen's own
 * default applies (Custom opens the list); an entry, true or false, is the person's last choice and wins over that default.
 */
export const capList = $state<Record<string, boolean>>({});

/**
 * One owner for a disclosure's open state. The initial openness is applied once when the element is created
 * (never as a reactive attribute), so a later change of `custom` or `capList` cannot re-open what the person
 * just closed. After that only the person's toggles write `capList`. The toggle event that the initial
 * programmatic open raises is ignored, so the default open of Custom is not stored as the person's choice.
 */
export function listFold(el: HTMLDetailsElement, args: { key: string; initial: boolean }) {
  let skip = false;
  let prev = args.initial;
  if (args.initial && !el.open) { skip = true; el.open = true; }
  const onToggle = () => {
    if (skip) { skip = false; if (el.open) return; }
    if (capList[args.key] !== el.open) capList[args.key] = el.open;
  };
  el.addEventListener('toggle', onToggle);
  return {
    update(next: { key: string; initial: boolean }) {
      if (!prev && next.initial && !el.open) { skip = true; el.open = true; }
      prev = next.initial;
    },
    destroy() { el.removeEventListener('toggle', onToggle); },
  };
}
