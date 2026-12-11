import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '../../../..');
const rd = f => fs.readFileSync(path.join(here, f), 'utf8');
let tokens = fs.readFileSync(path.join(root, 'web/src/brand/tokens.css'), 'utf8');
const font = f => 'data:font/woff2;base64,' + fs.readFileSync(path.join(root, 'web/src/fonts', f)).toString('base64');
tokens = tokens.replace(/url\("\.\.\/fonts\/([^"]+)"\)/g, (_, f) => `url("${font(f)}")`);
const html = `<!DOCTYPE html>
<html lang="en" data-theme="dark"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Unravis Blackbox: Check this PC (journey prototype)</title>
<!-- Prototype, not product. Standalone, no network. Tokens, fonts and wording copied from the real app (web/src/brand/tokens.css, internal/blackbox/doctor.go). Parity: UI twin of CLI unravis-blackbox doctor, MCP blackbox_doctor, Code Mode unravis.blackbox.doctor() and route GET /api/blackbox/this-pc/doctor. -->
<style>${tokens}</style><style>${rd('style.css')}</style></head>
<body><div class="stage"><aside class="guide" id="guide-wrap" aria-label="Prototype guide, not part of the product"><div id="guide"></div></aside>
<main class="frame"><div class="app"><div id="hdr"></div><div id="strip"></div><div class="page" id="page"></div></div><div id="ovl"></div>
<button class="pill-guide" id="pillg">Prototype guide</button></main></div>
<div class="live" id="live" role="status" aria-live="polite"></div>
<script>${rd('data.js')}
${rd('app.js')}</script></body></html>`;
const out = path.join(here, '../index.html');
fs.writeFileSync(out, html);
console.log('wrote', out, (html.length / 1024).toFixed(0) + ' KB');
