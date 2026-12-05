// The 40 connection limit needs a demo of its own, because it fills the saved list.
import { test, expect, type Page } from '../support/fixtures';

async function savedConnections(page: Page) {
  await page.getByRole('button', { name: 'All cases', exact: true }).click();
  await page.getByRole('button', { name: 'Open case Checkout slowdown, 17 October' }).click();
  const block = page.getByRole('region', { name: 'Saved connections' });
  await expect(block).toBeVisible();
  return block;
}

test('SRC-09: at 40 saved SQL connections the button is off, a 41st is refused with 409, and forgetting one makes room', async ({ api, page }) => {
  const save = (i: number) =>
    api('POST', '/api/sql-connections', { label: 's' + i, server: `s${i}.example.invalid`, auth: 'sql', username: 'u', password: 'p', database: 'd', encrypt: 'strict' });
  for (let i = 1; i <= 39; i++) expect((await save(i)).status, 'save ' + i).toBe(200);
  const full = await save(40);
  expect(full.status).toBe(409);
  expect((await api('GET', '/api/sql-connections')).json).toHaveLength(40);
  // Saving the same server, user and database again replaces it and does not count twice.
  expect((await save(1)).status).toBe(200);
  expect((await api('GET', '/api/sql-connections')).json).toHaveLength(40);
  const block = await savedConnections(page);
  await expect(block.getByRole('button', { name: '+ SQL Server', exact: true })).toBeDisabled();
  await expect(block).toContainText('You have 40 of 40 saved SQL Server connections. Forget one before you save another.');
  await expect(block).toContainText('1 MongoDB connection saved.');
  expect((await api('DELETE', '/api/sql-connections/demo-sql-1')).status).toBe(204);
  expect((await save(40)).status).toBe(200);
});
