// Shared by build.mjs and test-prototype.mjs: which screens, widths and states the build photographs.
import { createRequire } from 'node:module';
export const VIEWPORTS = [[1920, 1080], [1440, 900], [1024, 768], [390, 844]];
export const SCREENS = [
  { key: 'overview', label: 'Overview', route: 'overview' }, { key: 'work', label: 'Work', route: 'work/blackbox-wizard-popup' }, { key: 'decisions', label: 'Decisions', route: 'decisions' },
  { key: 'jobs', label: 'Jobs', route: 'jobs' }, { key: 'evidence', label: 'Evidence', route: 'evidence' }, { key: 'health', label: 'Health', route: 'health' },
  { key: 'efficiency', label: 'Efficiency', route: 'efficiency' }, { key: 'activity', label: 'Activity', route: 'activity' }, { key: 'approval', label: 'Approval', route: 'approve/factory-complete' },
];
export const STATES = [
  { key: 'normal', label: 'Normal', pv: 'real', screens: SCREENS.map((s) => s.key) }, { key: 'empty', label: 'Empty', pv: 'first', screens: ['overview', 'work'] },
  { key: 'loading', label: 'Loading', pv: 'loading', screens: ['overview', 'work'] }, { key: 'degraded', label: 'Degraded', pv: 'hub', screens: ['overview', 'health'] },
  { key: 'disconnected', label: 'Disconnected', pv: 'disconnected', screens: ['overview', 'work'] }, { key: 'usage', label: 'Usage-limited', pv: 'limit', screens: ['overview', 'health'] },
  { key: 'blocked', label: 'Blocked', pv: 'gate', screens: ['overview', 'evidence'] }, { key: 'decision', label: 'Decision-pending', pv: 'needs', screens: ['overview', 'decisions'] },
  { key: 'recovery', label: 'Recovery', pv: 'recovery', screens: ['overview', 'health'] },
];
export const plan = () => STATES.flatMap((st) => st.screens.flatMap((sk) => VIEWPORTS.map(([w, h]) => ({ key: `${sk}|${st.key}|${w}`, screen: SCREENS.find((s) => s.key === sk), state: st, w, h }))));
export const urlFor = (file, screen, st) => `file:///${file.split(String.fromCharCode(92)).join('/')}#/${screen.route}${st.pv !== 'real' ? '?pv=' + st.pv : ''}`;
export function loadPlaywright() {
  const req = createRequire(import.meta.url);
  for (const p of ['D:/Projects/api-audit-explorer/tools/e2e/node_modules/playwright', 'playwright']) { try { return req(p); } catch { /* next */ } }
  throw new Error('Playwright not found');
}
