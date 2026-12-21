// Regression for review round findings (blank names, stale boxes, unread paste on Skip, aria marks, focus).
const { chromium } = require('D:/Scratch/us-run/node_modules/playwright-core');const path=require('path');
const url='file:///'+path.resolve(__dirname,'..').replace(/\\/g,'/')+'/index.html';
(async()=>{const b=await chromium.launch();const r={};const errs=[];
const fresh=async()=>{const p=await b.newPage({viewport:{width:1280,height:720}});p.on('pageerror',e=>errs.push(e.message));await p.goto(url);return p};
let p=await fresh();await p.click('#sqlconn summary');await p.fill('#server','   ');await p.click('#test');r.blankName=await p.textContent('#sqlres');await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.fill('#server','a');await p.click('#test');await p.waitForTimeout(1100);r.okShown=!(await p.evaluate(()=>document.querySelector('#sqlres').classList.contains('hide')));await p.fill('#server','ab');r.boxHiddenAfterEdit=await p.evaluate(()=>document.querySelector('#sqlres').classList.contains('hide'));await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.click('input[data-g=mode][value=paste] >> xpath=..');await p.fill('#cs','Server=abc;User Id=u');await p.click('#defaults');r.skipWarnsUnread=/did not read it/.test(await p.textContent('#skipwarn'));await p.click('#defaults');r.reviewUnread=await p.textContent('#rvsql');await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.click('input[data-g=mode][value=paste] >> xpath=..');await p.fill('#cs','Server=abc;User Id=u;Password=p');await p.click('#fill');r.focusAfterPaste=await p.evaluate(()=>document.activeElement.id);await p.close();
p=await fresh();await p.click('#sqlconn summary');await p.fill('#server','a');await p.click('.proto [data-pg=res][data-v=pw]');await p.click('#test');await p.waitForTimeout(150);r.progressRole=await p.getAttribute('#sqlres','role');r.focusDuringTest=await p.evaluate(()=>document.activeElement.id);await p.waitForTimeout(1100);
r.invalidAfterPw=await p.evaluate(()=>[...document.querySelectorAll('[aria-invalid=true]')].map(e=>e.id));await p.close();
p=await fresh();await p.fill('#server','alpha').catch(()=>{});await p.click('#sqlconn summary');await p.fill('#server','alpha');await p.click('#next');await p.click('[data-rail="2"]').catch(()=>{});await p.click('#next').catch(()=>{});
r.warnGoneOnReturn=await p.evaluate(()=>!document.getElementById('skipwarn'));
r.changeLabels=await p.evaluate(()=>[...document.querySelectorAll('#st-review [data-goto]')].map(x=>x.getAttribute('aria-label')));
r.errs=errs;console.log(JSON.stringify(r,null,1));await b.close()})();
