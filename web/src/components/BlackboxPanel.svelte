<script lang="ts">
  import { timeZone } from '../lib/timeZone.svelte';
  import { DETAIL } from '../lib/copy/blackboxDetailCopy';
  import { formatTime } from '../lib/time';
  import { onMount, tick, untrack } from 'svelte';
  import {
    applyWait, blackboxApi, defaultSettings, fieldProblemNow, needsReload, refusalText, settingsChanges, settingsProblem, shownTime,
    type BlackboxItem, type BlackboxList, type Settings, type SettingsProblem, type SnapshotAnswer, type ThisPc, shownBytes
  } from '../lib/blackbox';
  import { BB_REFUSAL, BB_TEXT as T, applyChangePart } from '../lib/copy/blackboxCopy';
  import { checkSources } from '../lib/blackboxCheck.svelte';
  import { FIX_TEXT } from '../lib/blackboxFix';
  import type { CheckKind } from '../lib/copy/blackboxCheckCopy';
  import Drawer from './Drawer.svelte';
  import Sticker from './BlackboxSticker.svelte';
  import PlaceWizard from './BlackboxPlaceWizard.svelte';
  import AddBlackbox from './BlackboxAdd.svelte';
  import RemoveBlackbox from './BlackboxRemove.svelte';
  import SettingsFields from './BlackboxSettings.svelte';
  import HostCard from './BlackboxHostCard.svelte';
  import CaseUse from './BlackboxCaseUse.svelte';
  import ReadKey from './BlackboxReadKey.svelte';
  import Diagnostics from './BlackboxDiagnostics.svelte';
  import BlackboxCharts from './BlackboxCharts.svelte';
  import RecordingCoverage from './RecordingCoverage.svelte';
  import ServerDetails from './ServerDetails.svelte';
  import { openCase, openTracing } from '../lib/appState.svelte';
  import SqlCollect from './BlackboxSqlCollect.svelte';
  import StatusDialog from './BlackboxStatusDialog.svelte';
  import { doctor } from '../lib/blackboxDoctorRun.svelte';
  import { DOC } from '../lib/copy/blackboxDoctorCopy';
  import StatusRow from './BlackboxStatusRow.svelte';
  import RecorderFacts from './BlackboxRecorderFacts.svelte';
  import CardHelp from './BlackboxCardHelp.svelte';
  import { BBY_TEXT } from '../lib/copy/blackboxWhyCopy';
  import ConnectionsSection from './blackboxCheck/ConnectionsSection.svelte';
  import ConnectionChips from './blackboxCheck/ConnectionChips.svelte';
  import ConnectionLegend from './blackboxCheck/ConnectionLegend.svelte';
  import RedisConnect from './BlackboxRedisConnect.svelte';
  import { redisFarAddress } from '../lib/blackboxRedis';
  import MongoConnect from './BlackboxMongoConnect.svelte';
  import ChangeStep from './BlackboxChangeStep.svelte';
  import WhyLine from './BlackboxWhyLine.svelte';
  import Tour from './Tour.svelte';
  import { connectStepFromCards, firstAccessCard, fullStepsFor, markConnectSeen, markTourSeen, shouldOpenConnect, tourIsOpen, withConnectStep, type TourStep } from '../lib/blackboxTour';
  import { stripParts, techCards } from '../lib/blackboxStatus';
  import { areaCards, headlineOf, type StatusArea } from '../lib/blackboxAreas';
  import { fetchDrives } from '../lib/blackboxDrives';
  import type { DisksView } from '../lib/blackboxDisks';
  import { visiblePoll } from '../lib/visibility';
  import { RESTART_POLL_MS, restartCards, restartOf, restartReason, restartedLine } from '../lib/blackboxRestart';
  import { restartGate } from '../lib/blackboxRestartGate.svelte';
  import { driveLetterOf, readDrive, withDriveFacts, type DriveRead } from '../lib/blackboxDriveFacts';
  import { recorderHandoff } from '../lib/blackboxStatusHandoff.svelte';
  import { screenFor, type SessionState } from '../lib/blackboxDetail';
  import { BBA_TEXT as A } from '../lib/copy/blackboxAreasCopy';
  import { SQLC_TEXT } from '../lib/copy/blackboxSqlCopy';
  import { nextLineFor } from '../lib/blackboxHeadline';
  import { TOUR_TEXT as TT } from '../lib/copy/blackboxTourCopy';
  import { chartsTour, startFullTour, tourRequest } from '../lib/blackboxTourRun.svelte';
  import WizardDialog from './blackboxWizard/WizardDialog.svelte';
  import { capList } from '../lib/blackboxListFolds.svelte';

  // The Blackbox page: the list with a sticker per state, the Place pop-up, Add by folder, share or address, a status
  // screen per Blackbox with the actions that exist for it, Remove and Snapshot. It is not part of a case.
  // On this PC the actions go through the elevated helper; for another server Unravis shows steps and does nothing there.
  let { onClose }: { onClose: () => void } = $props();

  type RecorderTool = 'key' | 'read-key' | 'case' | 'diagnostics' | 'host' | 'sql' | 'update' | 'check' | 'services';
  type View =
    | { kind: 'list' }
    | { kind: 'add'; location: string; name: string }
    | { kind: 'status'; id: string }
    | { kind: 'tool'; id: string; tool: RecorderTool }
    | { kind: 'remove'; id: string }
    | { kind: 'apply'; id: string }
    | { kind: 'snapshot'; id: string; answer: SnapshotAnswer; fromStatus: boolean };

  let list = $state<BlackboxList | null>(null);
  let loading = $state(true);
  let loadError = $state('');
  let view = $state<View>({ kind: 'list' });
  let statusArea = $state<StatusArea | null>(null);
  let localStatus = $state<SessionState>({});
  let savedRedis = $state('');
  // BL-1205: the status pop-up opens straight on its whole Redis form (a recorder that reads a Redis on another computer never gets the small pop-up).
  let redisWholeForm = $state(false);
  let expandedRecorder = $state<string | null>(null);
  let editFor = $state<string | null>(null);
  let feedbackFor = $state<string | null>(null);
  let popupOpener: HTMLElement | null = null;
  const when = (iso: string) => shownTime(iso, timeZone.zone);
  const shortReading = (iso?: string) => formatTime(iso, { zone: timeZone.zone, precision: 'minute', suffix: false, fallback: '' }).replace(/ (?=\d{2}:\d{2}$)/, ', ');
  // The Time zone card names the zone the way the approved screen does (Windows style name) when the zone is one of its choices.
  const zoneName = (): string => DETAIL.zones.find(([zone]) => zone === timeZone.zone)?.[1].replace(/ \(.*\)$/, '') ?? timeZone.short;
  const zoneLabel = (): string => DETAIL.zones.find(([zone]) => zone === timeZone.zone)?.[1] ?? timeZone.named();
  const cardsFor = (item: BlackboxItem) => restartCards(areaCards(item, thisPc, shortReading, zoneName(), item.thisPc ? localStatus : undefined, item.thisPc ? disks : undefined), restartOf(item), shortReading(item.facts?.lastSample));
  // The Place pop-up opens over whatever the drawer shows, so closing it leaves the drawer where it was (OD-9: the drawer wizard is gone).
  let placeOpen = $state(false);
  // The charts pop-up, for one Blackbox. It opens over the drawer and closing it leaves the drawer as it was.
  let chartsFor = $state<BlackboxItem | null>(null);
  // The range the charts showed when the person left for "Days to keep": closing that screen brings them back to it.
  let chartsReturn = $state.raw<{ item: BlackboxItem; range: { startMs: number; endMs: number } } | null>(null);
  let chartsRange = $state.raw<{ startMs: number; endMs: number } | null>(null);
  let coverageFor = $state<BlackboxItem | null>(null);
  let detailsFor = $state<BlackboxItem | null>(null);
  // The link back to the case: every Blackbox pop-up closes first, so the investigation is what the person sees.
  function openCaseFromCoverage(caseId: string) { coverageFor = null; chartsFor = null; onClose(); openCase(caseId); openTracing(); }
  let redisOpen = $state(false);
  // Opened by a fix button of the Check box (not by the status card): the pop-up then opens straight on its form.
  let redisFix = $state(false);
  let mongoFix = $state(false);
  let changeFix = $state(false);
  let redisOpener: HTMLElement | undefined;
  let mongoOpen = $state(false);
  let mongoOpener: HTMLElement | undefined;
  // "Change" on a database card of a Blackbox on this PC: the SQL or Redis step of the wizard, with today's values (BBFLOW-13).
  let changeDb = $state<'sql' | 'redis' | null>(null);
  // "Change the whole connection" (BBCK-11): which database's full form is open, and the button to give focus back to.
  let changeOpener: HTMLElement | undefined;

  // ---- The full tour (8 steps). The launcher buttons ask through blackboxTourRun; this panel owns the layers, so it opens what each step needs and runs the shared Tour. ----
  const RUNNING_STATES = ['running', 'running-late', 'disk-low', 'clock-differs'];
  let fullSteps = $state.raw<TourStep[] | null>(null);
  let fullLauncher = $state.raw<HTMLElement | null>(null);
  // `connect` is true when the steps hold the Connect step, so finishing the tour marks it seen for that server.
  let fullRun: { item: BlackboxItem | null; charts: boolean; statusId: string | null; openedPanel: boolean; connect: boolean } | null = null;
  // The server the tour walks: the first running one that has a recording to chart, else the first with a recording, else the first in the list.
  const tourPick = $derived.by(() => {
    const withCharts = items.filter((i) => i.facts?.lastSample);
    const best = withCharts.find((i) => RUNNING_STATES.includes(i.state.state)) ?? withCharts[0];
    return best ? { item: best, charts: true } : { item: items[0] ?? null, charts: false };
  });
  // The Connect step for a server: worded for the state of its first Redis or MongoDB card that needs action, null when none does.
  const connectStepOf = (item: BlackboxItem | null | undefined): TourStep | null =>
    item ? connectStepFromCards(techCards(item, thisPc, (iso) => shownTime(iso, timeZone.zone))) : null;
  const statusItem = () => {
    const v = view;
    return v.kind === 'status' ? items.find((i) => i.id === v.id) ?? null : null;
  };
  function beginTour(steps: TourStep[], run: NonNullable<typeof fullRun>, launcher: HTMLElement | null) {
    fullRun = run;
    fullLauncher = launcher;
    fullSteps = steps;
  }
  $effect(() => {
    if (!tourRequest.pending || !list || loading || fullSteps) return;
    tourRequest.pending = false;
    untrack(() => {
      const statusId = view.kind === 'status' ? view.id : null;
      const base = { statusId, openedPanel: tourRequest.openedPanel };
      const requested = statusItem() ?? items.find((i) => i.id === expandedRecorder) ?? null;
      const only = tourRequest.connectOnly ? connectStepOf(requested) : null;
      tourRequest.connectOnly = false;
      if (only) { beginTour([only], { ...base, item: requested, charts: false, connect: true }, tourRequest.launcher); return; }
      const connect = connectStepOf(tourPick.item);
      beginTour(withConnectStep(fullStepsFor(tourPick.charts), connect !== null, connect ?? undefined), { ...tourPick, ...base, connect: connect !== null }, tourRequest.launcher);
    });
  });
  // A request nobody picked up (the list never loaded) must not start a tour the next time the panel opens.
  $effect(() => () => { tourRequest.pending = false; tourRequest.connectOnly = false; });
  // First visit: opening a server's status pop-up shows the one Connect step once per server and recording start. Not over another tour or dialog.
  function maybeStartConnect(id: string) {
    // Not over a Redis form that was opened on purpose (a fix button or a saved Redis), which the tour would move away from.
    if (fullSteps || tourIsOpen() || chartsFor || placeOpen || redisOpen || mongoOpen || redisWholeForm) return;
    const item = statusItem();
    const first = item?.facts?.firstSample;
    const step = connectStepOf(item);
    if (!item || item.id !== id || !first || !step || !shouldOpenConnect(item.id, first)) return;
    beginTour([step], { item, charts: false, statusId: id, openedPanel: false, connect: true }, null);
  }
  // Puts the layer a step needs in place. Layers are not stacked: the status pop-up and the charts are closed again when a step needs a layer below them.
  async function fullPrepare(step: TourStep) {
    const item = fullRun?.item ?? null;
    const wantCharts = step.layer === 'charts' || step.layer === 'happened';
    if (!wantCharts && chartsFor) { chartsFor = null; await tick(); }
    if (step.layer === 'status') {
      if (item && !(view.kind === 'status' && view.id === item.id)) await show({ kind: 'status', id: item.id });
      if (item) {
        const card = firstAccessCard(techCards(item, thisPc, when));
        statusArea = step.id === 'connect-access' && (card?.id === 'redis' || card?.id === 'mongo') ? card.id : null;
        await tick();
      }
    } else if (!wantCharts) {
      if (view.kind !== 'list') await show({ kind: 'list' });
    } else if (item && fullRun?.charts) {
      if (view.kind !== 'list') await show({ kind: 'list' });
      if (!chartsFor || chartsFor.id !== item.id) chartsFor = item;
      await tick();
      await (await chartsTour()).prepare(step);
    }
  }
  // Closes only what the tour opened: the charts, a status pop-up that was not open when it started, and the panel itself when the launcher was outside it.
  async function endFull(seen: boolean) {
    const run = fullRun;
    const first = run?.item?.facts?.firstSample;
    if (seen && run?.charts && run.item && first) markTourSeen(run.item.id, first);
    if (seen && run?.connect && run.item && first) markConnectSeen(run.item.id, first);
    chartsFor = null;
    try {
      if (run?.statusId && items.some((i) => i.id === run.statusId)) await show({ kind: 'status', id: run.statusId });
      else if (view.kind !== 'list') await show({ kind: 'list' });
    } finally {
      fullSteps = null;
      fullRun = null;
    }
    if (run?.openedPanel) onClose();
  }
  const fullFocus = () => document.querySelector<HTMLElement>(view.kind === 'status' ? '#hl' : '[data-tour="tutorial-panel"]');
  let scanning = $state(false);
  let scanNote = $state('');
  let working = $state('');
  let actionNote = $state('');
  let actionError = $state('');
  // True when the last failure means this page lost Unravis (it restarted or the tab is stale): a reload is the next step.
  let reloadHint = $state(false);
  let checkedAt = $state('');
  let keyInput = $state<HTMLInputElement>();
  let showNewKey = $state(false);
  let newKey = $state('');
  let applySettings = $state<Settings>(defaultSettings());
  let applyLogs = $state('');
  // The settings as the service runs them now, to show what Apply would change (UX-16).
  let applyBefore = $state<Settings | null>(null);
  let applyProblem = $state('');
  let applyField = $state<SettingsProblem | null>(null);
  const applyChanges = $derived.by(() => {
    if (!applyBefore) return [];
    return settingsChanges(applyBefore, { ...applySettings, logPaths: applyLogs.split('\n').map((s) => s.trim()).filter(Boolean) });
  });
  const applyFieldShown = $derived(fieldProblemNow(applyField, applySettings, applyLogs));
  let body = $state<HTMLElement>();
  let drawerEl = $state<HTMLElement>();
  // Status, Remove, Apply and Snapshot open in a pop-up over the list (BL-131), with the same shell as Place.
  let pop = $state<WizardDialog>();
  let removeBusy = $state(false);
  const popView = $derived(view.kind === 'tool' || view.kind === 'remove' || view.kind === 'apply' || view.kind === 'snapshot');
  const popLabels = {
    close: T.popCloseLabel,
    leaveTitle: T.popLeaveTitle,
    leaveBody: T.popLeaveBody,
    keepGoing: T.popKeepEditing,
    leave: T.popLeave,
    busyNote: T.popBusy
  };

  const thisPc = $derived<ThisPc>(list?.thisPc ?? { available: false, scanned: false, installed: false, running: false, listed: false });
  // The recorder's status can come without its free-space reading; this app reads the recordings drive itself and fills the gap (see blackboxDriveFacts).
  let driveRead = $state<DriveRead>();
  // Which drives are watched (FID-22): read when this PC has a Blackbox, and again every 15 s while a status screen is open (the recorder itself reads once a minute).
  let disks = $state<DisksView | null>(null);
  async function readDisks(): Promise<void> {
    if (!thisPc.installed) { disks = null; return; }
    try { disks = await blackboxApi.disks(); } catch { /* keep the last reading; the card falls back to today's one-drive card when there is none */ }
  }
  $effect(() => {
    if (!thisPc.installed) { disks = null; return; }
    void untrack(readDisks);
    if (view.kind !== 'status') return;
    return visiblePoll(readDisks, 15000);
  });
  const folderOf = (item: BlackboxItem) => thisPc.settings?.folder ?? (item.kind === 'url' ? '' : item.location);
  const missingFree = $derived((list?.items ?? []).find((item) => item.thisPc && item.facts && item.facts.freePercent == null));
  $effect(() => {
    const letter = missingFree ? driveLetterOf(folderOf(missingFree)) : '';
    if (!letter) return;
    const abort = new AbortController();
    void fetchDrives(abort.signal).then((answer) => { if (!abort.signal.aborted) driveRead = readDrive(answer.drives, letter); }).catch(() => {});
    return () => abort.abort();
  });
  const items = $derived(withDriveFacts(list?.items ?? [], driveRead, folderOf));
  /** The row that says a change ran after Check this PC was closed: the first Blackbox of this PC, so the notice shows once. */
  const ranClosedRow = $derived(items.find((i) => i.thisPc)?.id);
  // BL-1049: while Unravis restarts the recorder of this PC the status is read every 2 s until the server stops reporting the restart.
  // A failed read keeps the last answer: the page never turns a restart into "Unreachable" or "Stopped" by itself.
  const restarting = $derived(items.some((i) => i.thisPc && !!i.restarting));
  const restartWhy = $derived(restartReason(restartOf(items.find((i) => i.thisPc && !!i.restarting))));
  let restartNote = $state('');
  function noteRestart(next: BlackboxList) {
    const mine = next.items.filter((i) => i.thisPc);
    if (mine.some((i) => i.restarting)) restartNote = '';
    else { const line = mine.map(restartedLine).find(Boolean); if (line) restartNote = line; }
  }
  async function readRestart(): Promise<void> {
    try { const next = await blackboxApi.list(); noteRestart(next); list = next; } catch { /* keep the last answer */ }
  }
  $effect(() => { restartGate.reason = restartWhy; return () => { restartGate.reason = ''; }; });
  $effect(() => (restarting ? visiblePoll(readRestart, RESTART_POLL_MS) : undefined));
  // Why Apply is off, in words beside the button (RV-UI-11). Null when it is on.
  const applyBlocked = $derived(restartGate.reason ? 'busy' : applyWait({ working: !!working, hasSettings: !!thisPc.settings, readingSettings: loading || scanning, installed: thisPc.installed }));
  const applyWhy = $derived(restartGate.reason ? restartGate.reason : applyBlocked === 'busy' ? T.applyWaitBusy : applyBlocked === 'loading' ? T.applyWaitLoading : applyBlocked === 'unreadable' ? T.applyUnreadable : applyBlocked === 'unavailable' ? T.applyWaitNotInstalled : '');
  const current = $derived.by(() => {
    if (view.kind === 'list' || view.kind === 'add') return null;
    const id = view.id;
    return items.find((i) => i.id === id) ?? null;
  });
  const editItem = $derived(current ?? items.find((i) => i.id === editFor));
  const activeCards = $derived(current && view.kind === 'status' ? cardsFor(current) : []);

  // The Redis popup never reopens by itself: it closes whenever its mount condition is false.
  // The same for the Mongo popup.

  $effect(() => { if (!(editItem?.thisPc && thisPc.installed)) redisOpen = false; });
  $effect(() => { if (!(editItem?.thisPc && thisPc.installed)) mongoOpen = false; });

  onMount(() => {
    void load().then(() => {
      const request = recorderHandoff.savedRedis;
      recorderHandoff.savedRedis = '';
      const local = items.find((item) => item.thisPc);
      if (request && local && thisPc.installed) {
        void show({ kind: 'status', id: local.id });
        savedRedis = request;
      }
    });
  });

  /** The words for a failure. It also notes whether the cure is to reload the page. */
  function failed(error: unknown): string {
    reloadHint = needsReload(error);
    return refusalText(error, BB_REFUSAL);
  }
  const reload = () => { try { window.location.reload(); } catch { /* nothing more to do here */ } };

  /** What the status screens call after a change or a Check again: the list, then which drives are watched. */
  async function refreshAll(): Promise<void> {
    await load();
    await readDisks();
  }
  async function load(keepView = true) {
    loading = true;
    loadError = '';
    try {
      list = await blackboxApi.list();
      noteRestart(list);
      checkedAt = formatTime(Date.now(), { zone: timeZone.zone, precision: 'minute', date: false });
    } catch (error) {
      loadError = failed(error);
    } finally {
      loading = false;
    }
    if (!keepView) view = { kind: 'list' };
  }
  /**
   * Shows a screen. The drawer is the thing that scrolls, so it goes back to the top, and focus moves to the new screen's
   * heading (or the drawer title on the list), so a keyboard or screen reader user lands on what changed. Opening a status
   * from the list also looks at the list again, in case another tab changed it.
   */
  async function show(next: View, openerOverride?: HTMLElement) {
    const fromList = view.kind === 'list' || view.kind === 'add';
    const wasPop = popView || view.kind === 'status';
    // Leaving the pop-up from any of its screens goes back to the row it was opened from (D-C-22).
    const leavingStatus = view.kind !== 'list' && view.kind !== 'add' ? view.id : '';
    if (fromList && next.kind !== 'list' && next.kind !== 'add') {
      popupOpener = openerOverride ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    }
    view = next;
    statusArea = null;
    savedRedis = '';
    redisWholeForm = false;
    editFor = null;
    redisOpen = false;
    mongoOpen = false;
    changeDb = null;
    pathNote = '';
    restartNote = '';
    actionNote = '';
    actionError = '';
    reloadHint = false;
    showNewKey = false;
    newKey = '';
    await tick();
    // The drawer behind the pop-up keeps its scroll, so closing the pop-up lands back on the row that opened it.
    if (!popView && next.kind !== 'status' && !wasPop) drawerEl?.scrollTo?.({ top: 0 });
    // A screen inside the pop-up: the pop-up puts focus on its own title (or first field) and scrolls itself to the top.
    // Opening it does that by itself; moving between its screens asks for it here.
    if (popView || next.kind === 'status') {
      if (wasPop) pop?.focusStep();
      if (fromList && next.kind === 'status') void refreshOpened(next.id);
      return;
    }
    // Back from a status: return to the row that was opened (D-C-22). If it is gone, use the usual target.
    const row = next.kind === 'list' && leavingStatus
      ? Array.from(body?.querySelectorAll<HTMLElement>('[data-open-for]') ?? []).find((el) => el.dataset.openFor === leavingStatus)
      : undefined;
    const opener = leavingStatus && popupOpener?.isConnected ? popupOpener : null;
    popupOpener = null;
    const target = opener ?? row ?? body?.querySelector<HTMLElement>('h3[tabindex="-1"]') ?? drawerEl?.querySelector<HTMLElement>('h2');
    target?.focus({ preventScroll: true });
  }
  /** Closing the pop-up goes back to the list, read again, since a remove or an apply may have changed it. */
  async function closePop() {
    await show({ kind: 'list' });
    void load();
    const back = chartsReturn;
    chartsReturn = null;
    if (back) { chartsRange = back.range; chartsFor = items.find((i) => i.id === back.item.id) ?? back.item; }
  }
  async function openDaysToKeep(item: BlackboxItem, range: { startMs: number; endMs: number }) {
    chartsFor = null;
    chartsReturn = { item, range };
    await tick();
    void show({ kind: 'status', id: item.id });
    statusArea = 'files';
    for (let i = 0; i < 60; i++) {
      const field = document.querySelector<HTMLInputElement>('.bb-status-pop #c-days');
      if (field) {
        for (let d = field.closest('details'); d; d = d.parentElement?.closest('details') ?? null) d.open = true;
        field.scrollIntoView({ block: 'center' }); field.focus(); return;
      }
      await new Promise((r) => requestAnimationFrame(r));
    }
  }
  /** Reloads the list after a status opened. If that Blackbox was removed elsewhere, say so and show the list. */
  async function refreshOpened(id: string) {
    await load();
    if (view.kind === 'status' && view.id === id && !items.some((i) => i.id === id)) {
      await show({ kind: 'list' });
      scanNote = T.goneFromList;
      return;
    }
    await tick();
    maybeStartConnect(id);
  }
  async function scan() {
    if (scanning) return;
    scanning = true;
    scanNote = T.scanning;
    try {
      const found = await blackboxApi.thisPc();
      if (list) list = { ...list, thisPc: found };
      scanNote = found.problem ? T.scanFailed : '';
      if (!found.problem && found.scanned && !found.installed) scanNote = T.thisPcNote;
      // BLACKBOX-13: a scan that finds only what is already listed still says so, or the button seems to do nothing.
      else if (!found.problem && found.scanned && found.installed && found.listed) scanNote = T.scanNothingNew(found.name ?? thisPcName());
    } catch (error) {
      scanNote = failed(error);
    } finally {
      scanning = false;
    }
  }
  const thisPcName = () => items.find((i) => i.thisPc)?.name ?? T.rowThisPc;
  function replaceItem(updated: BlackboxItem) {
    if (!list) return;
    list = { ...list, items: list.items.map((i) => (i.id === updated.id ? updated : i)) };
  }
  function updateScan(found: ThisPc) {
    if (!list) return;
    const { updateAvailable, recorderVersion, programVersion } = list.thisPc;
    list = { ...list, thisPc: { ...found, updateAvailable, recorderVersion, programVersion } };
  }
  function focusConnections(item: BlackboxItem) {
    const root = Array.from(body?.querySelectorAll<HTMLElement>('[data-connections]') ?? []).find((el) => el.dataset.connections === item.id);
    root?.querySelector<HTMLElement>('[data-check-all]')?.focus();
  }

  /** Runs one action on this PC or on a saved place, keeps its words, and refreshes the list. */
  async function act(doing: string, run: () => Promise<string>) {
    if (working) return;
    working = doing;
    actionNote = '';
    actionError = '';
    try {
      actionNote = await run();
    } catch (error) {
      actionError = failed(error);
    } finally {
      working = '';
    }
    await load();
  }
  /**
   * BL-1205: a recorder that reads a Redis on another computer is signed in on the status pop-up's whole Redis form (it carries the server
   * and the Encryption choice). The small pop-up knows only the Redis on this PC, so it is never opened for one: true when the whole form was opened instead.
   */
  function openRedisWholeForm(item: BlackboxItem, kind: CheckKind, opener: HTMLElement): boolean {
    if (kind !== 'redis' || !redisFarAddress(thisPc)) return false;
    void show({ kind: 'status', id: item.id }, opener);
    redisWholeForm = true;
    return true;
  }
  /** A fix button or "Set it up" of the Check box, this PC with its recorder: that database's own form opens on top of the status pop-up. */
  function editThisPc(item: BlackboxItem, kind: CheckKind, opener: HTMLElement): void {
    if (openRedisWholeForm(item, kind, opener)) return;
    editFor = item.id;
    if (kind === 'sql') { changeOpener = opener; changeFix = true; changeDb = 'sql'; }
    else if (kind === 'redis') { redisOpener = opener; redisFix = true; redisOpen = true; }
    else { mongoOpener = opener; mongoFix = true; mongoOpen = true; }
  }
  function openRecorderEditor(item: BlackboxItem, kind: CheckKind, opener: HTMLElement, change: boolean) {
    if (openRedisWholeForm(item, kind, opener)) return;
    editFor = item.id;
    feedbackFor = item.id;
    if (kind === 'sql' || change && kind === 'redis') {
      changeOpener = opener; changeFix = false; changeDb = kind;
    } else if (kind === 'redis') {
      redisOpener = opener; redisFix = false; redisOpen = true;
    } else {
      mongoOpener = opener; mongoFix = false; mongoOpen = true;
    }
  }
  /** "Open What to record" in the charts (the IIS request logs group): the charts close and the status pop-up opens on the recorder's own screen,
   *  with its list of what to record open and the keyboard on the IIS request logs tick (prototype: goto-check opens the picker on the IIS row). */
  async function openRecordFromCharts(item: BlackboxItem) {
    chartsFor = null;
    capList.recorder = true;
    await tick();
    void show({ kind: 'status', id: item.id });
    statusArea = 'recorder';
    // The pop-up draws its screen after it opens: look for the row for up to about a second, then leave the focus where the pop-up put it.
    for (let i = 0; i < 60; i++) {
      const fold = document.querySelector<HTMLDetailsElement>('.bb-status-pop details[data-record-pick="recorder"]');
      const list = fold?.querySelector<HTMLDetailsElement>('details.cap-list[data-cl="recorder"]');
      const row = list?.querySelector<HTMLInputElement>('input[data-tick="iisLog"]');
      if (fold && list && row) {
        fold.open = true;
        list.open = true;
        row.scrollIntoView({ block: 'center' });
        row.focus();
        return;
      }
      await new Promise((r) => requestAnimationFrame(r));
    }
  }
  const check = (item: BlackboxItem) => {
    feedbackFor = item.id;
    return act(T.checking, async () => { replaceItem(await blackboxApi.check(item.id)); return ''; });
  };
  const update = () => act(T.workingUpdate, async () => {
    const done = await blackboxApi.updateThisPc();
    return !done.updated ? T.updateCurrent : done.restarted ? T.updatedRestarted : T.updatedStopped;
  });
  async function openTool(item: BlackboxItem, tool: RecorderTool) {
    await show({ kind: 'tool', id: item.id, tool });
    if (tool === 'key') keyInput?.focus();
    if (tool === 'check') void check(item);
  }
  async function snapshot(item: BlackboxItem, opener: HTMLElement) {
    if (working) return;
    const fromStatus = view.kind === 'status';
    feedbackFor = item.id;
    working = T.workingSnapshot;
    actionNote = '';
    actionError = '';
    try {
      const answer = await blackboxApi.snapshot();
      await show({ kind: 'snapshot', id: item.id, answer, fromStatus }, opener);
    } catch (error) {
      actionError = failed(error);
    } finally {
      working = '';
    }
  }
  let pathNote = $state('');
  async function copyPath(path: string) {
    pathNote = '';
    try { await navigator.clipboard.writeText(path); pathNote = T.snapshotPathCopied; } catch { pathNote = T.snapshotPathCopyFailed; }
  }
  async function saveKey(item: BlackboxItem) {
    if (working || !newKey) return;
    working = T.checking;
    actionNote = '';
    actionError = '';
    try {
      replaceItem(await blackboxApi.setKey(item.id, newKey));
      newKey = '';
      actionNote = T.keySaved;
    } catch (error) {
      actionError = failed(error);
    } finally {
      working = '';
    }
  }
  function openApply(item: BlackboxItem) {
    const found = thisPc.settings;
    show({ kind: 'apply', id: item.id });
    if (found) {
      applySettings = JSON.parse(JSON.stringify(found)) as Settings;
      applyLogs = (found.logPaths ?? []).join('\n');
      applyBefore = JSON.parse(JSON.stringify(found)) as Settings;
    }
    applyField = null;
    applyProblem = found ? '' : T.applyUnreadable;
  }
  async function apply(item: BlackboxItem) {
    if (working) return;
    applyField = null;
    applySettings.logPaths = applyLogs.split('\n').map((s) => s.trim()).filter(Boolean);
    const first = settingsProblem(applySettings);
    if (first === 'name') { applyProblem = T.settingProblems.name; return; }
    if (first) {
      applyProblem = '';
      applyField = first;
      await tick();
      body?.querySelector<HTMLElement>('#bb-apply-f-' + first)?.focus();
      return;
    }
    applyProblem = '';
    working = T.working;
    try {
      const answer = await blackboxApi.apply(JSON.parse(JSON.stringify(applySettings)) as Settings);
      await load();
      await show({ kind: 'list' });
      feedbackFor = item.id;
      // BL-139: the recorder applied, but the SQL service's settings lock did not land.
      actionNote = (answer.restarted ? T.applied : T.appliedNoRestart) + (answer.sqlWarning ? ' ' + answer.sqlWarning : '');
    } catch (error) {
      applyProblem = failed(error);
    } finally {
      working = '';
    }
  }

  // A this-PC address with a refused or missing key can be repaired here. Another server's can always be.
  const canChangeKey = (item: BlackboxItem) => item.kind === 'url' && (!item.thisPc || !item.hasKey || item.state.reason === 'key');
