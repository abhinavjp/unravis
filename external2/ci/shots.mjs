// CI vehicle only (external2/shots, never merged). Photographs approved or waiting prototypes for a decision page.
// Reads external2/shots.json: [{ name, file, width, height, dark, clicks: [selector], full }] and writes <out>/<name>.png.
import { chromium } from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const [, , listFile, out] = process.argv;
const list = JSON.parse(fs.readFileSync(listFile, 'utf8'));
fs.mkdirSync(out, { recursive: true });
const browser = await chromium.launch();
const log = [];
for (const s of list) {
  const page = await browser.newPage({ viewport: { width: s.width || 1280, height: s.height || 800 }, colorScheme: s.dark ? 'dark' : 'light' });
  await page.goto(pathToFileURL(path.resolve(s.file)).href);
  await page.waitForLoadState('networkidle');
  for (const sel of s.clicks || []) { await page.locator(sel).first().click(); await page.waitForTimeout(250); }
  if (s.hover) { await page.locator(s.hover).first().hover(); await page.waitForTimeout(400); }
  await page.screenshot({ path: path.join(out, s.name + '.png'), fullPage: !!s.full });
  log.push(s.name);
  await page.close();
}
await browser.close();
fs.writeFileSync(path.join(out, 'shots.txt'), log.join('\n') + '\n');
console.log('shots: ' + log.length);
