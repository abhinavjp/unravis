const fs = require('fs');
process.chdir(__dirname + '/src');
let s = fs.readFileSync('app.js', 'utf8');
const pairs = [
  ["'rc unknown'} · ${stable?.status", "'rc unknown'}, ${stable?.status"],
  ["'stable unknown'} · read ${rel(snap.at)}", "'stable unknown'}, read ${rel(snap.at)}"],
  ["`Advisory: ${sh.agree || 0} agree", "`${sh.agree || 0} agree"],
];
for (const [a, b] of pairs) {
  const n = s.split(a).length - 1;
  if (n !== 1) { console.error('MATCH', n, a.slice(0, 60)); process.exit(1); }
  s = s.replace(a, () => b);
}
fs.writeFileSync('app.js', s);
console.log('ok');
