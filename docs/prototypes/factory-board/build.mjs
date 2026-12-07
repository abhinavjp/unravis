// Builds ONE standalone HTML file from ./src plus the captured real snapshot in ./capture/snapshot.json.
// Usage: node build.mjs  ->  factory-board-prototype.html
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const here = path.dirname(fileURLToPath(import.meta.url));
const rd = (f) => fs.readFileSync(path.join(here, f), 'utf8');
const snap = JSON.stringify(JSON.parse(rd('capture/snapshot.json'))).replace(/</g, '\\u003c');
const evid = JSON.stringify(JSON.parse(fs.readFileSync(path.join(here, '..', '..', 'factory', 'vision', 'evidence.json'), 'utf8'))).replace(/</g, '\\u003c');
let html = rd('src/index.html');
const font = (f) => 'data:font/woff2;base64,' + fs.readFileSync(path.join(here, 'src', f)).toString('base64');
const fonts = rd('src/fonts.css').replace(/url\((font-[^)]+\.woff2)\)/g, (_, f) => `url(${font(f)})`);
html = html.replace('<link rel="stylesheet" href="fonts.css">', () => `<style>\n${fonts}\n</style>`);
html = html.replace('<link rel="stylesheet" href="board.css">', () => `<style>\n${rd('src/board.css')}\n</style>`);
html = html.replace('<script src="app.js"></script>', () => `<script>window.__SNAPSHOT__=${snap};window.__EVIDENCE__=${evid};</script>\n<script>\n${rd('src/app.js')}\n</script>`);
html = html.replace('<title>Factory board</title>', '<title>Factory control centre PROTOTYPE (real data, frozen copy)</title>');
fs.writeFileSync(path.join(here, 'factory-board-prototype.html'), html);
console.log('wrote', html.length, 'bytes');
