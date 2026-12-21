// Renders the same states from the previous spec version (before) and the current file (after) for BEFORE-AFTER.md.
import {createRequire} from 'module';import path from 'path';import {fileURLToPath} from 'url';
const here=path.dirname(fileURLToPath(import.meta.url));
const {chromium}=createRequire('D:/Projects/api-audit-explorer/tools/e2e/package.json')('playwright-core');
const b=await chromium.launch({executablePath:process.env.PW_CHROMIUM});
for(const [tag,file] of [['before',path.join(here,'before-after/_before.html')],['after',path.join(here,'../index.html')]])
 for(const [w,h] of [[1280,720]]){const p=await (await b.newContext({viewport:{width:w,height:h},colorScheme:'dark'})).newPage();await p.goto('file:///'+file.replace(/\\/g,'/'));
  for(const s of ['name-empty','src-list','src-mongo','rev-ready']){await p.evaluate(k=>{const d=document.querySelector('details.proto');d.open=true;document.querySelector(`[data-s="${k}"]`).click();d.open=false},s);await p.waitForTimeout(80);await p.screenshot({path:path.join(here,'before-after',`${s}-${tag}.png`)})}}
await b.close();
