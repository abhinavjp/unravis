// Regression for review rounds 1-2 of spec v2.0 (stale test result, double click, unread paste, focus, Esc after place).
const { chromium } = require('D:/Scratch/us-run/node_modules/playwright-core');const path=require('path');
const url='file:///'+path.resolve(__dirname,'..').replace(/\\/g,'/')+'/index.html';
(async()=>{const b=await chromium.launch();const r={};const errs=[];
const fresh=async()=>{const p=await b.newPage({viewport:{width:1280,height:720}});p.on('pageerror',e=>errs.push(e.message));await p.goto(url);return p};
let p=await fresh();
await p.click('#sqlconn summary');await p.fill('#server','alpha');await p.click('#test');await p.fill('#server','beta');await p.waitForTimeout(1200);
r.staleDiscarded=(await p.textContent('#sqlsum'))==='Not checked yet';await p.close();
p=await fresh();await p.dblclick('#next');r.doubleClickOneStep=(await p.textContent('#eyebrow')).includes('step 5');await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.click('input[data-g=mode][value=paste] >> xpath=..');await p.fill('#cs','Server=db1;User Id=sa;Password=x');await p.click('#next');
r.unreadPasteWarns=/did not read it/.test(await p.textContent('#skipwarn'));await p.close();
p=await fresh();await p.focus('#next');await p.keyboard.press('Enter');r.focusFirstStep=await p.evaluate(()=>document.activeElement.id);await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.fill('#server','a');await p.focus('#test');await p.keyboard.press('Enter');await p.waitForTimeout(1200);r.focusAfterCheck=await p.evaluate(()=>document.activeElement.id);await p.close();
p=await fresh();await p.click('#defaults');await p.click('#next');await p.waitForTimeout(1300);await p.keyboard.press('Escape');r.escAfterPlaceNoQuestion=await p.evaluate(()=>document.querySelector('#leave').classList.contains('hide'));
await p.click('[data-rail="3"]').catch(()=>{});r.railAfterPlaceIgnored=(await p.textContent('#ttl'))==='Placed';await p.close();
p=await fresh();await p.click('#mongo summary');await p.fill('#maddr','dbhost:27017');await p.click('#defaults');r.reviewMongo=await p.textContent('#rvmongo');
r.errs=errs;console.log(JSON.stringify(r,null,1));await b.close()})();
