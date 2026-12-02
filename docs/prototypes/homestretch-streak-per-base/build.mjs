// Builds ONE standalone HTML file from the real UI files in ./src plus the captured live data in ./capture.
// Usage: node build.mjs   ->  homestretch-streak-per-base-prototype.html
import fs from 'node:fs';
import path from 'node:path';
const here = path.dirname(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'));
const rd = (f) => fs.readFileSync(path.join(here, f), 'utf8');
const cap = (f) => JSON.parse(rd('capture/' + f));
const runs = {};
for (const f of fs.readdirSync(path.join(here, 'capture'))) {
  const m = /^run-(.+)\.json$/.exec(f); if (m) runs[m[1]] = cap(f);
}
const F = { ...Object.fromEntries(['projects', 'overview', 'runs', 'machines', 'queue', 'policy', 'holds', 'activity', 'snapshot'].map((k) => [k, cap(k + '.json')])), runDetail: runs, log: { title: '' } };
let html = rd('src/index.html');
const font = (f) => 'data:font/woff2;base64,' + fs.readFileSync(path.join(here, 'src', f)).toString('base64');
const fonts = rd('src/fonts.css').split('\n').filter((l) => /IBM Plex/.test(l)).join('\n').replace(/url\((font-[^)]+\.woff2)\)/g, (_, f) => `url(${font(f)})`);
const inlineCss = (href) => (href === 'fonts.css' ? fonts : rd('src/' + href));
html = html.replace(/<link rel="stylesheet" href="([^"]+)">/g, (_, h) => `<style data-src="${h}">\n${inlineCss(h)}\n</style>`);
html = html.replace(/<link rel="icon" id="fav"[^>]*>/, '<link rel="icon" id="fav" href="data:,">').replace(/<link rel="icon" type="image\/x-icon"[^>]*>\n?/, '');
const fixtures = `<script>window.__FIXTURES__=${JSON.stringify(F).replace(/</g, '\u003c')};</script>\n<script>\n${rd('shim.js')}\n</script>`;
html = html.replace(/<script src="appearance-boot.js"><\/script>/, (m) => fixtures + `\n<script data-src="appearance-boot.js">\n${rd('src/appearance-boot.js')}\n</script>`);
html = html.replace(/<script src="([^"]+)"><\/script>/g, (_, s) => `<script data-src="${s}">\n${rd('src/' + s).replace(/<\/script/g, '<\/script')}\n</script>`);
html = html.replace('<title>Homestretch</title>', '<title>Homestretch streak per branch PROTOTYPE (real data, nothing is changed)</title>');
html = html.replace(/favicon-(passed|failed|running)\.svg/g, (file) =>
  'data:image/svg+xml;base64,' + fs.readFileSync(path.join(here, 'src', file)).toString('base64'));
fs.writeFileSync(path.join(here, 'homestretch-streak-per-base-prototype.html'), html);
console.log('wrote', html.length, 'bytes');
