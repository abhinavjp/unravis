// Evidence probe: drives the prototype at several viewports and both themes, records layout facts as JSON and screenshots.
// Run: node probe.cjs [round-tag]   (needs playwright-core; set PW=<node_modules dir>)
const { chromium } = require((process.env.PW || 'D:/Scratch/us-run/node_modules') + '/playwright-core');
const fs = require('fs'), path = require('path');
const root = path.resolve(__dirname, '..');
const tag = process.argv[2] || 'run';
const out = path.join(__dirname, tag); fs.mkdirSync(out, { recursive: true });
const VP = [[1920, 1080], [1536, 864], [1366, 768], [1280, 720]];
const LONG = 'very-long-server-name-for-the-production-database-cluster-01.eu-west.corp.example-company.internal,14330';
const facts = [];
(async () => {
  const b = await chromium.launch();
  for (const [w, h] of VP) for (const theme of ['dark', 'light']) {
    const p = await b.newPage({ viewport: { width: w, height: h } });
    const errs = []; p.on('pageerror', e => errs.push(e.message)); p.on('console', m => m.type() === 'error' && errs.push(m.text()));
    await p.goto('file:///' + root.replace(/\\/g, '/') + '/index.html');
    await p.evaluate(t => document.documentElement.setAttribute('data-theme', t), theme); await p.waitForTimeout(500);
    const name = (s) => `${w}x${h}-${theme}-${s}`;
    const measure = async (state) => {
      const m = await p.evaluate(() => {
        const pop = document.querySelector('.pop'), body = document.querySelector('.shell-body'), foot = document.querySelector('.shell-foot'), r = pop.getBoundingClientRect(), fr = foot.getBoundingClientRect();
        const scrollers = [...document.querySelectorAll('.pop *')].filter(e => { const s = getComputedStyle(e); return (s.overflowY === 'auto' || s.overflowY === 'scroll') && e.scrollHeight > e.clientHeight + 1; }).map(e => e.className || e.tagName);
        const clipped = [...document.querySelectorAll('.pop button,.pop input,.pop summary')].filter(e => { const q = e.getBoundingClientRect(); return q.width && (q.right > r.right + 1 || q.left < r.left - 1); }).length;
        return { popTop: Math.round(r.top), popBottom: Math.round(r.bottom), popH: Math.round(r.height), vh: innerHeight, footVisible: fr.bottom <= innerHeight + 1 && fr.top >= 0, bodyScrollH: body.scrollHeight, bodyClientH: body.clientHeight, scrollers, clipped, hOverflow: document.documentElement.scrollWidth > innerWidth };
      });
      facts.push({ w, h, theme, state, ...m });
    };
    await measure('sql-start'); await p.screenshot({ path: path.join(out, name('1-sql-start') + '.png') });
    await p.click('#sqlconn summary'); await measure('sql-connection-open'); await p.screenshot({ path: path.join(out, name('1b-sql-connection-open') + '.png') });
    // typed content, long server name, sign-in
    await p.fill('#server', LONG); await p.click('input[data-g=auth][value=sql] >> xpath=..').catch(() => {});
    await p.fill('#u', 'service_account_with_long_name'); await p.fill('#p', 'x');
    await p.click('#mongo summary'); await measure('sql-mongo-open'); await p.screenshot({ path: path.join(out, name('2-sql-mongo-open') + '.png') });
    // failure state
    await p.click('#sqlconn summary'); await p.click('.proto [data-pg=res][data-v=cert]'); await p.click('#test'); await p.waitForTimeout(1100); await measure('sql-cert-error');
    await p.screenshot({ path: path.join(out, name('3-cert-error') + '.png') });
    // resize mid-flow: values must stay
    await p.setViewportSize({ width: 1280, height: 720 }); await p.setViewportSize({ width: w, height: h });
    const kept = await p.evaluate(() => ({ s: document.querySelector('#server').value.length, u: document.querySelector('#u').value }));
    facts.push({ w, h, theme, state: 'resize-keeps-data', ok: kept.s > 50 && kept.u.length > 5 });
    await p.click('#defaults'); await measure('review'); await p.screenshot({ path: path.join(out, name('4-review') + '.png') });
    facts.push({ w, h, theme, state: 'console-errors', errs });
    await p.close();
  }
  await b.close();
  fs.writeFileSync(path.join(out, 'facts.json'), JSON.stringify(facts, null, 1));
  const bad = facts.filter(f => f.state !== 'console-errors' && f.state !== 'resize-keeps-data' ? (!f.footVisible || f.scrollers.length > 1 || f.clipped || f.hOverflow) : f.ok === false || (f.errs && f.errs.length));
  console.log('states', facts.length, 'problems', bad.length);
  for (const f of bad.slice(0, 40)) console.log(JSON.stringify(f));
})();
