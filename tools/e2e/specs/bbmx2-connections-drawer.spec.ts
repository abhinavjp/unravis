// BBMX-2: the Connections drawer (saved MongoDB connection settings and the New connection form), for the buttons no other spec presses by
// their data-* hook: the two tabs, Use settings, Create a connection, Test connection, Save connection, Clear connection details, Select all,
// Clear selection, Enter database manually and Clear certificate. Each test starts from the start screen, opens the drawer the way a person
// does, clicks the control by its hook and checks what the click did.
// The New connection form can only be filled when the app says it is not the demo, and the demo cannot reach a real MongoDB. So for the
// form the page is told it is not the demo, and the connection test and the save to the saved list are answered here (page.route); every
// other call is the real demo, as in sources-ui.spec.ts.
import { test, expect, type Page } from '../support/fixtures';

const CASE = 'Checkout slowdown, 17 October';
const DATABASES = ['payroll_audit', 'orders_audit'];
const PEM = '-----BEGIN CERTIFICATE-----\nTUlJQnFhLW5vdC1hLXJlYWwtY2VydGlmaWNhdGU=\n-----END CERTIFICATE-----\n';

test('BBMX-2ag: the Saved connections tab shows the saved list, and the New connection tab shows the new-connection side', async ({ page }) => {
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case ' + CASE }).click();
  await expect(page.locator('#home-sources')).toBeVisible();
  const block = page.getByRole('region', { name: 'Saved connections' });
  await block.locator('[data-conn-add-mongo]').click();
  const drawer = page.getByRole('dialog', { name: /Connections/ });
  await expect(drawer).toBeVisible();

  const savedTab = drawer.locator('[data-cd-tab-saved]');
  await expect(savedTab).toHaveText('Saved connections');
  await savedTab.click();
  await expect(savedTab).toHaveAttribute('aria-selected', 'true');
  await expect(drawer.getByRole('tabpanel', { name: 'Saved connections' })).toContainText('Demo MongoDB');

  const newTab = drawer.locator('[data-cd-tab-new]');
  await expect(newTab).toHaveText('New connection');
  await newTab.click();
  await expect(newTab).toHaveAttribute('aria-selected', 'true');
  await expect(savedTab).toHaveAttribute('aria-selected', 'false');
  await expect(drawer.getByRole('tabpanel', { name: 'New connection' }).getByText('This is the demo')).toBeVisible();
});

interface Seen { tests: unknown[]; remembered: Array<Record<string, unknown>> }

/** Tells the page it is not the demo, answers the connection test and the save, and opens the drawer on New connection from Audit sources. */
async function openLive(page: Page, allow: (match: RegExp, why: string) => void, noSaved = false) {
  allow(/50\d.*\/api\//, 'the page is told it is not the demo while the backend is, so some live-only calls are refused');
  const seen: Seen = { tests: [], remembered: [] };
  await page.route('**/api/info', async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.demo = false;
    await route.fulfill({ response: res, json: body });
  });
  if (noSaved) await page.route('**/api/connections/recent', (route) => (route.request().method() === 'GET' ? route.fulfill({ json: [] }) : route.fallback()));
  await page.route('**/api/connections/test', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    seen.tests.push(route.request().postDataJSON());
    await route.fulfill({ json: { databases: DATABASES } });
  });
  await page.route('**/api/connections/remember', async (route) => {
    const body = route.request().postDataJSON() as Record<string, unknown>;
    seen.remembered.push(body);
    const c = (body.connection ?? {}) as Record<string, unknown>;
    await route.fulfill({ json: {
      id: 'qa-saved-' + seen.remembered.length, label: String(body.label ?? ''), uri: String(c.uri ?? ''), username: String(c.username ?? ''),
      authSource: String(c.authSource ?? ''), tlsMode: String(c.tlsMode ?? 'system'), caCertificate: '', collection: String(body.collection ?? ''),
      hasCredentials: false, lastUsedAt: '2026-10-20T09:00:00Z'
    } });
  });
  await page.reload(); // the app read its info before these routes existed
  // Live mode starts on Start an investigation; Go to the analysis shows "Audit sources: N sources", whose Add a connection opens the drawer.
  await page.getByRole('button', { name: 'Go to the analysis', exact: true }).click();
  await page.getByRole('button', { name: /^Audit sources:/ }).click();
  await page.getByRole('dialog', { name: 'Audit sources' }).getByRole('button', { name: 'Add a connection', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: /Connections/ });
  await expect(drawer).toBeVisible();
  return { drawer, form: drawer.getByRole('group', { name: 'New connection' }), seen };
}

