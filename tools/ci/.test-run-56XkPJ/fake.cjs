
const fs = require('node:fs'), path = require('node:path');
if (/^lock helper(?:\.exe)?$/.test(path.basename(process.execPath))) {
 const a = process.argv.slice(1);
 a[0]=path.basename(a[0]);
 fs.appendFileSync(process.env.EXCLUSIVE_LOG,JSON.stringify(a)+'\n');
 if(process.env.LOCK_BUSY) process.exit(75);
 const sep=a.indexOf('--');
 const r=require('node:child_process').spawnSync(a[sep+1],a.slice(sep+2),{stdio:'inherit'});
 process.exit(r.status ?? 2);
}
if (/^go(?:\.exe)?$/.test(path.basename(process.execPath)) || process.argv[1] === __filename) {
 const a = process.argv.slice(process.argv[1] === __filename ? 2 : 1);
 a[0]=path.basename(a[0]);
 fs.appendFileSync(process.env.ARG_LOG, JSON.stringify(a)+'\n');
 if(a.includes('-list')) {
  if(process.env.LIST_FAIL) { console.error('listing exploded'); process.exit(1); }
  if(!process.env.LIST_EMPTY) console.log('TestD\nTestA\nTestC\nTestB\nExampleX\nFuzzY\nBenchmarkNo\nok m/split 1s'); process.exit(0);
 }
 const cover = a.find(x=>x.startsWith('-coverprofile='));
 if(cover) fs.writeFileSync(cover.slice(14), 'mode: set\nm/file.go:1.1,2.1 1 1\n');
 console.log('unchanged stdout'); console.error('unchanged stderr');
 const regex = a[a.indexOf('-run')+1];
 process.exit(process.env.PART_FAIL && a.includes('-run') ? (regex.includes('ExampleX') ? 7 : 9) : a.includes('m/fail') ? 7 : a.includes('m/later') ? 9 : 0);
}
