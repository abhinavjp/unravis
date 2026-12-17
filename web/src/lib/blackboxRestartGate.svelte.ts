/**
 * Why the buttons that act on the recorder are off while it restarts (BL-1049), or '' when they are on. The status panel sets it from
 * the item of this PC; any button that restarts or stops the recorder (Start recording, Stop recorder, every Save that restarts)
 * reads it, so a form that is built elsewhere can switch its button off with the same words:
 *   disabled={busy || !!restartGate.reason}   and show {restartGate.reason} beside it.
 */
export const restartGate = $state({ reason: '' });
