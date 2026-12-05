import { test, expect } from '../support/fixtures';
import { SIZES, STATUS_DATA, blackboxDrawer, stubCardStates } from '../support/bbStatus';
// The same rules the fidelity gate runs on every built state (tools/prototypes/gate/consistency.mjs).
import { consistencyDiffs } from '../../prototypes/gate/consistency.mjs';

// What this PC's own drive list says (real numbers read from the owner's PC on 5 Dec: drive D, 312.3 GB free of 550.5 GB).
const DRIVE = { freeBytes: 312272900096, totalBytes: 550501347328, kind: 'fixed' };

const linesOf = (text: string) => text.split('\n').map((line) => line.trim()).filter(Boolean);

for (const size of SIZES) {
  for (const data of STATUS_DATA.filter((kind) => kind !== 'many problems')) {
    test(`BBST-2 FID-5 no card contradicts its detail when the recorder has no free-space reading (${data}, ${size.name}px)`, async ({ page }) => {
      await page.setViewportSize(size);
      await stubCardStates(page, 'web-a', data, { noFree: true });
      // The recorder gave no free-space reading, but this app can read the drive itself (its folder step uses the same list).
      await page.route('**/api/blackbox/this-pc/drives', (route) => route.fulfill({ json: { drives: ['C', 'D'].map((letter) => ({ letter, label: '', ...DRIVE })) } }));
      const drawer = await blackboxDrawer(page);
      await drawer.getByRole('button', { name: 'Open status: web-a', exact: true }).click();
      const pop = page.locator('dialog[aria-labelledby="pt"][open]');
      await expect(pop.locator('#pt')).toHaveText('web-a This PC');
      const disk = pop.locator('button.card').filter({ hasText: 'Disk space' });
      // Not "Not read": the percentage of the drive the app read, shown on the card.
      await expect(disk).not.toContainText('Not read');
      await expect(disk).toContainText(/57%/);
      const screens: string[][] = [linesOf(await pop.innerText())];
      for (const button of await pop.locator('button.card').all()) {
        const name = await button.locator('.card-top').innerText();
        await button.click();
        await expect(pop.locator('#dt')).toHaveText(name);
        screens.push(linesOf(await pop.innerText()));
        if (name === 'Disk space') {
          await expect(pop).not.toContainText('Not read');
          await expect(pop).toContainText(/312\.\d GB free/);
        }
        await pop.getByRole('button', { name: 'Back', exact: true }).click();
      }
      for (const lines of screens) expect(consistencyDiffs(lines), lines.join(' | ')).toEqual([]);
    });
  }
}
