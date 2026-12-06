// Finds a screenshot file and either links it where it is or copies it next to the report.
import { copyFileSync, existsSync, mkdirSync, statSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { basename, dirname, isAbsolute, join, relative, resolve } from 'node:path';
import { hrefOf } from './util.mjs';

const isFile = (p) => existsSync(p) && statSync(p).isFile();

/** First candidate that is a file, or null. Absolute paths stand alone; relative ones go against each base. */
export function locate(path, bases) {
  if (!path) return null;
  const list = isAbsolute(path) ? [path] : bases.filter(Boolean).map((b) => resolve(b, path));
  return list.find(isFile) ?? null;
}

/** Returns { state: 'copied' | 'linked', href } for a file that exists. href is relative to outDir. */
export function place(abs, { outDir, copy, folder, name }) {
  if (!copy) return { state: 'linked', href: hrefOf(relative(outDir, abs)) };
  const hash = createHash('sha1').update(abs).digest('hex').slice(0, 8);
  const rel = join('shots', folder, `${name ?? hash}-${basename(abs)}`.replace(/[^\w.-]+/g, '_'));
  mkdirSync(dirname(join(outDir, rel)), { recursive: true });
  copyFileSync(abs, join(outDir, rel));
  return { state: 'copied', href: hrefOf(rel) };
}
