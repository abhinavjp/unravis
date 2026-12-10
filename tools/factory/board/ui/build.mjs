import fs from 'node:fs';

const read = (name) => fs.readFileSync(new URL(name, import.meta.url), 'utf8');
const fonts = read('fonts.css').replace(/url\((font-[^)]+\.woff2)\)/gu,
  (_, name) => `url(data:font/woff2;base64,${fs.readFileSync(new URL(name, import.meta.url)).toString('base64')})`);
const scripts = ['bootstrap.js', 'core.js', 'views.js', 'approve.js', 'live.js', 'app.js']
  .map(read).join('\n');
let html = read('template.html');
html = html.replace('<link rel="stylesheet" href="fonts.css">', () => `<style>\n${fonts}\n</style>`);
html = html.replace('<link rel="stylesheet" href="board.css">', () => `<style>\n${read('board.css')}\n</style>`);
html = html.replace('<script src="app.js"></script>', () => `<script>\n${scripts}\n</script>`);
fs.writeFileSync(new URL('index.html', import.meta.url), html.replace(/\r\n/gu, '\n'));
