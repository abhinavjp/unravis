// The proofs the page and the app swap after an update restart (server: internal/sessionproof, ReturnClientProof and ReturnServerProof).
// While the app restarts, its old address is free for a moment and another program on this PC could take it. The reply that says an update
// was launched gives the page a return secret, which the next copy also gets; the page never sends it anywhere. It sends a fresh random nonce
// and a proof that it holds the secret (HMAC-SHA256 of the label, this page's port and the nonce); the app answers with a proof under another
// label. A copy that started after the update adds its new port and a salt, from which both sides work out a single-use launch code for its new session: the
// code is not in the answer, so a program that relays the exchange gets nothing it can use.

const CLIENT_LABEL = 'unravis-return-client-v1';
const SERVER_LABEL = 'unravis-return-server-v1';
const CODE_LABEL = 'unravis-return-code-v1';
const NONCE_BYTES = 32;

const hex = (bytes: ArrayBuffer | Uint8Array): string => Array.from(new Uint8Array(bytes), (b) => b.toString(16).padStart(2, '0')).join('');

/** A fresh random nonce, 64 lowercase hex characters. Throws when the browser has no secure random source (the caller treats that as "not back"). */
export function newReturnNonce(): string {
  const bytes = new Uint8Array(NONCE_BYTES);
  globalThis.crypto.getRandomValues(bytes);
  return hex(bytes);
}

async function proof(label: string, secret: string, ...parts: string[]): Promise<string> {
  const encoder = new TextEncoder();
  const key = await globalThis.crypto.subtle.importKey('raw', encoder.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return hex(await globalThis.crypto.subtle.sign('HMAC', key, encoder.encode([label, ...parts].join('\0'))));
}

/** What the page sends to show the app that it holds the secret. `port` is this page's port (location.port). */
export const returnClientProof = (secret: string, port: string, nonce: string): Promise<string> => proof(CLIENT_LABEL, secret, port, nonce);

/** What the app must answer for the page to trust it. `salt` and `next` (the port the app is on now) are ''
 *  from the copy that launched the update and is still running. */
export const returnServerProof = (secret: string, port: string, nonce: string, salt: string, next: string): Promise<string> => proof(SERVER_LABEL, secret, port, nonce, salt, next);

/** The single-use launch code of the copy that started after the update. */
export const returnLaunchCode = (secret: string, port: string, nonce: string, salt: string): Promise<string> => proof(CODE_LABEL, secret, port, nonce, salt);

/** Compares two proofs without stopping at the first difference. */
export function sameProof(a: unknown, b: string): boolean {
  if (typeof a !== 'string' || a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < b.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}
