/**
 * The "What happened" and "Latest compared" views as text, for the golden test (blackbox.happened.words.test.cjs). Test code only:
 * the screen does not import it. It runs the screen's own lib functions and copy, and repeats the few joins that live inside
 * BlackboxCharts.svelte; the same test pins each of those lines in the component, so a change there fails until this file (and the
 * Go package internal/blackboxwords, which the golden file holds to these words) follows.
 */
import { BBC_TEXT as T } from '../../src/lib/copy/blackboxChartsCopy';
import { chartTime } from '../../src/lib/chartTime';
import { zoneLabel } from '../../src/lib/time';
import { shownTime } from '../../src/lib/blackbox';
import { isIisLogLine } from '../../src/lib/blackboxIisLog';
import { andList, eventDots, eventRows, happenedItems, healthRows, lengthWords, nearbyEventTimes, recorderVerdict, statusChips, type HappenedItem } from '../../src/lib/blackboxHappened';
import { POSITION_WORDS, compareLatest, type Compared } from '../../src/lib/blackboxCompare';
import { defaultSelection, formatValue, lineTitle, seriesUnit, type SeriesAnswer, type SeriesUnit } from '../../src/lib/blackboxSeries';

// Joins repeated from BlackboxCharts.svelte.
const MAX_LINES = 24;

const levelWord = (l: number): string => l === 1 ? 'Critical' : l === 2 ? 'Error' : l === 3 ? 'Warning' : 'Information';
/** "The recorder stopped at 10:21 and started again at 10:35 (14 min)." for a restart or crash gap, with the clean-stop sentence. */
const gapSentence = (it: HappenedItem, clock: (ms: number) => string): string =>
  T.gapVerdict(clock(it.t), clock(it.end ?? it.t), lengthWords(((it.end ?? it.t) - it.t) / 1000)) + (it.clean ? ' ' + T.gapClean : '');
const nearSentence = (near: number[], clock: (ms: number) => string): string => T.showNear(andList(near.map(clock)));
/** The spoken sentence of one Latest compared bar. */
const latestSentence = (title: string, unit: SeriesUnit, c: Compared): string =>
  title + ': ' + POSITION_WORDS[c.position] + '. ' + formatValue(unit, c.last) + ' now. Lowest ' + formatValue(unit, c.min) + ', highest ' + formatValue(unit, c.max) + '.';
const latestNow = (unit: SeriesUnit, c: Compared): string => formatValue(unit, c.last) + ' · ' + POSITION_WORDS[c.position];
/** Windows event dots are placed at the start of a bucket, so "near a gap" allows a bucket (and at least a minute) either side. */
const slackFor = (bucketSeconds: number): number => Math.max(60_000, bucketSeconds * 1000);

const ZONE = 'UTC';

/** Both views as text, in the order the screen shows them, with times in UTC. Latest compared covers the counters picked on first open. */
export function happenedText(a: SeriesAnswer, firstSample: string | null | undefined, lastSample: string | null | undefined) {
  const when = (ms: number) => chartTime(ms, ZONE, { seconds: false });
  const clock = (ms: number) => chartTime(ms, ZONE, { seconds: false, zone: false, date: false });
  const happened = happenedItems(a);
  const verdict = recorderVerdict(a);
  const first = firstSample ? Date.parse(firstSample) : NaN;
  const rows = eventRows(a.eventIds);
  const dots = eventDots(a.lines);
  const slack = slackFor(a.bucketSeconds);
  const byKey = new Map(a.lines.map((l) => [l.key, l]));
  const picked = defaultSelection(a.lines).map((k) => byKey.get(k)!).filter((l) => !isIisLogLine(l)).slice(0, MAX_LINES);
  return {
    recordedSpan: firstSample && lastSample ? T.recordedSpan(shownTime(firstSample, ZONE), shownTime(lastSample, ZONE)) : '',
    chips: statusChips(a).map((c) => ({ text: c.text, hint: c.hint })),
    noSamples: a.samples === 0 ? T.noSamples : '',
    verdict: verdict.ok ? T.verdictOk : verdict.problem,
    verdictScope: verdict.ok || verdict.problem ? T.verdictScope : '',
    rangeBefore: Number.isFinite(first) ? T.rangeBefore(clock(first), zoneLabel(ZONE, ZONE, first)) : '',
    about: [T.shows + ' · ' + T.showsText, ...(happened.held.count ? [T.heldDefinition] : [])],
    heldCount: happened.held.count ? T.heldCount(happened.held.count) : '',
    heldSplit: happened.held.split.map((x) => T.heldSplit(x.chip, x.count)),
    normalGaps: happened.byDesign.parts.length ? [T.byDesignTitle + ' · ' + T.byDesignChip, T.byDesignSub, ...happened.byDesign.parts.map((p) => p.part + ' ' + p.every)] : [],
    normalGapsMore: happened.byDesign.ignored ? T.byDesignIgnored(happened.byDesign.ignored) : '',
    items: happened.items.map((it) => {
      const held = it.kind === 'held';
      const gap = (it.kind === 'restart' || it.kind === 'crash') && !!it.end;
      const near = nearbyEventTimes(it, dots.dots, slack);
      return {
        when: when(it.t),
        title: it.title,
        tag: held ? it.chip ?? '' : '',
        detail: held ? it.detail || T.heldUnknownHelp : gap ? gapSentence(it, clock) : it.detail,
        near: gap && near.length ? nearSentence(near, clock) : ''
      };
    }),
    empty: happened.items.length ? '' : T.happenedEmpty,
    more: happened.more ? T.happenedMore(happened.more) : '',
    namesNote: happened.items.length ? T.untrustedHint : '',
    events: rows.rows.map((r) => ({ log: r.log, level: r.level, eventId: r.eventId, count: r.count, meaning: r.meaning })),
    eventsEmpty: rows.rows.length ? '' : T.happenedEmpty,
    eventsMore: rows.more ? T.happenedMore(rows.more) : '',
    drawnMore: dots.more ? T.drawnMore(dots.more) : '',
    eventTimes: dots.dots.map((e) => when(e.t) + ' · ' + T.eventTimeRow(levelWord(e.level), e.count)),
    health: healthRows(a).map((h) => ({ label: h.label, value: h.value })),
    latest: {
      help: T.latestHelp,
      empty: picked.length ? '' : T.latestEmpty,
      counters: picked.map((l) => {
        const title = lineTitle(l), unit = seriesUnit(l.key, l.unit);
        const c = compareLatest(l.points, -Infinity, Infinity);
        return c
          ? { title, sentence: latestSentence(title, unit, c), lowest: formatValue(unit, c.min), now: latestNow(unit, c), highest: formatValue(unit, c.max) }
          : { title, sentence: T.notRead, lowest: '', now: '', highest: '' };
      })
    }
  };
}