</script>

{#snippet feedback()}
  {#if working}<p class="bb-note" role="status">{working}</p>{/if}
  {#if actionNote}<p class="bb-ok" role="status">{actionNote}</p>{/if}
  {#if actionError}<div class="inline-error" role="alert">{actionError}</div>{/if}
  {#if actionError && reloadHint}<button type="button" class="secondary-button" data-panel-reload-action onclick={reload}>{T.reload}</button>{/if}
  {#if loadError && view.kind !== 'list'}
    <div class="inline-error" role="alert" data-status-load-error>{T.loadFailed} {loadError}</div>
    <div class="bb-actions"><button type="button" class="secondary-button" data-panel-load-retry onclick={() => load()}>{T.retry}</button></div>
  {/if}
{/snippet}

{#snippet more(item: BlackboxItem)}
  {@const legacyCards = techCards(item, thisPc, when)}
  {@const sites = legacyCards.find((c) => c.id === 'sites')}
  {@const recording = stripParts(item, item.facts?.firstSample ? when(item.facts.firstSample) : '')}
  <div class="bb-block bb-more-body">
    <RecorderFacts {item} {checkedAt} />
    <p class="bb-note bb-next">{nextLineFor(item.state, item.thisPc, item.kind, legacyCards)}</p>
    <WhyLine thisPc={item.thisPc} surface="status" />
    <ConnectionLegend />
    <ConnectionChips {item} {thisPc} onOpen={() => focusConnections(item)} />
    <ConnectionsSection {item} {thisPc} onEditThisPc={(kind, opener) => editThisPc(item, kind, opener)} />
    {#each legacyCards as card (card.id)}
      {#if card.id === 'sql' || card.id === 'redis' || card.id === 'mongo'}
        {@const kind = card.id}
        <div class="bb-block" data-legacy-card={kind}>
          <p><strong>{card.title}</strong> <span class="bbs-word">{card.word}</span></p>
          {#if card.sub}<p class="bb-note">{card.sub}</p>{/if}
          <p class="bb-note">{card.note}</p>
          {#if card.action && item.thisPc}
            <button type="button" class="secondary-button" data-card-action={kind}
              onclick={(event) => openRecorderEditor(item, kind, event.currentTarget, false)}>{card.action.label}</button>
          {/if}
          {#if card.change && item.thisPc}
            <button type="button" class="quiet-button" data-card-change={kind} aria-label={BBY_TEXT.change + ' ' + card.title}
              onclick={(event) => openRecorderEditor(item, kind, event.currentTarget, true)}>{BBY_TEXT.change}</button>
          {/if}
          {#if card.help}<CardHelp db={card.help} scripts={list?.helpScripts} />{/if}
        </div>
      {/if}
    {/each}
    {#if recording.length}<p class="bb-note">{recording.join(' · ')}</p>{/if}
    {#if sites}<p class="bb-note"><strong>{sites.title}</strong> {sites.note}</p>{/if}
    {#if item.thisPc && item.state.state !== 'not-placed'}<p class="bb-note">{T.adminNote}</p>
    {:else if !item.thisPc && item.state.state !== 'not-found' && item.state.state !== 'not-placed'}<p class="bb-note">{T.anotherServer}</p>{/if}
    <div class="bb-actions">
      {#if item.thisPc && item.state.state === 'not-placed'}
        <button type="button" class="primary-button" data-recorder-tool="place" disabled={!!working} onclick={() => { placeOpen = true; }}>{T.place}</button>
      {:else if item.thisPc}
        <button type="button" class="secondary-button" data-recorder-tool="apply" disabled={applyBlocked !== null} aria-describedby={applyWhy ? 'bb-row-apply-why' : undefined} onclick={() => openApply(item)}>{T.apply}</button>
        <button type="button" class="secondary-button" data-recorder-tool="snapshot" disabled={!!working} onclick={(e) => snapshot(item, e.currentTarget)}>{T.snapshot}</button>
        <button type="button" class="quiet-button" data-recorder-tool="check-local" disabled={!!working} onclick={() => check(item)}>{T.check}</button>
        {#if thisPc.installed && thisPc.updateAvailable}<button type="button" class="secondary-button" data-recorder-tool="update" disabled={!!working} onclick={() => openTool(item, 'update')}>{T.updateButton}</button>{/if}
        {#if thisPc.installed}<button type="button" class="secondary-button" data-recorder-tool="sql" onclick={() => openTool(item, 'sql')}>{SQLC_TEXT.heading}</button>{/if}
      {:else}
        <button type="button" class="primary-button" data-recorder-tool="check" disabled={!!working} onclick={() => openTool(item, 'check')}>{T.check}</button>
        <button type="button" class="secondary-button" data-recorder-tool="services" onclick={() => openTool(item, 'services')}>{T.servicesTitle}</button>
      {/if}
      {#if canChangeKey(item)}<button type="button" class="secondary-button" data-recorder-tool="key" disabled={!!working} onclick={() => openTool(item, 'key')}>{T.changeKey}</button>{/if}
      {#if item.thisPc && item.kind === 'url' && item.hasKey}<button type="button" class="secondary-button" data-recorder-tool="read-key" onclick={() => openTool(item, 'read-key')}>{T.keyTitle}</button>{/if}
      <button type="button" class="secondary-button" data-recorder-tool="remove" disabled={!!working} onclick={() => show({ kind: 'remove', id: item.id })}>{item.thisPc && item.state.state !== 'not-placed' ? T.remove : T.removeForget}</button>
      <button type="button" class="secondary-button" data-recorder-tool="case" onclick={() => openTool(item, 'case')}>{T.caseUseTitle}</button>
      {#if item.facts}
        <button type="button" class="secondary-button" data-recorder-tool="host" onclick={() => openTool(item, 'host')}>{T.hostTitle}</button>
      {/if}
      {#if item.state.state !== 'not-found' && item.state.state !== 'not-placed' && item.state.state !== 'unreachable'}
        <button type="button" class="secondary-button" data-recorder-tool="diagnostics" onclick={() => openTool(item, 'diagnostics')}>{T.diagTitle}</button>
      {/if}
      <button type="button" class="secondary-button" data-recorder-tool="tutorial" title={TT.startHint} onclick={(e) => startFullTour(e.currentTarget, connectStepOf(item) !== null)}>{TT.start}</button>
    </div>
    {#if item.thisPc && applyWhy && item.state.state !== 'not-placed'}<p class="bb-note bb-reason" id="bb-row-apply-why">{applyWhy}</p>{/if}
    {#if feedbackFor === item.id && view.kind === 'list'}{@render feedback()}{/if}
  </div>
{/snippet}

<Drawer class="glossary-drawer blackbox-drawer" focusOnOpen bind:element={drawerEl} title={T.title} titleId="blackbox-title" intro={T.intro} closeLabel={T.close} {onClose}>
  <div class="bb-body" bind:this={body}>
    {#if view.kind === 'add'}
      {#key view.location + view.name}
        <AddBlackbox initialLocation={view.kind === 'add' ? view.location : ''} initialName={view.kind === 'add' ? view.name : ''}
          onAdded={async (item) => { await load(); show({ kind: 'status', id: item.id }); feedbackFor = item.id; actionNote = T.addFound(item.name); }}
          onOpen={(item) => show({ kind: 'status', id: item.id })}
          onCancel={() => show({ kind: 'list' })} />
      {/key}

    {:else}
      <div class="bb-nutshell"><span class="bb-label">{T.nutshellLabel}</span> {T.nutshell}</div>
      <div class="bb-actions bb-top">
        <button type="button" class="primary-button" data-panel-place onclick={() => { placeOpen = true; }}>{T.place}</button>
        <button type="button" class="secondary-button" data-panel-scan disabled={scanning} onclick={scan}>{T.scanPc}</button>
        <button type="button" class="quiet-button" data-panel-add-existing onclick={() => show({ kind: 'add', location: '', name: '' })}>{T.addExisting}</button>
        <button type="button" class="secondary-button bb-tutorial" data-tour="tutorial-panel" data-panel-tour title={TT.startHint} onclick={(e) => startFullTour(e.currentTarget)}>{TT.start}</button>
      </div>
      <p class="bb-note">{T.readOnly}</p>

      <div>
        {#if scanNote}<p class="bb-note" role="status">{scanNote}</p>{/if}
        {#if scanNote && reloadHint}<button type="button" class="secondary-button" data-panel-reload-scan onclick={reload}>{T.reload}</button>{/if}
        {#if thisPc.installed && !thisPc.listed}
          <div class="notice" role="status">
            <p>{thisPc.configUnreadable ? T.thisPcUnreadable : T.thisPcFound}</p>
            {#if thisPc.folder}<button type="button" class="secondary-button" data-panel-this-pc-add onclick={() => show({ kind: 'add', location: thisPc.folder ?? '', name: thisPc.name ?? '' })}>{T.thisPcFoundAdd}</button>{/if}
          </div>
        {/if}
      </div>

      {#if loadError}
        <!-- A failed read keeps the last good list under the error (RV-UI-12); with no list yet, the error is all there is. -->
        <div class="inline-error" role="alert">{T.loadFailed} {loadError}{#if list} {T.loadStale}{/if}</div>
        <div class="bb-actions">
          {#if reloadHint}<button type="button" class="primary-button" data-panel-reload-list onclick={reload}>{T.reload}</button>{/if}
          <button type="button" class="secondary-button" data-panel-retry onclick={() => load()}>{T.retry}</button>
        </div>
      {/if}
      {#if loading && !list}
        <p class="bb-note" role="status">{T.loading}</p>
      {:else if !list}
        <!-- nothing loaded and the error is shown above -->
      {:else if items.length === 0}
        <section class="bb-empty" aria-label={T.emptyTitle}>
          <h3 tabindex="-1">{T.emptyTitle}</h3>
          <p>{T.emptyText}</p>
        </section>
      {:else}
        <p class="bb-note" data-recorders-note>{T.recorderIs}</p>
        {#if thisPc.scanned && !thisPc.installed && scanNote !== T.thisPcNote}<p class="bb-note" data-no-recorder-here>{T.noRecorderHere}</p>{/if}
        <ul class="bb-list" aria-label={T.title}>
          {#each items as item (item.id)}
            {@const last = shortReading(item.facts?.lastSample)}
            <li class="bb-row" data-tour={item.id === tourPick.item?.id ? 'server-card' : undefined}>
              <StatusRow {item} {last} {restartNote} cards={cardsFor(item)} onOpen={() => show({ kind: 'status', id: item.id })} onCharts={() => { chartsFor = item; }} />
              <!-- The approved prototype's toast: a change that ran after Check this PC was closed is said on the row itself, not under More. -->
              {#if item.id === ranClosedRow && doctor.state.ranClosed}<p class="bb-ok" role="status" data-doctor-ran-closed>{DOC.ranClosed}</p>{/if}
              <details class="bb-more" open={expandedRecorder === item.id} ontoggle={(e) => {
                if (e.currentTarget.open) expandedRecorder = item.id;
                else if (expandedRecorder === item.id) expandedRecorder = null;
              }}>
                <summary>{A.more}</summary>
                {#if expandedRecorder === item.id}{@render more(item)}{/if}
              </details>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}

    {#if view.kind === 'status' && current}
      {#key current.id}
        <StatusDialog item={current} cards={activeCards} headline={headlineOf(activeCards, current, shortReading(current.facts?.lastSample))}
          initial={savedRedis || redisWholeForm ? screenFor('redis', 'whole', 'db-change') : statusArea ? screenFor(statusArea) : undefined} {savedRedis} {restartNote} pc={thisPc} helpScripts={list?.helpScripts}
          zone={zoneLabel()} when={shortReading} onClose={closePop} onCharts={() => { if (current) chartsFor = current; }} onCoverage={() => { if (current) coverageFor = current; }} onDetails={() => { if (current) detailsFor = current; }} onRefresh={refreshAll} onItem={replaceItem} onPc={updateScan}
          session={current.thisPc ? localStatus : {}} disks={current.thisPc ? disks : null} onDisks={readDisks} />
      {/key}
    {/if}

    <!-- Drawer tools use their existing popup shell. -->
    <WizardDialog
      bind:this={pop}
      open={popView && current !== null}
      titleId="bb-pop-title"
      busy={!!working || removeBusy}
      finished={!(view.kind === 'apply' && applyChanges.length > 0)}
      enterNeedsButton
      labels={popLabels}
      onLeave={closePop}
      onPrimary={() => {}}
    >
      {#snippet rail()}{/snippet}
      {#snippet header()}
        {#if current}
          <h2 id="bb-pop-title" class="bb-pop-title" tabindex="-1">{current.name} <Sticker info={current.state} />{#if current.thisPc}<span class="bb-chip">{T.rowThisPc}</span>{/if}</h2>
        {/if}
      {/snippet}
      {#snippet body()}
            {#if view.kind === 'remove' && current}
          <RemoveBlackbox item={current} {thisPc} onBusy={(b) => { removeBusy = b; }} onChanged={async () => { await load(); show({ kind: 'list' }); }} onCancel={() => show({ kind: 'list' })} />

        {:else if view.kind === 'snapshot'}
          <section class="bb-block" aria-label={T.snapshotTitle(current?.name ?? '')}>
            <h3 tabindex="-1">{T.snapshotTitle(current?.name ?? '')}</h3>
            <p role="status">{T.snapshotSaved(view.answer.dir, shownBytes(view.answer.bytes))}</p>
            <div class="bb-actions">
              <button type="button" class="secondary-button" data-panel-snapshot-copy onclick={() => copyPath(view.kind === 'snapshot' ? view.answer.dir : '')}>{T.snapshotCopyPath}</button>
              {#if pathNote}<span class="bb-ok" role="status">{pathNote}</span>{/if}
            </div>
            <p class="bb-note">{T.snapshotRecordings(view.answer.recordings)}</p>
            <p class="bb-note">{T.snapshotLogs(view.answer.logs)}</p>
            <p class="bb-note">{T.snapshotNot}</p>
            <div class="bb-actions"><button type="button" class="primary-button" data-panel-snapshot-done onclick={() => {
              if (view.kind === 'snapshot' && view.fromStatus) {
                void show({ kind: 'status', id: view.id });
                statusArea = 'recorder';
              } else void show({ kind: 'list' });
            }}>{T.done}</button></div>
          </section>

        {:else if view.kind === 'apply' && current}
          <section class="bb-block" aria-label={T.applyTitle}>
            <h3 tabindex="-1">{T.applyTitle}</h3>
            <p class="bb-note">{T.applyIntro}</p>
            <WhyLine thisPc={current.thisPc} surface="apply" />
            {#if thisPc.settings}
              <SettingsFields bind:settings={applySettings} bind:logPathsText={applyLogs} idPrefix="bb-apply" problem={applyFieldShown} lockReached />
            {/if}
            <div>
              {#if working}<p class="bb-note" role="status">{working}</p>{/if}
              {#if applyProblem}<div class="inline-error" role="alert">{applyProblem}</div>{#if reloadHint}<button type="button" class="secondary-button" data-panel-reload-apply onclick={reload}>{T.reload}</button>{/if}{/if}
            </div>
            {#if thisPc.settings}
              <p class="bb-note" id="bb-apply-diff">{applyChanges.length ? T.applyChangedLine(applyChanges.map(applyChangePart)) : T.applyNoChange}</p>
              {#if applyChanges.some((c) => c.field === 'folder')}<p class="bb-note bb-warn">{T.applyFolderWarn}</p>{/if}
              {#if applyChanges.some((c) => c.field === 'interval')}<p class="bb-note">{T.applyIntervalWarn}</p>{/if}
            {/if}
            <p class="bb-note">{T.adminNote}</p>
            <div class="bb-actions">
              <button type="button" class="primary-button" data-panel-apply disabled={applyBlocked !== null} aria-describedby={applyWhy ? 'bb-apply-why' : undefined} onclick={() => apply(current)}>{T.apply}</button>
              <button type="button" class="secondary-button" data-panel-apply-cancel disabled={!!working} onclick={() => show({ kind: 'list' })}>{T.cancel}</button>
              {#if applyWhy && !(applyBlocked === 'unreadable' && applyProblem)}<span class="bb-reason" id="bb-apply-why">{applyWhy}</span>{/if}
            </div>
          </section>

        {:else if view.kind === 'tool' && current}
          {@const item = current}
          <section class="bb-block">
            {#if view.tool === 'key'}
              <h3>{T.changeKey}</h3>
              <div class="bb-key">
                <label class="bb-field"><span>{T.newKey}</span>
                  <input id="bb-new-key" bind:this={keyInput} type={showNewKey ? 'text' : 'password'} bind:value={newKey} autocomplete="off" spellcheck="false" aria-describedby="bb-new-key-help"
                    onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); void saveKey(item); } }} />
                </label>
                <label class="bb-check"><input type="checkbox" bind:checked={showNewKey} /><span>{T.addKeyShow}</span></label>
                <p class="bb-note" id="bb-new-key-help">{T.keyFieldHelp}</p>
                <button type="button" class="secondary-button" data-panel-save-key disabled={!!working || !newKey} onclick={() => saveKey(item)}>{T.saveKey}</button>
              </div>
            {:else if view.tool === 'read-key'}
              <ReadKey {item} />
            {:else if view.tool === 'case'}
              <CaseUse {item} />
            {:else if view.tool === 'host'}
              <HostCard {item} />
            {:else if view.tool === 'diagnostics'}
              <Diagnostics {item} />
            {:else if view.tool === 'sql'}
              <SqlCollect {thisPc} onSaved={() => void load()} onChecked={updateScan} />
            {:else if view.tool === 'update'}
              <div class="bb-confirm" role="group" aria-label={T.updateTitle}>
                <strong>{T.updateTitle}</strong>
                <p class="bb-note">{T.updateText}</p>
                <div class="bb-actions"><button type="button" class="primary-button" data-panel-update disabled={!!working || !thisPc.updateAvailable} onclick={update}>{T.updateButton}</button></div>
              </div>
            {:else if view.tool === 'check'}
              <RecorderFacts {item} {checkedAt} />
              <button type="button" class="primary-button" data-panel-check-again disabled={!!working} onclick={() => check(item)}>{T.check}</button>
            {:else if view.tool === 'services'}
              <h3>{T.servicesTitle}</h3>
              <p class="bb-note">{item.state.state === 'running-late' ? T.servicesStepsLate : T.servicesSteps}</p>
            {/if}
            {@render feedback()}
          </section>
        {/if}
      {/snippet}
      {#snippet footer()}
        {#if view.kind === 'tool'}<button type="button" class="secondary-button" data-panel-pop-close disabled={!!working} onclick={() => pop?.requestLeave()}>{T.popClose}</button>{/if}
      {/snippet}
    </WizardDialog>

    <!-- The pop-up closes itself back to the button that opened it. After a real place the list reloads and shows. -->
    {#if placeOpen}
      <PlaceWizard {thisPc} canPack={list?.canPack ?? false} open={placeOpen}
        onLeave={() => { placeOpen = false; }}
        onPlaced={async (entry, opts) => {
          await load(); placeOpen = false;
          if (opts?.openMongo && entry) { await show({ kind: 'status', id: entry.id }); await tick(); document.querySelector<HTMLElement>('[data-card="mongo"]')?.scrollIntoView({ block: 'center' }); document.querySelector<HTMLElement>('[data-card="mongo"] button')?.focus(); }
          else await show({ kind: 'list' });
        }} />
    {/if}
    {#if editItem?.thisPc && thisPc.installed}
      {#if changeDb && thisPc.settings}
        <ChangeStep db={changeDb} found={thisPc.settings} name={editItem.name} open={true} fixNote={changeFix ? FIX_TEXT.changeNote : ''}
          onClose={() => { changeDb = null; changeOpener?.focus(); }}
          onSaved={async (answer) => { const db = changeDb; changeDb = null; await load(); actionNote = (answer.restarted ? T.applied : T.appliedNoRestart) + (answer.sqlWarning ? ' ' + answer.sqlWarning : ''); changeOpener?.focus(); if (changeFix && db) checkSources.announceFixed(db); }} />
      {/if}
      <RedisConnect {thisPc} open={redisOpen} fixEdit={redisFix} serverLabel={editItem.name + ' (' + T.rowThisPc + ')'}
        onClose={() => { redisOpen = false; redisOpener?.focus(); }}
        onApplied={() => { void load().then(() => checkSources.announceFixed('redis')); }}
        onChecked={(found) => { if (list) list = { ...list, thisPc: { ...found, updateAvailable: list.thisPc.updateAvailable, recorderVersion: list.thisPc.recorderVersion, programVersion: list.thisPc.programVersion } }; if (redisFix) checkSources.announceFixed('redis'); }}
        onOpenCharts={() => { redisOpen = false; if (editItem) chartsFor = editItem; }}
        onOpenWhole={() => { redisOpen = false; if (editItem && redisOpener) openRedisWholeForm(editItem, 'redis', redisOpener); }}
        onTutorial={() => { redisOpen = false; startFullTour(redisOpener ?? null); }} />
      <MongoConnect {thisPc} open={mongoOpen} fixEdit={mongoFix} serverLabel={editItem.name + ' (' + T.rowThisPc + ')'}
        onClose={() => { mongoOpen = false; mongoOpener?.focus(); }}
        onChecked={(found) => { if (list) list = { ...list, thisPc: { ...found, updateAvailable: list.thisPc.updateAvailable, recorderVersion: list.thisPc.recorderVersion, programVersion: list.thisPc.programVersion } }; if (mongoFix) checkSources.announceFixed('mongo'); }}
        onOpenCharts={() => { mongoOpen = false; if (editItem) chartsFor = editItem; }}
        onTutorial={() => { mongoOpen = false; startFullTour(mongoOpener ?? null); }} />
    {/if}
  </div>
</Drawer>
{#if chartsFor}{#key chartsFor.id}<BlackboxCharts item={chartsFor} onClose={() => { chartsFor = null; chartsRange = null; }} onStatus={() => { const it = chartsFor; chartsFor = null; chartsRange = null; if (it) void show({ kind: 'status', id: it.id }); }} onCoverage={() => { coverageFor = chartsFor; }} initialRange={chartsRange} onKeepDays={(range) => { if (chartsFor) void openDaysToKeep(chartsFor, range); }} onOpenRecord={chartsFor.thisPc ? () => { if (chartsFor) void openRecordFromCharts(chartsFor); } : null} />{/key}{/if}
{#if coverageFor}{#key coverageFor.id}<RecordingCoverage item={coverageFor} onClose={() => { coverageFor = null; }} onOpenCase={openCaseFromCoverage} />{/key}{/if}
{#if detailsFor}{#key detailsFor.id}<ServerDetails item={detailsFor} onClose={() => { detailsFor = null; }} />{/key}{/if}
{#if fullSteps}<Tour steps={fullSteps} launcher={fullLauncher} prepare={fullPrepare} fallbackFocus={fullFocus} onDone={() => endFull(true)} onSkip={() => endFull(true)} onLater={() => endFull(false)} />{/if}

<style>
  @media (max-width: 600px) { .bb-tutorial { min-height: 44px; } }
  .bb-body { display: grid; gap: var(--space-4); align-content: start; min-width: 0; margin-top: var(--space-3); }
  .bb-block { display: grid; gap: var(--space-3); margin: 0; padding: 0; border: 0; min-width: 0; }
  .bb-block h3, .bb-empty h3 { margin: 0; font-size: var(--fs-5); font-weight: 600; overflow-wrap: anywhere; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .bb-block p, .bb-empty p { margin: 0; font-size: 13px; line-height: 1.5; overflow-wrap: anywhere; }
  .bb-block p.bb-note { font-size: 12px; }
  /* The reason a button is off, beside it (not a tooltip). */
  .bb-reason { color: var(--text-2); font-size: 12px; }
  .bb-warn { color: var(--text); border-left: 3px solid var(--warn); padding-left: var(--space-2); }
  .bb-nutshell { padding: var(--space-3); font-size: 13px; line-height: 1.5; background: var(--surface-2); border-radius: var(--radius-sm); }
  .bb-label { font-weight: 600; margin-right: 4px; }
  .bb-pop-title { margin: 0; padding-right: 40px; font-size: var(--fs-6); font-weight: 600; line-height: 1.3; overflow-wrap: anywhere; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .bb-empty { display: grid; gap: var(--space-2); padding: var(--space-4) 0; border-top: 1px solid var(--line); }
  .bb-list { display: grid; gap: var(--space-4); margin: 0; padding: 0; list-style: none; }
  .bb-row { display: grid; gap: var(--space-3); padding: var(--space-4); border: 1px solid var(--line); background: var(--surface); border-radius: var(--radius-sm); min-width: 0; }
  .bb-chip { padding: 1px 8px; color: var(--text-2); background: var(--surface-2); border-radius: 999px; font-size: 12px; font-weight: 500; }
  .bb-more { border-top: 1px solid var(--line); padding-top: var(--space-2); }
  .bb-more > summary { width: fit-content; display: flex; align-items: center; font-size: 13px; color: var(--text-2); }
  .bb-more > summary::before { content: none; }
  .bb-more-body { padding-top: var(--space-3); }
  .bb-confirm { display: grid; gap: var(--space-2); padding: var(--space-3); border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--surface-2); }
  .bb-check { display: flex; align-items: center; gap: 8px; font-size: 13px; }
  .bb-key { display: grid; gap: var(--space-2); justify-items: start; }
  .bb-field { display: grid; gap: 4px; font-size: 13px; font-weight: 500; }
  .bb-field input { width: 100%; max-width: 320px; padding: 6px 8px; font: inherit; font-weight: 400; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); box-sizing: border-box; }
  .notice p { margin: 0 0 var(--space-2); }
</style>
