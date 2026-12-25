// BL-AUD-061: the MongoDB version screens, as the approved prototype docs/prototypes/mongo-version-offer draws them (owner answer
// BL-AUD-061.offer, 22 Dec 2026: approved as drawn, with the hold on). The demo cannot reach a real MongoDB, so the page is told it is not
// the demo and the server's answers are given here, in the shapes internal/server writes (the Go tests in internal/store check the real
// store gives them; TestRealMongoServerVersions checks real servers of each release line).
import { test, expect, type Page } from '../support/fixtures';

const KEY = 'a1b2c3d4e5f60718a1b2c3d4';
const HELD = 'MongoDB on QA payroll Mongo changed from 3.4 to 4.4. Unravis read it with its MongoDB 3.4 path. MongoDB 4.4 needs the main MongoDB driver. Unravis does not switch drivers without your decision, so the source was not opened.';
const NOTICE = 'MongoDB on Orders Mongo changed from 6.0 to 7.0. Unravis reads it the same way as before.';

async function openForm(page: Page, answers: { test?: () => { status: number; json: unknown }; add: Array<{ status: number; json: unknown }> }) {
  const posts: Array<Record<string, unknown>> = [];
  const accepts: Array<Record<string, unknown>> = [];
  await page.route('**/api/info', async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.demo = false;
    await route.fulfill({ response: res, json: body });
  });
  await page.route('**/api/connections/test', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const a = answers.test ? answers.test() : { status: 200, json: { databases: ['payroll'] } };
    await route.fulfill({ status: a.status, json: a.json });
  });
  await page.route(/\/api\/sources(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    posts.push(JSON.parse(route.request().postData() ?? '{}'));
    const a = answers.add[Math.min(posts.length - 1, answers.add.length - 1)];
    await route.fulfill({ status: a.status, json: a.json });
  });
  await page.route('**/api/mongo-versions/accept', async (route) => {
    accepts.push(JSON.parse(route.request().postData() ?? '{}'));
    await route.fulfill({ json: { note: 'Accepted.' } });
  });
  await page.reload();
  await page.getByRole('button', { name: 'Go to the analysis', exact: true }).click();
  await page.getByRole('button', { name: /^Audit sources:/ }).click();
  await page.getByRole('dialog', { name: 'Audit sources' }).getByRole('button', { name: 'Add a connection', exact: true }).click();
  const form = page.getByRole('dialog', { name: /Connections/ }).getByRole('group', { name: 'New connection' });
  await form.locator('#source-label').fill('QA payroll Mongo');
  await form.locator('#source-uri').fill('qa-mongo.example.invalid');
  await form.locator('#source-collection').fill('ApiAuditLog');
  return { form, posts, accepts };
}

const held = { status: 400, json: { error: HELD, code: 'mongo_driver_change', stage: 'source', mongoChange: { key: KEY, label: 'QA payroll Mongo', from: '3.4', to: '4.4', driver: 'the main MongoDB driver' } } };
const opened = { status: 201, json: { id: 'src-1', label: 'QA payroll Mongo', database: 'payroll', collection: 'ApiAuditLog', connectionLabel: 'QA payroll Mongo', mongo: { generation: '4.4', driver: 'main driver' } } };

test('BL-AUD-061 state 1: Check connection on a server this build cannot read says its MongoDB version plainly', async ({ page, allow }) => {
  allow(/400|50\d/, 'the server refuses the version on purpose, and the page is told it is not the demo');
  const words = 'This server runs MongoDB 4.2. Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server.';
  const { form } = await openForm(page, { test: () => ({ status: 400, json: { error: words, code: 'unsupported_version', stage: 'connection' } }), add: [opened] });
  await form.getByRole('button', { name: 'Test connection' }).click();
  await expect(form.getByText(words)).toBeVisible();
});

test('BL-AUD-061 states 2 and 3: a held driver change offers Accept and open and Not now; Accept accepts that server and opens the source', async ({ page, allow }) => {
  allow(/400|50\d/, 'the server holds the source on purpose, and the page is told it is not the demo');
  const { form, posts, accepts } = await openForm(page, { add: [held, held, opened] });
  await form.getByRole('button', { name: 'Test connection' }).click();
  await form.getByRole('checkbox', { name: 'payroll' }).check();
  await form.locator('[data-add-source]').click();

  const offer = form.locator('[data-mongo-offer]');
  await expect(offer).toBeVisible();
  await expect(offer.locator('b')).toHaveText('MongoDB on QA payroll Mongo changed from 3.4 to 4.4.');
  await expect(offer).toContainText('Unravis read it with its MongoDB 3.4 path. MongoDB 4.4 needs the main MongoDB driver. Unravis does not switch drivers without your decision, so the source was not opened.');
  await expect(form.locator('.inline-error')).toHaveCount(0);

  // Not now: nothing is accepted and the source stays closed.
  await offer.locator('[data-mongo-not-now]').click();
  await expect(offer).toHaveCount(0);
  expect(accepts).toHaveLength(0);

  // The database is still picked, so adding again meets the same decision.
  await form.locator('[data-add-source]').click();
  await expect(offer).toBeVisible();
  await offer.locator('[data-mongo-accept]').click();
  await expect(form.locator('[data-mongo-accepted]')).toHaveText('Accepted. Unravis now reads this server with the main MongoDB driver.');
  expect(accepts).toEqual([{ key: KEY }]);
  expect(posts).toHaveLength(3);
  expect(posts[2]).toMatchObject({ database: 'payroll', collection: 'ApiAuditLog' });
  await expect(offer).toHaveCount(0);
});

test('BL-AUD-061 state 4: a source whose MongoDB changed with the same driver shows its line and the quiet notice', async ({ page, allow }) => {
  allow(/50\d/, 'the page is told it is not the demo');
  // The page analyses the sources it lists, and the demo backend does not know the one this test adds (404 at 33a7e7046).
  allow(/404 \(Not Found\) \| \/api\/analyze/, 'the demo backend does not know the source this test adds to the list');
  // The demo's own sources stay, so the analysis the page runs on them still works; one source with the version line is added to the list.
  await page.route(/\/api\/sources(\?.*)?$/, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const real = (await res.json()) as unknown[];
    await route.fulfill({ response: res, json: [...real, { id: 'src-7', label: 'Orders Mongo / orders', database: 'orders', collection: 'ApiAuditLog', connectionLabel: 'Orders Mongo', connectionId: 'c7', mongo: { generation: '7.0', driver: 'main driver', notice: NOTICE } }] });
  });
  await page.route('**/api/info', async (route) => {
    const res = await route.fetch();
    const body = await res.json();
    body.demo = false;
    await route.fulfill({ response: res, json: body });
  });
  await page.reload();
  await page.getByRole('button', { name: 'Go to the analysis', exact: true }).click();
  await page.getByRole('button', { name: /^Audit sources:/ }).click();
  const list = page.getByRole('dialog', { name: 'Audit sources' });
  await expect(list.locator('[data-source-mongo]')).toHaveText('MongoDB 7.0, main driver');
  await expect(list.locator('[data-source-mongo-notice]')).toHaveText(NOTICE);
});
