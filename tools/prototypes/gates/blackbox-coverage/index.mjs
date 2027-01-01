// Fidelity gate of the Coverage screen (BL-1186): the prototype's #coverage panel against the built pop-up opened by "Coverage" on Blackbox
// status. Run it against a --demo build, whose Blackboxes "web-a" (this PC) and "web-b" are shown as the prototype's "This PC" and "web".
// See README.md.
import { waitQuiet } from '../../gate/driver.mjs';
import { configureBuilt, hostOf } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-coverage';
export const protoPath = 'web/prototype/blackbox-coverage-PROTOTYPE.html';

/** The "Example data" list of the prototype. */
export const states = [
  'fresh', 'stopped', 'behind', 'unreadable', 'copy', 'copy-stopped', 'clock', 'remote', 'never', 'error', 'loading', 'long', 'partial', 'rate',
  'gaps', 'gaps-earlier', 'login', 'rights', 'denied', 'not-installed', 'not-recording', 'no-case'
];
export const fixtures = () => states.map((state) => ({ state }));

/**
 * Prototype states the built screen cannot be taken to by this gate, so they are NOT compared and NOT part of a verdict:
 * `empty` (No Blackboxes) has no Blackbox to open Coverage from; the others start from an open case, whose windows the screen reads from the
 * app's case state (app.activeCaseId), which no route of this gate sets yet.
 */
export const notReached = {
  empty: 'No Blackbox is saved, so there is nothing to open Coverage from.',
  investigation: 'Needs an open case with an investigation window and a comparison period.',
  'ref-missing': 'Needs an open case.',
  'window-gap': 'Needs an open case.',
  'window-long': 'Needs an open case.',
  'case-changed': 'Needs an open case.'
};

const container = (selector, screenTitle, regions) => [{ key: 'coverage', title: 'Coverage', selector, screenTitle, regions }];
// The prototype scrolls its workspace, the app scrolls the pop-up: both are put back to the top, and the focus ring of the scripted click is dropped.
// What the accepted differences (deviations.mjs) replace or add is hidden on both sides; the rest is compared.
// Set on each element, because the app's content security policy refuses an added style sheet.
const mask = (page) => page.evaluate((selector) => {
  for (const node of document.querySelectorAll(selector)) node.style.setProperty('display', 'none', 'important');
}, deviations.flatMap((d) => d.mask ?? []).join(', '));
const rest = (page) => page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); document.querySelector('#workspace')?.scrollTo(0, 0); document.querySelector('dialog.cov')?.scrollTo(0, 0); });

export const hooks = {
  containers: {
    proto: container('#coverage', 'h1', { head: '.panel-head', body: '.panel-body', foot: '.panel-foot' }),
    built: container('dialog.cov[open]', 'h2', { head: '.cov-head', body: '.cov-body', foot: '.cov-foot' })
  },
  reusePrototypePage: true,
  formScripts: [],
  skipControls: {
    'Change investigation window': 'Opens the date picker. The app uses its shared one (accepted, DEV-2); the pop-up is not compared.',
    'Add a comparison period': 'Opens the date picker. The app uses its shared one (accepted, DEV-2); the pop-up is not compared.',
    'For the team': "The prototype's notes to the builder, marked there as not part of the product.",
    Close: 'The prototype returns to its status panel (not built there); the app closes the pop-up and shows Blackbox status again.',
    Refresh: 'The prototype moves "As of" by the seconds since the page was read and shows "All fresh"; the app reads the same answer again.'
  },
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    await page.reload({ waitUntil: 'load' });
    await page.locator('#coverage-case').selectOption(fixture.state);
    await page.evaluate((theme) => {
      document.documentElement.dataset.theme = theme;
      document.querySelector('header.preview-bar').hidden = true; // the toolbar chooses the fixture, it is not the screen
      document.querySelector('#team-notes').hidden = true; // notes to the builder, "Not part of the product"
    }, fixture.theme ?? 'dark');
    await mask(page);
    await rest(page);
  },
  async setupBuilt(page, fixture) {
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); localStorage.setItem('unravis.timeZone', 'utc'); }, fixture.theme ?? 'dark');
    await configureBuilt(page, fixture);
  },
  async openBuilt(page, fixture) {
    const direct = page.getByRole('button', { name: 'Blackbox', exact: true });
    const more = page.getByRole('button', { name: 'More', exact: true });
    await direct.or(more).filter({ visible: true }).first().waitFor({ timeout: 10000 });
    if (await direct.isVisible()) await direct.click();
    else {
      await more.click();
      await page.getByRole('menuitem', { name: 'Blackbox', exact: true }).click();
    }
    // The built side names its two Blackboxes as the prototype does (built-fixtures.mjs); the pop-up is opened from Blackbox status.
    await page.getByRole('button', { name: 'Open status: ' + hostOf(fixture.state), exact: true }).click();
    await page.locator('dialog[open]').last().getByRole('button', { name: 'Coverage', exact: true }).click();
    const screen = page.locator('dialog.cov[open]');
    // A read that fails or never ends has no table.
    await (['error', 'rate', 'loading'].includes(fixture.state) ? screen.locator('.cov-headline') : screen.locator('.cov-table table')).first().waitFor({ timeout: 10000 });
    await waitQuiet(page);
    await mask(page);
    await rest(page);
  },
  async settle(page, side) {
    if (side === 'built') await waitQuiet(page, 120, 1500);
    else await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done, 0))));
    await mask(page);
    await rest(page);
  }
};
