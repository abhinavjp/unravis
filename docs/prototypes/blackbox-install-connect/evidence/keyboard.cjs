// Keyboard-only run: Tab order on the SQL step, focus visibility, Enter on a summary, Esc for the leave question.
const { chromium } = require((process.env.PW || 'D:/Scratch/us-run/node_modules') + '/playwright-core');
const path = require('path'), fs = require('fs');
const root = path.resolve(__dirname, '..'); const tag = process.argv[2] || 'run';
const out = path.join(__dirname, tag); fs.mkdirSync(out, { recursive: true });
(async () => {
  const b = await chromium.launch(); const p = await b.newPage({ viewport: { width: 1280, height: 720 } });
  await p.goto('file:///' + root.replace(/\\/g, '/') + '/index.html');
  const order = [];
  for (let i = 0; i < 30; i++) {
    await p.keyboard.press('Tab');
    order.push(await p.evaluate(() => { const e = document.activeElement; const s = getComputedStyle(e); const r = e.getBoundingClientRect(); const pop = document.querySelector('.pop').getBoundingClientRect();
      return { el: (e.id || e.getAttribute('aria-label') || e.textContent || e.tagName).trim().slice(0, 40), outline: s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) > 0, inPop: r.top >= pop.top && r.bottom <= pop.bottom + 1, visible: r.top >= pop.top && r.bottom <= document.querySelector('.shell-foot').getBoundingClientRect().bottom }; }));
  }
  // Enter on SQL summary opens it; focus stays on the summary
  await p.focus('#sqlconn summary'); await p.keyboard.press('Enter');
  const opened = await p.evaluate(() => document.querySelector('#sqlconn').open);
  const focusKept = await p.evaluate(() => document.activeElement.tagName);
  await p.keyboard.press('Escape'); const leave1 = await p.evaluate(() => !document.querySelector('#leave').classList.contains('hide'));
  await p.keyboard.press('Escape'); const leave2 = await p.evaluate(() => !document.querySelector('#leave').classList.contains('hide'));
  const res = { opened, focusKept, escOpensLeave: leave1, escAgainCloses: !leave2, noOutline: order.filter(o => !o.outline).map(o => o.el), notVisible: order.filter(o => !o.visible).map(o => o.el), order: order.map(o => o.el) };
  fs.writeFileSync(path.join(out, 'keyboard.json'), JSON.stringify(res, null, 1)); console.log(JSON.stringify(res).slice(0, 900));
  await b.close();
})();