test('BBMX-2ah: with nothing saved, Create a connection opens the form; Save connection saves it, Clear connection details empties it, and Enter database manually shows the name box', async ({ page, allow }) => {
  const { drawer, form, seen } = await openLive(page, allow, true);
  await drawer.locator('[data-cd-tab-saved]').click();
  await expect(drawer.getByText('No saved connections')).toBeVisible();
  const create = drawer.locator('[data-cd-create]');
  await expect(create).toHaveText('Create a connection');
  await create.click();
  await expect(drawer.locator('[data-cd-tab-new]')).toHaveAttribute('aria-selected', 'true');
  await expect(form.locator('#source-uri')).toBeVisible();
  await expect(form.locator('#source-uri')).toHaveValue('');

  await form.locator('#source-label').fill('QA BBMX2 live save');
  await form.locator('#source-uri').fill('qa-live.example.invalid');
  const save = form.locator('[data-cd-save]');
  await expect(save).toHaveText('Save connection');
  await save.click();
  await expect.poll(() => seen.remembered.length).toBe(1);
  expect(seen.remembered[0]).toMatchObject({ label: 'QA BBMX2 live save', collection: 'ApiAuditLog' });
  expect(JSON.stringify(seen.remembered[0])).toContain('qa-live.example.invalid');
  await expect(form.getByText(/^Connection details saved to Recents\./)).toBeVisible();
  expect(seen.tests).toEqual([]);

  const clear = form.locator('[data-cd-clear-details]');
  await expect(clear).toHaveText('Clear connection details');
  await clear.click();
  await expect(form.locator('#source-uri')).toHaveValue('');

  const manual = form.locator('[data-cd-manual-toggle]');
  await expect(manual).toHaveText('Enter database manually');
  await manual.click();
  await expect(form.locator('#source-database-manual')).toBeVisible();
  await expect(manual).toHaveText('Choose a discovered database instead');
  await manual.click();
  await expect(form.locator('#source-database-manual')).toHaveCount(0);
  await expect(manual).toHaveText('Enter database manually');
});

test('BBMX-2ai: Use settings fills the form from a saved connection; Test lists the databases, Select all and Clear selection tick and untick them, and Clear certificate drops the file', async ({ page, allow }) => {
  const { drawer, form, seen } = await openLive(page, allow);
  await drawer.locator('[data-cd-tab-saved]').click();
  const saved = drawer.getByRole('tabpanel', { name: 'Saved connections' }).locator('article.recent-card').filter({ hasText: 'Demo MongoDB' });
  const use = saved.locator('[data-cd-use-settings]');
  await expect(use).toHaveText('Use settings');
  await use.click();
  await expect(drawer.locator('[data-cd-tab-new]')).toHaveAttribute('aria-selected', 'true');
  await expect(form.locator('#source-label')).toHaveValue(/Demo MongoDB/);
  await expect(form.locator('#source-uri')).toHaveValue(/demo-mongo\.example\.invalid/);

  const testButton = form.locator('[data-cd-test]');
  await expect(testButton).toHaveText('Test connection & load databases');
  await testButton.click();
  await expect.poll(() => seen.tests.length).toBe(1);
  expect(JSON.stringify(seen.tests[0])).toContain('demo-mongo.example.invalid');
  const first = form.getByRole('checkbox', { name: DATABASES[0] });
  await expect(first).toBeVisible();
  await expect(first).not.toBeChecked();

  const selectAll = form.locator('[data-cd-select-all]');
  await expect(selectAll).toHaveText('Select all');
  await selectAll.click();
  await expect(first).toBeChecked();

  const clearSelection = form.locator('[data-cd-clear-selection]');
  await expect(clearSelection).toHaveText('Clear selection');
  await clearSelection.click();
  await expect(first).not.toBeChecked();
  await expect(form.getByText(/^0 selected/)).toBeVisible();

  // A certificate file for a private certificate authority: it is shown once read, and Clear certificate drops it.
  await form.locator('#source-tls').selectOption('custom');
  await form.locator('#source-ca-file').setInputFiles({ name: 'qa-ca.pem', mimeType: 'application/x-pem-file', buffer: Buffer.from(PEM) });
  await expect(form.locator('.certificate-file')).toContainText('qa-ca.pem');
  const clearCert = form.locator('[data-cd-clear-cert]');
  await expect(clearCert).toHaveText('Clear certificate');
  await clearCert.click();
  await expect(form.locator('.certificate-file')).toHaveCount(0);
  await expect(form.locator('#source-ca-file')).toHaveValue('');
});
