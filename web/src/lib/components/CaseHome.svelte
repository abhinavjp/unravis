<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { api, ApiError } from '../api';
  import { app, caseErased, closeTracing, goHome, openAnalysis, openCase, openCaseImport, openCaseImportRetry, openConnections, openSidePanel, openTracing, results, scope } from '../appState.svelte';
  import { pacedTimeout } from '../visibility';
  import { JOB_POLL_MS, PREPARING_POLL_MS, believedState, caseCode, CaseApiError, deleteRetry, closeCase, getCaseView, isCaseChanged, isCaseGone, isCaseLocked, listImports, preparingAfterError, reopenCase, retryInPage, runRetry, type CaseInfo, type CaseView, type ImportRecord, type RetryItem } from '../cases';
  import { archiveButton, closeButton, closedEraseAt, readsCaseData, reopenButton, retryAction, retryServerName } from '../caseLifecycle';
  import { archiveFilePath, archivedActions, type ArchiveDrawerKind } from '../archiveModel';
  import { ARCHIVE_TEXT, filesMadeText, restoredNewNotice } from '../copy/archiveCopy';
  import ArchiveDrawers from './ArchiveDrawers.svelte';
  import { CASE_HOME_TEXT, closedEraseText, retryKindLabel, retryWhyText } from '../copy/caseHomeCopy';
  import { errorText, importerLabel, formatBytes } from '../copy/importCopy';
  import { fetchHealthRuns, type HealthRun } from '../health';
  import { stateLabel } from '../ledger';
  import { holdLedger, ledger, refreshLedger } from '../ledgerStore.svelte';
  import { buildStory, shortText } from '../story';
  import { caseAdded } from '../caseAdded.svelte';
  import { newestWins, readOnReturn, sameRead, watchReturn } from '../storyReturn';
  import { isHidden } from '../visibility';
  import { guidedOpenFor } from '../guided/stepModel';
  import GuidedAnalysis from './guided/GuidedAnalysis.svelte';
  import { TRACING_TEXT } from '../copy/tracingCopy';
  import { setDocTitle } from '../docTitle';
  import { lazyComponent } from '../lazy';
  import { formatTime } from '../time';
  import { timeZone } from '../timeZone.svelte';
  import { caseSpan, resourceFiles } from '../resourceSpan';
  import { getCaseKeyStatus } from '../caseKeyApi';
  import { keyEndingLabel, type CaseKeyStatus } from '../caseKey';
  import { CASE_KEY_TEXT } from '../copy/caseKeyCopy';
  import { ERASE_TEXT } from '../copy/eraseCopy';
  import { eraseOffered } from '../erase';
  import { requestRestore } from '../restoreIntent';
  import CaseKeyCard from '../../components/CaseKeyCard.svelte';
  import CaseKeyPage from '../../components/CaseKeyPage.svelte';
  import EraseCase from '../../components/EraseCase.svelte';
  import HealthPanel from './HealthPanel.svelte';
  import SourcesHub from '../../components/sources/SourcesHub.svelte';
  import { HUB_TEXT } from '../copy/sourcesCopy';

  const TracingPaper = lazyComponent(() => import('../../components/TracingPaper.svelte'));
  // The resource counters of the case's host files (BL-495j): its code (and the chart library) is read only when the case page is on screen.
  const ResourcePanel = lazyComponent(() => import('../../components/ResourcePanel.svelte'));

  // One page per case: the story (what happened, in order), the theories, the health checks, the analysis and the files.
  // Everything here is read from what the case already saved. Nothing runs by itself.
  const caseId = $derived(app.activeCaseId);

  // `locked`: the case has its own key and it is not entered yet. `untrusted`: an older version made it and it cannot be opened.
  let phase = $state<'loading' | 'ready' | 'gone' | 'failed' | 'locked' | 'untrusted'>('loading');
  // What the page shows over the home: the case key page or the Erase dialog. Each is a page of its own with one main button.
  let view = $state<'home' | 'key' | 'erase'>('home');
  let keyStatus = $state<CaseKeyStatus>({ ownKey: false, locked: false });
  let keyNote = $state('');
  let info = $state.raw<CaseView | null>(null);
  // The "needs another try" list the case keeps, the item being tried, and the notes this page shows about a move on the case.
  let reopening = $state(false);
  let closing = $state(false);
  let changed = $state(false);
  let lifeProblem = $state('');
  let tryingId = $state(0);
  let retryNote = $state<Record<number, string>>({});
  // Where focus goes when the button that was pressed leaves the page (Reopen, or an item that is done or removed).
  let headingEl = $state<HTMLElement>();
  let retriesEl = $state<HTMLElement>();
  let reloadEl = $state<HTMLButtonElement>();
  let imports = $state.raw<ImportRecord[]>([]);
  let health = $state.raw<HealthRun[]>([]);
  let theoryProblem = $state(false);
  let sharedCount = $state(0);
  let copying = $state(false);
  let copyNote = $state('');
  let copyProblem = $state('');
  // The case the guided view was opened on. Another case starts at its own home.
  let guidedFor = $state('');
  const guidedOpen = $derived(guidedOpenFor(guidedFor, caseId));
  // The case the Investigation timeline is open on. The app holds it (not this page) so the browser's Back and Forward and a reload can open and close it.
  const tracingOpen = $derived(!!caseId && app.tracingCase === caseId);
  // An archived case has no timeline (its files cannot be read). A reload or Back and Forward that lands on its timeline returns to the case page.
  // A closed case keeps its timeline as a viewer (UI-R2-03): it only reads, so closing the case in another tab does not send this page back.
  $effect(() => { if (phase === 'ready' && tracingOpen && isArchived) closeTracing(); });
  // The tab title names the screen: the timeline, else the case. The cleanup puts the plain app title back.
  $effect(() => { if (phase === 'ready') return setDocTitle(timelineShown ? TRACING_TEXT.heading : info?.title || caseCode(caseId)); });
  let controller: AbortController | null = null;
  let rereadRun = 0;
  // Counts the reads of the whole page (load). A re-read that began before one of them must not write over what that read decided, such as a locked or gone case.
  let pageLoads = 0;
  // Set when the page goes away: a re-read that was held for a read of the page is not run for a page that is no longer there.
  let destroyed = false;
  let loadedFor = '';

  // An archived case offers no analysis, files, checks or theories (spec section 9): the page shows its record and the way back.
  const offersWork = $derived(!info || readsCaseData(info));
  const theories = $derived(offersWork ? ledger.items : []);
  const showJump = $derived(offersWork);
  const story = $derived(buildStory({ info, imports, health, theories, history: info?.history }));
  const keptFiles = $derived(imports.filter(record => record.status === 'ok'));
  // The Resource counters panel exists only for a case that holds counter files (Windows Performance Monitor, SQL, runtime, Redis, Mongo, Linux samples,
  // the live recording): a case with only IIS or app logs mounts nothing, so it reads nothing, draws nothing and moves nothing. The panel reads the audit
  // window on screen, the period those files cover (for its "Show that period" offer) and the API P95 of the analysis already on screen.
  const counterFiles = $derived(resourceFiles(imports));
  const filesSpan = $derived(caseSpan(counterFiles));
  const apiWindows = $derived((results.analysis?.loadWindows ?? []).map(item => ({ at: item.at, p95Ms: item.timing.p95?.valueMs ?? null })));
  // An archived case reads no files, so the header counts them from the case record until the working copy is freed; after that there is no count.
  const filesShown = $derived(offersWork ? keptFiles.length : info?.archive?.freed ? null : (info?.imports ?? 0));
  const hasIis = $derived(keptFiles.some(record => record.importer === 'iis-w3c'));
  // A case that is not open (closed, archived) or is untrusted is read-only: nothing can be added, so the buttons that add say so up front.
  const readOnly = $derived(!!info && (!!info.untrusted || believedState(info) !== 'open'));
  const reopenState = $derived(info ? reopenButton(info, reopening) : 'hidden');
  const closeState = $derived(info ? closeButton(info, closing) : 'hidden');
  // Once another tab has moved the case this page is out of date: nothing that moves the case is offered until it is reloaded.
  const stale = $derived(changed);
  const retries = $derived(info?.retries ?? []);

  // Archive, restore and free. The drawer is local to this page; the notice says what the last move made, until another move or a reload.
  let archiveDrawer = $state<ArchiveDrawerKind | null>(null);
  let archiveNote = $state('');
  const archiveState = $derived(info ? archiveButton(info) : 'hidden');
  const isArchived = $derived(!!info && believedState(info) === 'archived');
  const isClosed = $derived(!!info && believedState(info) === 'closed');
  // When a closed case will be erased: 30 days after it was closed. Said on the closed page, so the deadline is in view when it starts (CASES-10).
  const eraseAt = $derived(isClosed ? closedEraseAt(info?.closed) : null);
  const timelineShown = $derived(tracingOpen && !isArchived);
  /* The case page proper (not the key, erase, locked or untrusted pages, which stay one narrow column): a side column with the case facts and a wide column of blocks. */
  const homeShown = $derived(!!caseId && phase === 'ready' && view === 'home' && !timelineShown && !guidedOpen);
  const archivedMoves = $derived(info ? archivedActions(info) : null);
  const madeCount = $derived(info?.archive?.files?.length || info?.filesMade || 0);
  const currentFile = $derived(info?.archive?.current ?? null);
  const archivingNow = $derived(!!info && believedState(info) === 'archiving');

  function archiveMoved(kind: ArchiveDrawerKind, made: CaseInfo | null) {
    void (async () => {
      // A move changes what the page may ask for (an archived case has no files or checks to read, a restored one has them again), so the
      // whole page is read again, quietly. Restore as new leaves this case as it was.
      if (kind === 'restore-as-new') await rereadFiles(); else if (caseId) await load(caseId, true);
      if (kind === 'restore-in-place') archiveNote = ARCHIVE_TEXT.restoreInPlaceDone;
      else if (kind === 'free') archiveNote = ARCHIVE_TEXT.freeDone;
      else if (kind === 'restore-as-new' && made) archiveNote = restoredNewNotice(made.title || caseCode(made.id), caseCode(made.id));
    })();
  }
  // The button that opened the drawer: Esc or Close puts focus back on it (the drawer also tries, but this works whichever way the drawer closed).
  let drawerOpener: HTMLElement | null = null;
  function openArchiveDrawer(kind: ArchiveDrawerKind, opener: HTMLElement) {
    drawerOpener = opener;
    archiveNote = '';
    archiveDrawer = kind;
  }
  // The drawer hands focus back to the button that opened it. When that button is gone (an archive finished, the page changed) the case name takes it.
  function closeArchiveDrawer() {
    const was = archiveDrawer;
    archiveDrawer = null;
    // Closed while the archive runs: read the case again so the page shows that it is being archived (and keeps showing how far it has got).
    if (was === 'archive' && caseId) void load(caseId, true);
    const opener = drawerOpener;
    drawerOpener = null;
    void tick().then(() => {
      if (opener?.isConnected && !(opener as HTMLButtonElement).disabled) { opener.focus(); return; }
      const now = document.activeElement; if (!now || now === document.body) headingEl?.focus();
    });
  }
  // The small "Jump to" row under the title: the page is long, so each part is one press away (CASES-28).
  const JUMPS = [
    { id: 'analysis', label: CASE_HOME_TEXT.analysisHeading },
    { id: 'tracing', label: TRACING_TEXT.heading },
    { id: 'theories', label: CASE_HOME_TEXT.theoriesHeading },
    { id: 'health', label: CASE_HOME_TEXT.healthHeading },
    { id: 'sources', label: HUB_TEXT.heading },
    { id: 'files', label: CASE_HOME_TEXT.filesHeading },
    { id: 'key', label: CASE_KEY_TEXT.homeLabel }
  ];
  function jumpTo(id: string) {
    const heading = document.getElementById('home-' + id);
    if (!heading) return;
    heading.setAttribute('tabindex', '-1');
    heading.scrollIntoView({ block: 'start', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
    heading.focus({ preventScroll: true });
  }
  // The saved case file's full path goes to the clipboard, so the person can paste it into a file dialog (CASES-20). A refused clipboard changes nothing.
  let copiedFile = $state(false);
  async function copyCaseFile() {
    const path = archiveFilePath(currentFile);
    if (!path) return;
    try { await navigator.clipboard.writeText(path); copiedFile = true; setTimeout(() => { copiedFile = false; }, 2500); } catch { copiedFile = false; }
  }
  function archiveChanged() { archiveDrawer = null; changed = true; void tick().then(() => reloadEl?.focus()); }

  // quiet: the page is read again after a move on the case (archive, restore, free), so it stays on screen and does not show the loading text.
  // An add that lands while a read of the page is on its way is not dropped and does not race it: the re-read waits for that read to end, then runs once.
  // Each kind of answer keeps the newest read that succeeded, so a newer failed read never erases or replaces a good answer.
  let loadsOpen = 0;
  let rereadWanted = '';
  async function load(id: string, quiet = false) {
    loadsOpen += 1;
    try { await loadPage(id, quiet); } finally {
      loadsOpen -= 1;
      if (loadsOpen === 0 && rereadWanted) { const wanted = rereadWanted; rereadWanted = ''; if (!destroyed && wanted === caseId) void rereadFiles(); }
    }
  }
  async function loadPage(id: string, quiet: boolean) {
    // The newest read wins: a quiet re-read that is still on its way (after an add) must not put its older answer over this one.
    rereadRun += 1;
    pageLoads += 1;
    controller?.abort();
    const mine = new AbortController();
    controller = mine;
    if (!quiet) phase = 'loading';
    // Another case: what this page holds of the last one (its health checks) is let go at once, so it can never show in this case's story.
    if (loadedFor !== id) {
      health = [];
      imports = [];
      caseReads = newestWins();
      fileReads = newestWins();
      healthReads = newestWins();
    }
    loadedFor = id;
    const caseToken = caseReads.begin();
    const fileToken = fileReads.begin();
    lastReadAt = Date.now();
    copyNote = '';
    copyProblem = '';
    sharedCount = 0;
    changed = false;
    lifeProblem = '';
    retryNote = {};
    view = 'home';
    keyNote = '';
    // The case is read first, with its key status beside it: an archived case answers 409 to its files, checks and theories, so those
    // are not asked for. A case that is gone, locked or untrusted is told apart before anything else is read.
    const [caseView, keys] = await Promise.allSettled([getCaseView(id, mine.signal), getCaseKeyStatus(id, mine.signal)]);
    if (mine.signal.aborted || id !== caseId) return;
    const found = caseView.status === 'fulfilled' ? caseView.value : null;
    const refused = caseView.status === 'rejected' && (isCaseGone(caseView.reason) || isCaseLocked(caseView.reason) || refusedWith(caseView, 'untrusted-case'));
    const reads = found ? readsCaseData(found) : !refused;
    holdLedger(id, !reads);
    const none = <T,>(value: T): Promise<T> => Promise.resolve(value);
    // The theories read takes no signal: an aborted load stops waiting for it, so it never holds a re-read that is waiting for this load to end.
    const aborted = new Promise<void>((resolve) => { if (mine.signal.aborted) resolve(); else mine.signal.addEventListener('abort', () => resolve(), { once: true }); });
    const healthToken = healthReads.begin();
    const [files, runs, theory] = await Promise.allSettled([reads ? listImports(id, mine.signal) : none<ImportRecord[]>([]), reads ? fetchHealthRuns(id, mine.signal) : none<HealthRun[]>([]), reads ? Promise.race([refreshLedger(), aborted]) : none<void>(undefined)]);
    if (mine.signal.aborted || id !== caseId) return;
    if (files.status === 'rejected' && isCaseGone(files.reason)) { phase = 'gone'; return; }
    if (caseView.status === 'rejected' && isCaseGone(caseView.reason)) { phase = 'gone'; return; }
    keyStatus = keys.status === 'fulfilled' ? keys.value : { ownKey: false, locked: false };
    if (refusedWith(caseView, 'case-locked') || refusedWith(files, 'case-locked')) { phase = 'locked'; return; }
    if (refusedWith(caseView, 'untrusted-case')) { phase = 'untrusted'; return; }
    if (caseView.status === 'rejected' && files.status === 'rejected') { phase = 'failed'; return; }
    if (found && caseReads.accept(caseToken)) info = found;
    if (files.status === 'fulfilled' && fileReads.accept(fileToken)) imports = files.value;
    // A health read that failed puts nothing in and takes no turn: the checks already shown stay, and an older good answer is not held back.
    // (A case opened afresh starts with none, see above.)
    if (runs.status === 'fulfilled' && healthReads.accept(healthToken)) health = runs.value;
    theoryProblem = theory.status === 'rejected';
    phase = 'ready';
    if (theory.status === 'fulfilled' && ledger.items.length === 0) void findShared(mine.signal);
  }

  function refusedWith(result: PromiseSettledResult<unknown>, reason: string): boolean {
    return result.status === 'rejected' && result.reason instanceof CaseApiError && result.reason.reason === reason;
  }

  // A case key was added, changed or removed (or the case was locked again). A locked case goes back to its key page; otherwise the new
  // state is kept and a short note says what changed.
  function keyChanged(status: CaseKeyStatus, note: string) {
    keyStatus = status;
    if (status.locked) { void load(caseId); return; }
    keyNote = note;
    view = 'home';
    void tick().then(() => headingEl?.focus());
  }

  // After an erase the case is gone: the list is shown, with one line left where the case was.
  function erasedDone() {
    const id = caseId;
    caseErased(id);
    goHome();
  }

  function restoreFromFile() {
    requestRestore();
    goHome();
  }

  async function backFromDialog() {
    view = 'home';
    await tick();
    headingEl?.focus();
  }

  // Theories written before cases kept their own are offered once, and only while this case has none.
  async function findShared(signal: AbortSignal) {
    try {
      const shared = (await api.ledgerSharedList()) ?? [];
      if (!signal.aborted) sharedCount = shared.length;
    } catch { /* silent on purpose: the one-time offer of old theories is a convenience; without it nothing is wrong or stuck */ }
  }

  async function copyShared() {
    const id = caseId;
    if (copying || !id) return;
    copying = true;
    copyProblem = '';
    try {
      await api.ledgerCopyShared(id);
    } catch (error) {
      // 409: another tab already put theories in this case. That is fine; they are read in below.
      if (!(error instanceof ApiError && error.status === 409)) {
        if (id === caseId) copyProblem = CASE_HOME_TEXT.copyFailed;
        copying = false;
        return;
      }
    }
    try {
      await refreshLedger();
      if (id === caseId) { sharedCount = 0; copyNote = CASE_HOME_TEXT.copyDone; }
    } catch {
      if (id === caseId) copyProblem = CASE_HOME_TEXT.copyFailed;
    } finally {
      copying = false;
    }
  }

  // Whatever is added to this case (files in the Add files pop-up, or a source in Add data) shows in the story at once, without waiting for the pop-up
  // to close: the case, its files and its health checks are read again, quietly (no loading screen, no focus move). One read for each successful add,
  // none for a failed one. `everything` (coming back to the page) also reads the theories, which another tab may have changed.
  // A read that fails keeps what the page shows. An answer that says what the page already shows is not put in, so nothing is redrawn.
  let lastReadAt = 0;
  let rereadsOpen = 0;
  // Each case owns its read turns. A slow older answer may be shown only when no newer successful answer has been shown; a failed read takes no turn.
  let caseReads = newestWins();
  let fileReads = newestWins();
  let healthReads = newestWins();
  async function rereadFiles(everything = false) {
    const id = caseId;
    if (!id || phase !== 'ready' || destroyed) return;
    const mine = ++rereadRun;
    const loadsBefore = pageLoads;
    lastReadAt = Date.now();
    rereadsOpen += 1;
    const caseToken = caseReads.begin();
    const fileToken = fileReads.begin();
    const healthToken = healthReads.begin();
    try {
      // The case was erased in another tab: say so (the page for a case that is gone, which reads nothing more) instead of showing it as if it were there.
      const fresh = await getCaseView(id).catch((error: unknown) => { if (isCaseGone(error)) return null; throw error; });
      if (!fresh) { if (id === caseId && mine === rereadRun) gone(); return; }
      const reads = readsCaseData(fresh);
      // Gone from this page while the case was read: nothing more is read or taken. A newer re-read does not discard this one's answer;
      // the per-kind turns below decide which successful answer is shown.
      if (id !== caseId) return;
      const [fileResult, healthResult] = await Promise.allSettled([reads ? listImports(id) : Promise.resolve([] as ImportRecord[]), reads ? fetchHealthRuns(id) : Promise.resolve(null)]);
      const theoriesRead = everything && reads ? refreshLedger().catch(() => { /* the theories keep what they show */ }) : Promise.resolve();
      // Checked again after the reads: nothing is written when another case was opened, or when a read of the whole page began meanwhile (it
      // may have ended locked or gone, and decides what the page shows). A newer re-read does not discard this one's answer; the per-kind
      // turns below decide which successful answer is shown. A files read that says the case is locked goes back to the key page, as before.
      if (id !== caseId || destroyed || loadsBefore !== pageLoads) return;
      if (fileResult.status === 'rejected' && lockedUnder(fileResult.reason)) return;
      if (caseReads.accept(caseToken) && !sameRead(info, fresh)) info = fresh;
      if (fileResult.status === 'fulfilled' && fileReads.accept(fileToken) && !sameRead(imports, fileResult.value)) imports = fileResult.value;
      if (healthResult.status === 'fulfilled' && healthResult.value && healthReads.accept(healthToken) && !sameRead(health, healthResult.value)) health = healthResult.value;
      await theoriesRead;
    } catch (error) { lockedUnder(error); /* otherwise the page keeps the list it had */ } finally { rereadsOpen -= 1; }
  }
  // Coming back to the page (the browser tab is shown again, the window is focused): something may have been added elsewhere (another tab, the API).
  // At most one read per couple of seconds, never while another read or a move on the case is running, and not after another tab moved the case.
  function backOnPage() {
    if (!readOnReturn({
      ready: phase === 'ready' && view === 'home' && !!caseId && !destroyed, hidden: isHidden(), changedElsewhere: changed,
      busy: loadsOpen > 0 || rereadsOpen > 0 || reopening || closing || tryingId !== 0, lastReadAt, now: Date.now()
    })) return;
    void rereadFiles(true);
  }
  let seenAdd = caseAdded.seq;
  $effect(() => {
    const seq = caseAdded.seq;
    if (seq === seenAdd) return;
    seenAdd = seq;
    const id = caseAdded.caseId;
    if (id !== untrack(() => caseId)) return;
    if (loadsOpen > 0) rereadWanted = id; else void untrack(() => rereadFiles());
  });

  async function rereadHealth() {
    const id = caseId;
    if (!id) return;
    const token = healthReads.begin();
    try {
      const runs = await fetchHealthRuns(id);
      if (id === caseId && healthReads.accept(token)) health = runs;
    } catch (error) { lockedUnder(error); /* otherwise the story keeps the list it had */ }
  }

  // The case was locked (for example in another tab) while this page showed it: read it again, which ends on the key card. True when it was that.
  function lockedUnder(error: unknown): boolean {
    if (!isCaseLocked(error)) return false;
    if (caseId) void load(caseId);
    return true;
  }

  function gone() { phase = 'gone'; }

  // The Investigation timeline closes back onto this page; focus goes back to the button that opened it.
  function leaveTracing() {
    closeTracing();
    void tick().then(() => document.getElementById('home-tracing-open')?.focus());
  }

  // A move on the case sends what this page believes about it. If another tab moved the case first, the server says so (409, M2): the page
  // shows that and offers a reload, and changes nothing by itself.
  function lifeFailed(error: unknown) {
    if (error instanceof DOMException && error.name === 'AbortError') return;
    if (lockedUnder(error)) return;
    if (isCaseGone(error)) { gone(); return; }
    if (isCaseChanged(error)) { changed = true; void tick().then(() => reloadEl?.focus()); return; }
    lifeProblem = error instanceof Error && 'status' in error ? errorText(error as never) : errorText({ status: 0, reason: 'unreachable', message: '' });
  }

  async function reopen() {
    const id = caseId;
    if (!info || reopening || stale || reopenState !== 'enabled') return;
    reopening = true;
    lifeProblem = '';
    let done = false;
    try {
      await reopenCase(id, believedState(info));
      await rereadFiles();
      done = true;
    } catch (error) { lifeFailed(error); } finally { reopening = false; }
    // The Reopen button is gone now, so focus goes to the case name instead of falling back to the top of the page.
    if (done) { await tick(); headingEl?.focus(); }
  }

  async function close() {
    const id = caseId;
    if (!info || closing || stale || closeState !== 'enabled') return;
    closing = true;
    lifeProblem = '';
    let done = false;
    try {
      await closeCase(id, believedState(info));
      await rereadFiles();
      done = true;
    } catch (error) { lifeFailed(error); } finally { closing = false; }
    // The Close button is gone now (Reopen takes its place), so focus goes to the case name.
    if (done) { await tick(); headingEl?.focus(); }
  }

  async function reload() {
    changed = false; lifeProblem = '';
    if (!caseId) return;
    await load(caseId);
    await tick();
    headingEl?.focus();
  }

  // After an item is done or removed its button is gone: focus goes to the same item if it is still there, else the next one, else the case name.
  async function focusRetry(index: number, id: number) {
    await tick();
    const rows = retriesEl ? [...retriesEl.querySelectorAll<HTMLElement>('li')] : [];
    const row = rows.find(item => item.dataset.retry === String(id)) ?? rows[Math.min(index, rows.length - 1)];
    ((row?.querySelector<HTMLButtonElement>('button:not(:disabled)')) ?? headingEl)?.focus();
  }

  async function tryAgain(item: RetryItem) {
    const id = caseId;
    if (!info || tryingId !== 0 || stale) return;
    if (retryAction(item, info) === 'add-file') {
      const serverName = retryServerName(item);
      if (serverName) openCaseImportRetry(serverName); else openCaseImport();
      return;
    }
    const index = retries.findIndex(row => row.id === item.id);
    tryingId = item.id;
    retryNote = { ...retryNote, [item.id]: '' };
    try {
      await runRetry(id, item.id, believedState(info));
      await rereadFiles();
    } catch (error) {
      if (lockedUnder(error)) return;
      if (retryInPage(error)) retryNote = { ...retryNote, [item.id]: CASE_HOME_TEXT.retryInPage };
      else if (isCaseChanged(error) || isCaseGone(error)) lifeFailed(error);
      else retryNote = { ...retryNote, [item.id]: CASE_HOME_TEXT.retryFailed };
    } finally { tryingId = 0; }
    await focusRetry(index, item.id);
  }

  async function dropRetry(item: RetryItem) {
    const id = caseId;
    if (tryingId !== 0 || stale) return;
    const index = retries.findIndex(row => row.id === item.id);
    tryingId = item.id;
    try { await deleteRetry(id, item.id, info ? believedState(info) : undefined); await rereadFiles(); } catch (error) { lifeFailed(error); } finally { tryingId = 0; }
    await focusRetry(index, item.id);
  }

  $effect(() => {
    const id = caseId;
    if (id && id !== loadedFor) void load(id);
  });
  onMount(() => {
    const stopWatching = watchReturn(backOnPage);
    return () => { destroyed = true; stopWatching(); controller?.abort(); };
  });

  // An archive that runs while its drawer is closed (closed on purpose, or the page was reloaded) is followed here, so it never finishes unseen.
  $effect(() => {
    const now = info;
    const id = caseId;
    if (!id || !now || archiveDrawer || believedState(now) !== 'archiving') return;
    // Slower while the page is hidden, at once on show (BL-429).
    return pacedTimeout(() => { if (id === caseId && !archiveDrawer) void load(id, true); }, JOB_POLL_MS);
  });

  // An old case builds its helper indexes once, in the background, and says so ("Preparing this case"). The case is read again, only the
  // case itself (not the files, checks or theories, and the page does not go back to its home), until it stops saying so. Reading stops
  // when the page is not showing the case (loading, gone, locked, erase or key page), when the case is gone, locked or read-only here, and
  // after a few failed reads in a row (a read that fails once is tried again at the next turn). An answer that says what the page already
  // shows is not put in, so nothing is redrawn.
  let preparingTurn = $state(0);
  let preparingFailures = 0;
  // True once reading gave up (BL-667): the note then says so, instead of claiming for ever that the case is being prepared.
  let preparingStalled = $state(false);
  $effect(() => {
    const id = caseId;
    void preparingTurn;
    if (!id || phase !== 'ready' || view !== 'home' || !info?.preparing) { preparingFailures = 0; preparingStalled = false; return; }
    return pacedTimeout(() => { void rereadPreparing(id); }, PREPARING_POLL_MS);
  });
  async function rereadPreparing(id: string) {
    const token = caseReads.begin();
    try {
      const fresh = await getCaseView(id);
      if (destroyed || id !== caseId || phase !== 'ready') return;
      preparingFailures = 0;
      preparingStalled = false;
      if (caseReads.accept(token) && !sameRead(info, fresh)) info = fresh;
    } catch (error) {
      if (destroyed || id !== caseId || phase !== 'ready') return;
      const next = preparingAfterError(error, ++preparingFailures);
      if (next === 'gone') { gone(); return; }
      if (next === 'locked') { lockedUnder(error); return; }
      if (next === 'stop') { preparingStalled = true; return; }
    }
    preparingTurn += 1;
  }

  // Every date on this page follows the time zone choice in the header (London by default), like the start screen's case list.
  const when = (value: string): string => formatTime(value, { zone: timeZone.zone, year: true, precision: 'minute', fallback: value });
  const kindLabel = { case: CASE_HOME_TEXT.kindCase, file: CASE_HOME_TEXT.kindFile, health: CASE_HOME_TEXT.kindHealth, theory: CASE_HOME_TEXT.kindTheory } as const;
</script>

<div class="case-home" class:wide={timelineShown} class:home={homeShown}>
  <!-- On the timeline (and the slow call screen inside it) the one way back is the timeline's own button, so "All cases" is not drawn a second time (ANALYSIS-15). -->
  {#if !timelineShown}
  <div class="top">
    <button type="button" class="secondary-button" aria-label={CASE_HOME_TEXT.backLabel} onclick={goHome}>&larr; {CASE_HOME_TEXT.back}</button>
  </div>
  {/if}

  {#if !caseId || phase === 'gone'}
    <div class="notice" role="alert">{CASE_HOME_TEXT.gone}</div>
  {:else if phase === 'loading'}
    <div class="loading-state" role="status"><div class="loading-pulse"></div><p>{CASE_HOME_TEXT.loading}</p></div>
  {:else if phase === 'failed'}
    <div class="inline-error" role="alert">{CASE_HOME_TEXT.failed}</div>
    <div><button type="button" class="secondary-button" onclick={() => void load(caseId)}>{CASE_HOME_TEXT.retry}</button></div>
  {:else if view === 'erase'}
    <EraseCase {caseId} title={info?.title ?? ''} archivePath={archiveFilePath(currentFile) || undefined} believed={info ? believedState(info) : undefined} onDone={erasedDone} onCancel={() => void backFromDialog()} />
  {:else if phase === 'locked'}
    <CaseKeyCard {caseId} ending={keyStatus.ending} onErased={erasedDone} onOpened={() => void load(caseId).then(() => tick()).then(() => headingEl?.focus())} onCancel={goHome} />
    <p class="note forgot-key">{ERASE_TEXT.forgot} <button type="button" class="link-button" aria-haspopup="dialog" onclick={() => { view = 'erase'; }}>{ERASE_TEXT.open}</button></p>
  {:else if phase === 'untrusted'}
    <section class="block untrusted" aria-labelledby="untrusted-title">
      <p class="eyebrow">Case {caseCode(caseId)} · {ERASE_TEXT.untrustedEyebrow}</p>
      <h2 id="untrusted-title" tabindex="-1" bind:this={headingEl}>{ERASE_TEXT.untrustedTitle}</h2>
      <p class="note">{ERASE_TEXT.untrustedWhy}</p>
      <p class="note">{ERASE_TEXT.untrustedSafe}</p>
      <div class="actions">
        <button type="button" class="primary-button" onclick={restoreFromFile}>{ERASE_TEXT.restore}</button>
        <button type="button" class="secondary-button" onclick={() => { view = 'erase'; }}>{ERASE_TEXT.open}</button>
      </div>
    </section>
  {:else if view === 'key'}
    <CaseKeyPage {caseId} status={keyStatus} masterState={app.lockState} onChanged={keyChanged} onCancel={() => void backFromDialog()} />
  {:else if timelineShown}
    {#key caseId}
      <TracingPaper {caseId} title={info?.title || caseCode(caseId)} closed={isClosed} readOnly={readOnly && !isClosed} onClose={leaveTracing} />
    {/key}
  {:else if guidedOpen}
    {#key caseId}
      <GuidedAnalysis {caseId} closed={!!info?.closed} {readOnly} {hasIis} onAddData={openCaseImport} onClose={() => (guidedFor = '')} />
    {/key}
  {:else}
    <div class="home-cols">
    <header class="head">
      <p class="eyebrow">{CASE_HOME_TEXT.heading} · {caseCode(caseId)}</p>
      <h2 tabindex="-1" bind:this={headingEl}>{info?.title || caseCode(caseId)}</h2>
      <p class="note">{CASE_HOME_TEXT.intro}</p>
      <dl class="counts">
        {#if info?.created}<div><dt>{CASE_HOME_TEXT.created}</dt><dd>{when(info.created)}</dd></div>{/if}
        {#if filesShown !== null}<div><dt>{CASE_HOME_TEXT.filesCount}</dt><dd>{filesShown}</dd></div>{/if}
        <div><dt>{CASE_HOME_TEXT.theoriesCount}</dt><dd>{theories.length}</dd></div>
        <div><dt>{CASE_HOME_TEXT.checksCount}</dt><dd>{health.length}</dd></div>
        {#if retries.length > 0}<div><dt>{CASE_HOME_TEXT.retryCount}</dt><dd>{retries.length}</dd></div>{/if}
      </dl>
      {#if showJump}
        <nav class="jump-row" aria-label={CASE_HOME_TEXT.jumpLabel}>
          <span>{CASE_HOME_TEXT.jumpLabel}</span>
          {#each JUMPS as jump (jump.id)}<button type="button" class="link-button" onclick={() => jumpTo(jump.id)}>{jump.label}</button>{/each}
        </nav>
      {/if}
      {#if madeCount > 0}<p class="note files-made">{filesMadeText(madeCount)}</p>{/if}
      {#if info?.untrusted}<p class="notice" role="status">{CASE_HOME_TEXT.untrusted}</p>
      {:else if isArchived}
        <p class="notice" role="status">{info?.missing ? ARCHIVE_TEXT.workingCopyMissing : info?.archive?.freed ? ARCHIVE_TEXT.freedNote : ARCHIVE_TEXT.archivedNote}</p>
        <p class="note">{ARCHIVE_TEXT.archivedWork}</p>
        {#if currentFile}<p class="note case-file-line">{ARCHIVE_TEXT.caseFileLine}: <code>{currentFile.name}</code>{currentFile.folder ? ' ' + ARCHIVE_TEXT.inFolder + ' ' : ''}{#if currentFile.folder}<code>{currentFile.folder}</code>{/if}{currentFile.keyEnding ? ' · ' + ARCHIVE_TEXT.keyEnding + ' ' + currentFile.keyEnding : ''} <button type="button" class="quiet-button" data-testid="copy-case-file" onclick={() => void copyCaseFile()}>{copiedFile ? ARCHIVE_TEXT.copied : ARCHIVE_TEXT.copyPath}</button></p>{/if}
      {:else if archivingNow}
        <p class="notice" role="status">{ARCHIVE_TEXT.archivingNote}{info?.percent !== undefined ? ' ' + info.percent + '%' : ''}</p>
        <div class="actions"><button type="button" class="secondary-button" aria-haspopup="dialog" disabled={stale} onclick={(e) => openArchiveDrawer('archive', e.currentTarget)}>{ARCHIVE_TEXT.showProgress}</button></div>
      {:else if info && believedState(info) === 'closed'}<p class="notice" role="status">{CASE_HOME_TEXT.closedNote}{#if eraseAt} {closedEraseText(when(eraseAt))}{/if}</p>{/if}
      {#if archiveNote}<p class="notice" role="status">{archiveNote}</p>{/if}
      {#if info?.preparing}<p class="notice" role="status" data-testid="case-preparing">{preparingStalled ? CASE_HOME_TEXT.preparingStalled : CASE_HOME_TEXT.preparing}</p>{/if}
      {#if archiveState !== 'hidden' || isArchived || closeState !== 'hidden'}
        <div class="actions">
          {#if archiveState !== 'hidden'}<button type="button" class="secondary-button" aria-haspopup="dialog" disabled={archiveState !== 'enabled' || stale} onclick={(e) => openArchiveDrawer('archive', e.currentTarget)}>{ARCHIVE_TEXT.archiveButton}</button>{/if}
          {#if archivedMoves?.restoreInPlace}<button type="button" class="secondary-button" aria-haspopup="dialog" disabled={stale} onclick={(e) => openArchiveDrawer('restore-in-place', e.currentTarget)}>{ARCHIVE_TEXT.restore}</button>{/if}
          {#if archivedMoves?.restoreAsNew}<button type="button" class="secondary-button" aria-haspopup="dialog" disabled={stale} onclick={(e) => openArchiveDrawer('restore-as-new', e.currentTarget)}>{ARCHIVE_TEXT.restoreAsNewMenu}</button>{/if}
          {#if archivedMoves?.free}<button type="button" class="secondary-button danger" aria-haspopup="dialog" disabled={stale} onclick={(e) => openArchiveDrawer('free', e.currentTarget)}>{ARCHIVE_TEXT.freeMenu}</button>{/if}
          {#if closeState !== 'hidden'}<button type="button" class="secondary-button" disabled={closeState !== 'enabled' || stale} aria-busy={closeState === 'busy'} aria-describedby="home-close-hint" onclick={() => void close()}>{closeState === 'busy' ? CASE_HOME_TEXT.closing : CASE_HOME_TEXT.closeButton}</button>{/if}
        </div>
      {/if}
      {#if closeState !== 'hidden'}
        <p class="note after-actions" id="home-close-hint">{CASE_HOME_TEXT.closeHint}</p>
      {/if}
      {#if reopenState !== 'hidden'}
        <div class="actions">
          <button type="button" class="secondary-button" disabled={reopenState !== 'enabled' || stale} aria-busy={reopenState === 'busy'} onclick={() => void reopen()}>{reopenState === 'busy' ? CASE_HOME_TEXT.reopening : CASE_HOME_TEXT.reopenButton}</button>
        </div>
        {#if reopenState === 'enabled' && !stale}<p class="note after-actions">{CASE_HOME_TEXT.reopenHint}</p>{/if}
      {/if}
      <div aria-live="polite">
        {#if changed}
          <div class="inline-error" role="alert">{CASE_HOME_TEXT.changedElsewhere} <button type="button" class="secondary-button" bind:this={reloadEl} onclick={() => void reload()}>{CASE_HOME_TEXT.reload}</button></div>
        {/if}
        {#if lifeProblem}<div class="inline-error" role="alert">{lifeProblem}</div>{/if}
      </div>
    </header>

    <div class="home-blocks">
    {#if retries.length > 0}
      <section class="block full" aria-labelledby="home-retries">
        <h3 id="home-retries">{CASE_HOME_TEXT.retryHeading}</h3>
        <p class="note">{CASE_HOME_TEXT.retryIntro}</p>
        <ul class="retries" bind:this={retriesEl}>
          {#each retries as item (item.id)}
            {@const action = info ? retryAction(item, info) : 'hidden'}
            <li data-retry={item.id}>
              <div class="retry-main">
                <span class="state">{retryKindLabel(item.kind)}</span>
                {#if item.label}<strong>{item.label}</strong>{/if}
                {#if retryWhyText(item)}<p class="note" data-testid="retry-why">{retryWhyText(item)}</p>{/if}
                {#if retryNote[item.id]}<p class="note" role="status">{retryNote[item.id]}</p>{/if}
                {#if action === 'reopen-first'}<p class="note">{CASE_HOME_TEXT.retryClosed}</p>{/if}
                {#if action === 'in-wizard'}<p class="note">{CASE_HOME_TEXT.retryInPage}</p>{/if}
                {#if action === 'add-file'}<p class="note" data-testid="retry-recopy">{CASE_HOME_TEXT.retryAddFileNote}</p>{/if}
              </div>
              {#if action !== 'hidden'}
                <div class="actions">
                  {#if action === 'retry' || action === 'add-file'}
                    <button type="button" class="secondary-button" disabled={tryingId !== 0 || stale} onclick={() => void tryAgain(item)}>{tryingId === item.id ? CASE_HOME_TEXT.retrying : action === 'add-file' ? CASE_HOME_TEXT.retryAddFile : CASE_HOME_TEXT.retryButton}</button>
                  {/if}
                  <button type="button" class="secondary-button" disabled={tryingId !== 0 || stale || action === 'reopen-first'} onclick={() => void dropRetry(item)}>{CASE_HOME_TEXT.retryDrop}</button>
                </div>
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    {#if offersWork}
    <section class="block" aria-labelledby="home-analysis">
      <h3 id="home-analysis">{CASE_HOME_TEXT.analysisHeading}</h3>
      <p class="note">{CASE_HOME_TEXT.analysisText} {CASE_HOME_TEXT.analysisHint}</p>
      <div><button type="button" class="primary-button" onclick={openAnalysis}>{CASE_HOME_TEXT.analysisButton}</button></div>
    </section>

    <section class="block" aria-labelledby="home-tracing">
      <h3 id="home-tracing">{TRACING_TEXT.heading}</h3>
      <p class="note">{TRACING_TEXT.entryNote}</p>
      <div><button id="home-tracing-open" type="button" class="secondary-button" onclick={openTracing}>{TRACING_TEXT.entryButton}</button></div>
    </section>

    {/if}

    <section class="block full" aria-labelledby="home-story">
      <h3 id="home-story">{CASE_HOME_TEXT.storyHeading}</h3>
      <p class="note">{CASE_HOME_TEXT.storyIntro}</p>
      {#if story.length === 0}
        <p class="empty">{CASE_HOME_TEXT.storyNone}</p>
      {:else}
        <ol class="story">
          {#each story as event (event.id)}
            <li class={'tone-' + event.tone}>
              <time datetime={event.at}>{when(event.at)}</time>
              <div>
                <p class="title"><span class="kind">{kindLabel[event.kind]}</span> {event.title}</p>
                {#if event.detail}<p class="detail">{event.detail}</p>{/if}
              </div>
            </li>
          {/each}
        </ol>
      {/if}
      <p class="note gap">{CASE_HOME_TEXT.storyGap}</p>
    </section>

    {#if offersWork}
    <section class="block full" aria-labelledby="home-theories">
      <h3 id="home-theories">{CASE_HOME_TEXT.theoriesHeading}</h3>
      <p class="note">{CASE_HOME_TEXT.theoriesIntro}</p>
      <div aria-live="polite">
        {#if theoryProblem}<div class="inline-error" role="alert">{CASE_HOME_TEXT.theoriesFailed}</div>{/if}
        {#if copyProblem}<div class="inline-error" role="alert">{copyProblem}</div>{/if}
        {#if copyNote}<p class="note" role="status">{copyNote}</p>{/if}
      </div>
      {#if theories.length === 0}
        <p class="empty">{CASE_HOME_TEXT.theoriesNone}</p>
      {:else}
        <ul class="theories">
          {#each theories as theory (theory.id)}
            <li><span class="state">{stateLabel(theory.state)}</span> {shortText(theory.text, 160)}</li>
          {/each}
        </ul>
      {/if}
      {#if sharedCount > 0 && theories.length === 0}
        <div class="offer">
          <strong>{CASE_HOME_TEXT.copyHeading}</strong>
          <p class="note">{CASE_HOME_TEXT.copyText}</p>
          <div><button type="button" class="secondary-button" disabled={copying || readOnly} onclick={() => void copyShared()}>{copying ? CASE_HOME_TEXT.copying : CASE_HOME_TEXT.copyButton}</button></div>
        </div>
      {/if}
      <div class="actions">
        <button type="button" class="secondary-button" aria-haspopup="dialog" disabled={readOnly && theories.length === 0} onclick={() => openSidePanel('ledger')}>{theories.length ? CASE_HOME_TEXT.theoriesOpen : CASE_HOME_TEXT.theoriesAdd}</button>
      </div>
    </section>

    <section class="block full" aria-labelledby="home-health">
      <h3 id="home-health">{CASE_HOME_TEXT.healthHeading}</h3>
      <p class="note">{CASE_HOME_TEXT.healthText}</p>
      <HealthPanel {caseId} embedded onGone={gone} onRan={() => void rereadHealth()} />
    </section>

    <!-- Resource counters (BL-495j): only when the case holds counter files. The panel's window is its own here; it never moves the analysis zoom. -->
    {#if counterFiles.length > 0}
      <div class="resource-slot full">
        {#key caseId + ':' + counterFiles.length}<ResourcePanel {caseId} query={scope.query} zone={timeZone.zone} span={filesSpan} {apiWindows} ownWindow onGone={gone} />{/key}
      </div>
    {/if}

    <section class="block full" aria-labelledby="home-sources">
      <h3 id="home-sources">{HUB_TEXT.heading}</h3>
      <p class="note">{HUB_TEXT.intro}</p>
      <SourcesHub {caseId} readOnly={readOnly || stale} onGone={gone} onAddFiles={openCaseImport} onAddMongo={() => void openConnections('new')} />
    </section>

    <section class="block" aria-labelledby="home-files">
      <h3 id="home-files">{CASE_HOME_TEXT.filesHeading}</h3>
      {#if keptFiles.length === 0}
        <p class="empty">{CASE_HOME_TEXT.filesNone}</p>
      {:else}
        <ul class="files">
          {#each keptFiles as file (file.id)}
            <li><strong>{file.fileName}</strong> <span>{importerLabel(file.importer)} · {file.rows} {CASE_HOME_TEXT.filesRows}{file.rejected > 0 ? ' · ' + file.rejected + ' ' + CASE_HOME_TEXT.filesSkipped : ''} · {formatBytes(file.bytes)}</span></li>
          {/each}
        </ul>
      {/if}
      <div class="actions"><button type="button" class="secondary-button" aria-haspopup="dialog" disabled={readOnly} onclick={openCaseImport}>{CASE_HOME_TEXT.filesAdd}</button></div>
    </section>

    <section class="block" aria-labelledby="home-key">
      <h3 id="home-key">{CASE_KEY_TEXT.homeLabel}{#if keyStatus.ownKey && keyEndingLabel(keyStatus.ending)} <span class="sticker">{keyEndingLabel(keyStatus.ending)}</span>{/if}</h3>
      <p class="note">{keyStatus.ownKey ? CASE_KEY_TEXT.sealedCase + ' ' + CASE_KEY_TEXT.separate : CASE_KEY_TEXT.createHelp}</p>
      {#if keyNote}<p class="note" role="status">{keyNote}</p>{/if}
      <div class="actions"><button type="button" class="secondary-button" aria-haspopup="dialog" onclick={() => { keyNote = ''; view = 'key'; }}>{keyStatus.ownKey ? CASE_KEY_TEXT.homeManage : CASE_KEY_TEXT.homeAdd}</button></div>
    </section>
    {/if}

    {#if info && eraseOffered(info)}
      <section class="block" aria-labelledby="home-erase">
        <h3 id="home-erase">{ERASE_TEXT.open}</h3>
        <p class="note">{ERASE_TEXT.removes} {ERASE_TEXT.archiveKept}</p>
        <div class="actions"><button type="button" class="secondary-button danger" aria-haspopup="dialog" onclick={() => { view = 'erase'; }}>{ERASE_TEXT.open}</button></div>
      </section>
    {/if}
    </div>
    </div>
  {/if}
</div>

<ArchiveDrawers drawer={archiveDrawer} {info} onClose={closeArchiveDrawer} onChanged={archiveChanged} onGone={() => { archiveDrawer = null; gone(); }} onOpenNew={(id) => { archiveDrawer = null; openCase(id); }} onDone={archiveMoved} />

<style>
  /* width: 100% matters: a grid item with margin auto shrinks to its content, so its width (and everything inside) moved sideways
     whenever hover text or table rows changed. With a fixed width the column only ever stops at its max-width. */
  .case-home { display: grid; gap: 20px; width: 100%; max-width: var(--form-max); margin: 0 auto; padding: 8px 0 48px; }
  /* The Investigation timeline needs room for its plot; the other pages of the case keep the narrow column. */
  .case-home.wide, .case-home.home { max-width: var(--page-max); }
  /* The case page on a wide window: the case facts and actions stay in view in a side column; the blocks fill the rest, two across where they are short. */
  .home-cols { display: grid; gap: 20px 32px; min-width: 0; }
  .home-blocks { display: grid; gap: 20px; min-width: 0; }
  .home-blocks .block .note, .home-blocks .block .empty { max-width: var(--read-max); }
  /* Decided by the width of the case page itself, not the window, so a narrower page (any panel beside it) never gets columns it has no room for. */
  .case-home.home { container-type: inline-size; }
  @container (min-width: 1300px) {
    .home-cols { grid-template-columns: minmax(300px, 360px) minmax(0, 1fr); row-gap: 32px; align-items: start; }
    .home-blocks { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .home-blocks > .block.full, .home-blocks > .resource-slot.full { grid-column: 1 / -1; }
  }
  /* The side column stays in view while the blocks scroll; if it is taller than the window it scrolls on its own, so none of its buttons is out of reach. The padding keeps the focus ring inside the scrolling box. */
  @media (min-height: 760px) {
    @container (min-width: 1300px) {
      .head { position: sticky; top: 0; max-height: calc(100dvh - 180px); overflow-y: auto; padding: 4px; margin: -4px; scrollbar-width: thin; }
    }
  }
  .top { display: flex; }
  .head h2 { margin: 2px 0 6px; font-size: 24px; overflow-wrap: anywhere; }
  .eyebrow { margin: 0; color: var(--text-2); font-size: 12px; letter-spacing: 0.04em; text-transform: uppercase; }
  .counts { display: flex; flex-wrap: wrap; gap: 8px 28px; margin: 14px 0 0; }
  .counts div { display: grid; gap: 2px; }
  .counts dt { color: var(--text-2); font-size: 12px; }
  .counts dd { margin: 0; font-size: 15px; }
  .block { display: grid; align-content: start; gap: 10px; padding: 16px 18px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-md); }
  .block h3 { margin: 0; font-size: 16px; }
  /* The resource panel brings its own section; it is dressed as a block here. */
  .resource-slot { min-width: 0; }
  .resource-slot.full > :global(.tools) { padding: 16px 18px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-md); }
  .resource-slot :global(.tools h3) { font-size: 16px; }
  .note, .empty { margin: 0; color: var(--text-2); font-size: 14px; }
  .gap { font-size: 13px; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; }
  .head .actions { margin-top: 14px; }
  .head .actions + .actions { margin-top: 8px; }
  /* The explanation belongs to the row of buttons above it, with a clear gap, not touching the last button (CASES-20). */
  .after-actions { margin-top: 8px; max-width: 640px; }
  .case-file-line code { overflow-wrap: anywhere; }
  .forgot-key { margin: 0; }
  .link-button { display: inline-flex; align-items: center; min-height: 24px; padding: 0; color: var(--accent); background: transparent; border: 0; font: inherit; text-decoration: underline; cursor: pointer; }
  .link-button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .jump-row { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; margin: 12px 0 0; font-size: 13px; }
  .jump-row span { color: var(--text-2); }
  .jump-row .link-button { font-size: 13px; }
  .story { list-style: none; margin: 0; padding: 0; display: grid; gap: 0; border-left: 2px solid var(--line); }
  .story li { position: relative; display: grid; grid-template-columns: 170px 1fr; gap: 12px; padding: 8px 0 8px 16px; }
  .story li::before { content: ''; position: absolute; left: -6px; top: 14px; width: 10px; height: 10px; border-radius: 50%; background: var(--text-2); }
  .story li.tone-ok::before { background: var(--tone-ok); }
  .story li.tone-warn::before { background: var(--warn); }
  .story li.tone-bad::before { background: var(--bad); }
  .story time { color: var(--text-2); font-size: 12px; padding-top: 2px; }
  .story .title { margin: 0; font-size: 14px; }
  .story .kind { display: inline-block; margin-right: 6px; padding: 0 6px; color: var(--text-2); font-size: 11px; text-transform: uppercase; letter-spacing: 0.04em; border: 1px solid var(--line); border-radius: 4px; }
  .story .detail { margin: 2px 0 0; color: var(--text-2); font-size: 13px; overflow-wrap: anywhere; }
  .theories, .files { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
  .theories li, .files li { font-size: 14px; overflow-wrap: anywhere; }
  .theories .state { margin-right: 6px; padding: 0 6px; color: var(--text-2); font-size: 12px; border: 1px solid var(--line); border-radius: 4px; }
  .files li span { color: var(--text-2); font-size: 13px; }
  .retries { list-style: none; margin: 0; padding: 0; display: grid; gap: 0; }
  .retries li { padding: 10px 0; border-top: 1px solid var(--line-soft); display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 12px; font-size: 14px; }
  .retry-main { display: grid; gap: 4px; min-width: 0; overflow-wrap: anywhere; }
  .retries .state { justify-self: start; padding: 0 6px; color: var(--text-2); font-size: 12px; border: 1px solid var(--line); border-radius: 4px; }
  .sticker { padding: 0 6px; color: var(--text-2); font-size: 12px; font-weight: 400; border: 1px solid var(--line); border-radius: 4px; }
  .danger { color: var(--bad); border-color: var(--bad); }
  .offer { display: grid; gap: 6px; padding: 10px 12px; border: 1px dashed var(--line); border-radius: var(--radius-sm); }
  @media (max-width: 640px) {
    .story li { grid-template-columns: 1fr; gap: 2px; }
  }
</style>
