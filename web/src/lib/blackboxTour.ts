import type { TechCard } from './blackboxStatus';
import { TOUR_STEP_COPY, connectTourCopy } from './copy/blackboxTourCopy';

/**
 * The Blackbox first-run tour: what it remembers and the steps it walks. Pure TypeScript, no DOM, so it is tested on its own.
 *
 * The memory is one field, `tourSeen: { recordingStart }`, inside the per-server record `localStorage['unravis.bbCharts.' + itemId]`
 * that the charts view already keeps (`{ keys?, log?, tourSeen? }`). Storage is a convenience: every access is in try/catch, and without it
 * the tour still works and simply shows again next time. Whatever is read back is checked, never trusted.
 */

export const TOUR_STORE = 'unravis.bbCharts.';
/** The Connect step's own memory, same record shape, so the charts tour memory is never touched by it. */
export const CONNECT_STORE = 'unravis.bbConnect.';

export type TourStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
export interface TourSeen { recordingStart: string }

const own = (o: object, key: string): boolean => Object.prototype.hasOwnProperty.call(o, key);
const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** A time as milliseconds, or null when it is not text that parses. */
function timeOf(v: unknown): number | null {
  if (typeof v !== 'string' || v.length === 0 || v.length > 64) return null;
  const ms = Date.parse(v);
  return Number.isFinite(ms) ? ms : null;
}

function storageOrNull(storage?: TourStorage): TourStorage | null {
  try { return storage ?? globalThis.localStorage ?? null; } catch { return null; }
}
// 'intro' is the charts intro strip's own key, not a server.
const keyFor = (itemId: unknown, store = TOUR_STORE): string | null => typeof itemId === 'string' && itemId !== '' && itemId !== 'intro' ? store + itemId : null;

/** The stored text as a plain record. Anything that is not a JSON object gives an empty record; an own "__proto__" key is dropped. */
export function parseRecord(raw: string | null | undefined): Record<string, unknown> {
  const out: Record<string, unknown> = Object.create(null);
  if (typeof raw !== 'string') return out;
  let value: unknown;
  try { value = JSON.parse(raw); } catch { return out; }
  if (!isRecord(value)) return out;
  for (const k of Object.keys(value)) if (k !== '__proto__') out[k] = value[k];
  return out;
}

/** The `tourSeen` field of a record, only if it is an own field of the right shape. */
export function tourSeenOf(record: unknown): TourSeen | null {
  if (!isRecord(record) || !own(record, 'tourSeen')) return null;
  const seen = record.tourSeen;
  if (!isRecord(seen) || !own(seen, 'recordingStart')) return null;
  const start = seen.recordingStart;
  return typeof start === 'string' && start.length > 0 && start.length <= 64 ? { recordingStart: start } : null;
}

/**
 * Should the tour open by itself? Yes when the server's record has no usable `tourSeen`, or it was saved for a different first reading
 * (a reset or a new recording starts a new first reading). Never without a known first-reading time: then there is nothing to compare.
 */
export function tourSeenDecision(record: unknown, recordingStart: unknown): boolean {
  const start = timeOf(recordingStart);
  if (start === null) return false;
  const seen = tourSeenOf(record);
  if (!seen) return true;
  const was = timeOf(seen.recordingStart);
  return was === null || was !== start;
}

/** The decision for one server, from its latest stored record. */
export function shouldOpenTour(itemId: string, recordingStart: unknown, storage?: TourStorage): boolean {
  return tourSeenDecision(readTourRecord(itemId, storage), recordingStart);
}

