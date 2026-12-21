// Interaction verification for the create-case prototype. Run: PW_CHROMIUM=<chrome.exe> node verify.mjs
// Playwright is taken from the repo's e2e folder. Writes results.json and shots/.
import {createRequire} from 'module';import {writeFileSync} from 'fs';import {fileURLToPath} from 'url';import path from 'path';
const here=path.dirname(fileURLToPath(import.meta.url));
const rq=createRequire('D:/Projects/api-audit-explorer/tools/e2e/package.json');const {chromium}=rq('playwright-core');
const URL='file:///'+path.resolve(here,'../index.html').replace(/\\/g,'/');
const VPS=[[1920,1080],[1536,864],[1366,768],[1280,720]],THEMES=['dark','light'];
const STATES=['name-empty','name-error','name-filled','name-key','name-resumed','src-list','src-loading','src-found','src-none','src-fail','src-other','src-mongo','src-redis','src-added','rev-empty','rev-ready','rev-blocked','rev-making','rev-fail','rev-done','leave'];
const b=await chromium.launch({executablePath:process.env.PW_CHROMIUM,channel:process.env.PW_CHROMIUM?undefined:'chrome'});
const out={url:URL,date:new Date().toISOString(),metrics:[],journeys:[],failures:[]};
const fail=(m)=>{out.failures.push(m);console.log('FAIL',m)};
const probe=()=>{const vw=innerWidth,vh=innerHeight;const res={};
 res.pageOverflowY=document.documentElement.scrollHeight-vh;res.pageOverflowX=document.documentElement.scrollWidth-vw;
 const sc=[...document.querySelectorAll('*')].filter(e=>{const s=getComputedStyle(e);return /(auto|scroll)/.test(s.overflowY)&&e.scrollHeight>e.clientHeight+1&&e.clientHeight>0&&!e.closest('details.proto:not([open])')});
 res.scrollers=sc.map(e=>e.className||e.id||e.tagName);
 res.nested=sc.some(a=>sc.some(c=>c!==a&&a.contains(c)));
 const vis=e=>e&&e.offsetParent!==null||e&&getComputedStyle(e).position==='fixed';
 const btn=id=>{const e=document.getElementById(id);if(!e||!vis(e))return null;const r=e.getBoundingClientRect();return r.top>=0&&r.bottom<=vh&&r.left>=0&&r.right<=vw};
 res.nextInView=btn('nextBtn');res.backInView=btn('backBtn');
 const clip=[...document.querySelectorAll('.card *')].filter(e=>{if(!e.offsetParent||e.closest('details.proto')||e.closest('.dbody'))return false;const r=e.getBoundingClientRect();const p=e.closest('.body');if(!p)return false;const pr=p.getBoundingClientRect();return r.width>0&&r.right>pr.right+1});
 res.clippedRight=clip.slice(0,3).map(e=>e.tagName+'.'+e.className);
 // contrast AA
 const lum=c=>{const [r,g,bb]=c.map(v=>{v/=255;return v<=.03928?v/12.92:((v+.055)/1.055)**2.4});return .2126*r+.7152*g+.0722*bb};
 const parse=s=>{const m=s.match(/rgba?\(([^)]+)\)/);if(!m)return null;const p=m[1].split(',').map(Number);return {c:p.slice(0,3),a:p[3]===undefined?1:p[3]}};
 const bg=e=>{for(;e;e=e.parentElement){const p=parse(getComputedStyle(e).backgroundColor);if(p&&p.a>0.95)return p.c}return [255,255,255]};
 const low=[];for(const e of document.querySelectorAll('.card *,header *,.top *')){if(!e.offsetParent||e.closest('details.proto')||e.children.length)continue;const t=(e.textContent||'').trim();if(!t||e.disabled)continue;const s=getComputedStyle(e);const f=parse(s.color);if(!f)continue;const B=bg(e);const L1=lum(f.c),L2=lum(B);const cr=(Math.max(L1,L2)+.05)/(Math.min(L1,L2)+.05);const big=parseFloat(s.fontSize)>=18.66||(parseFloat(s.fontSize)>=14&&+s.fontWeight>=700);if(cr<(big?3:4.5)&&e.getAttribute('aria-disabled')!=='true')low.push(t.slice(0,24)+' '+cr.toFixed(2))}
 res.lowContrast=[...new Set(low)].slice(0,6);
 res.smallText=[...new Set([...document.querySelectorAll('.card *')].filter(e=>e.offsetParent&&!e.children.length&&(e.textContent||'').trim()&&parseFloat(getComputedStyle(e).fontSize)<12).map(e=>e.className||e.tagName))].slice(0,4);
 const unl=[...document.querySelectorAll('.card input,.card select,.card textarea')].filter(e=>e.offsetParent&&e.type!=='hidden'&&!e.labels?.length&&!e.getAttribute('aria-label')&&!e.getAttribute('aria-labelledby')).map(e=>e.id||e.name||e.type);
 res.unlabelled=unl;return res};
