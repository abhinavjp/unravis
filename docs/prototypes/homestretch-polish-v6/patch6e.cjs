const fs = require('fs');
process.chdir(__dirname + '/src');
let s = fs.readFileSync('app.js', 'utf8');
const pairs = [
  ["<td class=\"hide-s since\">${red ? `<b>${red.sure ? '' : '≥ '}${esc(dur(Date.now() - ts(red.since)))}</b>` : ''}</td>",
   "<td class=\"hide-s since\">${red ? `<b>${red.sure ? '' : '≥ '}${esc(dur(Date.now() - ts(red.since)))}</b>` : state === 'running' && b.finished && norm(b.finished.status) === 'failed' ? `<span class=\"muted\">failed ${esc(rel(b.finished.end || b.finished.start))}</span>` : ''}</td>"],
  ["${candidate?.verify === 'passed' ? ' verified' : ' on the feed'}` : 'rc unknown'}, ${stable",
   "${candidate?.verify === 'passed' ? ' passed its release check' : ' on the feed'}` : 'rc unknown'}, ${stable"],
];
for (const [a, b] of pairs) {
  const n = s.split(a).length - 1;
  if (n !== 1) { console.error('MATCH', n, a.slice(0, 60)); process.exit(1); }
  s = s.replace(a, () => b);
}
fs.writeFileSync('app.js', s);
console.log('ok');
