import { baseline, themes, verdictKey, viewports } from './runtime.mjs';

export const skipReason = 'same screen id already covered';
const required = new Set(['overview', 'list-row', 'case']);
export const isBaseline = ({ theme, viewport }) => theme === baseline.theme && viewport === baseline.viewport;
const alwaysCapture = ({ screenId, kind }) => required.has(screenId) || required.has(kind);

function structureKey(state) {
  const { proto, built } = state?.structure ?? {};
  return proto && built ? JSON.stringify([state.screenId, proto, built]) : null;
}

export function planCaptures(baseStates, captureThemes, widths) {
  const captures = [];
  const notExercised = [{ ...baseline, count: 0, reason: skipReason, skipped: [] }];
  for (const theme of captureThemes) {
    for (const viewport of widths) {
      if (isBaseline({ theme, viewport })) continue;
      const covers = new Map();
      const kinds = new Set();
      const skipped = [];
      for (const state of baseStates) {
        const structure = structureKey(state);
        const cover = covers.get(structure);
        if (!alwaysCapture(state) && cover && kinds.has(state.kind)) {
          skipped.push({ id: state.id, coverId: cover.id });
        } else {
          captures.push({ id: state.id, theme, viewport });
          kinds.add(state.kind);
          if (structure && !cover) covers.set(structure, state);
        }
      }
      notExercised.push({ theme, viewport, count: skipped.length, reason: skipReason, skipped });
    }
  }
  return { captures, notExercised };
}

export function validCoverage(report) {
  const captured = new Map(report.states.map((state) => [verdictKey(state), state]));
  const baselines = report.states.filter(isBaseline);
  if (captured.size !== report.states.length || baselines.length !== report.enumeratedCount) return false;
  const ids = new Map(baselines.map((state) => [state.id, state]));
  if (report.states.some((state) => !ids.has(state.id) || !themes.includes(state.theme) ||
    !Object.hasOwn(viewports, state.viewport) || ids.get(state.id).screenId !== state.screenId || ids.get(state.id).kind !== state.kind)) {
    return false;
  }
  const records = report.summary.notExercised;
  if (!Array.isArray(records)) return false;
  const groups = new Map(records.map((row) => [row.theme + '|' + row.viewport, row]));
  if (groups.size !== records.length || groups.size !== themes.length * Object.keys(viewports).length) return false;
  for (const theme of themes) {
    for (const viewport of Object.keys(viewports)) {
      const group = groups.get(theme + '|' + viewport);
      if (group?.reason !== skipReason || !Array.isArray(group.skipped) || group.count !== group.skipped.length) return false;
      if (isBaseline({ theme, viewport })) {
        if (group.count) return false;
        continue;
      }
      const skipped = new Map(group.skipped.map(({ id, coverId }) => [id, coverId]));
      if (skipped.size !== group.count || [...skipped.keys()].some((id) => !ids.has(id))) return false;
      const capturedKinds = new Set(report.states.filter((state) => state.theme === theme && state.viewport === viewport)
        .map(({ kind }) => kind));
      for (const state of baselines) {
        const key = verdictKey({ id: state.id, theme, viewport });
        if (captured.has(key)) {
          if (skipped.has(state.id)) return false;
          continue;
        }
        const coverId = skipped.get(state.id);
        const cover = captured.get(verdictKey({ id: coverId, theme, viewport }));
        const baseCover = ids.get(coverId);
        const structure = structureKey(state);
        if (alwaysCapture(state) || !capturedKinds.has(state.kind) || cover?.status !== 'PASS' ||
          !structure || structureKey(baseCover) !== structure) return false;
      }
    }
  }
  return true;
}
