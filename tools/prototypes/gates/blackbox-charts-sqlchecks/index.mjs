// Fidelity gate of the five SQL Server cards in Open charts (BL-1330). The prototype draws them alone in a window; the build draws them in
// the real charts pop-up, so the cards are the container on both sides. Run it against a --demo build: "web-a" is this PC, "web-b" another
// server.
import { waitQuiet } from '../../gate/driver.mjs';
import { configureBuilt, host } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'blackbox-charts-sqlchecks';
export const protoPath = 'web/prototype/blackbox-charts-sqlchecks-PROTOTYPE.html';
export const states = ['problems', 'fine', 'off', 'rights', 'empty'];
export const fixtures = () => ['self', 'other'].flatMap((who) => states.map((state) => ({ who, state })));

const dataSelectors = '.status p,.kv b,.tb td,svg text';
// The picture is of the card in front: the first one, or the one whose button the path pressed last (`front` below marks it on both sides).
// There is no `actionRow`: that check is for the fixed button row of a pop-up. These buttons are inside the cards, and the contract puts the
// cards in the scrolling body after the other charts. `front` checks instead that the buttons of the card in front can be seen in full.
const FRONT = 'data-gate-front';
const container = (selector, covers) => [{ key: 'cards', title: 'SQL Server cards', selector, dataSelectors, covers, regions: { card: '[' + FRONT + ']' } }];
const scope = { proto: '#body', built: '[data-testid="bb-sqlchecks"]' };

/** Brings one card to the top of the scrolling body, the same way on both sides, and drops the focus ring the scripted click leaves. */
async function front(page, side, title) {
  const problem = await page.evaluate(({ selector, title, mark }) => {
    const cards = [...document.querySelectorAll(selector + ' section.card')];
    const card = cards.find((c) => c.querySelector('h3').textContent.trim() === title) ?? cards[0];
    if (!card) return 'the cards are not on the screen';
    cards.forEach((c) => c.toggleAttribute(mark, c === card));
    document.activeElement?.blur();
    card.scrollIntoView({ block: 'start', behavior: 'instant' });
    for (const button of card.querySelectorAll('.row-btns button')) {
      const { x, y, width, height } = button.getBoundingClientRect();
      for (const [px, py] of [[x + 2, y + 2], [x + width - 2, y + height - 2]])
        if (!button.contains(document.elementFromPoint(px, py))) return 'the button "' + button.textContent + '" of the card in front is cut off';
    }
    return '';
  }, { selector: scope[side], title, mark: FRONT });
  if (problem) throw new Error(problem);
}

export const hooks = {
  containers: { proto: container(scope.proto, '.cp-head,.tools,.cp-foot'), built: container(scope.built) },
  reusePrototypePage: true,
  formScripts: [],
  skipControls: {
    'Open What to record': 'The prototype button does nothing. In the app it closes the charts and opens What to record, a screen of the blackbox-status gate; tools/e2e/specs/bl1330-sql-check-cards.spec.ts presses it.'
  },
  async preparePrototype(page) {
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    await page.reload({ waitUntil: 'load' });
    await page.locator(`[data-state="${fixture.state}"]`).click();
    await page.evaluate((theme) => {
      document.documentElement.dataset.theme = theme;
      document.querySelector('#proto').hidden = true; // the toolbar chooses the fixture, it is not the screen
    }, fixture.theme ?? 'dark');
    await front(page, 'proto');
  },
  async setupBuilt(page, fixture) {
    await page.addInitScript((theme) => { localStorage.setItem('unravis.theme', theme); localStorage.setItem('unravis.timeZone', 'utc'); }, fixture.theme);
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
    await waitQuiet(page);
    await front(page, 'built');
  },
  async click(page, side, fixture, step, item) {
    page.__front = await item.evaluate((node) => node.closest('section.card').querySelector('h3').textContent.trim());
    return false;
  },
  async settle(page, side) { await front(page, side, page.__front); },
  screenId: (screen) => screen.title,
};
