<script lang="ts">
  import { logSeriesReadTiming, watchSize } from '../lib/chartPerf';
  import { timeZone } from '../lib/timeZone.svelte';
  import { onMount, tick, untrack } from 'svelte';
  import BlackboxRangeForm from './BlackboxRangeForm.svelte';
  import BlackboxRangeNotice from './BlackboxRangeNotice.svelte';
  import { coverageSegments, planRange, type RangePlan } from '../lib/blackboxRange';
  import { createRangeLoad, type LoadState, type LoadStatus } from '../lib/blackboxRangeLoad';
  import { createSummaryFirst, summaryChart, summaryKeys, summaryRequest, wantsSummary, type SummaryFirstLoad, type SummaryPreview } from '../lib/blackboxSummaryFirst';
  import { formatStamp } from '../lib/tracing/pickerModel';
  import { utcToWall } from '../lib/zoneStamp';
  import { MarkAreaComponent } from 'echarts/components';
  import { echarts, palette } from '../lib/charts';
  import { theme } from '../lib/theme.svelte';
  import { chartTime } from '../lib/chartTime';
  import { blackboxApi, refusalText, shownTime, type BlackboxItem } from '../lib/blackbox';
  import { BB_REFUSAL } from '../lib/copy/blackboxCopy';
  import { BBC_TEXT as T } from '../lib/copy/blackboxChartsCopy';
  import { sqlNote } from '../lib/blackboxSqlNames';
  import {
    PRESET_LABELS, PRESET_MS, UNIT_TITLES, axisValue, chartData, gapsForLine, coverNote, targetNote, defaultSelection, firstPreset, formatValue, lineFigures, pickerGroups,
    presetWindow, readSeriesAnswer, chartLabels, lineTitle, siteLabel, seriesUnit, unitStrips, GROUP_TITLES, own, niceBinaryMax, biggestPlotted, settleWidth,
    type SeriesAnswer, type SeriesLine, type SeriesPoint, type SeriesRequest, type SeriesUnit, type WindowPreset
  } from '../lib/blackboxSeries';
  import { MAX_DRAWN, NO_HAPPENED, andList, eventDots, eventRows, type EventRow, happenedItems, healthRows, lengthWords, nearbyEventTimes, recorderVerdict, statusChips } from '../lib/blackboxHappened';
  import { POSITION_WORDS, QUICK_QUESTIONS, compareLatest, meaningOf, quickKeys, shapePath, type QuickQuestion } from '../lib/blackboxCompare';
  import Tour from './Tour.svelte';
  import { COVERAGE_TEXT } from '../lib/copy/coverageScreenCopy';
  import { HAPPENED_STEPS, filterSteps, markTourSeen, saveChartSettings, shouldOpenTour, tourIsOpen, type TourStep } from '../lib/blackboxTour';
  import { TOUR_TEXT as TT } from '../lib/copy/blackboxTourCopy';
  import { registerChartsTour } from '../lib/blackboxTourRun.svelte';
  import IisLogCards from './BlackboxIisLogCards.svelte';
  import HttpPoolCards from './BlackboxHttpPoolCards.svelte';
  import SqlCheckCards from './BlackboxSqlCheckCards.svelte';
  import ServiceStateLane from './ServiceStateLane.svelte';
  import { laneReason, servicesModel, SV_NARROW, SV_TEXT } from '../lib/blackboxServices';
  import SqlTop from './BlackboxSqlTop.svelte';
  import { SQL_TOP_TEXT } from '../lib/copy/blackboxSqlTopCopy';
  import BlackboxCause from './BlackboxCause.svelte';
  import SlowRows from './BlackboxSlowRows.svelte';
  import ServerDetails from './ServerDetails.svelte';
  import { WEB_FIELD, causeBox, causeChartKeys, causeMarkKey, causeMarkLost, causeMarks, dragTimes, type CauseSuspect } from '../lib/blackboxCause';
  import { causeRunFor } from '../lib/blackboxCauseRun.svelte';
  import { CAUSE_TEXT as CT } from '../lib/copy/blackboxCauseCopy';
  import { httpPoolsModel, noIis as httpNoIis } from '../lib/blackboxHttpPools';
  import { HTTP_POOL_TEXT } from '../lib/copy/blackboxHttpPoolsCopy';
  import { IIS_FIELD, IIS_QUICK, IIS_STRIPS, defaultPicks as iisDefaultPicks, iisLogModel, iisOnServer, isIisLogLine, siteFullLabel } from '../lib/blackboxIisLog';
  import { IIS_LOG_TEXT as IT } from '../lib/copy/blackboxIisLogCopy';

  // The Blackbox charts view: what one Blackbox recorded, drawn like Perfmon (pick counters, linear or log scale, a figures bar
  // under the chart). The numbers come from POST /api/blackbox/{id}/series, which reads the recordings with the same reader as the
  // host check. Nothing is collected here. A value that was not read is a break in the line, never 0. Times follow the header's time zone choice, like the panel.
  echarts.use([MarkAreaComponent]);

  // `inline` puts the same charts in the page instead of a pop-up (Unravis Lite). Nothing closes it, so there is no close button and Esc does nothing.
  // onOpenRecord opens What to record for this Blackbox (the IIS request logs group points to it); null where there is none to open.
  let { item, onClose = () => {}, inline = false, onCoverage, onOpenRecord = null, onKeepDays = null, initialRange = null, onStatus = null }: { /** Goes back to Blackbox status (Find the cause points there to start a stopped recorder); null where there is none. */ onStatus?: (() => void) | null; onKeepDays?: ((range: { startMs: number; endMs: number }) => void) | null; initialRange?: { startMs: number; endMs: number } | null; item: BlackboxItem; onClose?: () => void; inline?: boolean; onCoverage?: () => void; onOpenRecord?: (() => void) | null } = $props();

  const POINTS = 600;
  const STORE = 'unravis.bbCharts.';

  type Win = { startMs: number; endMs: number };
  type Saved = { keys?: string[]; log?: boolean };
  const loadSaved = (id: string): Saved => { try { const v = JSON.parse(localStorage.getItem(STORE + id) ?? '{}'); return v && typeof v === 'object' && !Array.isArray(v) ? (v as Saved) : {}; } catch { return {}; } };
  // The settings are written into the latest stored record (saveChartSettings), so the tour's "seen" mark in the same record is kept.

  // svelte-ignore state_referenced_locally
  const facts = item.facts;
  // svelte-ignore state_referenced_locally
  const saved = loadSaved(item.id);
  // svelte-ignore state_referenced_locally
  let preset = $state<WindowPreset | 'detail' | 'custom'>(firstPreset(facts?.firstSample, facts?.lastSample));
  let win = $state<Win | null>(presetWindow(firstPreset(facts?.firstSample, facts?.lastSample), facts?.firstSample, facts?.lastSample));
  let back = $state<Array<{ win: Win; preset: WindowPreset | 'detail' | 'custom' }>>([]);
  let busy = $state(false);
  let problem = $state('');
  // The words the services lane's error card writes for the same failure: none for a refusal with no reason of its own (laneReason).
  let svcReason = $state('');
  let attempt = $state(0);
  // 0 until the chart box has a real size: nothing is read before then (a hidden box would ask for a 1-point answer).
  let chartWidth = $state(0);
  // The window the current zoom belongs to: a new window clears the zoom, a new width does not.
  let zoomWin: Win | null = null;
  let paintSample = $state.raw<{ answer: SeriesAnswer; startedAt: number } | null>(null);
  // The width the reads use: in steps of WIDTH_STEP, with some slack on a shrink, so a scrollbar or a nudge does not read again.
  let pixelWidth = $state(0);
  $effect(() => { const measured = chartWidth; untrack(() => { pixelWidth = settleWidth(pixelWidth, measured); }); });
  let log = $state(saved.log === true);
  let keys = $state<string[]>(Array.isArray(saved.keys) ? saved.keys : []);
  let tab = $state<'counters' | 'processes' | 'cause'>('counters');
  let view = $state<'charts' | 'happened' | 'latest' | 'everything'>('charts');
  const INTRO = 'unravis.bbCharts.intro';
  const introWasHidden = (): boolean => { try { return localStorage.getItem(INTRO) === 'hidden'; } catch { return false; } };
  let showIntro = $state(!introWasHidden());
  const setIntro = (on: boolean) => { showIntro = on; try { if (on) localStorage.removeItem(INTRO); else localStorage.setItem(INTRO, 'hidden'); } catch { /* a convenience only */ } };
  let focusKey = $state('');
  let openGroups = $state<string[]>(['host']);
  let everySearch = $state('');
  let procMetric = $state<'cpu' | 'workingSet' | 'privateBytes'>('cpu');
  let search = $state('');
  let zoom = $state<Win | null>(null);

  let dialog = $state<HTMLDialogElement>();
  let node = $state<HTMLDivElement>();
  let chart = $state<ReturnType<typeof echarts.init>>();

  onMount(() => {
    if (initialRange) { preset = 'custom'; win = { ...initialRange }; }
    if (inline) dialog?.show(); else dialog?.showModal();
  });

  // The chart exists only while the Charts view is on screen: leaving it (or closing the pop-up) removes the listener, stops the
  // size watcher and frees the chart object, so nothing is held for a view nobody is looking at.
  $effect(() => {
    const target = node;
    if (!target) return;
    let made: ReturnType<typeof echarts.init> | undefined;
    const stopSize = watchSize(target, () => {
      if (!made) {
        if (target.clientWidth > 0 && target.clientHeight > 0) {
          made = echarts.init(target);
          made.on('datazoom', onZoom);
          chart = made;
        }
        return;
      }
      made.resize();
    });
    return () => {
      stopSize();
      if (made) { made.off('datazoom', onZoom); made.dispose(); made = undefined; }
      chart = undefined;
    };
  });

  // One load per window: a long range is read part by part, newest first. A newer load stops the older one, whose late parts are
  // dropped. A width that is not measured yet waits. The user's zoom is kept when only the width changed; a new window clears it.
  type Load = { key: string; plan: RangePlan; load: SummaryFirstLoad; onState: ((st: LoadState) => void) | null; keyed: boolean };
  // Kept per window object, so Back shows a long or stopped range again with its loaded parts. A finished one-read range is read again.
  const loads = new WeakMap<Win, Load>();
  let current: Load | null = null;
  // The answer on screen and the load it came from. The old answer stays until the first part of a new load arrives.
  let shown = $state.raw<{ answer: SeriesAnswer; plan: RangePlan; key: string; status: LoadStatus; progress: number } | null>(null);
  const answer = $derived(shown?.answer ?? null);
  const partial = $derived(!!shown && shown.status !== 'done');
  const shownKey = $derived(shown?.key ?? '');
  // BL-1009: the stored per-minute summary of a long range, drawn as the lines until every reading is loaded (blackboxSummaryFirst.ts).
  let preview = $state.raw<SummaryPreview | null>(null);
  const summaryView = $derived(summaryChart(answer, shown?.status, shown ? (shown.answer.coveredFrom ? Date.parse(shown.answer.coveredFrom) : shown.plan.fromMs) : NaN, preview));
  const lineAnswer = $derived(summaryView?.answer ?? answer);

  function startLoad(w: Win, width: number): Load {
    const maxPoints = Math.max(1, Math.min(POINTS, width));
    const first = facts?.firstSample ? Date.parse(facts.firstSample) : NaN;
    const plan = planRange(w.startMs, w.endMs, facts?.effectiveIntervalSeconds || facts?.intervalSeconds || 15, maxPoints, { ...(Number.isFinite(first) ? { oldestMs: first } : {}), newestMs: Math.max(Date.now(), Date.parse(facts?.lastSample ?? '') || 0) });
    const key = `${plan.bucketSeconds}:${plan.chunks.length}:${plan.chunks.length === 1 ? maxPoints : 0}:${w.startMs}:${w.endMs}:${attempt}`;
    const had = loads.get(w);
    if (had?.key === key && (had === current || plan.chunks.length > 1 || had.load.state().status === 'stopped')) return had;
    // Both asks go to the one series route.
    const ask = (body: SeriesRequest, signal: AbortSignal, packed: boolean) => blackboxApi.series(item.id, body, signal, packed);
    const told = () => entry.onState?.(entry.load.state());
    // A range whose every reading is already on screen (a new width, the same range again) is not drawn coarser first.
    const sameRange = shown?.status === 'done' && shown.plan.fromMs === plan.fromMs && shown.plan.toMs === plan.toMs;
    const entry: Load = {
      key, plan, onState: null, keyed: false,
      load: createSummaryFirst(createRangeLoad(plan, (c, signal) => ask({
        start: new Date(c.startMs).toISOString(), end: new Date(c.endMs).toISOString(), points: c.points, width, shape: 'm4', sqlChecks: true
      }, signal, true).then((raw) => readSeriesAnswer(raw)), told), {
        plan, onChange: told, read: wantsSummary(plan) && !sameRange ? (signal) => ask(summaryRequest(plan, width), signal, false) : null
      })
    };
    loads.set(w, entry);
    return entry;
  }

  function show(entry: Load, st: LoadState, began: number) {
    if (current !== entry) return;
    busy = st.status === 'loading';
    const a = st.answer;
    // The summary of this range, kept while the read runs or after it failed; a stopped read with nothing loaded shows nothing, as before.
    const summary = st.status === 'stopped' && !a ? null : entry.load.preview();
    preview = summary;
    if (!a) {
      const reason = st.status === 'failed' ? (st.error ? refusalText(st.error, BB_REFUSAL) || T.readFailed : T.badAnswer) : '';
      if (reason) { problem = reason; svcReason = st.error ? laneReason(st.error, refusalText(st.error, BB_REFUSAL)) : reason; }
      // Stopped before anything arrived, or the summary of this range is drawn: the answer of the range before must not stand in for this one.
      if (st.status !== 'loading' || summary) shown = null;
      return;
    }
    if (shown?.key !== entry.key) paintSample = { answer: a, startedAt: began };
    shown = { answer: a, plan: entry.plan, key: entry.key, status: st.status, progress: st.progress };
    // The default lines are picked once per load; saved picks are replaced only when the whole range has none of them.
    const have = new Set(a.lines.map((l) => l.key));
    const picked = untrack(() => keys);
    if (!entry.keyed && !picked.some((k) => have.has(k)) && (st.status === 'done' || !picked.length)) { keys = defaultSelection(a.lines); entry.keyed = true; }
  }

  $effect(() => {
    const w = win, width = pixelWidth;
    void attempt;
    if (!w || width <= 0) return;
    untrack(() => {
      if (w !== zoomWin) { zoom = null; zoomWin = w; }
      const entry = startLoad(w, width);
      if (entry === current) return;
      current?.load.stop();
      current = entry;
      paintSample = null;
      preview = null;
      problem = '';
      const began = performance.now();
      entry.onState = (st) => show(entry, st, began);
      const st = entry.load.state();
      // A load that was stopped or finished earlier is shown as it was left.
      if (st.answer) { show(entry, st, began); return; }
      busy = true;
      setTimeout(() => { if (current === entry) void entry.load.run(); }, 150);
    });
  });
  onMount(() => () => { current?.load.stop(); current = null; });

  const stopLoad = () => current?.load.stop();
  const loadRest = () => { problem = ''; void current?.load.run(); };
  let formOpen = $state(false);
  let customButton = $state<HTMLButtonElement>();
  const atZone = (ms: number) => { const iso = new Date(ms).toISOString(); return shownTime(iso, timeZone.zone); };
  // The words about the summary are said only where its lines are: the programs and the other views show nothing of it.
  const summaryLines = $derived(view === 'charts' && tab === 'counters' ? summaryView : null);
  const problemText = $derived(problem && summaryLines?.stage === 'summary' ? T.summaryOnlyFailed(problem) : problem);
  const summaryNote = $derived(!summaryLines || problem ? '' : summaryLines.stage === 'mixed' ? T.summaryBefore : preview?.whole ? T.summaryWhile : T.summaryWhileFrom(atZone(summaryLines.summaryFromMs)));
  const wallAt = (ms: number) => utcToWall(formatStamp(ms), timeZone.zone);
  function closeForm() { formOpen = false; customButton?.focus(); }
  function showRange(startMs: number, endMs: number) {
    back = [];
    preset = 'custom';
    win = { startMs, endMs };
    closeForm();
  }

  $effect(() => { saveChartSettings(item.id, { keys, log }); });

  function pickPreset(p: WindowPreset) {
    const w = presetWindow(p, facts?.firstSample, facts?.lastSample);
    if (!w) return;
    back = [];
    preset = p;
    win = w;
  }
  function readZoom() {
    if (!zoom || !win) return;
    back = [...back, { win, preset }];
    preset = 'detail';
    win = { ...zoom };
  }
  function goBack() {
    const prev = back[back.length - 1];
    if (!prev) return;
    back = back.slice(0, -1);
    preset = prev.preset;
    win = prev.win;
    dialog?.querySelector<HTMLElement>('.bbc-seg button')?.focus();
  }
  // Set by the drawing effect: prints the chart names that fit the time now on screen.
  let relabel: ((visibleMs: number) => void) | null = null;
  function onZoom() {
    if (!chart || !win) return;
    const dz = (chart.getOption() as { dataZoom?: Array<{ startValue?: number; endValue?: number; start?: number; end?: number }> }).dataZoom?.[0];
    if (!dz) return;
    const span = win.endMs - win.startMs;
    const s = typeof dz.startValue === 'number' ? dz.startValue : win.startMs + span * (dz.start ?? 0) / 100;
    const e = typeof dz.endValue === 'number' ? dz.endValue : win.startMs + span * (dz.end ?? 100) / 100;
    zoom = e - s < span * 0.98 ? { startMs: Math.round(s), endMs: Math.round(e) } : null;
    relabel?.(e - s);
  }

  function toggle(key: string) { keys = keys.includes(key) ? keys.filter((k) => k !== key) : [...keys, key]; }

  // Find the cause (BL-1178): the slow time the person picks, read by the suspects engine. The run lives here, not in the panel, so
  // its answer stays while another tab, What happened or Server details is open.
  // svelte-ignore state_referenced_locally
  const cause = causeRunFor(item.id, (ms, range) => causeBox(ms, timeZone.zone, range), () => timeZone.zone, () => (facts?.firstSample ? Date.parse(facts.firstSample) : NaN));
  // Where the range the person chose starts: a range button is shortened to the first reading, and Find the cause then says so.
  const causeChosenStart = $derived(win ? (Object.hasOwn(PRESET_MS, preset) ? win.endMs - PRESET_MS[preset as WindowPreset] : win.startMs) : NaN);
  // The finding whose readings are marked on its own chart: the line that chart is found by, and the marked times.
  let causeMark = $state.raw<{ id: string; key: string; times: number[]; text: string } | null>(null);
  // Server details opened from a finding ("Where are the logs?"); `from` gets the focus back.
  let causeDoor = $state.raw<{ filesOpen: boolean; from: HTMLElement } | null>(null);
  // The times of one slow-command or operation list, drawn as dashed lines on every chart (BL-1120).
  let rowMarks = $state.raw<number[]>([]);
  let causeBand = $state.raw<{ left: number; width: number } | null>(null);
  const causeOn = $derived(tab === 'cause' && view === 'charts');
  // On a phone the list of counters is folded away; Find the cause is never folded, it comes before the charts.
  $effect(() => { if (narrow && tab === 'cause') sideOpen = true; });
  const causeWin = $derived(cause.win && !cause.error && cause.status !== 'toolong' ? cause.win : null);
  $effect(() => { const w = win; if (w) untrack(() => cause.rangeChanged(w)); });
  $effect(() => { void timeZone.zone; const w = untrack(() => win); if (w) untrack(() => cause.rezone(w)); });
  $effect(() => () => cause.dispose());
  // The marks go with their answer, and with the line they are on: a range that has no such line has no marks. A long range is read
  // part by part, and a first part may not hold the counter: the marks wait until the range is read (they are drawn when the line is).
  $effect(() => { const m = causeMark, lines = answer?.lines, reading = shown?.status === 'loading'; if (m && (!cause.shown || causeMarkLost(m.key, lines, reading))) causeMark = null; });
  // The charts Find the cause draws without asking: processor, disk and web, then the charts of the findings to start with and of
  // the marked finding. A check that is still reading, or that failed, draws the usual three. The list is worked out from the lines
  // read so far, so a line that a later part of a long read brings is drawn too. It is the tab's own list: the counters the person
  // ticked (the saved picks) are never changed by a check, and are what the other tabs draw. Null: the person's own picks are drawn.
  const causeKeys = $derived.by((): string[] | null => {
    const lines = answer?.lines;
    if (tab !== 'cause' || !cause.win || !lines || cause.status === 'toolong') return null;
    const next = causeChartKeys(cause.shown, lines, causeMark?.id ?? '');
    return next.length ? next : null;
  });
  // The everyday word of a Windows event source ("Disk"), from the server's fixed table in the charts' answer (BL-1141).
  const causeSources = $derived(new Map((answer?.eventProviders ?? []).filter((e) => e.providerName && e.providerPlain).map((e) => [e.providerName!, e.providerPlain!])));
  async function markCause(s: CauseSuspect) {
    const wide = !window.matchMedia('(max-width: 899px)').matches;
    if (causeMark?.id === s.id) {
      causeMark = null;
      await tick();
      // On a narrow screen "Clear marks" goes back to the finding.
      dialog?.querySelector<HTMLElement>('[data-cause-chart="' + s.id + '"]')?.scrollIntoView({ block: 'nearest' });
      return;
    }
    const lines = answer?.lines ?? [];
    // The finding's own chart, else the processor chart. With neither recorded there is no chart to mark: the button stays as it is.
    const key = causeMarkKey(s.id, lines);
    if (!key) return;
    const m = causeMarks(s);
    causeMark = { id: s.id, key, times: m.times, text: m.cut ? CT.markedCut(m.shown, m.total) : CT.marked(m.shown) };
    await tick();
    dialog?.querySelector<HTMLElement>('[data-bbc-onchart]')?.scrollIntoView({ block: wide ? 'nearest' : 'start' });
  }
  function clearCauseMark() {
    const id = causeMark?.id;
    causeMark = null;
    const b = id ? dialog?.querySelector<HTMLElement>('[data-cause-chart="' + id + '"]') : null;
    b?.focus({ preventScroll: true });
    b?.scrollIntoView({ block: 'nearest' });
  }
  function causeLast24() {
    pickPreset('24h');
    const w = win;
    if (w) cause.ask(w.startMs, w.endMs);
  }
  // The hour that ends at the last reading, with its last half hour checked.
  function causeLastReading() {
    const last = facts?.lastSample ? Date.parse(facts.lastSample) : NaN;
    if (!Number.isFinite(last)) return;
    const first = facts?.firstSample ? Date.parse(facts.firstSample) : NaN;
    // The hour ends with the minute that holds the last reading, so the boxes (whole minutes) hold it.
    const end = Math.floor(last / 60_000) * 60_000 + 60_000;
    const from = Math.max(end - 3_600_000, Number.isFinite(first) ? first : -Infinity);
    back = [];
    preset = 'custom';
    win = { startMs: from, endMs: end };
    cause.ask(Math.max(from, end - 30 * 60_000), end);
  }
  function closeCauseDoor() {
    const from = causeDoor?.from;
    causeDoor = null;
    void tick().then(() => from?.isConnected && from.focus());
  }
  // Dragging across a chart while Find the cause is open picks the slow time. The press is taken before the chart sees it, so the chart
  // does not pan; the wheel, the bar under the charts and the tooltip stay the chart's own.
  // The drag that is under way: the pointer that started it (no other pointer moves, ends or cancels it), where it started, and `end`,
  // which ends it without checking a time. Null when there is none.
  let drag: { id: number; x: number; ms: number; end: () => void } | null = null;
  $effect(() => () => drag?.end());
  // Leaving Find the cause while the button is held (another tab or view chosen by keyboard) ends the drag: letting go checks nothing.
  $effect(() => { if (!causeOn) untrack(() => drag?.end()); });
  const dragAt = (e: MouseEvent): { x: number; ms: number; inGrid: boolean } | null => {
    if (!chart || !node) return null;
    const r = node.getBoundingClientRect();
    const x = e.clientX - r.left, y = e.clientY - r.top;
    let inGrid = false;
    for (let i = 0; i < strips.length && !inGrid; i++) inGrid = chart.containPixel({ gridIndex: i }, [x, y]);
    const v = chart.convertFromPixel({ xAxisIndex: 0 }, x);
    return typeof v === 'number' && Number.isFinite(v) ? { x, ms: v, inGrid } : null;
  };
  function causeDragStart(e: PointerEvent | MouseEvent) {
    if (!causeOn || e.button !== 0 || ('pointerType' in e && e.pointerType === 'touch') || !win || !strips.length) return;
    const at = dragAt(e);
    if (!at || !at.inGrid) return;
    e.stopPropagation();
    if (e.type !== 'pointerdown') return;
    e.preventDefault();
    const id = (e as PointerEvent).pointerId;
    // A second pointer (a pen beside the mouse) does not take over or end the drag of the first.
    if (drag && drag.id !== id) return;
    drag?.end();
    const move = (ev: PointerEvent) => {
      if (!drag || ev.pointerId !== id) return;
      // The button was let go where the page could not see it (outside the window): the drag is over, and nothing is checked.
      if (ev.pointerType === 'mouse' && !(ev.buttons & 1)) { end(); return; }
      const now = dragAt(ev);
      if (!now) return;
      // The start is where its time is drawn now (the range may have been zoomed meanwhile).
      const x0 = chart?.convertToPixel({ xAxisIndex: 0 }, drag.ms);
      const start = typeof x0 === 'number' && Number.isFinite(x0) ? x0 : drag.x;
      causeBand = { left: Math.min(start, now.x), width: Math.abs(now.x - start) };
    };
    // A drag the browser takes away (pointercancel: a system gesture, a pen lifted out of range, the window losing the pointer) ends
    // like one that is let go, but checks nothing: no listener and no band is left behind. So does Escape.
    const end = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      window.removeEventListener('pointercancel', cancel);
      drag = null;
      causeBand = null;
    };
    const cancel = (ev: PointerEvent) => { if (ev.pointerId === id) end(); };
    const up = (ev: PointerEvent) => {
      if (ev.pointerId !== id) return;
      const from = drag, now = dragAt(ev), w = win;
      end();
      // Only while Find the cause is still open (D3a): a drag never starts a check from another tab or view.
      const picked = from && now && w && causeOn ? dragTimes(from.ms, now.ms, w) : null;
      if (picked) cause.ask(picked.startMs, picked.endMs);
    };
    drag = { id, x: at.x, ms: at.ms, end };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
    window.addEventListener('pointercancel', cancel);
  }

  // The lines the chart draws: picked counters, or the busiest programs for one measure.
  type Drawn = { key: string; title: string; unit: SeriesUnit; points: SeriesPoint[] };
  function pickedLines(src: SeriesAnswer, keys: string[]): Drawn[] {
    const byKey = new Map(src.lines.map((l) => [l.key, l]));
    return keys.map((k) => byKey.get(k)).filter((l): l is SeriesLine => !!l && (!isIisLogLine(l) || isWebLine(l))).slice(0, MAX_LINES).map((l) => ({ key: l.key, title: lineTitle(l), unit: seriesUnit(l.key, l.unit), points: l.points }));
  }
  const drawn = $derived.by((): Drawn[] => {
    const src = lineAnswer;
    if (!src) return [];
    if (tab === 'processes') {
      const unit: SeriesUnit = procMetric === 'cpu' ? 'pct' : 'bytes';
      return src.processes.map((p) => ({ key: 'proc:' + p.name, title: p.name, unit, points: p[procMetric] })).filter((d) => d.points.length);
    }
    return pickedLines(src, answer ? causeKeys ?? keys : summaryKeys(keys, src.lines, defaultSelection));
  });
  // Find the cause draws how long the slowest web requests took (a line of the IIS request log) as the web chart: a chart of its own,
  // never on the axis of the disk times.
  const isWebLine = (l: Pick<SeriesLine, 'key' | 'group'>) => isIisLogLine(l) && l.key.split('.').pop() === WEB_FIELD;
  // The same lines with nothing of the summary in them: the figures and Latest say what every reading of the loaded part gives.
  const measured = $derived(summaryView && answer && tab === 'counters' ? pickedLines(answer, keys) : drawn);
  const strips = $derived(unitStrips(drawn.map((d) => d.key), drawn.map((d) => ({ key: d.key, group: '', label: '', unit: d.unit, points: [] })), isWebLine));
  const groups = $derived(answer ? pickerGroups(answer.lines.filter((l) => !isIisLogLine(l))) : []);
  // The IIS request logs group (BL-1002, BL-AUD-076): its lines are drawn on their own cards below the chart, one per website, and
  // picked here per site. iisPicks[site] is the list of ticked fields; the cards fill in the usual lines for a new site.
  const iis = $derived(iisLogModel(answer));
  const httpPools = $derived(httpPoolsModel(answer));
  const HTTP_RANGE_WORDS = HTTP_POOL_TEXT.rangeWords;
  const iisShown = $derived(!!answer && answer.samples > 0 && (iis.present || iisOnServer(answer)));
  let iisPicks = $state<Record<string, string[]>>({});
  let iisGroupOpen = $state(true);
  let iisQuick = $state(false);
  const iisRows = $derived.by(() => {
    const q = search.trim().toLowerCase();
    return iis.sites.map((s) => ({ s, rows: IIS_STRIPS.flatMap((st) => st.keys).map((k) => IIS_FIELD[k]).filter((f) => s.series[f.k] && (!q || (f.name + ' ' + s.title + ' ' + s.id + ' ' + f.k + ' ' + IT.group).toLowerCase().includes(q))) }))
      .filter((x) => !q || x.rows.length);
  });
  // Which site folds the person opened: kept here so a new answer (it redraws the rows) does not fold them shut again.
  let iisSiteOpen = $state<Record<string, boolean>>({});
  function iisToggle(site: string, k: string) {
    const cur = iisPicks[site] ?? [];
    iisPicks = { ...iisPicks, [site]: cur.includes(k) ? cur.filter((x) => x !== k) : [...cur, k] };
  }
  function iisAskQuick() {
    const first = iis.sites[0];
    iisQuick = !iisQuick;
    if (!first) return;
    iisPicks = { ...iisPicks, [first.id]: iisQuick ? IIS_QUICK.filter((k) => first.series[k]) : [...iisDefaultPicks(first)] };
  }
  const shownGroups = $derived.by(() => {
    const q = search.trim().toLowerCase();
    if (!q) return groups;
    return groups.map((g) => ({ ...g, lines: g.lines.filter((l) => ((siteLabel(l) ?? '') + ' ' + lineTitle(l) + ' ' + l.key + ' ' + g.title).toLowerCase().includes(q)) })).filter((g) => g.lines.length);
  });
  const sqlNoteText = $derived(answer && answer.samples > 0 ? sqlNote(answer.sql) : null);
  const notRead = $derived((answer?.groups ?? []).map((c) => ({ c, note: answer && answer.samples > 0 ? coverNote(c) : null })).filter((x) => x.note));
  // BLACKBOX-04: a colour is never used twice inside one chart. The colours run per chart (per unit), not across all of them; only a
  // chart with more lines than the palette has colours goes on to dashed and then dotted lines, and the swatches show that too.
  type Dash = 'solid' | 'dashed' | 'dotted';
  const colourOf = $derived.by(() => {
    const p = (void theme.epoch, palette());
    const n = p.series.length;
    const out = new Map<string, { color: string; dash: Dash }>();
    for (const s of strips) s.keys.forEach((k, j) => out.set(k, { color: p.series[j % n], dash: j < n ? 'solid' : j < 2 * n ? 'dashed' : 'dotted' }));
    return out;
  });
  const fullTitle = (key: string, shown: string): string => { const l = lineByKey.get(key); return (l && siteLabel(l)) || shown; };
  const legends = $derived(strips.map((s) => {
    const names = s.keys.map((k) => ({ key: k, title: drawn.find((d) => d.key === k)?.title ?? k, c: colourOf.get(k) }));
    return { unit: s.unit, id: s.unit + (s.apart ? ':apart' : ''), shown: names.slice(0, 4), more: Math.max(0, names.length - 4) };
  }));
  let hidden = $state(0);
  const MAX_LINES = 24;
  // No status chip, verdict or "nothing happened" line is stated while older parts are unread.
  const chips = $derived(partial ? [] : statusChips(answer));
  const happened = $derived(answer && view !== 'latest' && view !== 'everything' ? happenedItems(answer) : NO_HAPPENED);
  // What happened: the verdict, the held-back count (counted over every held-back note in the range, not only the rows listed) and the range caption. All derived from the answer already read.
  const verdict = $derived(view === 'happened' ? recorderVerdict(answer) : { ok: false, problem: '' });
  const held = $derived(happened.held);
  const lanesUsed = $derived(happened.drawn.gaps.some((x) => x.end && x.end > x.t) || happened.drawn.dumps.length > 0 || happened.drawn.restarts.length > 0 || happened.drawn.deadlocks.length > 0);
  const firstReading = $derived(facts?.firstSample ? Date.parse(facts.firstSample) : NaN);
  // One "?" help box open at a time; the Windows events section and the times marked near a gap. A new range or answer clears them.
  let helpOpen = $state('');
  let eventsOpen = $state(false);
  let markedTimes = $state<number[]>([]);
  let byDesignOpen = $state(false);

  // ---- The tour of this screen (3 steps). It never changes the user's data: a disclosure it opens for a step goes back to how it was. ----
  let tourSteps = $state.raw<TourStep[] | null>(null);
  let tourLauncher = $state.raw<HTMLElement | null>(null);
  let tourSnap: { byDesign: boolean } | null = null;
  let tourWait: (() => void) | null = null;
  let tourArmed = false;
  let tourEntered = '';
  const hasTarget = (selector: string) => !!dialog?.querySelector(selector);
  const firstHeldId = $derived(happened.items.find((i) => i.kind === 'held')?.id ?? '');
  // Puts the layer a step needs in place: the view, and the Normal gaps disclosure open for its own step only.
  async function tourPrepare(step: TourStep) {
    const snap = (tourSnap ??= { byDesign: byDesignOpen });
    if (step.layer === 'charts' && view !== 'charts') view = 'charts';
    if (step.layer === 'happened' && view !== 'happened') view = 'happened';
    if (step.layer === 'happened' && !answer && !problem) await new Promise<void>((resolve) => { tourWait = resolve; });
    byDesignOpen = step.id === 'normal-gaps' ? true : snap.byDesign;
    await tick();
  }
  function tourRestore() {
    if (tourSnap) byDesignOpen = tourSnap.byDesign;
    tourSnap = null;
  }
  $effect(() => { if ((answer || problem) && tourWait) { const resolve = tourWait; tourWait = null; resolve(); } });
  onMount(() => registerChartsTour({ prepare: tourPrepare }));
  function startTour(launcher: HTMLElement | null) {
    if (tourSteps) return;
    const steps = filterSteps(HAPPENED_STEPS, hasTarget);
    if (!steps.length) return;
    tourLauncher = launcher;
    tourSteps = steps;
  }
  // Done and Skip tour remember the first reading they were seen for; Esc only closes.
  function endTour(seen: boolean) {
    if (seen && facts?.firstSample) markTourSeen(item.id, facts.firstSample);
    tourRestore();
    tourSteps = null;
  }
  // Once per entry into What happened, when the answer is in and the first-reading time is known: open it if this server's record has not seen this recording.
  $effect(() => {
    const v = view;
    if (v !== tourEntered) { tourEntered = v; tourArmed = v === 'happened'; }
    if (!tourArmed || !answer || problem || busy || tourSteps) return;
    tourArmed = false;
    if (tourIsOpen()) return;
    if (!shouldOpenTour(item.id, facts?.firstSample)) return;
    void tick().then(() => { if (view === 'happened') startTour(null); });
  });
  const tourFocus = () => dialog?.querySelector<HTMLElement>('.bbc-views button.on') ?? null;
  $effect(() => { void shownKey; void win; helpOpen = ''; markedTimes = []; evAll = false; });
  $effect(() => { if (!eventsOpen) markedTimes = []; });
  const helpId = (id: string) => 'bbc-help-' + id.replace(/[^A-Za-z0-9]/g, '-');
  async function toggleHelp(id: string) {
    if (helpOpen === id) { helpOpen = ''; return; }
    helpOpen = id;
    await tick();
    dialog?.querySelector<HTMLElement>('#' + helpId(id))?.focus({ preventScroll: true });
  }
  async function showNearbyEvents(times: number[]) {
    eventsOpen = true;
    markedTimes = times;
    await tick();
    const heading = dialog?.querySelector<HTMLElement>('#bbc-win-title');
    heading?.scrollIntoView({ block: 'start' });
    heading?.focus({ preventScroll: true });
  }
  // The Windows services lane of What happened (BL-1008 P-11): "Only changed services" and the zoom live in the tools row, as the
  // approved prototype draws them; the lane itself is ServiceStateLane.svelte.
  let svcOnly = $state(false);
  // On a phone the lane draws "Only changed services" in its own body (the prototype's 390 px tool row); the range stays here.
  let svcNarrow = $state(false);
  $effect(() => {
    const q = window.matchMedia(SV_NARROW);
    const set = () => { svcNarrow = q.matches; };
    set();
    q.addEventListener('change', set);
    return () => q.removeEventListener('change', set);
  });
  let svcTries = $state(0);
  $effect(() => { if (answer && !problem) untrack(() => { svcTries = 0; }); });
  const svcKind = $derived(answer && view === 'happened' ? servicesModel(answer, Date.parse(answer.start), Date.parse(answer.end)).kind : null);
  const RANGE_WORDS: Record<string, string> = { '15m': 'the last 15 minutes', '1h': 'the last hour', '6h': 'the last 6 hours', '24h': 'the last 24 hours', '7d': 'the last 7 days', detail: 'this zoomed part', custom: 'this range' };
  const svcRange = $derived(own(RANGE_WORDS, preset) ?? 'this range');
  const svcClock = (ms: number, secs: boolean) => chartTime(ms, timeZone.zone, { seconds: secs, zone: false, date: false });
  const svcZoomWords = $derived(preset === 'detail' && win ? SV_TEXT.zoomed(svcClock(win.startMs, win.endMs - win.startMs <= 30 * 60_000), svcClock(win.endMs, win.endMs - win.startMs <= 30 * 60_000)) : '');
  async function svcZoom(w: Win) {
    if (!win) return;
    back = [...back, { win, preset }];
    preset = 'detail';
    win = { ...w };
    await tick();
    dialog?.querySelector<HTMLElement>('[data-bbc-zoom-back]')?.focus();
  }
  // "Windows events near 13:02": the Windows events part of What happened, with the times near that one marked.
  function svcEvents(t: number) { void showNearbyEvents(evDots.dots.map((d) => d.t).filter((x) => Math.abs(x - t) <= slackMs)); }
  const evRows = $derived(answer && view === 'happened' ? eventRows(answer.eventIds, answer.eventProviders) : { rows: [], more: 0, noSource: false });
  // The events table lists four rows until "Show N more" is pressed (BL-1141); a new answer folds it again.
  const EV_FIRST = 4;
  let evAll = $state(false);
  const evShown = $derived(evAll ? evRows.rows : evRows.rows.slice(0, EV_FIRST));
  // As the prototype draws it: the clock time alone, with the day in front when the range shown covers more than one day. The zone is
  // named in the header.
  const evDayOf = (ms: number) => chartTime(ms, timeZone.zone, { seconds: false, zone: false }).replace(clock(ms), '').trim();
  const evTime = (ms: number | undefined) => ms === undefined ? '' : win && evDayOf(win.startMs) === evDayOf(win.endMs) ? clock(ms) : chartTime(ms, timeZone.zone, { seconds: false, zone: false });
  const evWhen = (r: EventRow) => {
    const from = evTime(r.firstAt), to = evTime(r.lastAt);
    return !from ? '' : to && to !== from ? T.eventSpan(from, to) : from;
  };
  const evSign = (level: number) => level <= 2 ? '■' : level === 3 ? '▲' : '●';
  const evDots = $derived(answer && view === 'happened' ? eventDots(answer.lines) : { dots: [], more: 0 });
  const health = $derived(answer && view === 'happened' ? healthRows(answer, partial ? T.loadedPartOnly : shown && answer.oldestSaved && shown.plan.fromMs < Date.parse(answer.oldestSaved) ? T.savedPartOnly : '') : []);
  const quick = $derived(answer ? QUICK_QUESTIONS.map((q) => ({ q, keys: quickKeys(q, answer!.lines) })).filter((x) => x.keys.length) : []);
  const lineByKey = $derived(new Map((answer?.lines ?? []).map((l) => [l.key, l])));
  const compared = $derived(view === 'latest' ? measured.map((d) => ({ d, c: compareLatest(d.points, zoom?.startMs ?? -Infinity, zoom?.endMs ?? Infinity) })) : []);
  const allGroups = $derived.by(() => {
    if (view !== 'everything' || !answer) return [];
    const q = everySearch.trim().toLowerCase();
    return pickerGroups(answer.lines).map((g) => ({ ...g, lines: q ? g.lines.filter((l) => ((siteLabel(l) ?? '') + ' ' + lineTitle(l) + ' ' + l.key).toLowerCase().includes(q)) : g.lines })).filter((g) => g.lines.length);
  });
  const whenText = (ms: number | null | undefined) => ms == null ? '' : chartTime(ms, timeZone.zone, { seconds: false });
  const clock = (ms: number) => chartTime(ms, timeZone.zone, { seconds: false, zone: false, date: false });
  const levelWord = (l: number) => l === 1 ? 'Critical' : l === 2 ? 'Error' : l === 3 ? 'Warning' : 'Information';
  // Windows event dots are placed at the start of a bucket, so "near a gap" allows a bucket (and at least a minute) either side.
  const slackMs = $derived(Math.max(60_000, (answer?.bucketSeconds ?? 0) * 1000));
  const focusLine = $derived(drawn.find((d) => d.key === focusKey));
  function ask(q: QuickQuestion, ks: string[]) { void q; tab = 'counters'; view = 'charts'; keys = ks; focusKey = ''; }
  function toggleGroup(g: string) { openGroups = openGroups.includes(g) ? openGroups.filter((x) => x !== g) : [...openGroups, g]; }
  function pickFocus(k: string) { focusKey = focusKey === k ? '' : k; }

  const STRIP_H = 150;
  const TOP = 30;
  const GAP = 54;
  const LEFT = 86;
  const BOTTOM = 56;
  // The line "Marked: 6 of 18" sits on the finding's own chart, above its legend: that chart and the ones under it move down for it.
  const MARK_H = 38;
  const markAt = $derived(causeMark && causeOn ? strips.findIndex((s) => s.keys.includes(causeMark!.key)) : -1);
  const stripTop = (i: number, at: number) => TOP + i * (STRIP_H + GAP) + (at >= 0 && i >= at ? MARK_H : 0);
  const height = $derived(Math.max(1, strips.length) * (STRIP_H + GAP) - GAP + TOP + BOTTOM + (markAt >= 0 ? MARK_H : 0));

  const ticks = (w: Win) => {
    const longSpan = w.endMs - w.startMs > 20 * 3_600_000;
    return (v: number) => chartTime(v, timeZone.zone, { seconds: false, zone: false, date: longSpan });
  };

  // Zoom with buttons, for people who cannot drag (BLACKBOX-05). The same chart zoom as the bar and the wheel: it goes through
  // the chart, which reports it back to onZoom, so the table and "Read this range in detail" follow.
  function moveZoom(how: 'in' | 'out' | 'earlier' | 'later') {
    if (!win || !chart) return;
    const full = { startMs: win.startMs, endMs: win.endMs };
    const cur = zoom ?? full;
    const span = cur.endMs - cur.startMs;
    const mid = (cur.startMs + cur.endMs) / 2;
    let s = cur.startMs, e = cur.endMs;
    if (how === 'in') { s = mid - span / 4; e = mid + span / 4; }
    else if (how === 'out') { s = mid - span; e = mid + span; }
    else { const step = span / 4 * (how === 'earlier' ? -1 : 1); s += step; e += step; }
    const fullSpan = full.endMs - full.startMs;
    if (e - s >= fullSpan * 0.98) { s = full.startMs; e = full.endMs; }
    else if (s < full.startMs) { e += full.startMs - s; s = full.startMs; }
    else if (e > full.endMs) { s -= e - full.endMs; e = full.endMs; }
    chart.dispatchAction({ type: 'dataZoom', startValue: Math.round(s), endValue: Math.round(e) });
    zoom = e - s < fullSpan * 0.98 ? { startMs: Math.round(s), endMs: Math.round(e) } : null;
  }

  // On a phone the list of counters is behind a button, and the chart comes first (BLACKBOX-24).
  let narrow = $state(false);
  let sideOpen = $state(false);
  onMount(() => {
    const q = window.matchMedia('(max-width: 639px)');
    const set = () => { narrow = q.matches; };
    set();
    q.addEventListener('change', set);
    return () => q.removeEventListener('change', set);
  });

  $effect(() => {
    if (!chart) return;
    void theme.epoch;
    void timeZone.zone; // a new zone choice redraws the axis
    const p = palette();
    const a = lineAnswer;
    const w = win;
    if (!a || !w || !strips.length) { chart.clear(); hidden = 0; relabel = null; return; }
    const byKey = new Map(drawn.map((d) => [d.key, d]));
    const lookup = new Map(drawn.map((d) => [d.key, new Map(d.points.map((pt) => [pt[0], pt]))]));
    const axis = { axisLine: { lineStyle: { color: p.axisLine } }, axisLabel: { color: p.text2 }, nameTextStyle: { color: p.text2 }, splitLine: { lineStyle: { color: p.grid } } };
    const gapAreas: Array<Array<{ xAxis: number; name?: string }>> = a.gaps.slice(0, MAX_DRAWN).map((g) => [{ xAxis: Date.parse(g.from), name: T.gapLabel }, { xAxis: Date.parse(g.to) }]);
    // The stretches of the asked range with nothing saved, and the ones not read yet, each under its own name.
    const sh = untrack(() => shown);
    if (sh) {
      const loaded = sh.answer.coveredFrom ? Date.parse(sh.answer.coveredFrom) : sh.plan.fromMs;
      const oldest = sh.answer.oldestSaved ? Date.parse(sh.answer.oldestSaved) : null;
      for (const s of coverageSegments(sh.plan.fromMs, sh.plan.toMs, loaded, oldest, [])) if (s.kind !== 'saved') gapAreas.push([{ xAxis: s.startMs, name: s.kind === 'none' ? T.gapLabel : T.notLoadedLabel }, { xAxis: s.endMs }]);
    }
    // Crash dumps and restarts are drawn as dotted lines (at most MAX_DRAWN, newest first). The label is plain text from safeText.
    const drawnNow = untrack(() => happened).drawn;
    // A deadlock known only from SQL Server's counter is drawn lighter than one with an exact time (BL-1004 REQ-040).
    const markerLines = [...drawnNow.dumps.map((it) => ({ xAxis: it.t, name: T.markDump })), ...drawnNow.restarts.map((it) => ({ xAxis: it.t, name: T.markRestart })),
      ...drawnNow.deadlocks.map((it) => ({ xAxis: it.t, name: it.title, lineStyle: { color: p.bad, type: 'solid', width: 1, opacity: it.approx ? 0.35 : 0.8 } }))];
    const focus = untrack(() => focusKey);
    // Find the cause: the checked time is shaded on every chart, and a finding's readings are dashed lines on its own chart only.
    const cw = causeWin, cm = causeMark;
    const causeArea = cw ? [[{ xAxis: cw.startMs, name: CT.windowLabel, label: { show: false }, itemStyle: { color: p.accent, opacity: 0.14, borderColor: p.accent, borderWidth: 1 } }, { xAxis: cw.endMs }]] : [];
    const causeLines = cm ? cm.times.map((t) => ({ xAxis: t, name: CT.markLabel, label: { show: false }, lineStyle: { color: p.warn, type: 'dashed', width: 1.5 } })) : [];
    // "No recording" and "Restart" share one row of room: chartLabels prints a name only where it fits. Zooming changes what fits.
    const at = (v: unknown) => (typeof v === 'number' ? v : Date.parse(String(v)));
    const labelled = (visibleMs: number) => {
      const shownLabels = chartLabels(gapAreas.map((g) => [at(g[0].xAxis), at(g[1].xAxis)]), markerLines.map((m) => at(m.xAxis)), visibleMs, chart!.getWidth() - LEFT - 24);
      return {
        areas: gapAreas.map((g, n) => [{ ...g[0], label: { show: shownLabels[n] && gapAreas.length <= 6 } }, g[1]]),
        // A mark's name is written inside the chart, along its line, so it never sits on the chart's title above it.
        lines: markerLines.map((m, n) => ({ ...m, label: { show: shownLabels[gapAreas.length + n] && markerLines.length <= 6, position: 'insideEndTop' } }))
      };
    };
    const z = untrack(() => zoom);
    const { areas, lines } = labelled(z ? z.endMs - z.startMs : w.endMs - w.startMs);
    const rowLines = rowMarks.map((t) => ({ xAxis: t, name: '', label: { show: false }, lineStyle: { color: p.accent, type: 'dashed', width: 1.5 } }));
    let hiddenNow = 0;
    const markedAt = markAt;
    const grids = strips.map((_, i) => ({ left: LEFT, right: 24, containLabel: false, top: stripTop(i, markedAt), height: STRIP_H }));
    const xAxes = strips.map((_, i) => ({
      type: 'time', gridIndex: i, min: Math.min(w.startMs, Date.parse(a.start) || w.startMs), max: Math.max(w.endMs, Date.parse(a.end) || w.endMs), ...axis, splitLine: { show: false },
      axisLabel: { color: p.text2, formatter: ticks(w), hideOverlap: true }
    }));
    const yAxes = strips.map((s, i) => {
      // Byte axes get a round top in binary units, so the grid reads 512 MB, 1 GB, 1.5 GB, 2 GB and not 954 MB, 1.86 GB.
      const top = !log && (s.unit === 'bytes' || s.unit === 'bytesPerSec') ? niceBinaryMax(biggestPlotted(s.keys.map((k) => byKey.get(k)!).filter(Boolean)) ?? 0) : null;
      return {
        type: log ? 'log' : 'value', gridIndex: i, name: UNIT_TITLES[s.unit], nameLocation: 'middle', nameGap: 70, scale: !log && s.unit !== 'pct',
        min: !log && (s.unit === 'pct' || s.unit === 'count' || s.unit === 'perSec' || s.unit === 'bytes' || s.unit === 'bytesPerSec') ? 0 : undefined,
        ...(top ? { max: top, interval: top / 4 } : { splitNumber: 4 }),
        // On the log scale the minor lines show where 2, 3 ... 9 times a step fall, so a value between two labels can still be read.
        ...(log ? { minorTick: { show: true, splitNumber: 9 }, minorSplitLine: { show: true, lineStyle: { color: p.grid, opacity: 0.4 } } } : {}),
        ...axis, axisLabel: { color: p.text2, formatter: (v: number) => axisValue(s.unit, v) }
      };
    });
    const series: unknown[] = [];
    strips.forEach((s, i) => {
      s.keys.forEach((k, j) => {
        const d = byKey.get(k)!;
        const c = colourOf.get(k);
        const cd = chartData(d.points, gapsForLine(a, k), log);
        hiddenNow += cd.hidden;
        series.push({
          type: 'line', name: d.title, id: k, xAxisIndex: i, yAxisIndex: i, data: cd.data, connectNulls: false, showSymbol: cd.data.length < 40, symbolSize: 4,
          sampling: 'lttb', lineStyle: { width: focus === k ? 3 : 1.6, opacity: focus && focus !== k ? 0.35 : 1, color: c?.color, type: c?.dash ?? 'solid' }, itemStyle: { color: c?.color },
          markArea: j === 0 && (gapAreas.length || causeArea.length) ? { silent: true, itemStyle: { color: p.empty, opacity: 0.5 }, label: { show: i === 0 && gapAreas.length <= 6, position: 'insideBottom', color: p.text2, fontSize: 11 }, data: [...(i === 0 ? areas : gapAreas), ...causeArea] } : undefined,
          markLine: j === 0 && (markerLines.length || rowLines.length || (cm && s.keys.includes(cm.key))) ? { silent: true, symbol: 'none', lineStyle: { color: p.warn, type: 'dotted' }, label: { show: i === 0 && markerLines.length <= 6, formatter: '{b}', color: p.text2, fontSize: 11 }, data: [...(i === 0 ? lines : markerLines), ...rowLines, ...(cm && s.keys.includes(cm.key) ? causeLines : [])] } : undefined
        });
      });
    });
    hidden = hiddenNow;
    const all = strips.map((_, i) => i);
    const keep = z ? { startValue: z.startMs, endValue: z.endMs } : {};
    chart.setOption({
      animation: false, textStyle: { color: p.text2 }, grid: grids, xAxis: xAxes, yAxis: yAxes, series,
      axisPointer: { link: [{ xAxisIndex: 'all' }] },
      dataZoom: [
        { type: 'inside', xAxisIndex: all, filterMode: 'none', ...keep },
        { type: 'slider', xAxisIndex: all, filterMode: 'none', ...keep, bottom: 8, height: 22, left: LEFT, right: 40, labelFormatter: ticks(w), textStyle: { color: p.text2 } }
      ],
      tooltip: {
        // BLACKBOX-18: the tooltip sits at the top of the chart, beside the pointer, so it does not cover the lines being read.
        trigger: 'axis', confine: true, renderMode: 'richText', axisPointer: { type: 'line' },
        position: (pt: number[]) => [pt[0] + 16, 8],
        textStyle: { rich: Object.fromEntries(drawn.map((d, i) => ['s' + i, { color: colourOf.get(d.key)?.color ?? p.text2 }])) },
        formatter: (raw: unknown) => {
          const items = (Array.isArray(raw) ? raw : [raw]) as Array<{ seriesId: string; seriesName: string; value: [number, number | null] }>;
          if (!items.length) return '';
          const t = items[0].value[0];
          const rows = items.map((it) => {
            const d = byKey.get(it.seriesId);
            const pt = lookup.get(it.seriesId)?.get(t);
            if (!d) return '';
            // A coloured line mark first, so a row can be matched to its line (and to the dash of a repeated colour).
            const dash = colourOf.get(d.key)?.dash ?? 'solid';
            const mark = '{s' + drawn.indexOf(d) + '|' + (dash === 'solid' ? '━━' : dash === 'dashed' ? '╍╍' : '┅┅') + '} ';
            const name = it.seriesName.replace(/[{}|]/g, '');
            if (!pt) return mark + name + ': ' + T.notRead;
            const range = pt[2] !== pt[3] ? ' (' + formatValue(d.unit, pt[2]) + ' to ' + formatValue(d.unit, pt[3]) + ')' : '';
            return mark + name + ': ' + formatValue(d.unit, pt[1]) + range;
          }).filter(Boolean);
          // The marks are silent, so the reading under the pointer says what happened in it.
          const half = Math.max(1, a.bucketSeconds) * 500;
          const locks = drawnNow.deadlocks.filter((x) => Math.abs(x.t - t) <= half).slice(0, 3).map((x) => x.detail + (x.approx ? '' : ' Exact time: ' + chartTime(x.t, timeZone.zone)));
          return chartTime(t, timeZone.zone) + '\n' + [...rows, ...locks].join('\n');
        }
      }
    }, true);
    // The marks of the first chart carry the names; after a zoom they are worked out again for the time now on screen.
    const first = strips[0].keys[0];
    relabel = (visibleMs) => {
      const next = labelled(visibleMs);
      chart?.setOption({ series: [{ id: first, ...(gapAreas.length || causeArea.length ? { markArea: { data: [...next.areas, ...causeArea] } } : {}), ...(markerLines.length || rowLines.length ? { markLine: { data: [...next.lines, ...rowLines, ...(cm && strips[0].keys.includes(cm.key) ? causeLines : [])] } } : {}) }] });
    };
    const sample = untrack(() => paintSample);
    if (sample?.answer === a) {
      paintSample = null;
      logSeriesReadTiming('blackbox-paint', performance.now() - sample.startedAt);
    }
  });

  // A click on a table row only restyles the lines (no rebuild of the chart).
  $effect(() => {
    const c = chart;
    const f = focusKey;
    if (!c || !untrack(() => answer) || !((c.getOption() as { series?: unknown[] }).series?.length)) return;
    const ids = untrack(() => drawn).map((d) => d.key);
    c.setOption({ series: ids.map((id) => ({ id, lineStyle: { width: f === id ? 3 : 1.6, opacity: f && f !== id ? 0.35 : 1 } })) });
  });

  const figures = $derived(measured.map((d) => ({ d, f: lineFigures(d.points, zoom?.startMs ?? -Infinity, zoom?.endMs ?? Infinity) })));
  const bucketWords = (s: number) => s >= 3600 ? (s / 3600).toFixed(s % 3600 ? 1 : 0) + ' h' : s >= 60 ? Math.round(s / 60) + ' min' : s + ' s';
