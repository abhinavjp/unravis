/**
 * A drawer opened from inside a native modal dialog (the Blackbox status pop-up) has to live inside that dialog. A modal dialog sits in the
 * browser's top layer, which no z-index can rise above, so a drawer left on the page body would open behind it. This is the action that
 * moves a stacked drawer's scrim and box into the topmost open modal dialog. With no modal dialog open the node stays where it is.
 */
export function topModalDialog(doc: Document = document): HTMLDialogElement | null {
  const open = [...doc.querySelectorAll<HTMLDialogElement>('dialog[open]')].filter((d) => d.matches(':modal'));
  return open.length ? open[open.length - 1] : null;
}

export function liftIntoModal(node: HTMLElement, active: boolean): { destroy(): void } | void {
  if (!active) return;
  const host = topModalDialog();
  if (!host || node.parentElement === host) return;
  host.appendChild(node);
  return { destroy() { node.remove(); } };
}
