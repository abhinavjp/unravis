// Turns round data into the page. The only place that does: other generators emit round JSON and call renderRound.
import fs from 'node:fs';
import { requireRound, questionIds, restsOn } from './round.mjs';
import { themeCss } from './theme.mjs';
import { digest } from './util.mjs';

const TEMPLATE = new URL('../page/page.html', import.meta.url);
const FONT = new URL('../page/fonts/atkinson-hyperlegible-next-latin-wght-normal.woff2', import.meta.url);

// "<" becomes \u003c so "</script" and "<!--" cannot end the script block; U+2028/2029 break old JS parsers.
export function jsonForScript(value) {
  return JSON.stringify(value)
    .replace(/</gu, '\\u003c')
    .replace(/\u2028/gu, '\\u2028')
    .replace(/\u2029/gu, '\\u2029');
}

// What an answer to a question rests on: the question as asked, every option as offered and everything shown with them,
// down to the content of the pictures. Only the explanations around it may change without asking the person to look again.
const AROUND = ['explain', 'details', 'recommendation', 'why', 'basis', 'because', 'later', 'example', 'reopens'];
function fingerprint(q, round, files) {
  const shown = Object.fromEntries(Object.entries(q).filter(([key]) => !AROUND.includes(key)));
  shown.choices = q.choices.map((c) => Object.fromEntries(Object.entries(c).filter(([key]) => key !== 'recommended' && key !== 'then')));
  shown.items = q.items?.map((it) => Object.fromEntries(Object.entries(it).filter(([key]) => key !== 'recommended')));
  const text = JSON.stringify(shown), pictures = [...Object.entries(round.images ?? {}), ...Object.entries(files)].filter(([name]) => text.includes(JSON.stringify(name)));
  return digest({ shown, ids: questionIds(q), rests: restsOn(q), pictures: Object.fromEntries(pictures.map(([name, content]) => [name, digest(content)])) }).slice(0, 16);
}
// files: relative path -> hash of its content.
export const fingerprints = (round, files = {}) => Object.fromEntries(round.questions.map((q) => [q.id, fingerprint(q, round, files)]));

function fontCss(theme) {
  if ((theme?.font ?? 'legible') !== 'legible') return '';
  return `@font-face{font-family:"Atkinson Hyperlegible Next";font-weight:200 800;font-display:swap;src:url(data:font/woff2;base64,${fs.readFileSync(FONT).toString('base64')}) format("woff2")}\n`;
}

// host: null for a page on its own (copy, or save to the server that shows it), else what lib/server.mjs or lib/page.mjs hands the page.
export function renderRound(round, { host = null, theme = round?.theme, nonce } = {}) {
  requireRound(round);
  let html = fs.readFileSync(TEMPLATE, 'utf8').replaceAll('\r\n', '\n'); // Git on Windows may check it out with CRLF
  const put = (slot, text) => {
    if (!html.includes(slot)) throw new Error(`page.html has no ${slot}`);
    html = html.replace(slot, () => text);
  };
  put('/*THEME*/', fontCss(theme) + themeCss(theme));
  put('window.WIZARD = __WIZARD_DATA__;', `window.WIZARD = ${jsonForScript(round)};`);
  put('window.DECIDE_HOST = null;', `window.DECIDE_HOST = ${jsonForScript(host && { prints: fingerprints(round), ...host })};`);
  return nonce ? html.replaceAll('<script>', `<script nonce="${nonce}">`) : html;
}

// Reads the round back out of a rendered page (used by tests and tooling).
export function extractRound(html) {
  const start = html.indexOf('window.WIZARD = ') + 'window.WIZARD = '.length;
  const end = html.indexOf(';\n/*DATA-END*/', start);
  return JSON.parse(html.slice(start, end));
}
