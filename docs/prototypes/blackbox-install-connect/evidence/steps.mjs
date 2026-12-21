// Drives the prototype into each state listed under "## States" in SPEC.md. Used by tools/prototypes/viewport-run.mjs.
const theme = async (p) => { const t = await p.evaluate(() => matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark'); await p.evaluate((x) => document.documentElement.setAttribute('data-theme', x), t); await p.waitForTimeout(450); };
const openSql = async (p) => { await p.click('#sqlconn summary'); };
const test = async (p, outcome) => { await p.click(`.proto [data-pg=res][data-v=${outcome}]`); await p.click('#test'); await p.waitForTimeout(1100); };
const typed = async (p) => { await openSql(p); await p.fill('#server', 'db01.corp.local,14330'); };
const remote = async (p) => { await p.click('#sqlconn summary'); await p.click('input[data-g=where][value=far] >> xpath=..'); await p.fill('#server', 'db01.corp.local,14330'); await p.fill('#u', 'svc'); await p.fill('#p', 'placeholder'); };
export const states = {
  'SQL step, nothing set': async (p) => { await theme(p); },
  'SQL connection open, typed details': async (p) => { await theme(p); await typed(p); },
  'SQL connection pasted and read': async (p) => { await theme(p); await openSql(p); await p.click('input[data-g=mode][value=paste] >> xpath=..'); await p.fill('#cs', 'Server=db01.corp.local,14330;User Id=svc;Password=x;Encrypt=false'); await p.click('#fill'); },
  'SQL check works': async (p) => { await theme(p); await remote(p); await test(p, 'ok'); },
  'SQL check wrong password': async (p) => { await theme(p); await remote(p); await test(p, 'pw'); },
  'SQL check cannot reach': async (p) => { await theme(p); await remote(p); await test(p, 'down'); },
  'SQL check certificate error': async (p) => { await theme(p); await remote(p); await test(p, 'cert'); },
  'MongoDB section open': async (p) => { await theme(p); await p.click('#mongo summary'); await p.fill('#maddr', 'db2.corp.local:27017'); },
  'Review': async (p) => { await theme(p); await remote(p); await p.click('#defaults'); },
  'Place needs administrator approval': async (p) => { await theme(p); await p.click('#defaults'); await p.click('.proto [data-pg=inst][data-v=admin]'); await p.click('#next'); await p.waitForTimeout(1200); },
  'Placed': async (p) => { await theme(p); await p.click('#defaults'); await p.click('#next'); await p.waitForTimeout(1200); },
};
