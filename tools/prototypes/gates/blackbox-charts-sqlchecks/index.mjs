// Fidelity gate of the five SQL Server cards in Open charts (BL-1330). The prototype draws them alone in a window; the build draws them in
// the real charts pop-up, so the cards are the container on both sides. Run it against a --demo build: "web-a" is this PC, "web-b" another
// server.
import { configureBuilt, host } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-charts-sqlchecks';
export const protoPath = 'web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html';
export const states = ['problems', 'fine', 'off', 'rights', 'empty'];
export const fixtures = () => ['self', 'other'].flatMap((who) => states.map((state) => ({ who, state })));

const dataSelectors = '.status p,.kv b,.tb td,svg text';
const container = (selector) => [{ key: 'cards', title: 'SQL Server cards', selector, dataSelectors, actionRow: '.row-btns', regions: { header: '.card-head', body: '.card', footer: '.row-btns' } }];

export const hooks = {
  containers: { proto: container('#body'), built: container('[data-testid="bb-sqlchecks"]') },
  reusePrototypePage: true,
  formScripts: [],
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    await page.reload({ waitUntil: 'load' });
    await page.locator(`[data-state="${fixture.state}"]`).click();
    await page.evaluate((theme) => {
      document.documentElement.dataset.theme = theme;
      document.querySelector('#proto').hidden = true; // the toolbar chooses the fixture, it is not the screen
      document.activeElement?.blur();
    }, fixture.theme ?? 'dark');
  },
  async setupBuilt(page, fixture) {
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); }, fixture.theme);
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
    await page.getByRole('button', { name: 'Open charts: ' + host[fixture.who], exact: true }).click();
    await page.getByTestId('bb-sqlchecks').waitFor({ timeout: 10000 });
  },
  async click() { return false; },
  screenId: (screen) => screen.title,
};
