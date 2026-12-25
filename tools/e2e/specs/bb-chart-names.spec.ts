import { openChartsFromRow } from '../support/bbStatus';
// BL-1362: figures that showed their internal names on a real recording (25 December) have plain names in the charts picker.
// The demo recording does not carry them all, so the series answer is read for real and the lines are added.
import { test, expect } from '../support/fixtures';

test.use({ demoOptions: { cases: false } });

test('BL-1362, BL-1376 the charts picker names drive space, server facts and memory figures in plain words', async ({ page }) => {
  await page.route(/\/api\/blackbox\/[^/]+\/series(\?.*)?$/, async (route) => {
    const response = await route.fetch({ headers: { ...route.request().headers(), accept: 'application/json' } });
    const answer = await response.json();
    const points = answer.lines[0].points;
    for (const [key, group] of [['volumes.C.f', 'volumes'], ['facts.dns.count', 'facts'], ['memCommitLimit', 'host'], ['diskCpu.timeSync.offsetUs', 'diskCpu']]) {
      answer.lines.push({ key, group, label: key, unit: key === 'facts.dns.count' ? 'count' : 'bytes', points });
      if (!answer.groups.some((g: { group: string }) => g.group === group)) answer.groups.push({ group, read: 1, missing: 0, slow: 0, busy: 0 });
    }
    await route.fulfill({ response, json: answer });
  });

  await openChartsFromRow(page, 'web-a');
  const charts = page.locator('dialog.bbc[open]');
  await expect(charts.locator('canvas').first()).toBeVisible();
  const find = charts.getByRole('searchbox', { name: 'Find a counter' });
  for (const [typed, name] of [['drive C', 'Free space: drive C'], ['DNS settings', 'DNS settings (number of entries)'], ['commit limit', 'Memory commit limit'], ['time source', 'Clock offset from the time source']]) {
    await find.fill(typed);
    await expect(charts.locator('label.bbc-pick', { hasText: name })).toBeVisible();
  }
});
