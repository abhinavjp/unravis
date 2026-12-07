// Takes the build-time screenshots with headless Chromium and returns small JPEG data URIs. Used by build.mjs.
import { loadPlaywright, plan, urlFor, VIEWPORTS } from './shotplan.mjs';
async function scale(page, buf, width, q) {
  return page.evaluate(async ({ b64, width, q }) => {
    const img = new Image(); img.src = 'data:image/jpeg;base64,' + b64; await img.decode();
    const w = Math.min(width, img.width), h = Math.round(img.height * w / img.width);
    const c = document.createElement('canvas'); c.width = w; c.height = h; const g = c.getContext('2d'); g.imageSmoothingQuality = 'high'; g.drawImage(img, 0, 0, w, h);
    return { uri: c.toDataURL('image/jpeg', q), w, h };
  }, { b64: buf.toString('base64'), width, q });
}
export async function takeShots(file, log = console.log) {
  const { chromium } = loadPlaywright();
  const browser = await chromium.launch();
  const out = { cells: {}, approval: [] };
  const scaler = await (await browser.newContext()).newPage();
  const items = plan();
  let n = 0;
  for (const [w, h] of VIEWPORTS) {
    const ctx = await browser.newContext({ viewport: { width: w, height: h }, reducedMotion: 'reduce', colorScheme: 'light' });
    const page = await ctx.newPage();
    await page.route(/^https?:/, (r) => r.abort());
    for (const it of items.filter((x) => x.w === w)) {
      await page.goto(urlFor(file, it.screen, it.state));
      await page.evaluate(() => { localStorage.clear(); });
      await page.reload();
      await page.waitForSelector('#main h1, #main .col', { state: 'attached' });
      await page.waitForTimeout(120);
      const buf = await page.screenshot({ type: 'jpeg', quality: 70 });
      const t = await scale(scaler, buf, 360, 0.5);
      out.cells[it.key] = { thumb: t.uri, tw: t.w, th: t.h };
      if (it.screen.key === 'overview' && it.state.key === 'normal') {
        const th = await scale(scaler, buf, 320, 0.6), full = await scale(scaler, buf, 1280, 0.72);
        out.approval.push({ vw: w, thumb: th.uri, tw: th.w, th: th.h, full: full.uri });
      }
      n++; if (n % 20 === 0) log(`  shots ${n}/${items.length}`);
    }
    await ctx.close();
  }
  await browser.close();
  return out;
}
