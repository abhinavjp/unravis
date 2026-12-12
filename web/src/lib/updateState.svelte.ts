import { api } from './api';
import { isUnreachableError } from './copy/unreachableCopy';
import { expectRestart, holdSession, noteCheckUnreachable } from './livenessCore';
import { updatePreviewNow } from './updateCheck';
import type { UpdateCheckReply } from './types';
import { visiblePoll } from './visibility';
import { GONE_AFTER_FAILURES, GONE_CHECK_MS, HICCUP_NOTE, RECOVER_CHECK_MS, RESTART_WAIT_MS, lostServer } from './updateLink';
import { normalizeVersion, parseableVersion, readSeen, shouldAutoOpen, writeSeen } from './updateNotes';

// The update status shown across the app: the "Version X is available" bar and the Help panel's Updates section.
// The program checks on its own timer; this only reads the last answer from the local server (no network call), when the page
// opens and every ten minutes after, so a long-open window still hears about a new version.
// While the page is hidden nothing is read (BL-429, visibility.ts): the first look after it is shown again happens at once when a full
// interval has passed, so a window that was minimised for an hour is current as soon as it is seen.

const DISMISSED_KEY = 'unravis.updateDismissed';
const REFRESH_MS = 10 * 60 * 1000;

export const updates = $state<{ reply: UpdateCheckReply | null; dismissed: string; historyRequested: boolean }>({
  reply: null, dismissed: readDismissed(), historyRequested: false
});

function readDismissed(): string {
  try { return localStorage.getItem(DISMISSED_KEY) ?? ''; } catch { return ''; }
}

/** Replaces the shared answer, for example with the reply to "Check for updates" or to a settings change. */
export function setUpdateReply(reply: UpdateCheckReply | null): void { updates.reply = reply; }

/** Whether this page has lost the app: it was restarted (an update) and now answers on another address, or not at all. */
export const appLink = $state<{ gone: boolean; recheckFailed: boolean }>({ gone: false, recheckFailed: false });
let failedReads = 0;

/** Notes that the app answered: whatever was thought lost is back. */
function appAnswered(): void { failedReads = 0; appLink.gone = false; appLink.recheckFailed = false; }

/** Notes a read that failed. A page that is waiting for the restart (the update was launched) gives up after a few misses. */
function readFailed(cause: unknown): void {
  if (!lostServer(cause)) return;
  failedReads += 1;
  // From the first lost read of a launched update this page stops sending its session token: the old address is free now, and a program
  // that takes it must not be handed the token. The page asks again only with a proof that needs no token on the wire (api.probeReturn).
  if (armed || updates.reply?.install?.state === 'launched') holdSession(true);
  if (failedReads >= GONE_AFTER_FAILURES && updates.reply?.install?.state === 'launched') markGone();
}

function markGone(): void {
  appLink.gone = true;
  installing.error = '';
  stopDownloadPoll?.();
  stopDownloadPoll = undefined;
  stopLaunchPoll?.();
  stopLaunchPoll = undefined;
  // The update was launched and the app has quit: it is restarting, usually at the same address with the same session. Wait for it.
  if (updates.reply?.install?.state === 'launched') beginRecovery();
}

// The restart after an update (docs/ui/update-restart-flow.md). The page that started the update waits for the app to come back at its own
// address. When it does, the page reloads and is the new version; no second page is needed. When it does not within RESTART_WAIT_MS (or
// something else answers there), the app came back at another address and opened its own page: this one says so.
//   none         nothing is expected.
//   restarting   the update was launched and the app is gone or about to be.
//   newWindow    the app did not come back here. The update screens say it opened in a new window.
export const restart = $state<{ phase: 'none' | 'restarting' | 'newWindow' }>({ phase: 'none' });
let armed = false; // an update was launched from, or is being watched by, this page
let launchedFrom = ''; // the version this page was running when the update was launched
let recovering = false;
let recoverTimer: ReturnType<typeof setTimeout> | undefined;
let recoverDeadline = 0;
let reloading = false;

/** This page has seen the update launched: lost connections are now the restart, not a stop (liveness), and a new version means reload. */
function armRestart(reply: UpdateCheckReply): void {
  if (!armed) { armed = true; launchedFrom = reply.current ?? ''; }
  expectRestart(true);
}

/** The app answered with something other than "launched" and no new version: the restart did not happen (or is over). Back to normal. */
function disarmRestart(): void {
  armed = false;
  launchedFrom = '';
  holdSession(false);
  stopRecovery();
  restart.phase = 'none';
  expectRestart(false);
}

