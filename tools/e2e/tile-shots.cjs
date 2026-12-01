// Cuts the tall phone screenshots of the UI test gate into 390 x 1400 tiles a reviewer can read.
// A full-page 390 wide capture is often 6000 px tall; an image viewer shrinks it until the text is gone.
// Usage (from tools/e2e): node tile-shots.cjs [shotsDir] [outDir]
const { chromium } = require('playwright');
const fs = require('fs');
const path = require('path');

const src = path.resolve(process.argv[2] || path.join(__dirname, 'report', 'ui-shots'));
const out = path.resolve(process.argv[3] || path.join(__dirname, 'report', 'ui-tiles'));
const TILE = 1400;

(async () => {
  fs.mkdirSync(out, { recursive: true });
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 390, height: TILE } });
  const files = fs.readdirSync(src).filter((f) => /-390-.*\.png$/.test(f) && !/-light\.png$/.test(f));
  let n = 0;
  for (const f of files) {
    const data = fs.readFileSync(path.join(src, f)).toString('base64');
    await p.setContent(`<body style="margin:0;background:#000"><img id=i src="data:image/png;base64,${data}" style="display:block;width:390px">`);
    await p.waitForFunction(() => document.getElementById('i').complete);
    const h = await p.evaluate(() => document.getElementById('i').naturalHeight);
    for (let y = 0, k = 1; y < h; y += TILE, k++) {
      await p.screenshot({ path: path.join(out, f.replace('.png', `-p${k}.png`)), clip: { x: 0, y, width: 390, height: Math.min(TILE, h - y) }, fullPage: true });
      n++;
    }
  }
  await b.close();
  console.log(files.length + ' shots, ' + n + ' tiles in ' + out);
})();
