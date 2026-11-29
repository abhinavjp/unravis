const { chromium } = require('playwright-core');
const URL='file:///D:/Projects/unravis-hs-v5/docs/prototypes/homestretch-machines-v9/homestretch-machines-v11-prototype.html#/machines';
let bad=0; const ok=(c,m)=>{console.log((c?'PASS ':'FAIL ')+m); if(!c) bad++;};
(async()=>{const b=await chromium.launch();
for (const [id,label] of [['pc-new','finish'],['pc-hold','hold'],['pc-drain','drain']]) {
  const p=await b.newPage({viewport:{width:1440,height:900}}); await p.goto(URL); await p.waitForTimeout(700);
  await p.selectOption('#protoSt','busy'); await p.waitForTimeout(600);
  const before=await p.locator('.mach').first().innerText();
  const nBefore=(before.match(/push|pr \d+/gi)||[]).length;
  await p.locator('[data-ops=modal-pause]').first().click(); await p.waitForTimeout(200);
  const optText=await p.locator('#'+id).evaluate(e=>e.closest('label,div').innerText);
  await p.locator('#'+id).check(); await p.locator('[data-ops=mp-go]').click(); await p.waitForTimeout(700);
  const t1=await p.locator('.mach').first().innerText();
  const stopped=/offline|not running|stopped/i.test(t1);
  console.log('--',label,'| option text:',optText.replace(/\s+/g,' ').slice(0,160));
  ok(!stopped,label+': machine is not offline right after click');
  ok((t1.match(/push|pr \d+/gi)||[]).length>=nBefore,label+': running jobs still listed ('+nBefore+' before)');
  if(label==='drain'){ await p.waitForTimeout(8800); const t2=await p.locator('.mach').first().innerText(); ok(/offline/i.test(t2),'drain: offline only after jobs finish (8 s in the prototype)'); }
  await p.close();
}
console.log(bad?'FAILED '+bad:'ALL PASS'); await b.close(); process.exit(bad?1:0);})();
