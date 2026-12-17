import type { RemoteAsk } from './blackboxWhole';
import { FORM } from './copy/blackboxConnectionCopy';

/** The warning can be answered "go on" only when the server gave a token and the Encryption choice was made (it asks for a choice first otherwise). */
export const canAnswer = (ask: RemoteAsk): boolean => ask.token !== '' && ask.reason !== 'mongo-remote-encryption-needed';

export interface WarningView {
  /** The server's main sentence, then its sentence about the Encryption choice (the prototype's words when the server sent none). */
  lines: string[];
  /** The buttons, in order: key, label, whether it is the primary. */
  buttons: { key: 'warn-go' | 'warn-choose' | 'warn-cancel'; label: string; primary: boolean }[];
}

/**
 * The other-server box. Off: Save without encryption, Choose Encryption, Cancel. Any On choice: Save anyway, Cancel.
 * The same words with "Test" for Test only. A warning that cannot be answered offers Choose Encryption and Cancel.
 */
export function warningView(w: { mode: 'save' | 'test'; plain: boolean; insecure: boolean; ask: RemoteAsk }): WarningView {
  const test = w.mode === 'test';
  const second = w.ask.warning || (w.plain ? FORM.otherServerPlain : w.insecure ? FORM.otherServerInsecure : FORM.otherServerChecked);
  const lines = [w.ask.what || FORM.otherServerMain, ...(w.ask.reason === 'mongo-remote-encryption-needed' ? [] : [second])];
  const cancel = { key: 'warn-cancel' as const, label: FORM.warnCancel, primary: false };
  const choose = { key: 'warn-choose' as const, label: FORM.warnChoose, primary: false };
  if (!canAnswer(w.ask)) return { lines, buttons: [choose, cancel] };
  if (w.plain) return { lines, buttons: [{ key: 'warn-go', label: test ? FORM.warnTestPlain : FORM.warnSavePlain, primary: false }, choose, cancel] };
  return { lines, buttons: [{ key: 'warn-go', label: test ? FORM.warnTest : FORM.warnSave, primary: true }, cancel] };
}