function stopRecovery(): void {
  recovering = false;
  if (recoverTimer !== undefined) clearTimeout(recoverTimer);
  recoverTimer = undefined;
}

function reloadNow(): void {
  if (reloading) return;
  reloading = true;
  stopRecovery();
  try { window.location.reload(); } catch { reloading = false; }
}

/**
 * The app is at this address with a newer version than this page: prove it holds this page's session (and tell it this page is here, so it
 * opens no second page), then reload. Nothing else is trusted: an answer that cannot prove it is not the app, and the page does not reload onto it.
 */
async function reloadOntoNewVersion(): Promise<void> {
  if (reloading) return;
  stopRecovery();
  let answer: Awaited<ReturnType<typeof api.probeReturn>> = 'down';
  try { answer = await api.probeReturn(); } catch { /* not proved */ }
  if (answer === 'back') { holdSession(false); reloadNow(); return; }
  if (!armed) return;
  if (answer === 'refused') { holdSession(true); restart.phase = 'newWindow'; } else beginRecovery(); // not proved yet: keep asking
}

function beginRecovery(): void {
  if (recovering) return;
  recovering = true;
  holdSession(true);
  restart.phase = 'restarting';
  recoverDeadline = Date.now() + RESTART_WAIT_MS;
  recoverTimer = setTimeout(recoverStep, RECOVER_CHECK_MS);
}

async function recoverStep(): Promise<void> {
  recoverTimer = undefined;
  if (!recovering) return;
  let answer: Awaited<ReturnType<typeof api.probeReturn>> = 'down';
  try { answer = await api.probeReturn(); } catch { /* counts as not back yet */ }
  if (!recovering) return; // ended while the question was out
  if (answer === 'back') { holdSession(false); reloadNow(); return; } // only a copy that proved it holds this session
  // Another session answers at this address: the app came back as a new run, which opened its own page. Reloading would only fail.
  if (answer === 'refused' || Date.now() >= recoverDeadline) { recovering = false; restart.phase = 'newWindow'; return; }
  recoverTimer = setTimeout(recoverStep, RECOVER_CHECK_MS);
}

/** What the page last heard of the app's version through the light check (liveness). A change means the app was updated under this page. */
let probedVersion = '';
export function noteAppVersion(version: string | undefined, commit?: string): void {
  const now = (version ?? '') + (commit ? '/' + commit : '');
  if (!version) return;
  if (!probedVersion) { probedVersion = now; return; }
  if (now !== probedVersion) void reloadOntoNewVersion();
}

export async function refreshUpdateStatus(): Promise<void> {
  try {
    const reply = await api.updateStatus(updatePreviewNow());
    appAnswered();
    if (reply && typeof reply.status === 'string') {
      if (reply.install?.state === 'launched') armRestart(reply);
      else if (armed) {
        // The app answers and no longer says "launched": it was restarted at this address. A newer version than this page's is the update
        // (reload onto it); the same version means the update did not happen, and the page goes back to its normal state.
        if (reply.current && launchedFrom && reply.current !== launchedFrom) { void reloadOntoNewVersion(); return; }
        disarmRestart();
      }
      updates.reply = reply;
      if (reply.install?.state === 'ready' || reply.install?.state === 'launched') installing.error = ''; // an old refusal is stale now
      if (reply.install?.state === 'downloading') pollWhileDownloading(); // also after a page reload mid-download
      if (reply.install?.state === 'launched') pollWhileLaunched(); // also after a page reload mid-update
    }
  } catch (cause) {
    readFailed(cause);
    // A lost connection here is as good as a failed light check: the page says the app has stopped now, and that hides this bar,
    // rather than waiting up to 20 seconds for the next check. A refusal (401) is already reported by the request layer.
    if (isUnreachableError(cause)) noteCheckUnreachable();
    // otherwise the bar stays as it was
  }
}

/** "Check again" on the lost-app note: one more look; the note goes away when the app answers. */
export async function checkAppAgain(): Promise<void> {
  failedReads = 0;
  await refreshUpdateStatus();
  appLink.recheckFailed = appLink.gone; // still no answer: the note says so
  // After "opened in a new window": look for the app at this address once more, for another full wait.
  if (appLink.gone && armed && restart.phase === 'newWindow') beginRecovery();
}

