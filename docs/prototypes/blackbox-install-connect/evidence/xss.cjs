const { chromium } = require('D:/Scratch/us-run/node_modules/playwright-core');const path=require('path');
(async()=>{const b=await chromium.launch();const p=await b.newPage({viewport:{width:1366,height:768}});const errs=[];p.on('pageerror',e=>errs.push(e.message));
await p.goto('file:///'+path.resolve(__dirname,'..').replace(/\\/g,'/')+'/index.html');
await p.click('#mongo summary');await p.click('input[data-g=mmode][value=paste] >> xpath=..');
await p.fill('#mcs','mongodb://h:27017/?<img src=x onerror=window.PWN=1>=1');await p.click('#mfill');
const pwn=await p.evaluate(()=>!!window.PWN);
await p.click('input[data-g=mmode][value=paste] >> xpath=..');await p.fill('#mcs','mongodb://u%zz@h:1');await p.click('#mfill');const msg=await p.textContent('#mfillmsg');
// stale test: works then edit
await p.click('#sqlconn summary');await p.fill('#server','db1');await p.click('.proto [data-pg=res][data-v=ok]');await p.click('#test');await p.waitForTimeout(1100);
const okBefore=await p.textContent('#sqlsum');await p.fill('#server','db2');const after=await p.textContent('#sqlsum');
await p.click('#next');const focus=await p.evaluate(()=>document.activeElement.id);
console.log(JSON.stringify({xssRan:pwn,malformedMsg:msg,sumAfterOk:okBefore,sumAfterEdit:after,focusAfterNext:focus,errs}));await b.close()})();
