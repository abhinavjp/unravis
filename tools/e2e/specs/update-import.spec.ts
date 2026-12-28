// Import update (BL-149): from home to the button, and each answer in plain words. The demo answers with the canned code in
// the address; the real folder checks are covered by the Go tests (TestBL149...).
import { test, expect } from '../support/fixtures';
import { goHome } from '../support/ui';

test('BL-149: home leads to Import update, and the answer says what happened and what to do next', async ({ page }) => {
  // A development build has no version to show, so the demo's canned "latest" status stands in for an installed build:
  // the version label then appears on the home screen, as it does in a release, and opens Updates.
  await page.route('**/api/update/status*', (route) => route.continue({ url: new URL('?preview=latest', route.request().url()).toString() }));
  await page.reload();
  await goHome(page);
  await page.getByTestId('version-chip').click();
  const section = page.getByTestId('updates-import');
  await section.scrollIntoViewIfNeeded();
  const button = section.getByTestId('updates-import-run');
  await expect(button).toBeDisabled();
  await section.getByTestId('updates-import-folder').fill('E:\\unravis-release');
  const result = section.getByTestId('updates-import-result');
  for (const [code, title, next] of [
    ['not-genuine', 'could not be proven', 'official releases page'],
    ['bad-hash', 'changed or damaged', 'download the release again'],
    ['expired', 'too old to trust', 'fresh copy'],
    ['older-version', 'older version than yours', 'newer release'],
    ['setup-missing', 'setup program is missing', 'Copy the whole release folder again'],
    ['started', 'passed every check', 'setup runs']
  ]) {
    await page.evaluate((x) => { history.replaceState(null, '', '#import=' + x); }, code);
    await button.click();
    await expect(result).toHaveAttribute('data-code', code);
    await expect(result).toContainText(title);
    await expect(result).toContainText(next);
  }
});