/** The record text with `tourSeen` set, every other field kept. */
export function mergeTourSeen(raw: string | null | undefined, recordingStart: string): string {
  const record = parseRecord(raw);
  record.tourSeen = { recordingStart };
  return JSON.stringify(record);
}
/** The record text with the chart settings set, `tourSeen` (and any other field) kept. */
export function mergeChartSettings(raw: string | null | undefined, settings: { keys: string[]; log: boolean }): string {
  const record = parseRecord(raw);
  record.keys = settings.keys;
  record.log = settings.log;
  return JSON.stringify(record);
}
/** The record text without `tourSeen`, or null when there was none to remove. An empty record is then null too (the caller removes the key). */
export function withoutTourSeen(raw: string | null | undefined): { text: string | null; changed: boolean } {
  const record = parseRecord(raw);
  if (!own(record, 'tourSeen')) return { text: typeof raw === 'string' ? raw : null, changed: false };
  delete record.tourSeen;
  return { text: Object.keys(record).length ? JSON.stringify(record) : null, changed: true };
}

/** The stored record for a server (an empty record when there is none or it cannot be read). */
export function readTourRecord(itemId: string, storage?: TourStorage, store = TOUR_STORE): Record<string, unknown> {
  const key = keyFor(itemId, store);
  const s = storageOrNull(storage);
  if (!key || !s) return parseRecord(null);
  try { return parseRecord(s.getItem(key)); } catch { return parseRecord(null); }
}
export function readTourSeen(itemId: string, storage?: TourStorage): TourSeen | null {
  return tourSeenOf(readTourRecord(itemId, storage));
}
/** Done and Skip tour call this. The latest stored record is read again just before writing, so chart settings are never lost. */
export function markTourSeen(itemId: string, recordingStart: string, storage?: TourStorage, store = TOUR_STORE): boolean {
  const key = keyFor(itemId, store);
  if (!key || timeOf(recordingStart) === null) return false;
  try {
    const s = storageOrNull(storage);
    if (!s) return false;
    s.setItem(key, mergeTourSeen(s.getItem(key), recordingStart));
    return true;
  } catch { return false; }
}
/** The chart settings writer: merges into the latest stored record, so `tourSeen` survives. */
export function saveChartSettings(itemId: string, settings: { keys: string[]; log: boolean }, storage?: TourStorage): boolean {
  const key = keyFor(itemId);
  if (!key) return false;
  try {
    const s = storageOrNull(storage);
    if (!s) return false;
    s.setItem(key, mergeChartSettings(s.getItem(key), settings));
    return true;
  } catch { return false; }
}
/** Should the one-step Connect tour open by itself for this server and recording start? Same rule as the charts tour, its own memory. */
export function shouldOpenConnect(itemId: string, recordingStart: unknown, storage?: TourStorage): boolean {
  return tourSeenDecision(readTourRecord(itemId, storage, CONNECT_STORE), recordingStart);
}
export function markConnectSeen(itemId: string, recordingStart: string, storage?: TourStorage): boolean {
  return markTourSeen(itemId, recordingStart, storage, CONNECT_STORE);
}
/** The reset path: a forgotten or deleted recording starts over, so the tours may show again (the charts tour and the Connect step). Chart settings stay. */
export function clearTourSeen(itemId: string, storage?: TourStorage): boolean {
  const charts = clearSeenIn(itemId, storage, TOUR_STORE);
  const connect = clearSeenIn(itemId, storage, CONNECT_STORE);
  return charts && connect;
}
function clearSeenIn(itemId: string, storage: TourStorage | undefined, store: string): boolean {
  const key = keyFor(itemId, store);
  if (!key) return false;
  try {
    const s = storageOrNull(storage);
    if (!s) return false;
    const { text, changed } = withoutTourSeen(s.getItem(key));
    if (!changed) return true;
    if (text === null) s.removeItem(key); else s.setItem(key, text);
    return true;
  } catch { return false; }
}

// ---- Escape and the open count ----
// Other handlers that close things on Esc ask this first, so Esc closes the tour and nothing behind it.
let openCount = 0;
export function tourOpened(): () => void {
  openCount++;
  let released = false;
  return () => { if (!released) { released = true; openCount = Math.max(0, openCount - 1); } };
}
export const tourIsOpen = (): boolean => openCount > 0;