const jump=(p,k)=>p.evaluate(k=>{document.querySelector('details.proto').open=true;document.querySelector(`[data-s="${k}"]`).click();document.querySelector('details.proto').open=false},k);
for(const th of THEMES)for(const [w,h] of VPS){
 const ctx=await b.newContext({viewport:{width:w,height:h},colorScheme:th});const p=await ctx.newPage();const errs=[];p.on('pageerror',e=>errs.push(e.message));
 await p.goto(URL);await p.evaluate(t=>document.documentElement.dataset.theme=t,th);
 for(const s of STATES){await jump(p,s);await p.waitForTimeout(60);const m=await p.evaluate(probe);m.vp=`${w}x${h}`;m.theme=th;m.state=s;out.metrics.push(m);
  if(m.pageOverflowY>0||m.pageOverflowX>0)fail(`${m.vp} ${th} ${s}: page overflow y${m.pageOverflowY} x${m.pageOverflowX}`);
  if(m.nested)fail(`${m.vp} ${th} ${s}: nested scrollers ${m.scrollers}`);
  if(m.nextInView===false||m.backInView===false)fail(`${m.vp} ${th} ${s}: primary button out of view`);
  if(m.clippedRight.length)fail(`${m.vp} ${th} ${s}: content clipped right ${m.clippedRight}`);
  if(m.lowContrast.length)fail(`${m.vp} ${th} ${s}: contrast ${m.lowContrast}`);
  if(m.unlabelled.length)fail(`${m.vp} ${th} ${s}: unlabelled controls ${m.unlabelled}`);
  if(h<=768&&['src-list','src-found','src-mongo','src-added','rev-ready','name-key'].includes(s))await p.screenshot({path:path.join(here,'shots',`${w}x${h}-${th}-${s}.png`)});}
 // journey 1: real clicks, long content, resize mid-flow, data preserved
 await p.goto(URL);await p.evaluate(t=>document.documentElement.dataset.theme=t,th);
 const J={vp:`${w}x${h}`,theme:th,steps:[]};const ok=(n,v)=>{J.steps.push([n,!!v]);if(!v)fail(`${J.vp} ${th} journey: ${n}`)};
 const long=('Payroll-incident-'+'very-long-case-name-'.repeat(6)).slice(0,80);
 await p.fill('#title',long);ok('long name accepted',(await p.inputValue('#title'))===long);
 await p.fill('#title',long+'x');await p.click('#title');await p.press('#title','Tab');ok('81 characters shows a plain error',await p.isVisible('#titleErr'));await p.fill('#title',long);
await p.click('#nextBtn');ok('reaches Sources',await p.isVisible('#v-sources'));
 await p.click('[data-tile=sql]');await p.fill('#sqlcs,#addForm input[name=server],#addForm input >> nth=0','sql1').catch(()=>{});
 const before=await p.evaluate(()=>[...document.querySelectorAll('#addForm input')].map(i=>i.value));
 await p.setViewportSize({width:1280,height:720});await p.waitForTimeout(150);await p.setViewportSize({width:w,height:h});
 const after=await p.evaluate(()=>[...document.querySelectorAll('#addForm input')].map(i=>i.value));
 ok('form data kept after resize',JSON.stringify(before)===JSON.stringify(after));
 await p.keyboard.press('Escape');await p.waitForTimeout(80);
 await p.click('#backBtn');ok('title kept after Back',(await p.inputValue('#title'))===long);
 const m=await p.evaluate(probe);if(m.pageOverflowY>0||m.nested)fail(`${J.vp} ${th} long title: overflow ${m.pageOverflowY} nested ${m.nested}`);
 out.journeys.push(J);out.pageErrors=(out.pageErrors||[]).concat(errs);await ctx.close();
}
// keyboard-only run at 1366x768 dark
{const ctx=await b.newContext({viewport:{width:1366,height:768},colorScheme:'dark'});const p=await ctx.newPage();await p.goto(URL);
 const K={steps:[]};const ok=(n,v)=>{K.steps.push([n,!!v]);if(!v)fail('keyboard: '+n)};
 const focusInfo=()=>p.evaluate(()=>{const e=document.activeElement;if(!e||e===document.body)return {tag:'BODY'};const s=getComputedStyle(e);const vis=(s.outlineStyle!=='none'&&parseFloat(s.outlineWidth)>0)||(s.boxShadow&&s.boxShadow!=='none');return {tag:e.tagName,id:e.id,txt:(e.textContent||e.value||'').trim().slice(0,20),vis}});
 let seen=0,noRing=[];for(let i=0;i<40;i++){await p.keyboard.press('Tab');const f=await focusInfo();if(f.tag==='BODY')continue;seen++;if(!f.vis)noRing.push(f.id||f.txt||f.tag)}
 ok('Tab reaches controls ('+seen+')',seen>10);ok('every focused control shows a focus ring '+JSON.stringify(noRing.slice(0,5)),noRing.length===0);
 await p.focus('#title');await p.keyboard.type('Keyboard case');await p.keyboard.press('Enter');await p.waitForTimeout(100);ok('Enter in name goes to Sources',await p.isVisible('#v-sources'));
 await p.focus('[data-tile=sql]');await p.keyboard.press('Enter');await p.waitForTimeout(100);ok('Enter opens SQL tile',await p.isVisible('#addForm'));
 await p.keyboard.press('Escape');await p.waitForTimeout(100);const f=await focusInfo();ok('Esc closes form and returns focus to the tile '+JSON.stringify(f),f.tag!=='BODY');
 await p.focus('[data-tile=sql]');await p.keyboard.press('Enter');await p.waitForTimeout(100);let f2=await focusInfo();ok('opening a form moves focus into it '+JSON.stringify(f2),['INPUT','TEXTAREA','SELECT'].includes(f2.tag));
 await p.selectOption('#auth','sql');await p.fill('#pw','S3cret-Pw-123');await p.click('[data-act=test]').catch(()=>{});await p.waitForTimeout(100);
 ok('typed password is never in the page markup',!(await p.content()).includes('S3cret-Pw-123'));
 ok('value still held in the field',(await p.inputValue('#pw'))==='S3cret-Pw-123');
 await p.keyboard.press('Escape');await p.waitForTimeout(100);
 await p.click('#leaveBtn');await p.waitForTimeout(100);let f3=await focusInfo();ok('Leave dialog takes focus '+JSON.stringify(f3),f3.id==='keepBtn');
 for(let i=0;i<5;i++)await p.keyboard.press('Tab');const inDlg=await p.evaluate(()=>!!document.activeElement.closest('.dlg'));ok('Tab stays inside the Leave dialog',inDlg);
 await p.keyboard.press('Escape');await p.waitForTimeout(100);
 await p.click('#backBtn');await p.fill('#title','');await p.keyboard.press('Tab');
 ok('Next is aria-disabled, not removed from the tab order, when the name is empty',await p.evaluate(()=>{const b=document.getElementById('nextBtn');return b.getAttribute('aria-disabled')==='true'&&!b.disabled}));
 ok('active step has aria-current',await p.evaluate(()=>!!document.querySelector('.stp[aria-current=step]')));
 out.keyboard=K;await ctx.close()}
await b.close();writeFileSync(path.join(here,'results.json'),JSON.stringify(out,null,1));
console.log('metrics',out.metrics.length,'failures',out.failures.length,'pageErrors',(out.pageErrors||[]).length);