/** "Not now": hides the bar for this version. A newer version shows it again. */
export function dismissUpdate(version: string): void {
  updates.dismissed = version;
  try { localStorage.setItem(DISMISSED_KEY, version); } catch { /* it then lasts until the page reloads */ }
}

/** Whether the bar should show for this answer. A running download keeps the bar open; every other state can be hidden with
 *  "Not now" or "Later" (for that version only). A hidden bar does not stop an automatic apply while nobody uses the app. */
export function updateBarVisible(reply: UpdateCheckReply | null, dismissed: string): boolean {
  if (!reply || reply.status !== 'available' || !reply.latest) return false;
  const state = reply.install?.state;
  if (state === 'downloading') return true;
  return reply.latest !== dismissed;
}

let stopDownloadPoll: (() => void) | undefined;
// The progress read while a download runs: once a second while the bar can be seen, not at all while it cannot. On show the next read
// is at once (more than a second has passed), so the bar jumps to where the download is.
function pollWhileDownloading(): void {
  if (stopDownloadPoll) return;
  stopDownloadPoll = visiblePoll(async () => {
    await refreshUpdateStatus();
    if (updates.reply?.install?.state === 'downloading') return true;
    stopDownloadPoll = undefined; // the poll ends itself when its run answers false
    return false;
  }, 1000);
}

let stopLaunchPoll: (() => void) | undefined;
// While an update is being applied the app quits and starts again. Look every few seconds, so the page notices it is gone (and then waits
// for it to come back, beginRecovery) instead of waiting for a button press to fail. It ends when the app answers with another state, or is
// gone. A plain timer, not visiblePoll: a page in a background tab must notice the restart too, or it would be left behind while the app
// opens a second page. Only a few requests, only while an update is being applied.
function pollWhileLaunched(): void {
  if (stopLaunchPoll || appLink.gone) return;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  const step = async (): Promise<void> => {
    timer = undefined;
    await refreshUpdateStatus();
    if (stopped) return;
    if (updates.reply?.install?.state === 'launched' && !appLink.gone) { timer = setTimeout(step, GONE_CHECK_MS); return; }
    stopLaunchPoll = undefined;
  };
  stopLaunchPoll = () => { stopped = true; if (timer !== undefined) clearTimeout(timer); };
  timer = setTimeout(step, GONE_CHECK_MS);
}

/** busy: a button was pressed and its answer has not come back. error: the reason the last press was refused, in plain words. */
export const installing = $state<{ busy: boolean; error: string }>({ busy: false, error: '' });

/** A press that fails because the app is gone is not an error to show raw ("Failed to fetch"): the bar says the app is gone instead. */
function failureText(cause: unknown): string {
  return cause instanceof Error && cause.message ? cause.message : 'That did not work. Try again.';
}

/** "Update now": starts the download, then watches its progress. */
export async function startUpdateDownload(): Promise<void> {
  if (installing.busy) return;
  installing.busy = true;
  installing.error = '';
  try {
    const reply = await api.updateDownload(updatePreviewNow());
    appAnswered();
    if (reply && typeof reply.status === 'string') updates.reply = reply;
    if (reply?.install?.state === 'downloading') pollWhileDownloading();
  } catch (cause) { await pressFailed(cause); } finally { installing.busy = false; }
}

/** "Install": opens the installer for the downloaded file. */
export async function startUpdateInstall(): Promise<void> {
  if (installing.busy) return;
  installing.busy = true;
  installing.error = '';
  try {
    const reply = await api.updateInstall(updatePreviewNow());
    appAnswered();
    if (reply && typeof reply.status === 'string') updates.reply = reply;
    if (reply?.install?.state === 'launched') { armRestart(reply); pollWhileLaunched(); } // look for the restart now, not only after a page reload
  } catch (cause) { await pressFailed(cause); } finally { installing.busy = false; }
}

async function pressFailed(cause: unknown): Promise<void> {
  if (lostServer(cause)) {
    // One more look before saying so: a single lost request on a live app is only a hiccup.
    try {
      const reply = await api.updateStatus(updatePreviewNow());
      appAnswered();
      if (reply && typeof reply.status === 'string') updates.reply = reply;
      // The press may have worked and only its reply was lost: if the read says the setup was launched, that is not an error. Keep watching.
      if (reply?.install?.state === 'launched') { installing.error = ''; armRestart(reply); pollWhileLaunched(); } else installing.error = HICCUP_NOTE;
    } catch (again) { if (lostServer(again)) markGone(); else installing.error = failureText(again); }
    return;
  }
  installing.error = failureText(cause);
  await refreshUpdateStatus();
}

