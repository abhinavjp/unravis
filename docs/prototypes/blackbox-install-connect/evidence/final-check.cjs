// Final regression script for the findings of review round 1-3 (run after the last change).
const { chromium } = require('D:/Scratch/us-run/node_modules/playwright-core');const path=require('path');
(async()=>{const b=await chromium.launch();const p=await b.newPage({viewport:{width:1366,height:768}});const errs=[];p.on('pageerror',e=>errs.push(e.message));
await p.goto('file:///'+path.resolve(__dirname,'..').replace(/\\/g,'/')+'/index.html');const r={};
await p.click('#mongo summary');await p.fill('#maddr','dbhost:27017');await p.fill('#mu','u');
await p.click('#next');await p.click('#next');r.reviewMongo=await p.textContent('#rvmongo');r.focusAfterNext=await p.evaluate(()=>document.activeElement.id);
await p.click('#back').catch(()=>{});
await p.evaluate(()=>{});await p.goto('file:///'+path.resolve(__dirname,'..').replace(/\\/g,'/')+'/index.html');
await p.click('#sqlconn summary');await p.fill('#server','x'.repeat(2000));await p.click('#next');r.skipWarnThenEdit=await p.evaluate(()=>!!document.getElementById('skipwarn'));await p.fill('#server','other');r.warnClearedOnEdit=await p.evaluate(()=>!document.getElementById('skipwarn'));
await p.click('input[data-g=mode][value=paste] >> xpath=..');await p.fill('#cs','Server='+'h'.repeat(2000)+';User Id=a;Password=b');await p.click('#fill');
r.sidewaysScroll=await p.evaluate(()=>{const s=document.querySelector('.shell-body');return s.scrollWidth>s.clientWidth+1});
await p.click('#defaults');await p.click('#next');await p.waitForTimeout(1200);r.focusAfterPlace=await p.evaluate(()=>document.activeElement.id||document.activeElement.tagName);r.errs=errs;
console.log(JSON.stringify(r));await b.close()})();
