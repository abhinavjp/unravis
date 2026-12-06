import fs from 'node:fs';
import { requireRound } from './round.mjs';

const TEMPLATE = new URL('../template.html', import.meta.url);

// "<" becomes < so "</script" and "<!--" cannot end the script block; U+2028/2029 break old JS parsers.
export function jsonForScript(value) {
  return JSON.stringify(value)
    .replace(/</gu, '\\u003c')
    .replace(/\u2028/gu, '\\u2028')
    .replace(/\u2029/gu, '\\u2029');
}

export function renderRound(round) {
  requireRound(round);
  const template = fs.readFileSync(TEMPLATE, 'utf8');
  const slot = 'window.WIZARD = __WIZARD_DATA__;';
  if (!template.includes(slot)) throw new Error('template.html has no data slot');
  return template.replace(slot, () => `window.WIZARD = ${jsonForScript(round)};`);
}

// Reads the round back out of a rendered page (used by tests and tooling).
export function extractRound(html) {
  const start = html.indexOf('window.WIZARD = ') + 'window.WIZARD = '.length;
  const end = html.indexOf(';\n/*DATA-END*/', start);
  return JSON.parse(html.slice(start, end));
}