/** True from the press of "Update now" until the installer has been started or the download failed: it spans download, check and install. */
export const updateFlow = $state<{ chaining: boolean }>({ chaining: false });
const sleep = (ms: number) => new Promise<void>(done => setTimeout(done, ms));
const DOWNLOAD_PATIENCE_MS = 15 * 60 * 1000;

/** The one-step "Update now": downloads the update, waits until it is checked and ready, then starts the installer.
 *  An update that is already downloaded goes straight to the install. A failure stops it and shows in the reply (`install.state` 'failed'). */
export async function updateNow(): Promise<void> {
  if (updateFlow.chaining) return;
  updateFlow.chaining = true;
  try {
    if (updates.reply?.install?.state !== 'ready') {
      await startUpdateDownload();
      if (installing.error) return;
      const give = Date.now() + DOWNLOAD_PATIENCE_MS;
      while (updates.reply?.install?.state === 'downloading' && Date.now() < give) await sleep(400);
    }
    if (updates.reply?.install?.state === 'ready') await startUpdateInstall();
  } finally { updateFlow.chaining = false; }
}

/** The person has read what an update nobody watched did. */
export async function dismissUpdateResult(): Promise<void> {
  try {
    const reply = await api.updateResultDismiss();
    if (reply && typeof reply.status === 'string') updates.reply = reply;
  } catch { updates.reply = updates.reply ? { ...updates.reply, result: undefined } : null; }
}

// Presence: while the page is visible and the person touched it in the last five minutes, tell the program every 45 seconds, so an
// update is never applied while the app is being used. The program decides "in use" from these pings (two minutes after the last).
const PRESENCE_MS = 45 * 1000;
const TOUCH_WINDOW_MS = 5 * 60 * 1000;
// Opening the page counts as a touch only while it is visible and focused (a person just opened it); a page that comes back in the
// background after an update does not.
let lastTouch = (typeof document !== 'undefined' && document.visibilityState === 'visible' && document.hasFocus()) ? Date.now() : 0;

function startPresence(): () => void {
  const touch = () => { lastTouch = Date.now(); };
  const events = ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart'] as const;
  for (const name of events) window.addEventListener(name, touch, { passive: true });
  // The rule is unchanged: a ping goes out only while the page is visible and was touched in the last five minutes. A hidden page sends
  // nothing, so the program sees no ping, and two minutes after the last one it counts the app as not in use. The timer itself now
  // sleeps while hidden (a wake-up that sent nothing); on show it pings at once if the last look was more than 45 seconds ago.
  const ping = () => {
    if (document.visibilityState !== 'visible' || Date.now() - lastTouch > TOUCH_WINDOW_MS) return;
    void api.uiPresence().catch(() => { /* a missed ping only makes the app look idle for a moment */ });
  };
  const stop = visiblePoll(ping, PRESENCE_MS, { immediate: true });
  return () => { stop(); for (const name of events) window.removeEventListener(name, touch); };
}

/** Starts reading the status. Returns the function that stops it. */
export function startUpdateWatch(): () => void {
  // The first read is at once; the next ones every ten minutes, only while the page is visible.
  const stopStatus = visiblePoll(async () => { await refreshUpdateStatus(); }, REFRESH_MS, { immediate: true });
  const stopPresence = startPresence();
  return () => { stopStatus(); stopPresence(); };
}

// What's new: whether the window is open, and the version whose notes the person last read (kept in this browser).
export const whatsNew = $state<{ open: boolean; after: boolean; seen: string }>({ open: false, after: false, seen: readSeen() });

/** Opens the "What's new" window. `after` is true when it opens by itself because the app was just updated. */
export function openWhatsNew(after = false): void { whatsNew.after = after; whatsNew.open = true; }

/** Closes the window and remembers that the notes up to the installed version were read. */
export function closeWhatsNew(current: string): void {
  whatsNew.open = false;
  if (parseableVersion(current)) { whatsNew.seen = normalizeVersion(current); writeSeen(current); }
}

/** Run once the installed version is known: a first run just remembers the version; a newer version than the one last read opens the window. */
export function checkWhatsNewOnStart(current: string): void {
  if (!parseableVersion(current) || whatsNew.open) return;
  if (!whatsNew.seen) { whatsNew.seen = normalizeVersion(current); writeSeen(current); return; }
  if (shouldAutoOpen(whatsNew.seen, current)) openWhatsNew(true);
}
