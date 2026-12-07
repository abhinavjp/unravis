const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { folderOfFile } = loadTypeScript('src/lib/blackboxFolderPath.ts');

test('FID-12 DEV-3 the open-folder result names the folder, not the .json file', () => {
  assert.equal(folderOfFile('C:\\ProgramData\\Unravis\\snapshots\\snap-1.json'), 'C:\\ProgramData\\Unravis\\snapshots');
});
test('FID-12 DEV-3 a file in the drive root keeps the root slash', () => {
  assert.equal(folderOfFile('D:\\snap.json'), 'D:\\');
});
test('FID-12 DEV-3 a folder path is left as it is', () => {
  assert.equal(folderOfFile('C:\\ProgramData\\Unravis\\snapshots'), 'C:\\ProgramData\\Unravis\\snapshots');
});
test('FID-12 DEV-3 the run code uses the folder for r-open only', () => {
  const src = require('node:fs').readFileSync(require('node:path').join(__dirname, '..', 'src/lib/blackboxStatusRun.svelte.ts'), 'utf8');
  assert.match(src, /b\.key === 'r-open' \? folderOfFile\(path\) : path/);
  assert.match(src, /ok \? path : T\.pathFailed/);
});
