import { configureBuilt, openBuilt } from './built-fixtures.mjs';
import { deviations } from './deviations.mjs';

export { deviations };
export const slug = 'factory-board';
export const protoPath = 'docs/prototypes/factory-board/factory-board-prototype.html';
const clock = '2026-12-08T12:00:00.000Z';

// The owner's accepted deviations (10 Dec 2026) are masked regions: every
// selector a deviation lists is hidden on BOTH sides, identically, for the
// structural snapshot and the screenshot alike. Everything outside the masks
// is still compared and still fails. A style rule, not one-time hidden
// attributes, because re-renders rebuild the masked elements.
// A deviation with `routes` is masked only on those routes.
async function maskAcceptedRegions(page, fixture) {
  const acceptedMask = deviations.filter(({ routes }) => !routes || routes.includes(fixture.route))
    .flatMap(({ mask }) => mask).join(', ');
  await page.addStyleTag({ content: acceptedMask + '{display:none!important}' });
}

// test-prototype.mjs exercises every route in every preview, not just the
// smaller set in the approval screenshot matrix.
export const previews = ['real', 'healthy', 'needs', 'gate', 'limit', 'hub', 'source', 'dog', 'answer',
  'advisory', 'cloud', 'several', 'first', 'loading', 'disconnected', 'recovery', 'conductor'];
export const routes = ['overview', 'work/blackbox-wizard-popup', 'decisions', 'jobs', 'evidence',
  'health', 'efficiency', 'activity', 'approve/factory-complete'];
const panelItems = Object.fromEntries(previews.filter((preview) => !['first', 'loading'].includes(preview))
  .map((preview) => [preview, preview === 'healthy' ? 'connect-tour-restore-p1' :
    preview === 'needs' ? 'import-popup' : 'blackbox-wizard-popup']));
export const groups = ['needs', 'blocked', 'merged', 'progress', 'all'];
export function fixtures() {
  return [
    ...previews.flatMap((preview) => routes.map((route) => ({ preview, route }))),
    ...Object.entries(panelItems).map(([preview, panel]) => ({ preview, route: 'overview', panel })),
    ...groups.map((group) => ({ preview: 'real', route: 'work/blackbox-wizard-popup', group })),
  ];
}

// The toolbar chooses fixtures; it is not part of the built screen. Keep the
// surrounding header and snapshot banner in the comparison.
const containers = [
  { key: 'dialog', selector: '#dlg[open]', screenTitle: 'h2',
    regions: { header: '.dh', body: ':scope > :last-child' } },
  { key: 'panel', selector: '#panel:not([hidden]) .pbox', screenTitle: '#pane-h',
    regions: { header: '.ptop', body: '.pscroll' } },
  { key: 'page', selector: 'body', screenTitle: '#main h1',
    regions: { header: '#top', banner: '#banner', body: '#main', footer: '.foot-bar' } },
];

export const hooks = {
  containers: { proto: containers, built: containers },
  reusePrototypePage: true,
  formScripts: [{
    name: 'Board drafts and answers',
    cases: {
      valid: { 'cp-text': 'Explain this fixture.', 'dr-prompt': 'Explain this fixture.',
        'changes-reason': 'The fixture needs changes.', 'Or write your own': 'Fixture note.' },
      empty: { 'cp-text': '', 'dr-prompt': '', 'changes-reason': '', 'Or write your own': '' },
    },
  }],
  formAction(control) {
    return /^(Save request|Send the request|Save answer|Save this request|Save this command to my list)$/.test(control.name);
  },
  repeatFormActions: () => true,
  async preparePrototype(page) {
    await page.clock.setFixedTime(new Date(clock));
    await page.route(/^https?:/, (route) => route.abort('blockedbyclient'));
  },
  async setupPrototype(page, fixture) {
    await page.evaluate(() => localStorage.clear());
    const hash = `#/${fixture.route}${fixture.preview === 'real' ? '' : '?pv=' + fixture.preview}`;
    await page.goto(new URL(hash, page.url()).href, { waitUntil: 'load' });
    await page.reload({ waitUntil: 'load' });
    await page.evaluate(() => { document.querySelector('#proto').hidden = true; });
    await maskAcceptedRegions(page, fixture);
    if (fixture.panel) {
      await page.locator(`.cols4 a.ci[data-item="${fixture.panel}"]`).click();
    }
    if (fixture.group) await page.locator(`[data-filter="${fixture.group}"]`).click();
    await page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); });
  },
  async setupBuilt(page, fixture, url) {
    await configureBuilt(page, fixture, url, clock);
  },
  async openBuilt(page, fixture) {
    await openBuilt(page, fixture);
    await page.evaluate(() => { document.querySelector('#proto').hidden = true; });
    await maskAcceptedRegions(page, fixture);
    if (fixture.panel) {
      await page.locator(`.cols4 a.ci[data-item="${fixture.panel}"]`).click();
    }
    if (fixture.group) {
      const filter = page.locator(`[data-filter="${fixture.group}"]`);
      if (!await filter.count()) {
        await page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); });
        throw new Error('Built work board has no ' + fixture.group + ' filter');
      }
      await filter.click();
    }
    await page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); });
  },
  async click(page, side, fixture, step, item) {
    const external = await item.evaluate((node) => {
      const link = node.closest('a[href]');
      if (!link) return false;
      const destination = new URL(link.href, location.href);
      return link.target === '_blank' || destination.origin !== location.origin || destination.pathname !== location.pathname;
    });
    if (external) throw new Error('External link is outside the factory board');
    return false;
  },
  async settle(page) {
    // Dialog closure can schedule history.back(); let it finish before replay.
    await page.waitForTimeout(75);
    await page.evaluate(() => { document.activeElement?.blur(); });
  },
  screenId(screen) {
    return screen.screen === 'page' ? screen.title : screen.screen + ' ' + screen.title;
  },
};