</script>

<!-- Esc closes only this pop-up, wherever focus is: it is caught first here so the Blackbox drawer behind it and the app's own Esc stay put. -->
<svelte:window onkeydowncapture={(e) => { if (e.key === 'Escape' && drag) { e.preventDefault(); e.stopPropagation(); drag.end(); return; } const f = e.target as HTMLElement | null; if (f?.closest?.('[data-bbc-range-form]') || f instanceof HTMLSelectElement || (f instanceof HTMLInputElement && f.type === 'search' && f.value)) return; if (e.key === 'Escape' && dialog?.querySelector('[data-svc-layer]')) return; if (e.key === 'Escape' && !f?.closest?.('dialog.cov') && !causeDoor && !inline && dialog?.open && !tourIsOpen()) { e.preventDefault(); e.stopPropagation(); dialog.close(); } }} />
<dialog bind:this={dialog} class="bbc" class:inline aria-labelledby="bbc-title" onclose={onClose}>
  <header class="bbc-head">
    <div>
      <h2 id="bbc-title">{T.title(item.name)}</h2>
      <p class="bbc-note">{[facts?.firstSample && facts?.lastSample ? T.recordedSpan(shownTime(facts.firstSample, timeZone.zone), shownTime(facts.lastSample, timeZone.zone)) : '', T.timesIn(timeZone.named(facts?.lastSample)), T.sameAsPerfmon].filter(Boolean).join(' ')}</p>
      {#if chips.length}
        <ul class="bbc-chips" aria-label={T.chipsLabel}>
          {#each chips as c (c.id)}<li><span class="bbc-chip {c.id}" title={c.hint}>{c.text}<span class="bbc-sr">. {c.hint}</span></span></li>{/each}
        </ul>
      {/if}
    </div>
    <div class="bbc-head-actions">
      {#if win && view === 'happened' && !problem}<button type="button" class="secondary-button bbc-tutorial" data-tour="tutorial-happened" data-bbc-tour title={TT.startScreenHint} onclick={(e) => startTour(e.currentTarget)}>{TT.startScreen}</button>{/if}
      {#if !showIntro}<button type="button" class="quiet-button" data-bbc-help-show title={T.helpShowHint} onclick={() => setIntro(true)}>{T.helpShow}</button>{/if}
      {#if onCoverage || !inline}
        <span class="chd-acts">
          {#if onCoverage}<button type="button" class="secondary-button" data-act="open-coverage" title={COVERAGE_TEXT.openHint} onclick={onCoverage}>{COVERAGE_TEXT.open}</button>{/if}
          {#if !inline}<button type="button" class="bbc-close" data-bbc-close aria-label={T.close} title={T.close} onclick={() => dialog?.close()}>×</button>{/if}
        </span>
      {/if}
    </div>
  </header>

  {#if !win}
    <p class="bbc-body">{T.nothingRecorded}</p>
  {:else}
    {#if showIntro}
      <section class="bbc-intro" aria-labelledby="bbc-intro-title">
        <h3 id="bbc-intro-title">{T.introTitle}</h3>
        <ol><li>{T.intro1}</li><li>{T.intro2}</li><li>{T.intro3}</li></ol>
        <button type="button" class="secondary-button" data-bbc-intro-dismiss title={T.introDismissHint} onclick={() => setIntro(false)}>{T.introDismiss}</button>
      </section>
    {/if}
    <div class="bbc-bar">
      <div class="bbc-seg" role="group" aria-label={T.window}>
        {#each Object.keys(PRESET_LABELS) as p (p)}
          <button type="button" data-bbc-preset={p} class:on={preset === p} aria-pressed={preset === p} title={T.windowHint(PRESET_LABELS[p as WindowPreset])} onclick={() => pickPreset(p as WindowPreset)}>{PRESET_LABELS[p as WindowPreset]}</button>
        {/each}
        <button type="button" data-bbc-custom bind:this={customButton} class:on={preset === 'custom'} aria-pressed={preset === 'custom'} aria-expanded={formOpen} title={T.customHint} onclick={() => { formOpen = !formOpen; }}>{T.custom}</button>
      </div>
      <div class="bbc-seg bbc-views" role="group" aria-label={T.viewLabel}>
        <button type="button" data-bbc-view="charts" class:on={view === 'charts'} aria-pressed={view === 'charts'} title={T.viewChartsHint} onclick={() => { view = 'charts'; }}>{T.viewCharts}</button>
        <button type="button" data-bbc-view="happened" class:on={view === 'happened'} aria-pressed={view === 'happened'} title={T.viewHappenedHint} onclick={() => { view = 'happened'; }}>{T.viewHappened}</button>
        <button type="button" data-bbc-view="latest" class:on={view === 'latest'} aria-pressed={view === 'latest'} title={T.viewLatestHint} onclick={() => { view = 'latest'; }}>{T.viewLatest}</button>
        <button type="button" data-bbc-view="everything" class:on={view === 'everything'} aria-pressed={view === 'everything'} title={T.viewEverythingHint} onclick={() => { view = 'everything'; }}>{T.viewEverything}</button>
      </div>
      {#if view === 'charts'}
        <div class="bbc-labelled">
          <span class="bbc-seg-label" aria-hidden="true" title={T.scaleHint}>{T.scale}</span>
          <div class="bbc-seg" role="group" aria-label={T.scale}>
            <button type="button" data-bbc-scale="linear" class:on={!log} aria-pressed={!log} title={T.linearHelp} onclick={() => { log = false; }}>{T.linear}</button>
            <button type="button" data-bbc-scale="log" class:on={log} aria-pressed={log} title={T.logHelp} onclick={() => { log = true; }}>{T.log}</button>
          </div>
        </div>
        {#if answer && drawn.length}
          <div class="bbc-seg" role="group" aria-label={T.zoomGroup}>
            <button type="button" data-bbc-zoom="earlier" title={T.zoomEarlierHint} onclick={() => moveZoom('earlier')}>{T.zoomEarlier}</button>
            <button type="button" data-bbc-zoom="later" title={T.zoomLaterHint} onclick={() => moveZoom('later')}>{T.zoomLater}</button>
            <button type="button" data-bbc-zoom="in" title={T.zoomInHint} onclick={() => moveZoom('in')}>{T.zoomIn}</button>
            <button type="button" data-bbc-zoom="out" title={T.zoomOutHint} onclick={() => moveZoom('out')}>{T.zoomOut}</button>
          </div>
        {/if}
        {#if zoom}<button type="button" class="secondary-button" data-bbc-zoom-read title={T.zoomReadHint} onclick={readZoom}>{T.zoomRead}</button>{/if}
        {#if narrow}<button type="button" class="secondary-button" data-bbc-side-toggle aria-expanded={sideOpen && tab !== 'cause'} title={T.sideToggleHint} onclick={() => { if (tab === 'cause') tab = 'counters'; else sideOpen = !sideOpen; }}>{T.sideToggle(tab === 'processes' ? drawn.length : keys.length)}</button>{/if}
      {/if}
      {#if back.length && view === 'happened' && svcZoomWords}<span class="bbc-zoomed">{svcZoomWords}</span>{/if}
      {#if back.length}<button type="button" class="quiet-button" data-bbc-zoom-back title={T.zoomBackHint} onclick={goBack}>{T.zoomBack}</button>{/if}
      {#if view === 'happened' && svcKind === 'ok' && !svcNarrow}<button type="button" class="secondary-button" data-testid="bb-services-only" aria-pressed={svcOnly} onclick={() => { svcOnly = !svcOnly; }}>{SV_TEXT.onlyChanged}</button>{/if}
    </div>
    <!-- What the log scale means is written out while it is chosen, not only in a tooltip that keyboard and touch users never see (SWEEP-F2-S7). -->
    {#if view === 'charts' && log}<p class="bbc-note">{T.scaleHint}</p>{/if}

    {#if formOpen}
      <BlackboxRangeForm from={wallAt(win.startMs)} to={wallAt(win.endMs)} zone={timeZone.zone} zoneName={timeZone.named(win.endMs)} onShow={showRange} onClose={closeForm} />
    {/if}
    {#if shown}
      <BlackboxRangeNotice fromMs={shown.plan.fromMs} toMs={shown.plan.toMs} loadedFromMs={shown.answer.coveredFrom ? Date.parse(shown.answer.coveredFrom) : shown.plan.fromMs}
        oldestMs={shown.answer.oldestSaved ? Date.parse(shown.answer.oldestSaved) : null} keepDays={shown.answer.keepDays ?? null} status={shown.status} progress={shown.progress}
        gaps={shown.answer.gaps} stamp={atZone}
        onStartAtOldest={() => showRange(Date.parse(shown!.answer.oldestSaved!), shown!.plan.toMs)}
        onKeepDays={onKeepDays && win ? () => onKeepDays?.({ startMs: shown!.plan.fromMs, endMs: shown!.plan.toMs }) : null}
        onStop={stopLoad} onLoadRest={loadRest} />
    {/if}
    <div class="bbc-main" class:wide={view !== 'charts'} class:inv={causeOn}>
      {#if view === 'charts'}
      <aside class="bbc-side" class:folded={narrow && !sideOpen}>
        <div class="bbc-tabs" role="group" aria-label={T.sideLabel}>
          <button type="button" data-bbc-tab="counters" aria-pressed={tab === 'counters'} class:on={tab === 'counters'} title={T.tabCountersHint} onclick={() => { tab = 'counters'; }}>{T.tabCounters}</button>
          <button type="button" data-bbc-tab="processes" aria-pressed={tab === 'processes'} class:on={tab === 'processes'} title={T.tabProcessesHint} onclick={() => { tab = 'processes'; }}>{T.tabProcesses}</button>
          <button type="button" data-bbc-tab="cause" aria-pressed={tab === 'cause'} class:on={tab === 'cause'} title={CT.tabHint} onclick={() => { tab = 'cause'; }}>{CT.tab}</button>
        </div>
        {#if tab === 'counters'}
          {#if quick.length}
            <div class="bbc-quick">
              <strong>{T.quickTitle}</strong>
              {#each quick as x (x.q.id)}
                <button type="button" class="bbc-q" data-bbc-quick={x.q.id} title={x.q.hint} onclick={() => ask(x.q, x.keys)}>{x.q.label}</button>
              {/each}
            </div>
          {/if}
          {#if iis.sites.length}
            <div class="bbc-quick" role="group" aria-label={IT.group}>
              <button type="button" class="bbc-q" data-testid="bb-iislog-quick" aria-pressed={iisQuick} title={IT.quickHint} onclick={iisAskQuick}>{IT.quick}</button>
              {#if iisQuick}<span class="bbc-iis-chip">{IT.quickShowing(iis.sites[0].title.slice(0, 30))}</span>{/if}
            </div>
          {/if}
          <input class="bbc-search" type="search" placeholder={T.search} aria-label={T.search} title={T.searchHint} bind:value={search} />
          <div class="bbc-pick-actions">
            <button type="button" class="quiet-button" data-bbc-reset title={T.resetHint} onclick={() => { keys = answer ? defaultSelection(answer.lines) : []; }}>{T.reset}</button>
            <button type="button" class="quiet-button" data-bbc-clear title={T.clearHint} onclick={() => { keys = []; }}>{T.clear}</button>
          </div>
          <div class="bbc-list" role="group" aria-label={T.pickerTitle}>
            {#each shownGroups as g (g.group)}
              <details open={g.group === 'host' || !!search || g.lines.some((l) => keys.includes(l.key))}>
                <summary>{g.title} <span class="bbc-count">{g.lines.length}</span></summary>
                {#each g.lines as l (l.key)}
                  {@const c = colourOf.get(l.key)}
                  <label class="bbc-pick" title={siteLabel(l) ?? meaningOf(l.key, l.unit)}>
                    <input type="checkbox" checked={keys.includes(l.key)} onchange={() => toggle(l.key)} />
                    <span class="bbc-swatch {c?.dash ?? 'solid'}" style:--sw={c?.color ?? 'transparent'} aria-hidden="true"></span>
                    <span>{lineTitle(l)}</span>
                  </label>
                {/each}
              </details>
            {:else}
              {#if answer && !iisRows.length}<p class="bbc-note">{T.noMatch}</p>{/if}
            {/each}
            {#if iisRows.length}
              {@const total = iisRows.reduce((n, x) => n + x.rows.length, 0)}
              <details data-testid="bb-iislog-picker" open={iisGroupOpen || !!search} ontoggle={(e) => { if (!search) iisGroupOpen = (e.currentTarget as HTMLDetailsElement).open; }}>
                <summary>{IT.group} <span class="bbc-count">{total}</span></summary>
                {#each iisRows as x (x.s.id)}
                  <details class="bbc-iis-site" open={!!search || !!iisSiteOpen[x.s.id]} ontoggle={(e) => { const o = (e.currentTarget as HTMLDetailsElement).open; if (!search && o !== !!iisSiteOpen[x.s.id]) iisSiteOpen = { ...iisSiteOpen, [x.s.id]: o }; }}>
                    <summary><span title={siteFullLabel(x.s)}>{x.s.title.length > 26 ? x.s.title.slice(0, 26) + '...' : x.s.title}</span> <span class="bbc-count">{x.rows.length}</span></summary>
                    {#each x.rows as f (f.k)}
                      <label class="bbc-pick" title={f.mean}>
                        <input type="checkbox" data-testid="bb-iislog-pick" data-site={x.s.id} data-key={f.k} checked={(iisPicks[x.s.id] ?? []).includes(f.k)} onchange={() => iisToggle(x.s.id, f.k)} />
                        <span>{f.name}</span>
                      </label>
                    {/each}
                  </details>
                {/each}
              </details>
            {/if}
          </div>
          {#if iisShown && !iis.present && answer}
            <div class="bbc-notread" data-testid="bb-iislog-notread"><strong>{IT.notReadTitle}</strong><ul><li>{IT.notReadNone(answer.samples)}</li></ul></div>
          {/if}
          {#if notRead.length || sqlNoteText || answer?.targetStates?.length}
            <div class="bbc-notread">
              <strong>{T.notReadGroups}</strong>
              <ul>{#each notRead as x (x.c.group)}<li>{own(GROUP_TITLES, x.c.group) ?? x.c.group}: {x.note}</li>{/each}{#each answer?.targetStates ?? [] as t (t.kind + '/' + t.name + '/' + t.state)}<li>{targetNote(t, answer?.samples ?? 0)}</li>{/each}{#if sqlNoteText}<li>{own(GROUP_TITLES, 'sqlDmv')}: {sqlNoteText}</li>{/if}</ul>
            </div>
          {/if}
        {:else if tab === 'cause'}
          <BlackboxCause run={cause} {item} range={win} zoneName={timeZone.named(win.endMs)} markedId={causeMark?.id ?? ''} sourcePlain={(name) => causeSources.get(name) ?? ''} lastReadingMs={facts?.lastSample ? Date.parse(facts.lastSample) : null}
            firstReadingMs={Number.isFinite(firstReading) ? firstReading : null} chosenStartMs={causeChosenStart} dumps={answer?.dumps ?? []}
            {onOpenRecord} onStatus={inline ? null : onStatus ?? (() => dialog?.close())}
            onMark={markCause} onPrograms={() => { tab = 'processes'; sideOpen = true; }} onEvents={() => { view = 'happened'; void showNearbyEvents([]); }}
            onDoor={(_, kind, from) => { causeDoor = { filesOpen: kind === 'logs', from }; }} onLast24={causeLast24} onLastReading={causeLastReading} />
        {:else}
          <label class="bbc-field">{T.procMetric}
            <select bind:value={procMetric} title={T.procMetricHint}>
              <option value="cpu">{T.procCpu}</option>
              <option value="workingSet">{T.procWs}</option>
              <option value="privateBytes">{T.procPriv}</option>
            </select>
          </label>
          <p class="bbc-note">{T.procHelp}</p>
          {#if cause.win}<button type="button" class="secondary-button" data-bbc-cause-back onclick={() => { tab = 'cause'; }}>{CT.backToCause}</button>{/if}
        {/if}
      </aside>
      {/if}

      <section class="bbc-chart-area" aria-label={T.title(item.name)}>
        <div aria-live="polite">
          {#if busy || summaryNote}<p class="bbc-note" role="status" data-bbc-summary={summaryNote ? summaryLines?.stage : undefined}>{summaryNote || T.reading}</p>{/if}
          <!-- In What happened the Windows services card says the error, with the server's reason and its own Try again: one error, one button. -->
          {#if problem && view !== 'happened'}<div class="inline-error" role="alert">{problemText} <button type="button" class="secondary-button" data-bbc-retry title={T.retryHint} onclick={() => { attempt++; }}>{T.retry}</button></div>{/if}
        </div>

        {#if view === 'charts'}
          {#if answer && !problem}
            {#if answer.samples === 0 && !partial}<p class="bbc-note">{T.noSamples}</p>
            {:else if !drawn.length && answer.samples > 0}
              <div class="bbc-empty">
                <p class="bbc-empty-title">{tab === 'processes' ? T.procNone : T.pickSome}</p>
                {#if tab !== 'processes'}
                  <p class="bbc-empty-help">{T.pickSomeHelp}</p>
                  <button type="button" class="secondary-button" data-bbc-use-default onclick={() => { keys = answer ? defaultSelection(answer.lines) : []; }}>{T.useDefault}</button>
                {/if}
              </div>
            {/if}
          {/if}
          {#if causeMark && causeOn && markAt >= 0}
            <div class="bbc-onchart-at"><div class="bbc-onchart" data-bbc-onchart role="status" style:top={(stripTop(markAt, -1) - 24) + 'px'}><span>{causeMark.text}</span><button type="button" class="quiet-button" data-bbc-onchart-clear onclick={clearCauseMark}>{CT.clearMarks}</button></div></div>
          {/if}
          <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
          <div class="bbc-canvas-wrap" data-tour="charts" role="img" aria-label={T.chartLabel(item.name, drawn.slice(0, 6).map((d) => d.title).join(', '), Math.max(0, drawn.length - 6))} style:height={height + 'px'} class:empty={!drawn.length || (!!problem && !summaryView)}
            class:picking={causeOn} title={causeOn ? CT.dragHint : undefined} onpointerdowncapture={causeDragStart} onmousedowncapture={causeDragStart}>
            <div class="bbc-canvas" bind:this={node} bind:clientWidth={chartWidth}></div>
            {#if causeBand}<div class="bbc-band" aria-hidden="true" style:left={causeBand.left + 'px'} style:width={causeBand.width + 'px'} style:top={TOP + 'px'} style:bottom={BOTTOM + 'px'}></div>{/if}
            <div class="bbc-legends" aria-hidden="true">
              {#each legends as lg, i (lg.id)}
                <ul class="bbc-legend" style:top={(stripTop(i, markAt) - 24) + 'px'} style:left={LEFT + 'px'}>
                  {#each lg.shown as n (n.key)}<li><span class="bbc-swatch {n.c?.dash ?? 'solid'}" style:--sw={n.c?.color ?? 'transparent'}></span><span class="bbc-lgt" title={fullTitle(n.key, n.title)}>{n.title}</span></li>{/each}
                  {#if lg.more}<li class="bbc-legend-more">{T.legendMore(lg.more)}</li>{/if}
                </ul>
              {/each}
            </div>
          </div>
          {#if answer && !problem && drawn.length}
            <p class="bbc-note">
              {T.bucket(bucketWords(answer.bucketSeconds), bucketWords(answer.intervalSeconds || answer.bucketSeconds))}
              {#if answer.gaps.length}{T.gaps(answer.gaps.length)} {/if}
              {#if log && hidden}{T.logHidden(hidden)} {/if}
              {#if answer.read.dropped?.length || answer.read.missing?.length}{T.incomplete} {/if}
              {#if answer.truncated}{T.truncated} {/if}
              {#if tab === 'counters' && keys.length > MAX_LINES}{T.tooMany(MAX_LINES)} {/if}
              {T.zoomHelp}
            </p>
            <table class="bbc-figs">
              <caption class="bbc-cap">{T.meaningFocus}{partial ? T.loadedPartOnly : ''}</caption>
              <thead><tr><th scope="col"></th><th scope="col">{tab === 'processes' ? T.colProgram : T.colCounter}</th><th scope="col">{T.last}</th><th scope="col">{T.average}</th><th scope="col">{T.lowest}</th><th scope="col">{T.highest}</th><th scope="col" title={T.highestAtHint}>{T.highestAt}</th><th scope="col"></th></tr></thead>
              <tbody>
                {#each figures as { d, f } (d.key)}
                  {@const c = colourOf.get(d.key)}
                  <tr class:focus={focusKey === d.key}>
                    <td><span class="bbc-swatch {c?.dash ?? 'solid'}" style:--sw={c?.color ?? 'transparent'} aria-hidden="true"></span></td>
                    <th scope="row"><button type="button" class="bbc-rowbtn" data-bbc-row={d.key} aria-pressed={focusKey === d.key} title={T.rowHint(d.title)} onclick={() => pickFocus(d.key)}>{d.title}</button></th>
                    <td>{formatValue(d.unit, f.last)}</td><td>{formatValue(d.unit, f.avg)}</td><td>{formatValue(d.unit, f.min)}</td><td>{formatValue(d.unit, f.max)}</td>
                    <td class="bbc-when">{whenText(f.maxAt)}</td>
                    <td>{#if tab === 'counters'}<button type="button" class="bbc-x" data-bbc-remove={d.key} aria-label={T.remove(d.title)} title={T.remove(d.title)} onclick={() => toggle(d.key)}>×</button>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
            <section class="bbc-meaning" aria-labelledby="bbc-mean-title">
              <h3 id="bbc-mean-title">{T.meaningTitle}</h3>
              {#if focusLine}
                <p><strong>{focusLine.title}.</strong> {tab === 'processes' ? meaningOf(procMetric === 'cpu' ? 'cpuPct' : procMetric, '') : meaningOf(focusLine.key, lineByKey.get(focusLine.key)?.unit ?? '')}</p>
              {:else}<p class="bbc-note">{T.meaningEmpty}</p>{/if}
            </section>
          {/if}

          {#if answer && !problem && iisShown && iis.present}
            <IisLogCards id={item.id} {answer} host={item.facts?.host || item.name} zone={timeZone.zone} {log} bind:picks={iisPicks} {onOpenRecord} />
          {/if}
          {#if answer && !problem && (httpPools.present || httpPools.unreadable || httpNoIis(answer, httpPools))}
            <HttpPoolCards {answer} zone={timeZone.zone} {log} range={(preset === 'detail' || preset === 'custom' ? HTTP_RANGE_WORDS : PRESET_LABELS[preset].toLowerCase()) + (partial ? T.loadedPartOnly : '')} />
          {/if}
          {#if answer && !problem && answer.sql?.checks?.length}
            <SqlCheckCards {answer} zone={timeZone.zone} {onOpenRecord} />
          {/if}
          {#if answer && !problem && answer.sql?.topStatementsState && (answer.sql.topStatementsState !== 'not-recorded' || answer.sql.samples > 0)}
            <SqlTop {answer} zone={timeZone.zone} />
          {/if}
          {#if answer && !problem && win}
            <SlowRows item={item.id} {win} zone={timeZone.zone} onMark={(t) => { rowMarks = t; }} />
          {/if}

        {:else if view === 'happened'}
          {#if answer && !problem}
            {#if answer.samples === 0 && !partial}<p class="bbc-note">{T.noSamples}</p>{/if}
            {#if (verdict.ok && !partial) || verdict.problem}
              <p class="bbc-verdict">{verdict.ok ? T.verdictOk : verdict.problem}</p>
              <p class="bbc-note">{T.verdictScope}</p>
            {/if}
            {#if Number.isFinite(firstReading)}<p class="bbc-note">{T.rangeBefore(clock(firstReading), timeZone.named(firstReading))}</p>{/if}
            <section class="bbc-explain" aria-label={T.shows}>
              <p><strong>{T.shows}</strong> · {T.showsText}</p>
              {#if held.count}<p>{T.heldDefinition}</p>{/if}
            </section>

            <h3 class="bbc-h" data-tour="happened-notes">{T.happenedList}</h3>
            {#if held.count}
              <p class="bbc-held-count"><strong>{T.heldCount(held.count)}</strong></p>
              {#if held.split.length}
                <ul class="bbc-tags" aria-label={T.heldSplitLabel}>{#each held.split as x (x.chip)}<li><span class="bbc-tag">{T.heldSplit(x.chip, x.count)}</span></li>{/each}</ul>
              {/if}
            {/if}
            {#if happened.byDesign.parts.length}
              <div data-tour="normal-gaps"><details class="bbc-quiet" bind:open={byDesignOpen}>
                <summary title={T.byDesignHint}>
                  <span class="bbc-quiet-head"><span>{T.byDesignTitle}</span><span class="bbc-tag">{T.byDesignChip}</span><span class="bbc-show">{byDesignOpen ? T.byDesignHide : T.byDesignShow}</span></span>
                  <span class="bbc-quiet-sub">{T.byDesignSub}</span>
                </summary>
                <ul>{#each happened.byDesign.parts as p (p.group)}<li><strong>{p.part}</strong> <span>{p.every}</span></li>{/each}</ul>
              </details></div>
            {/if}
            {#if happened.byDesign.ignored}<p class="bbc-note">{T.byDesignIgnored(happened.byDesign.ignored)}</p>{/if}
            {#if !happened.items.length}{#if !partial}<p class="bbc-note">{T.happenedEmpty}</p>{/if}
            {:else}
              <table class="bbc-list-table bbc-stack">
                <thead><tr><th scope="col">{T.colWhen}</th><th scope="col">{T.colWhat}</th></tr></thead>
                <tbody>
                  {#each happened.items as it (it.id)}
                    {@const near = nearbyEventTimes(it, evDots.dots, slackMs)}
                    <tr data-tour={it.kind === 'held' && it.id === firstHeldId ? 'held-example' : undefined}><td class="bbc-when">{whenText(it.t)}</td><td>
                      <div class="bbc-what">
                        <span class="bbc-dot {it.tone}" aria-hidden="true"></span>
                        <div class="bbc-what-main">
                          <div class="bbc-what-top">
                            <strong>{it.title}</strong>
                            {#if it.kind === 'held'}
                              {#if it.chip}<span class="bbc-tag">{it.chip}</span>{/if}
                              <button type="button" class="bbc-qmark" data-bbc-held-help aria-label={T.helpOpen} title={T.helpOpenHint} aria-expanded={helpOpen === it.id} aria-controls={helpId(it.id)} onclick={() => toggleHelp(it.id)}>?</button>
                            {/if}
                          </div>
                          {#if it.kind === 'held'}
                            <div class="bbc-help" id={helpId(it.id)} hidden={helpOpen !== it.id} tabindex="-1">{it.detail || T.heldUnknownHelp}</div>
                          {:else if (it.kind === 'restart' || it.kind === 'crash') && it.end}
                            <div class="bbc-sub">{T.gapVerdict(clock(it.t), clock(it.end), lengthWords((it.end - it.t) / 1000))}{#if it.clean} {T.gapClean}{/if}</div>
                            {#if near.length}
                              <button type="button" class="secondary-button bbc-gap-action" data-bbc-show-near title={T.showNearHint} onclick={() => showNearbyEvents(near)}>{T.showNear(andList(near.map(clock)))}</button>
                            {/if}
                          {:else if it.detail}<div class="bbc-sub">{it.detail}</div>{/if}
                        </div>
                      </div>
                    </td></tr>
                  {/each}
                </tbody>
              </table>
              {#if happened.more}<p class="bbc-note">{T.happenedMore(happened.more)}</p>{/if}
              <p class="bbc-note">{T.untrustedHint}</p>
            {/if}

            <h3 class="bbc-h">{T.happenedTimeline}</h3>
            <p class="bbc-note">{T.happenedTimelineHint}</p>
            {@const w0 = Math.min(win.startMs, Date.parse(answer.start) || win.startMs)}
            {@const w1 = Math.max(win.endMs, Date.parse(answer.end) || win.endMs)}
            {@const pos = (t: number) => Math.max(0, Math.min(100, ((t - w0) / (w1 - w0)) * 100))}
            <div class="bbc-tl" role="group" aria-label={T.happenedTimeline}>
              <details class="bbc-lanes" open={lanesUsed}>
                <summary>{lanesUsed ? T.lanesUsed : T.lanesEmpty}</summary>
                <div class="bbc-tl">
                  <div class="bbc-lane"><span class="bbc-lane-name">{T.laneGaps}</span><div class="bbc-lane-track">
                    {#each happened.drawn.gaps.filter((x) => x.end && x.end > x.t) as it (it.id)}
                      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                      <span tabindex="0" class="bbc-gapblock {it.tone}" style:left={pos(it.t) + '%'} style:width={Math.max(0.4, pos(it.end ?? it.t) - pos(it.t)) + '%'} title={whenText(it.t) + ': ' + it.title + '. ' + it.detail} role="img" aria-label={it.title}></span>
                    {/each}
                  </div></div>
                  <div class="bbc-lane"><span class="bbc-lane-name">{T.laneDumps}</span><div class="bbc-lane-track">
                    {#each happened.drawn.dumps as it (it.id)}
                      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                      <span class="bbc-mark dump" style:left={pos(it.t) + '%'} title={whenText(it.t) + ': ' + it.title + ' ' + it.detail} tabindex="0" role="img" aria-label={whenText(it.t) + ': ' + it.title + ' ' + it.detail}></span>
                    {/each}
                  </div></div>
                  <div class="bbc-lane"><span class="bbc-lane-name">{SQL_TOP_TEXT.lane}</span><div class="bbc-lane-track">
                    {#each happened.drawn.deadlocks as it (it.id)}
                      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                      <span class="bbc-mark deadlock" class:approx={it.approx} style:left={pos(it.t) + '%'} title={whenText(it.t) + ': ' + it.detail} tabindex="0" role="img" aria-label={whenText(it.t) + ': ' + it.detail}></span>
                    {/each}
                  </div></div>
                  <div class="bbc-lane"><span class="bbc-lane-name">{T.laneRestarts}</span><div class="bbc-lane-track">
                    {#each happened.drawn.restarts as it (it.id)}
                      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                      <span class="bbc-mark restart" style:left={pos(it.t) + '%'} title={T.restartMark(whenText(it.t), it.title, it.detail)} tabindex="0" role="img" aria-label={T.restartMark(whenText(it.t), it.title, it.detail)}></span>
                    {/each}
                  </div></div>
                </div>
              </details>
              <div class="bbc-lane"><span class="bbc-lane-name">{T.laneEvents}</span><div class="bbc-lane-track">
                {#each evDots.dots as e (e.t + ':' + e.level)}
                  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
                  <span class="bbc-mark ev l{e.level}" style:left={pos(e.t) + '%'} title={whenText(e.t) + ': ' + levelWord(e.level) + ' events from Windows'} tabindex="0" role="img" aria-label={whenText(e.t) + ': ' + levelWord(e.level) + ' events from Windows'}></span>
                {/each}
              </div></div>
              <div class="bbc-axis"><span>{whenText(w0)}</span><span>{whenText(w1)}</span></div>
            </div>
            {#if evDots.more}<p class="bbc-note">{T.drawnMore(evDots.more)}</p>{/if}

            <ServiceStateLane {answer} zone={timeZone.zone} zoneName={timeZone.named(win?.endMs)} range={svcRange} onlyChanged={svcOnly} onToggleOnly={() => { svcOnly = !svcOnly; }} onShowAll={() => { svcOnly = false; void tick().then(() => dialog?.querySelector<HTMLElement>('[data-testid="bb-services-only"]')?.focus()); }}
              onRetry={() => { svcTries++; attempt++; }} onZoom={svcZoom} onEvents={svcEvents} {onStatus} />

            <details class="bbc-extra" bind:open={eventsOpen}>
              <summary id="bbc-win-title" class="bbc-win-title"><h3 class="bbc-h bbc-h-in">{T.happenedEvents}</h3></summary>
              <p class="bbc-note">{T.happenedEventsHint}</p>
              {#if !evRows.rows.length}<p class="bbc-note">{T.happenedEmpty}</p>
              {:else}
                {#if evRows.noSource}<p class="bbc-ev-note">{T.eventsNoSource}</p>{/if}
                <table class="bbc-list-table bbc-stack bbc-events">
                  <thead><tr><th scope="col">{T.colLevel}</th><th scope="col">{T.colSource}</th><th scope="col" class="num">{T.colId}</th><th scope="col" class="num">{T.colEventCount}</th><th scope="col">{T.colWhen}</th><th scope="col">{T.colMeaningShort}</th></tr></thead>
                  <tbody>
                    {#each evShown as r (r.id)}
                      {@const short = r.sourceName.replace(/^Microsoft-Windows-/, '')}
                      <tr>
                        <td data-label={T.colLevel}><span><span class="bbc-ev-sign l{r.levelNum}" aria-hidden="true">{evSign(r.levelNum)}</span> {r.level}</span></td>
                        <td data-label={T.colSource}>
                          {#if r.source === 'named'}<span title={T.sourceTitle(r.sourceName, r.log)}>{#if r.sourcePlain && r.sourcePlain.toLowerCase() !== short.toLowerCase()}{r.sourcePlain} <span class="bbc-ev-muted">({short})</span>{:else}{r.sourcePlain || short}{/if}</span>
                          {:else}<span class="bbc-ev-muted" title={T.logTitle(r.log)}>{r.source === 'unread' ? T.sourceUnread : r.source === 'unlisted' ? T.sourceUnlisted : T.sourceNotRecorded}</span>{/if}
                        </td>
                        <td data-label={T.colId} class="num">{r.eventId}</td>
                        <td data-label={T.colEventCount} class="num">{r.count}</td>
                        <td data-label={T.colWhen}>{#if r.firstAt !== undefined}<time datetime={new Date(r.firstAt).toISOString()}>{evWhen(r)}</time>{:else}<span class="bbc-ev-muted">{T.sourceNotRecorded}</span>{/if}</td>
                        <td data-label={T.colMeaningShort}><span title={r.meaningFull || undefined}>{r.meaning || T.eventNoMeaning(r.eventId)}</span></td>
                      </tr>
                    {/each}
                  </tbody>
                </table>
                {#if evRows.rows.length > EV_FIRST}<div><button type="button" class="secondary-button" data-testid="bb-events-more" aria-expanded={evAll} onclick={() => (evAll = !evAll)}>{evAll ? T.eventsShowFewer : T.eventsShowMore(evRows.rows.length - EV_FIRST)}</button></div>{/if}
                {#if evRows.more}<p class="bbc-note">{T.happenedMore(evRows.more)}</p>{/if}
              {/if}
              {#if evDots.dots.length}
                <p class="bbc-note"><strong>{T.windowsEventsTimes}</strong>{#if markedTimes.length} · {T.windowsEventsTimesHint}{/if}</p>
                <ul class="bbc-evtimes">{#each evDots.dots as e (e.t + ':' + e.level)}<li class:bbc-nearby-time={markedTimes.includes(e.t)}>{whenText(e.t)} · {T.eventTimeRow(levelWord(e.level), e.count)}</li>{/each}</ul>
              {/if}
            </details>

            <h3 class="bbc-h">{T.happenedHealth}</h3>
            <table class="bbc-list-table bbc-stack">
              <tbody>{#each health as h (h.label)}<tr><th scope="row">{h.label}</th><td><span class="bbc-dot {h.tone}" aria-hidden="true"></span>{h.value}</td></tr>{/each}</tbody>
            </table>
          {/if}

          {#if !answer || problem}
            <ServiceStateLane answer={null} zone={timeZone.zone} zoneName={timeZone.named(win?.endMs)} range={svcRange} loading={busy && !problem} error={problem} reason={svcReason} tries={svcTries}
              onShowAll={() => { svcOnly = false; }} onRetry={() => { svcTries++; attempt++; }} onZoom={svcZoom} onEvents={svcEvents} {onStatus} />
          {/if}

        {:else if view === 'latest'}
          {#if answer && !problem}
            <p class="bbc-note">{T.latestHelp} {#if zoom}{T.latestZoomed}{/if}</p>
            {#if !compared.length}<p class="bbc-note">{T.latestEmpty}</p>
            {:else}
              <ul class="bbc-cmp">
                {#each compared as { d, c } (d.key)}
                  <li>
                    <div class="bbc-cmp-name">{d.title}</div>
                    {#if c}
                      <div class="bbc-bar-track" role="img" aria-label={d.title + ': ' + POSITION_WORDS[c.position] + '. ' + formatValue(d.unit, c.last) + ' now. Lowest ' + formatValue(d.unit, c.min) + ', highest ' + formatValue(d.unit, c.max) + '.'}>
                        <span class="bbc-bar-mark" style:left={(c.at * 100) + '%'}></span>
                      </div>
                      <div class="bbc-cmp-nums"><span>{formatValue(d.unit, c.min)}</span><strong>{formatValue(d.unit, c.last)} · {POSITION_WORDS[c.position]}</strong><span>{formatValue(d.unit, c.max)}</span></div>
                    {:else}<p class="bbc-note">{T.notRead}</p>{/if}
                  </li>
                {/each}
              </ul>
            {/if}
          {/if}

        {:else}
          {#if answer && !problem}
            <p class="bbc-note">{T.everythingHelp}</p>
            <input class="bbc-search" type="search" placeholder={T.search} aria-label={T.search} title={T.searchHint} bind:value={everySearch} />
            {#each allGroups as g (g.group)}
              <details class="bbc-eg" open={openGroups.includes(g.group) || !!everySearch} ontoggle={(e) => { const o = (e.currentTarget as HTMLDetailsElement).open; if (!everySearch && o !== openGroups.includes(g.group)) toggleGroup(g.group); }}>
                <summary>{g.title} <span class="bbc-count">{g.lines.length}</span></summary>
                {#if openGroups.includes(g.group) || everySearch}
                  <table class="bbc-list-table bbc-every">
                    <thead><tr><th scope="col">{T.colCounter}</th><th scope="col" class="num">{T.last}</th><th scope="col" class="num">{T.average}</th><th scope="col" class="num">{T.highest}</th><th scope="col">{T.colShape}</th><th scope="col">{T.colMeaning}</th></tr></thead>
                    <tbody>
                      {#each g.lines as l (l.key)}
                        {@const u = seriesUnit(l.key, l.unit)}
                        {@const f = lineFigures(l.points)}
                        <tr>
                          <th scope="row" title={siteLabel(l) ?? undefined}>{lineTitle(l)}</th>
                          <td class="num" data-label={T.last}>{formatValue(u, f.last)}</td><td class="num" data-label={T.average}>{formatValue(u, f.avg)}</td><td class="num" data-label={T.highest}>{formatValue(u, f.max)}</td>
                          <td><svg class="bbc-spark" viewBox="0 0 80 18" aria-hidden="true"><path d={shapePath(l.points)} /></svg></td>
                          <td class="bbc-mean">{meaningOf(l.key, l.unit)}</td>
                        </tr>
                      {/each}
                    </tbody>
                  </table>
                {/if}
              </details>
            {:else}
              <p class="bbc-note">{answer.lines.length ? T.noMatch : T.everythingNone}</p>
            {/each}
          {/if}
        {/if}
      </section>
    </div>
  {/if}
  {#if causeDoor}<ServerDetails {item} filesOpen={causeDoor.filesOpen} backLabel={CT.backToCharts} onClose={closeCauseDoor} />{/if}
  {#if tourSteps}<Tour steps={tourSteps} launcher={tourLauncher} prepare={tourPrepare} fallbackFocus={tourFocus} onDone={() => endTour(true)} onSkip={() => endTour(true)} onLater={() => endTour(false)} />{/if}
</dialog>

<style>
  .bbc { width: min(1840px, calc(100vw - 32px)); max-width: none; height: calc(100vh - 32px); max-height: none; padding: 0; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-md, 8px); display: flex; flex-direction: column; overflow: hidden; }
  .bbc:not([open]) { display: none; }
  /* In the Lite page the charts sit in the flow of the page, not over it. */
  .bbc.inline { position: static; inset: auto; margin: 0; width: 100%; height: max(640px, calc(100vh - 150px)); }
  .bbc::backdrop { background: var(--scrim); }
  .bbc-head { display: flex; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-4); border-bottom: 1px solid var(--line); }
  .bbc-head h2 { margin: 0; font-size: var(--fs-6); font-weight: 600; }
  .bbc-close { width: 32px; height: 32px; flex: 0 0 auto; padding: 0; color: var(--text-2); background: transparent; border: 1px solid transparent; border-radius: var(--radius-sm); font-size: 20px; }
  .bbc-close:hover { border-color: var(--line); }
  .bbc-body { padding: var(--space-4); }
  .bbc-note { margin: 4px 0 0; color: var(--text-2); font-size: 12px; line-height: 1.5; }
  .bbc-bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-2) var(--space-4); border-bottom: 1px solid var(--line); }
  .bbc-seg { display: inline-flex; border: 1px solid var(--line); border-radius: var(--radius-sm); overflow: hidden; }
  .bbc-seg button, .bbc-tabs button { padding: 5px 10px; font: inherit; font-size: 13px; color: var(--text-2); background: transparent; border: 0; border-right: 1px solid var(--line); cursor: pointer; }
  .bbc-seg button:last-child { border-right: 0; }
  .bbc-seg button.on, .bbc-tabs button.on { color: var(--text); background: var(--surface-2); font-weight: 600; }
  .bbc-main { flex: 1; min-height: 0; display: grid; grid-template-columns: 300px minmax(0, 1fr); }
  .bbc-side { display: flex; flex-direction: column; gap: var(--space-2); min-height: 0; padding: var(--space-3); border-right: 1px solid var(--line); overflow: auto; }
  /* The side column is a scrolling flex column and this strip has overflow: hidden (so it has no minimum height): without flex-shrink 0 a long list squeezed it to 12px (BL-496). */
  .bbc-tabs { display: flex; flex-shrink: 0; border: 1px solid var(--line); border-radius: var(--radius-sm); overflow: hidden; }
  .bbc-tabs button { flex: 1; }
  .bbc-tabs button:last-child { border-right: 0; }
  .bbc-search, .bbc-field select { width: 100%; box-sizing: border-box; padding: 6px 8px; font: inherit; font-size: 13px; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .bbc-field { display: grid; gap: 4px; font-size: 13px; font-weight: 500; }
  .bbc-pick-actions { display: flex; gap: var(--space-2); }
  .bbc-list details { border-top: 1px solid var(--line-soft, var(--line)); padding: 4px 0; }
  .bbc-list summary { cursor: pointer; font-size: 13px; font-weight: 600; padding: 4px 0; }
  .bbc-count { color: var(--text-2); font-weight: 400; font-size: 12px; }
  .bbc-pick { display: flex; align-items: center; gap: 6px; padding: 3px 0 3px 4px; font-size: 12.5px; line-height: 1.3; cursor: pointer; }
  /* A checkbox never shrinks beside a long name, so the names of all rows start at the same place. */
  .bbc-pick input { flex: 0 0 auto; }
  /* A swatch is the line itself: a solid bar, or a dashed or dotted one for a colour that a crowded chart has to use again. */
  .bbc-swatch { --sw: currentColor; display: inline-block; flex: 0 0 auto; width: 16px; height: 0; border-top: 3px solid var(--sw); vertical-align: middle; }
  .bbc-swatch.dashed { border-top-style: dashed; }
  .bbc-swatch.dotted { border-top-style: dotted; }
  .bbc-labelled { display: inline-flex; align-items: center; gap: var(--space-2); }
  .bbc-seg-label { color: var(--text-2); font-size: 12px; font-weight: 500; }
  .bbc-side.folded { display: none; }
  .bbc-canvas-wrap { position: relative; width: 100%; }
  .bbc-canvas-wrap .bbc-canvas { position: absolute; inset: 0; }
  .bbc-canvas-wrap.empty { visibility: hidden; height: 0 !important; }
  .bbc-legends { position: absolute; inset: 0; pointer-events: none; }
  .bbc-legend { position: absolute; display: flex; flex-wrap: nowrap; gap: var(--space-4); margin: 0; padding: 0; list-style: none; max-width: calc(100% - 100px); overflow: hidden; color: var(--text-2); font-size: 12px; white-space: nowrap; }
  .bbc-legend li { display: inline-flex; align-items: center; gap: 6px; min-width: 0; flex: 0 1 auto; }
  .bbc-lgt { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .bbc-legend-more { color: var(--text-2); }
  .bbc-empty { display: grid; justify-items: center; gap: var(--space-2); padding: var(--space-8, 48px) var(--space-4); text-align: center; }
  .bbc-empty-title { margin: 0; font-size: 14px; font-weight: 600; }
  .bbc-empty-help { margin: 0 0 var(--space-2); color: var(--text-2); font-size: 13px; }
  .bbc-notread { font-size: 12px; color: var(--text-2); border-left: 3px solid var(--warn); padding-left: var(--space-2); }
  .bbc-notread ul { margin: 4px 0 0; padding-left: 16px; }
  .bbc-chart-area { min-width: 0; min-height: 0; overflow: auto; padding: var(--space-3) var(--space-4); }
  .bbc-chart-area .bbc-note { max-width: 110ch; }
  .bbc-figs { font-family: inherit; background: transparent; width: 100%; margin-top: var(--space-3); border-collapse: collapse; font-size: 12.5px; font-variant-numeric: tabular-nums; }
  .bbc-figs th, .bbc-figs td { font-family: inherit; background: transparent; letter-spacing: normal; text-transform: none; padding: 4px 8px; text-align: right; border-top: 1px solid var(--line); white-space: nowrap; }
  .bbc-figs th[scope="row"], .bbc-figs thead th:nth-child(2) { text-align: left; white-space: normal; font-weight: 500; }
  .bbc-figs thead th { color: var(--text-2); font-weight: 500; border-top: 0; }
  .bbc-x { box-sizing: border-box; min-width: 24px; min-height: 24px; padding: 0.45px 7.5px; margin: -0.45px -1.5px; color: var(--text-2); background: transparent; border: 0; font-size: 16px; cursor: pointer; }
  .chd-acts { display: flex; align-items: center; gap: var(--space-3); }
  .bbc-head-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: flex-start; gap: var(--space-2); }
  .bbc-tutorial { white-space: nowrap; }
  .bbc-chips { display: flex; flex-wrap: wrap; gap: var(--space-2); list-style: none; margin: 6px 0 0; padding: 0; }
  .bbc-chip { display: inline-block; padding: 2px 10px; font-size: 12px; font-weight: 600; color: var(--text); background: var(--surface-2); border: 1px solid var(--line); border-radius: 999px; cursor: help; }
  .bbc-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .bbc-chip.saved { border-color: var(--control-line); }
  .bbc-chip.late, .bbc-chip.partly { border-color: var(--warn); }
  .bbc-chip:focus-visible, .bbc-mark:focus-visible, .bbc-rowbtn:focus-visible, .bbc-seg button:focus-visible, .bbc-tabs button:focus-visible, .bbc-q:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .bbc-intro { margin: 0; padding: var(--space-2) var(--space-4); background: var(--surface-2); border-bottom: 1px solid var(--line); display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: var(--space-3); }
  .bbc-intro h3 { margin: 0; font-size: var(--fs-5, 15px); }
  .bbc-intro ol { margin: 0; padding-left: 18px; font-size: 12.5px; line-height: 1.45; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-4); }
  .bbc-quick { display: grid; gap: 4px; }
  .bbc-quick strong { font-size: 12px; color: var(--text-2); font-weight: 600; }
  .bbc-q { text-align: left; padding: 5px 8px; font: inherit; font-size: 12.5px; color: var(--text); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius-sm); cursor: pointer; }
  .bbc-q:hover { border-color: var(--control-line); }
  .bbc-q[aria-pressed='true'] { border-color: var(--accent); background: var(--surface-2); }
  .bbc-iis-chip { align-self: flex-start; font-size: 11.5px; color: var(--text-2); background: var(--surface-2); border: 1px solid var(--line); border-radius: 999px; padding: 1px 8px; }
  .bbc-iis-site { margin-left: var(--space-2); }
  .bbc-iis-site > summary { font-size: 12.5px; }
  .bbc-verdict { margin: var(--space-2) 0 0; font-size: 14px; font-weight: 600; color: var(--text); }
  .bbc-explain { display: grid; gap: 4px; margin-top: var(--space-2); padding: var(--space-2) var(--space-3); font-size: 13px; background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius-sm); }
  .bbc-explain p { margin: 0; max-width: 66ch; }
  .bbc-tag { display: inline-block; padding: 1px 8px; font-size: 12px; font-weight: 600; color: var(--text); background: var(--surface-2); border: 1px solid var(--line); border-radius: 999px; }
  .bbc-tags { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 4px 0 0; padding: 0; list-style: none; }
  .bbc-held-count { margin: 4px 0 0; font-size: 13px; }
  .bbc-quiet { margin-top: var(--space-2); padding: var(--space-2) var(--space-3); border: 1px dashed var(--control-line); border-radius: var(--radius-sm); color: var(--text-2); }
  .bbc-quiet summary { display: grid; gap: 2px; cursor: pointer; min-height: 24px; font-size: 13px; color: var(--text); }
  .bbc-quiet-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
  .bbc-show { margin-left: auto; color: var(--text-2); }
  .bbc-quiet-sub { font-size: 12px; color: var(--text-2); }
  .bbc-quiet ul { display: grid; gap: 4px; margin: var(--space-2) 0 0; padding: 0; list-style: none; }
  .bbc-quiet li { display: flex; flex-wrap: wrap; gap: 4px var(--space-3); font-size: 13px; color: var(--text); }
  .bbc-quiet li span { color: var(--text-2); }
  .bbc-what-main { flex: 1 1 auto; min-width: 0; }
  .bbc-what-top { display: flex; flex-wrap: wrap; align-items: center; gap: 4px var(--space-2); }
  .bbc-qmark { display: inline-grid; place-items: center; flex: none; margin-left: auto; width: 24px; height: 24px; padding: 0; font-size: 12px; color: var(--text-2); background: transparent; border: 1px solid var(--control-line); border-radius: 50%; cursor: pointer; }
  .bbc-qmark[aria-expanded='true'] { color: var(--text); background: var(--surface-2); }
  .bbc-qmark:focus-visible, .bbc-gap-action:focus-visible, .bbc-quiet summary:focus-visible, .bbc-lanes summary:focus-visible, .bbc-extra > summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .bbc-help { margin-top: 4px; padding: 8px 12px; font-size: 13px; background: var(--surface-2); border-radius: var(--radius-sm); }
  .bbc-help[hidden] { display: none; }
  .bbc-gap-action { margin-top: var(--space-1, 4px); }
  .bbc-lanes > summary { width: fit-content; cursor: pointer; font-size: 13px; }
  .bbc-lanes .bbc-tl { margin-top: 6px; }
  .bbc-extra { margin-top: var(--space-3); }
  .bbc-extra > summary { cursor: pointer; }
  .bbc-h-in { display: inline; margin: 0; }
  /* A focused heading (after "Show Windows events near ...") always gets a visible ring, also when focus is set by a click. */
  .bbc-win-title:focus { outline: 2px solid var(--focus); outline-offset: 2px; }
  .bbc-evtimes { margin: 4px 0 0; padding-left: 18px; font-size: 12.5px; }
  .bbc-nearby-time { font-weight: 700; text-decoration: underline; }
  .bbc-main.wide { grid-template-columns: minmax(0, 1fr); }
  /* Find the cause needs room for a finding's sentence beside the charts. */
  .bbc-main.inv { grid-template-columns: 380px minmax(0, 1fr); }
  .bbc-main.inv .bbc-tabs button { padding: 5px 6px; white-space: nowrap; }
  .bbc-main.inv .bbc-side { gap: var(--space-3); font-size: 14px; line-height: 1.45; }
  .bbc-main.inv .bbc-tabs { border-radius: 4px; }
  .bbc-onchart-at { position: relative; z-index: 1; height: 0; }
  .bbc-onchart { position: absolute; left: 0; right: 0; display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: center; padding: 6px 10px; background: var(--surface-2); border-left: 4px solid var(--accent); font-size: 13px; scroll-margin-top: 8px; }
  /* "Clear marks" is beside the marks only where the finding is out of sight: on a narrow screen. */
  [data-bbc-onchart-clear] { display: none; }
  .bbc-canvas-wrap.picking { cursor: crosshair; }
  .bbc-band { position: absolute; background: var(--accent); opacity: 0.18; pointer-events: none; }
  .bbc-h { margin: var(--space-4) 0 0; font-size: var(--fs-5, 15px); font-weight: 600; }
  .bbc-cap { caption-side: top; text-align: left; padding: 0 8px 4px; color: var(--text-2); font-size: 12px; }
  .bbc-rowbtn { box-sizing: border-box; min-height: 24px; padding: 3.5px 0; margin-block: -3.5px; font: inherit; color: inherit; text-align: left; background: transparent; border: 0; cursor: pointer; text-decoration: underline dotted; text-underline-offset: 3px; }
  .bbc-zoomed { display: inline-flex; align-items: center; font-size: 13px; color: var(--text); }
  .bbc-rowbtn[aria-pressed='true'] { font-weight: 700; text-decoration: underline; }
  tr.focus { background: var(--surface-2); }
  .bbc-when { color: var(--text-2); }
  .bbc-meaning { margin-top: var(--space-3); padding: var(--space-3); background: var(--surface-2); border-radius: var(--radius-sm); }
  .bbc-meaning h3 { margin: 0 0 4px; font-size: 13px; }
  .bbc-meaning p { margin: 0; font-size: 13px; line-height: 1.5; }
  .bbc-tl { display: grid; gap: 6px; margin-top: var(--space-2); }
  .bbc-lane { display: grid; grid-template-columns: 120px minmax(0, 1fr); align-items: center; gap: var(--space-2); font-size: 12px; }
  .bbc-lane-name { color: var(--text-2); }
  .bbc-lane-track { position: relative; height: 22px; background: var(--surface-2); border: 1px solid var(--line); border-radius: 3px; }
  .bbc-gapblock { position: absolute; top: 0; bottom: 0; background: repeating-linear-gradient(45deg, var(--pending) 0 3px, transparent 3px 6px); opacity: 0.8; }
  .bbc-gapblock.bad { background: repeating-linear-gradient(45deg, var(--bad) 0 3px, transparent 3px 6px); }
  .bbc-gapblock.warn { background: repeating-linear-gradient(45deg, var(--warn) 0 3px, transparent 3px 6px); }
  .bbc-mark { position: absolute; top: 50%; width: 10px; height: 10px; margin: -5px 0 0 -5px; }
  .bbc-mark.dump { background: var(--bad); transform: rotate(45deg); }
  .bbc-mark.restart { width: 4px; height: 16px; margin: -8px 0 0 -2px; background: var(--accent); border-radius: 1px; }
  .bbc-mark.deadlock { width: 3px; height: 16px; margin: -8px 0 0 -1px; background: var(--bad); }
  .bbc-mark.deadlock.approx { opacity: 0.45; }
  .bbc-mark.ev { border-radius: 50%; background: var(--warn); }
  .bbc-mark.ev.l1, .bbc-mark.ev.l2 { background: var(--bad); }
  .bbc-mark.ev.l4 { background: var(--pending); }
  .bbc-axis { display: flex; justify-content: space-between; margin-left: 128px; font-size: 11px; color: var(--text-2); }
  .bbc-list-table { width: 100%; margin-top: var(--space-2); border-collapse: collapse; font-size: 12.5px; background: transparent; font-family: inherit; }
  .bbc-list-table th, .bbc-list-table td { padding: 4px 8px; text-align: left; vertical-align: top; border-top: 1px solid var(--line); background: transparent; font-family: inherit; letter-spacing: normal; text-transform: none; overflow-wrap: anywhere; }
  .bbc-list-table thead th { color: var(--text-2); font-weight: 500; border-top: 0; }
  .bbc-list-table th, .bbc-list-table td { border-bottom: 0; }
  /* The Windows events table (BL-1141): a sign and a word for the level, a quiet second word, and a note for an older recording. */
  .bbc-ev-sign.l1, .bbc-ev-sign.l2 { color: var(--bad); }
  .bbc-ev-sign.l3 { color: var(--warn); }
  .bbc-ev-sign.l4 { color: var(--text-2); }
  .bbc-ev-muted { color: var(--text-2); }
  .bbc-ev-note { margin-top: var(--space-2); padding: var(--space-2) var(--space-3); background: var(--surface-2); border-left: 4px solid var(--warn); font-size: 13px; }
  .bbc-list-table .num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
  /* The events table has the row height and the heading size its prototype draws (docs/prototypes/blackbox-investigate). */
  .bbc-list-table.bbc-events th, .bbc-list-table.bbc-events td { padding: 5px 8px; font-variant-numeric: normal; }
  .bbc-list-table.bbc-events thead th { font-size: 12.5px; box-shadow: none; }
  .bbc-list-table th[scope='row'] { font-weight: 500; }
  .bbc-what { display: flex; align-items: flex-start; gap: 6px; }
  .bbc-what .bbc-dot { margin: 5px 0 0; flex: 0 0 auto; }
  .bbc-sub { color: var(--text-2); }
  .bbc-dot { display: inline-block; width: 8px; height: 8px; margin-right: 6px; border-radius: 50%; background: var(--pending); }
  .bbc-dot.bad { background: var(--bad); }
  .bbc-dot.warn { background: var(--warn); }
  .bbc-cmp { list-style: none; margin: var(--space-2) 0 0; padding: 0; display: grid; gap: var(--space-3); }
  .bbc-cmp-name { font-size: 13px; font-weight: 600; }
  .bbc-bar-track { position: relative; height: 10px; margin: 6px 0 2px; background: var(--surface-2); border: 1px solid var(--control-line); border-radius: 5px; }
  .bbc-bar-mark { position: absolute; top: -5px; width: 6px; height: 18px; margin-left: -3px; background: var(--accent); border: 1px solid var(--surface); border-radius: 2px; }
  .bbc-cmp-nums { display: flex; justify-content: space-between; gap: var(--space-2); font-size: 12px; color: var(--text-2); font-variant-numeric: tabular-nums; }
  .bbc-cmp-nums strong { color: var(--text); font-weight: 600; text-align: center; }
  .bbc-eg { border-top: 1px solid var(--line-soft, var(--line)); padding: 4px 0; }
  .bbc-eg summary { cursor: pointer; font-weight: 600; font-size: 13px; padding: 4px 0; }
  .bbc-every .bbc-mean { color: var(--text-2); min-width: 240px; }
  .bbc-spark { width: 80px; height: 18px; fill: none; stroke: var(--series-1); stroke-width: 1.4; }
  @media (max-width: 899px) {
    .bbc-intro { grid-template-columns: minmax(0, 1fr); }
    .bbc-intro ol { grid-template-columns: minmax(0, 1fr); gap: 2px; }
    .bbc-main, .bbc-main.inv { grid-template-columns: minmax(0, 1fr); }
    /* The chart comes first and the list of counters under it. */
    .bbc-side { order: 2; border-right: 0; border-top: 1px solid var(--line); max-height: none; overflow: visible; }
    /* Find the cause comes before the charts: the answer says which chart to look at. */
    .bbc-main.inv .bbc-side { order: 0; border-top: 0; border-bottom: 1px solid var(--line); }
    [data-bbc-onchart-clear] { display: inline-block; }
    .bbc-lane { grid-template-columns: 84px minmax(0, 1fr); }
    .bbc-axis { margin-left: 92px; }
  }
  /* A small or zoomed window: the whole pop-up scrolls as one, so the chart is never squeezed between two small scrolling boxes (BLACKBOX-06). */
  @media (max-width: 899px), (max-height: 799px) {
    .bbc { display: block; overflow: auto; }
    .bbc-head { position: static; }
    .bbc-main { overflow: visible; }
    .bbc-chart-area { overflow: visible; }
    .bbc-side { overflow: visible; max-height: none; }
  }
  @media (max-width: 899px) {
    /* The Everything table stacks each row: the name, then the numbers, then the meaning, so nothing scrolls sideways. */
    .bbc-every, .bbc-every tbody, .bbc-every tr, .bbc-every th, .bbc-every td { display: block; width: 100%; max-width: 100%; box-sizing: border-box; min-width: 0; overflow-wrap: anywhere; white-space: normal; }
    .bbc-every thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    .bbc-every tr { border-top: 1px solid var(--line); padding: 4px 0; }
    .bbc-every th, .bbc-every td { border-top: 0; padding: 2px 8px; text-align: left; }
    /* With the header row hidden, each number says what it is. */
    .bbc-every td.num { display: flex; justify-content: space-between; gap: 12px; }
    .bbc-every td.num::before { content: attr(data-label); color: var(--text-2); }
  }
  @media (max-width: 639px) {
    /* The notes and the recording-quality tables stack their cells, so a long name wraps inside the pop-up instead of widening it. */
    .bbc-stack, .bbc-stack tbody, .bbc-stack tr, .bbc-stack th, .bbc-stack td { display: block; width: 100%; max-width: 100%; box-sizing: border-box; min-width: 0; overflow-wrap: anywhere; white-space: normal; }
    .bbc-stack thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    .bbc-stack tr { border-top: 1px solid var(--line); padding: 4px 0; }
    .bbc-stack th, .bbc-stack td { border-top: 0; padding: 2px 8px; }
    /* On a phone each event is a small card: the column name, then the value. */
    .bbc-list-table.bbc-events td { display: grid; grid-template-columns: 76px 1fr; gap: 8px; text-align: left; }
    .bbc-events td::before { content: attr(data-label); color: var(--text-2); }
    .bbc-stack.bbc-events tr { padding: 5px 0; }
    .bbc-stack.bbc-events th { display: table-cell; width: auto; max-width: none; }
    .bbc-list-table.bbc-events td { max-width: none; padding: 2px 8px; }
    .bbc-gap-action { width: 100%; min-height: 44px; }
    .bbc-tutorial { min-height: 44px; }
    .bbc-qmark { width: 44px; height: 44px; border-radius: var(--radius-sm); }
    .bbc-quiet summary { min-height: 44px; align-content: center; }
    .bbc-lanes > summary, .bbc-extra > summary { padding-block: 11px; }
    .bbc.inline { width: 100%; height: auto; min-height: 640px; }
    .bbc:not(.inline) { width: 100vw; height: 100vh; height: 100dvh; max-height: 100dvh; border-radius: 0; border: 0; }
    .bbc-legend { max-width: calc(100% - 40px); }
  }
  @media (max-width: 639px) {
    .bbc-main.inv .bbc-side { padding: 10px 12px; }
  }
</style>
