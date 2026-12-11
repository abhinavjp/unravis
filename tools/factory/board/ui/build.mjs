import fs from 'node:fs';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { checkHash } from './verify.mjs';

// The approved source is the UI, not a reference for a second implementation.
const source = new URL('../../../../docs/prototypes/factory-board/src/', import.meta.url);
const prototype = new URL('../../../../docs/prototypes/factory-board/', import.meta.url);
const hash = spawnSync(process.execPath, [fileURLToPath(new URL('verify-hash.mjs', prototype))], {
  encoding: 'utf8', windowsHide: true,
});
const recorded = JSON.parse(fs.readFileSync(new URL('SOURCE.json', import.meta.url), 'utf8')).hash;
if (!checkHash(hash.stdout ?? '', hash.status, recorded)) throw new Error('Approved prototype hash mismatch');
const lf = (text) => text.replace(/\r\n/gu, '\n');
const original = (name) => lf(fs.readFileSync(new URL(name, source), 'utf8'));
const approved = lf(fs.readFileSync(new URL('factory-board-prototype.html', prototype), 'utf8'));
const approvedFonts = original('fonts.css').replace(/url\((font-[^)]+\.woff2)\)/gu,
  (_, name) => `url(data:font/woff2;base64,${fs.readFileSync(new URL(name, source)).toString('base64')})`);
const template = original('index.html')
  .replace('<title>Factory control centre</title>', '<title>Factory control centre PROTOTYPE (real data, frozen copy)</title>')
  .replace('<link rel="stylesheet" href="fonts.css">', () => `<style>\n${approvedFonts}\n</style>`)
  .replace('<link rel="stylesheet" href="board.css">', () => `<style>\n${original('board.css')}\n</style>`);
const [prefix, suffix] = template.split('<script src="app.js"></script>');
if (!suffix || !approved.startsWith(prefix) || !approved.endsWith(suffix) ||
    ['core.js', 'views.js', 'approve.js', 'app.js'].some((name) => !approved.includes(original(name)))) {
  throw new Error('Prototype source differs from the approved build');
}
for (const name of ['index.html', 'fonts.css', 'board.css', 'core.js', 'views.js', 'approve.js', 'app.js',
  'font-plex-sans-400.woff2', 'font-plex-sans-500.woff2', 'font-plex-sans-600.woff2', 'font-plex-mono-400.woff2']) {
  fs.copyFileSync(new URL(name, source), new URL(name === 'index.html' ? 'template.html' : name, import.meta.url));
}
const read = (name) => fs.readFileSync(new URL(name, import.meta.url), 'utf8');
const fonts = read('fonts.css').replace(/url\((font-[^)]+\.woff2)\)/gu,
  (_, name) => `url(data:font/woff2;base64,${fs.readFileSync(new URL(name, import.meta.url)).toString('base64')})`);
const scripts = ['bootstrap.js', 'core.js', 'views.js', 'approve.js', 'live.js', 'action-client.js', 'app.js']
  .map(read).join('\n') + `
const prototypeRender = render;
render = () => {
  prototypeRender();
  $('banner').innerHTML = connectionLost
    ? \`<span>Disconnected. Last capture \${esc(dayTime(LIVE.capturedAt))}, about \${esc(capAgeNow())} ago. Reload when the server is back.</span>\`
    : \`<span>Live, read \${esc(dayTime(LIVE.capturedAt))}</span>\`;
  $('foot-line').textContent = 'Factory observations are read-only. Requests and action records are saved in the request store at %LOCALAPPDATA%/Unravis/factory/requests; Tell also records a touch in touches.jsonl. The decision page saves answers in the work item files.';
  document.title = \`\${TITLES[ROUTE.page]} . Factory control centre\`;
  if (!RAW_READY) $('foot-src').textContent = \`Data: snapshot \${dayTime(S.capturedAt)}; evidence report not measured yet. Prototype build record not supplied by the snapshot.\`;
};
window.__render = render;
render();
let checkingConnection = false;
const connectionTimer = setInterval(async () => {
  if (connectionLost) { clearInterval(connectionTimer); return; }
  if (checkingConnection) return;
  checkingConnection = true;
  try {
    const response = await fetch('/', { cache: 'no-store', signal: AbortSignal.timeout(1000) });
    if (!response.ok || response.headers.get('x-board-token') !== window.__BOARD_TOKEN__) throw new Error('Disconnected');
  } catch { clearInterval(connectionTimer); loseConnection(); }
  finally { checkingConnection = false; }
}, 1000);
try {
  const notice = sessionStorage.getItem('board-stale');
  if (notice) { sessionStorage.removeItem('board-stale'); actionStatus('Board changed', notice); }
} catch {}
}
`;
let html = read('template.html');
html = html.replace(' <span class="tag">prototype</span>', '');
html = html.replace('<details class="proto" id="proto">', '<details class="proto" id="proto" hidden>');
html = html.replace('<link rel="stylesheet" href="fonts.css">', () => `<style>\n${fonts}\n</style>`);
html = html.replace('<link rel="stylesheet" href="board.css">', () => `<style>\n${read('board.css')}\n</style>`);
html = html.replace('<script src="app.js"></script>', () => `<script>\n${scripts}\n</script>`);
fs.writeFileSync(new URL('index.html', import.meta.url), html.replace(/\r\n/gu, '\n'));
