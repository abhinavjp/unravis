// The rules for "can this page still reach the Unravis app" (W-02, RV-UI-1 part 2). Plain TypeScript with no framework and no imports, so
// the request layer (api.ts, cases.ts) can report into it without pulling in the screen's reactive store, and without an import cycle.
// The screens read the reactive mirror in liveness.svelte.ts.
//
// Every answer from the app clears the count, every lost connection adds one. Three lost connections in a row, or one failed light check
// (liveness.svelte.ts), say the app has stopped. A page whose session the app refuses after that belongs to an earlier run (a new run has
// a new session), which Reload cannot fix. Only a lost connection (code `unreachable`) may be reported here: a read that ran out of time
// (`timeout`) is a slow app, not a stopped one, and a long import must never raise this alarm.

/** How many lost connections in a row say the app has stopped (one or two are a hiccup). */
export const STOP_AFTER_MISSES = 3;

/** The longest a restart is expected for: after this the app counts as stopped again even if nothing ended the expectation. */
export const RESTART_EXPECT_MS = 15 * 60 * 1000;

export interface LivenessState {
  /** The app does not answer. Cleared by the next answer. */
  stopped: boolean;
  /** The app answers but refuses this page's session: it was started again. Stays until the page is closed or reloaded. */
  earlier: boolean;
  /** When the app last answered this page (ms since 1970), or 0 if it never did. */
  lastHeardAt: number;
}

const state: LivenessState = { stopped: false, earlier: false, lastHeardAt: 0 };
const listeners = new Set<() => void>();
let misses = 0;
let watching = false;
let expectUntil = 0;

const changed = (): void => { for (const listener of [...listeners]) listener(); };

/** A copy of the state as it is now. */
export const livenessSnapshot = (): LivenessState => ({ ...state });

/** Calls `listener` after every change. Returns the function that stops it. */
export function onLivenessChange(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/**
 * An update was started from this page, so the app is about to quit and start again: for a while a lost connection (or a refused session
 * from the new run) is the restart, not a stop. The stopped and earlier-run banners stay quiet while this is on; the update screens say
 * "restarting" instead, so the page never shows two states that disagree. Set it when the install is launched, clear it when the app
 * answers with anything other than "launched". It also ends by itself after RESTART_EXPECT_MS.
 */
export function expectRestart(on: boolean): void {
  expectUntil = on ? Date.now() + RESTART_EXPECT_MS : 0;
  changed();
}

const restarting = (): boolean => Date.now() < expectUntil;

let held = false;

/**
 * Once an update is launched the app may quit at any moment and another program may take its address, so the page must not send its session
 * token to whatever answers there. True from the moment the page learns the install was launched; lifted only after the app has proved
 * itself (api.probeReturn). The request layer sends nothing while this is true.
 */
export function holdSession(on: boolean): void { held = on; }
export const sessionHeld = (): boolean => held;

let secret = '';

/**
 * What this page recognises the app by after an update restart (returnProof.ts). It comes with the first reply that says "launched", is kept
 * in memory only and is never sent. The app keeps one for as long as it runs, so a later value is not taken over the first. It is forgotten
 * once the update turns out not to have happened; the next launched reply brings it again.
 */
export function keepReturnSecret(value: string): void { secret ||= value; }
export function forgetReturnSecret(): void { secret = ''; }
export const returnSecret = (): string => secret;

/**
 * Every part of the program that is fetched on first use goes through here. While the page waits for an update restart, another program may
 * answer at its address, and a script from it would run inside this page and could read the secret: so nothing is fetched then. What was
 * already loaded keeps working.
 */
export function loadCode<T>(importer: () => Promise<T>): Promise<T> {
  return held || secret ? Promise.reject(new Error('Unravis is being updated.')) : importer();
}

/** Tells the rules that the light check is running (so a refused session is read as an earlier run even before any stop). */
export function setLivenessWatching(on: boolean): void { watching = on; }

/** The app answered a request (any answer, even a refusal of the request itself): it is there. */
export function noteAnswered(): void {
  misses = 0;
  state.stopped = false;
  state.lastHeardAt = Date.now();
  changed();
}

/** A request never got an answer. Only an `unreachable` failure may be passed in; a time-limit failure is not one. */
export function noteUnreachable(): void {
  misses += 1;
  if (misses >= STOP_AFTER_MISSES && !restarting()) state.stopped = true;
  changed();
}

/** The light check could not reach the app: one is enough. */
export function noteCheckUnreachable(): void {
  if (!restarting()) state.stopped = true;
  changed();
}

/**
 * The app refused this page's session (401). After a stop, or while the light check runs, that means a newer run has started and this
 * page belongs to the one before. Before any of that (the start screen) the start error already says it, so nothing is added.
 */
export function noteRefused(): void {
  if (restarting()) return; // the new run of an update has a new session: the update screens say so
  if (!state.stopped && !watching) return;
  misses = 0;
  state.stopped = false;
  state.earlier = true;
  changed();
}

/**
 * For the request layers that call `fetch` themselves (BL-728): reports whether the app answered. A network failure (TypeError)
 * counts as unreachable; a cancel or time limit does not. A 401 is left to the caller, which knows whether the session was refused
 * (noteRefused) or a key was wrong (noteAnswered).
 */
export async function reportedFetch(doFetch: () => Promise<Response>): Promise<Response> {
  let response: Response;
  try {
    response = await doFetch();
  } catch (error) {
    if (error instanceof TypeError) noteUnreachable();
    throw error;
  }
  if (response.status !== 401) noteAnswered();
  return response;
}

/** For tests: back to a page that has heard nothing yet. */
export function resetLiveness(): void {
  misses = 0;
  watching = false;
  expectUntil = 0;
  held = false;
  secret = '';
  state.stopped = false;
  state.earlier = false;
  state.lastHeardAt = 0;
  changed();
}
