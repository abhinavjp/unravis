const fs=require('fs');
function sub(file,a,b){let t=fs.readFileSync(file,'utf8');if(!t.includes(a)){console.error('MISS',file,a.slice(0,60));process.exit(1)}t=t.replace(a,b);fs.writeFileSync(file,t)}
// V02: carry channel into dialog
sub('app.js',"b.onclick = () => dialog(b.dataset.dlg, b.dataset.v); });","b.onclick = () => dialog(b.dataset.dlg, b.dataset.v, b.dataset.ch); });");
sub('app.js',"function dialog(kind, v) {","function dialog(kind, v, ch = 'rc') {");
sub('app.js',"-Channel rc -KeyFile <your key file> -Block ${v}`","-Channel ${ch === 'stable' ? 'stable' : 'rc'} -KeyFile <your key file> -Block ${v}`");
sub('app.js',"'Withdraw ' + esc(v)","'Withdraw ' + esc(v) + (ch === 'stable' ? ' from stable' : ' from rc')");
sub('app.js','`data-dlg="withdraw" data-v="${esc(f.version)}"`','`data-dlg="withdraw" data-v="${esc(f.version)}" data-ch="${esc(name)}"`');
// V13: view release link on lane
sub('app.js','<div class="btns">${name === \'rc\' ? laterBtn','<div class="btns"><a class="btn sm" href="#/releases?v=${encodeURIComponent(f.version)}">View release</a>${name === \'rc\' ? laterBtn');
// V03: feed cell uses the release's own channel feed
sub('app.js',"${cur.onFeed ? 'Yes' : feeds.some((f) => f.status === 'ok') ? 'No' : 'Unknown'}","${(() => { const cf = feeds.find((f) => f.channel === (cur.channel || 'rc')); return cur.onFeed ? 'Yes' : cf && cf.status === 'ok' ? 'No' : `Unknown (${esc(cur.channel || 'rc')} feed not reachable)`; })()}");
// V04: one run per PR per workflow; label
sub('app.js',"const previous = latestPulls.get(r.pr);\n    if (!previous || ts(r.start) > ts(previous.start)) latestPulls.set(r.pr, r);","const key = `${r.pr}|${r.workflow}`; const previous = latestPulls.get(key);\n    if (!previous || ts(r.start) > ts(previous.start)) latestPulls.set(key, r);");
sub('app.js','Recent pushes to this branch, oldest first.','Recent checks on this branch, oldest first.');
sub('app.js','>Pushes</th>','>Recent checks</th>');
// V05: no regex hiding
sub('ops.js',"const noise = [], real = [];\n    for (const e of list) {\n      const sample = isTest(e) || testHolds.has(holdTarget(e.target)?.[1]);\n      (sample ? noise : real).push(e);\n    }","const noise = [], real = list;");
sub('ops.js',"`<p class=\"empty\">No real changes yet.${noise.length ? ' Test and demo entries are hidden below.' : ''}</p>`","'<p class=\"empty\">No recorded changes yet.</p>'");
