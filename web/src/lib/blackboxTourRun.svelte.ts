import { openSidePanel, panels } from './appState.svelte';
import type { TourStep } from './blackboxTour';

/**
 * The hand-off for the full eight-step tour. A launcher button (header, Blackbox panel, recording status) calls `startFullTour`;
 * the Blackbox panel, which owns the layers, sees the request, opens what the steps need and runs the shared Tour inside.
 * Nothing here runs, listens or waits while no tour is asked for.
 */
export const tourRequest = $state<{ pending: boolean; launcher: HTMLElement | null; openedPanel: boolean; connectOnly: boolean }>({ pending: false, launcher: null, openedPanel: false, connectOnly: false });

/**
 * Ask for the full path. Opens the Blackbox side panel first when it is not open (and remembers that, so the tour closes only what it opened).
 * `connectOnly` asks for the one Connect step on the open status pop-up; the panel runs the full path instead when no such step applies.
 */
export function startFullTour(launcher: HTMLElement | null, connectOnly = false): void {
  const wasOpen = panels.sidePanel === 'blackbox';
  if (!wasOpen) openSidePanel('blackbox');
  if (panels.sidePanel !== 'blackbox') return;
  tourRequest.launcher = launcher;
  tourRequest.openedPanel = !wasOpen;
  tourRequest.connectOnly = connectOnly;
  tourRequest.pending = true;
}

/** What the charts view offers the full path: put the layer a step needs in place (the view, the Normal gaps disclosure). */
export interface ChartsTourApi {
  prepare(step: TourStep): Promise<void>;
}
let charts: ChartsTourApi | null = null;
let waiting: Array<(api: ChartsTourApi) => void> = [];
export function registerChartsTour(api: ChartsTourApi): () => void {
  charts = api;
  const now = waiting;
  waiting = [];
  for (const resolve of now) resolve(api);
  return () => { if (charts === api) charts = null; };
}
/** The charts view once it is on screen (at once when it already is). */
export function chartsTour(): Promise<ChartsTourApi> {
  return charts ? Promise.resolve(charts) : new Promise((resolve) => { waiting.push(resolve); });
}
