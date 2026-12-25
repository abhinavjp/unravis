import { statfs } from 'node:fs/promises';
import { takeScreenshot } from './driver.mjs';

export const minimumFreeGB = 5;

// Asked once before the hours of capturing start: is there room for the pictures, does the built app answer without a server error, and can the
// browser take a picture. It only ever stops a run; it never changes a result.
export async function checkEnvironment(browser, builtUrl, directory, { freeSpace = statfs } = {}) {
  const disk = await freeSpace(directory);
  const free = disk.bavail * disk.bsize / 1024 ** 3;
  if (free < minimumFreeGB) throw new Error('Environment check: only ' + free.toFixed(1) + ' GB free for ' + directory + ', ' + minimumFreeGB + ' GB needed');
  const context = await browser.newContext();
  try {
    const page = await context.newPage();
    const broken = [];
    page.on('response', (response) => { if (response.status() >= 500) broken.push(response.status() + ' ' + new URL(response.url()).pathname); });
    await page.goto(builtUrl, { waitUntil: 'load', timeout: 60_000 });
    await page.waitForLoadState('networkidle', { timeout: 15_000 }).catch(() => {}); // A page that keeps polling never goes idle.
    if (broken.length) throw new Error('Environment check: the built app answers with a server error: ' + broken.slice(0, 3).join(', '));
    await takeScreenshot(page);
  } finally {
    await context.close();
  }
}

// Asked again after the capturing: a demo whose case list stopped answering part way makes later screens fail for no fault of their own.
// Returns why the run cannot be trusted, or '' when the list still answers. It never turns a failure into a pass.
export async function demoStillAnswers(demo, request = fetch) {
  let answer;
  try {
    answer = (await request(demo.base + '/api/cases', { headers: { 'X-Audit-Token': demo.token }, signal: AbortSignal.timeout(30_000) })).status;
  } catch (error) {
    answer = error.message;
  }
  return typeof answer === 'number' && answer < 500 ? '' : 'The demo stopped answering during the run (case list: ' + answer +
    '), so failures may come from the environment, not the screens. Run it again into the same folder.';
}
