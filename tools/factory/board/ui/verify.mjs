import fs from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const approved = '11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e';
const here = path.dirname(fileURLToPath(import.meta.url));
const prototype = path.resolve(here, '../../../../docs/prototypes/factory-board');
const entities = (s) => s.replace(/&#(?:x([a-f0-9]+)|(\d+));?/giu, (_, hex, dec) => {
  const n = parseInt(hex ?? dec, hex ? 16 : 10);
  return n <= 0x10ffff ? String.fromCodePoint(n) : '';
}).replace(/&(?:nbsp|Tab|NewLine);/giu, ' ');

export function checkBuild(reference, build) {
  const errors = [];
  for (const attribute of ['data-view', 'data-testid']) {
    const values = (html) => new Set([...html.matchAll(new RegExp(`\\b${attribute}\\s*=\\s*["']([^"']+)["']`, 'gu'))].map((m) => m[1]));
    const actual = values(build);
    for (const value of values(reference)) if (!actual.has(value)) errors.push(`Missing ${attribute}: ${value}`);
  }
  // Script and style contents are not text nodes. A fixture is exempt only
  // when an enclosing element is explicitly labelled as a demo fixture.
  const stack = [];
  const voids = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'param', 'source', 'track', 'wbr']);
  const tokens = /<!--[\s\S]*?-->|<![^>]*>|<\/?[a-z][^>]*>|[^<]+|</giu;
  let raw = null;
  for (const match of build.matchAll(tokens)) {
    const token = match[0];
    if (raw) {
      if (new RegExp(`^</${raw}\\s*>$`, 'iu').test(token)) { stack.pop(); raw = null; }
      continue;
    }
    if (token.startsWith('<!--') || token.startsWith('<!')) continue;
    const close = /^<\/([a-z][\w:-]*)/iu.exec(token);
    if (close) {
      const index = stack.map((e) => e.name).lastIndexOf(close[1].toLowerCase());
      if (index >= 0) stack.length = index;
      continue;
    }
    const open = /^<([a-z][\w:-]*)\b/iu.exec(token);
    if (open) {
      const name = open[1].toLowerCase();
      const demo = stack.some((e) => e.demo) ||
        /\bdata-demo-fixture(?:\s|=|>|\/)/iu.test(token) ||
        /\bdata-fixture\s*=\s*["']demo["']/iu.test(token);
      if (!voids.has(name) && !/\/\s*>$/u.test(token)) {
        stack.push({ name, demo });
        if (name === 'script' || name === 'style') raw = name;
      }
    } else if (!stack.some((e) => e.demo) && /\b(?:todo|lorem|sample\s+data)\b/iu.test(entities(token))) {
      errors.push('Placeholder text outside a labelled demo fixture');
    }
  }
  return errors;
}

export function checkHash(output, status, recorded) {
  const lines = output.trim().split(/\r?\n/u);
  return status === 0 && lines[0] === approved && recorded === approved && /^MATCH:/u.test(lines[1] ?? '');
}

export function verify() {
  const source = JSON.parse(fs.readFileSync(path.join(here, 'SOURCE.json'), 'utf8'));
  const hash = spawnSync(process.execPath, [path.join(prototype, 'verify-hash.mjs')], {
    encoding: 'utf8', windowsHide: true,
  });
  if (!checkHash(hash.stdout ?? '', hash.status, source.hash)) throw new Error('Approved prototype hash mismatch');
  const errors = checkBuild(fs.readFileSync(path.join(prototype, 'factory-board-prototype.html'), 'utf8'),
    fs.readFileSync(path.join(here, 'index.html'), 'utf8'));
  if (errors.length) throw new Error(errors.join('\n'));
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try { verify(); } catch (error) { console.error(error.message); process.exitCode = 1; }
}
