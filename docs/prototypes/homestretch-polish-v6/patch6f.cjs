const fs = require('fs');
process.chdir(__dirname + '/src');
let s = fs.readFileSync('app.js', 'utf8');
const pairs = [
  ["${esc(branch)}</a> failed ${esc(rel(finished.end || finished.start))}${again ? `, <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking</a>` : reason ? ` (${esc(reason)})` : ''}`;",
   "${esc(branch)}</a>${again ? `: <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking</a>` : ` failed ${esc(rel(finished.end || finished.start))}${reason ? ` (${esc(reason)})` : ''}`}`;"],
  [" passed its release check' : ' on the feed'}` : 'rc unknown'}, ${stable", " verified' : ' on the feed'}` : 'rc unknown'}, ${stable"],
  ["<p class=\"muted\"${stable?.status === 'ok' ? '' : ' title=\"The stable feed could not be reached from this PC, so its version is not known here.\"'}>",
   "<p class=\"muted\" title=\"Verified means the release's own smoke test passed. It says nothing about code checks on that commit.${stable?.status === 'ok' ? '' : ' The stable feed could not be reached from this PC, so its version is not known here.'}\">"],
];
for (const [a, b] of pairs) {
  const n = s.split(a).length - 1;
  if (n !== 1) { console.error('MATCH', n, a.slice(0, 60)); process.exit(1); }
  s = s.replace(a, () => b);
}
fs.writeFileSync('app.js', s);
console.log('ok');
