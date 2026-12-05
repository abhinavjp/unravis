// The proofs the page and the app swap after an update restart (server: internal/sessionproof, ReturnClientProof and ReturnServerProof).
// While the app restarts, its old address is free for a moment and another program on this PC could take it, so the page must never send
// its session token to whatever answers there. It sends a fresh random nonce and a proof that it holds the token (HMAC-SHA256 of the label,
// this page's port and the nonce); the app answers with the same kind of proof under the other label, and the page reloads only when that
// answer checks out. A program that does not hold the token can do neither, and the port in the proof stops it relaying to the real app.

const CLIENT_LABEL = 'unravis-return-client-v1';
const SERVER_LABEL = 'unravis-return-server-v1';
const NONCE_BYTES = 32;

const hex = (bytes: ArrayBuffer | Uint8Array): string => Array.from(new Uint8Array(bytes), (b) => b.toString(16).padStart(2, '0')).join('');

/** A fresh random nonce, 64 lowercase hex characters. Throws when the browser has no secure random source (the caller treats that as "not back"). */
export function newReturnNonce(): string {
  const bytes = new Uint8Array(NONCE_BYTES);
  globalThis.crypto.getRandomValues(bytes);
  return hex(bytes);
}

async function proof(label: string, token: string, port: string, nonce: string): Promise<string> {
  const encoder = new TextEncoder();
  const key = await globalThis.crypto.subtle.importKey('raw', encoder.encode(token), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return hex(await globalThis.crypto.subtle.sign('HMAC', key, encoder.encode(label + '\0' + port + '\0' + nonce)));
}

/** What the page sends to show the app that it holds the token. `port` is this page's port (location.port). */
export const returnClientProof = (token: string, port: string, nonce: string): Promise<string> => proof(CLIENT_LABEL, token, port, nonce);

/** What the app must answer for the page to trust it. */
export const returnServerProof = (token: string, port: string, nonce: string): Promise<string> => proof(SERVER_LABEL, token, port, nonce);

/** Compares two proofs without stopping at the first difference. */
export function sameProof(a: unknown, b: string): boolean {
  if (typeof a !== 'string' || a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < b.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}
