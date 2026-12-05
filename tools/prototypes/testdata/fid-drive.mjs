// Drive module for test-fidelity.mjs: loads each side itself (the driver does not navigate in --drive mode), then opens the "more" state.
export const states = ['more'];
export default async function drive(page, side, state, url) {
  await page.goto(url, { waitUntil: 'load' });
  if (state === 'more') await page.locator('#more').first().click();
}
