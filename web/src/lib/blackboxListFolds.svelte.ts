/**
 * Which "Pick items one by one" disclosure and which SQL check groups the person opened (BL-1089, prototype `ui.capList`).
 * Kept per picker and for the whole visit, like the other folds, so a save, a discard or a repaint does not close them.
 * Keys: the area ("sql"), or "sql.<n>" for the n-th check group.
 */
export const capList = $state<Record<string, boolean>>({});