// ---- The steps ----

/** Which layer of the screen a step needs: the page, the Blackbox panel, a server's status pop-up, the charts, or the What happened view. */
export type TourLayer = 'header' | 'panel' | 'status' | 'charts' | 'happened';
export interface TourStep {
  id: string;
  title: string;
  body: string;
  /** A selector from this table only, always `[data-tour="..."]`. Never built from stored or recorded text. */
  target: string;
  layer: TourLayer;
  /** Left out when its target is missing. A step that is not optional still shows, in the middle of the screen. */
  optional?: boolean;
}

export const TOUR_TARGET = /^\[data-tour="[a-z-]+"\]$/;
const at = (name: string): string => '[data-tour="' + name + '"]';
const step = (id: string, target: string, layer: TourLayer, optional = false): TourStep =>
  ({ id, title: TOUR_STEP_COPY[id].title, body: TOUR_STEP_COPY[id].body, target: at(target), layer, ...(optional ? { optional: true } : {}) });

export const HAPPENED_STEPS: TourStep[] = [
  step('happened-notes', 'happened-notes', 'happened'),
  step('normal-gaps', 'normal-gaps', 'happened', true),
  step('held-example', 'held-example', 'happened', true)
];
const HEADER_STEPS: TourStep[] = [
  step('blackbox-button', 'blackbox-button', 'header', true),
  step('server-card', 'server-card', 'panel', true),
  step('recording-status', 'recording-status', 'status', true),
  step('charts', 'charts', 'charts', true)
];
export const END_STEP: TourStep = step('end', 'tutorial-happened', 'happened');
/** The end step when no server has charts to open: the same words are not true then, so it points at the panel's own button. */
export const END_NO_CHARTS_STEP: TourStep = step('end-no-charts', 'tutorial-panel', 'panel');

/** Shown only when a section needs access: the target exists only then, so the optional step drops out by itself. */
export const CONNECT_STEP: TourStep = step('connect-access', 'connect-access', 'status', true);

/** The steps with the connect step placed right after the recording status, or unchanged when no section needs action. */
export function withConnectStep(steps: TourStep[], needsAction: boolean, connect: TourStep = CONNECT_STEP): TourStep[] {
  const i = steps.findIndex((s) => s.id === 'recording-status');
  if (!needsAction || i < 0) return steps;
  return [...steps.slice(0, i + 1), connect, ...steps.slice(i + 1)];
}

/** The first card whose part needs action: Redis before MongoDB, as the cards are listed. */
export const firstAccessCard = (cards: TechCard[]): TechCard | null => cards.find((c) => !!c.access && (c.id === 'redis' || c.id === 'mongo')) ?? null;

/** The Connect step for the first card that needs action, worded for its state. Null when nothing needs action or the state has no words. */
export function connectStepFromCards(cards: TechCard[]): TourStep | null {
  const card = firstAccessCard(cards);
  const copy = card && connectTourCopy(card.id === 'redis' ? 'redis' : 'mongo', card.access ?? '');
  return copy ? { id: 'connect-access', title: copy.title, body: copy.body, target: at('connect-access'), layer: 'status', optional: true } : null;
}

export const FULL_STEPS: TourStep[] = [...HEADER_STEPS, ...HAPPENED_STEPS, END_STEP];

/** The steps of the full path. With no charts to open it keeps the steps before the charts and ends with the plain-words end step. */
export function fullStepsFor(hasCharts: boolean): TourStep[] {
  return hasCharts ? FULL_STEPS : [...HEADER_STEPS.filter((s) => s.layer !== 'charts'), END_NO_CHARTS_STEP];
}

/** The steps whose target exists. A missing target drops an optional step; one that is not optional is kept. */
export function filterSteps(steps: TourStep[], exists: (selector: string) => boolean): TourStep[] {
  return steps.filter((s) => TOUR_TARGET.test(s.target) && (!s.optional || exists(s.target)));
}
