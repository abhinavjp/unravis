// Reads the output folder of tools/uiaudit: report/REPORT.md verdict and report/data/*.json (one file per screen and look).
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { InputError, byText, readJson } from './util.mjs';
import { locate, place } from './shots.mjs';

export const LOOKS = ['desktop-dark', 'desktop-light', 'phone-dark', 'phone-light'];

/** Accepts the report folder itself or the tools/uiaudit folder that holds report/. */
function reportDir(dir) {
  for (const d of [dir, join(dir, 'report')]) if (existsSync(join(d, 'data'))) return d;
  throw new InputError(`${dir}: no data/ folder (expected report/data/*.json of tools/uiaudit)`);
}

function verdictOf(dir) {
  const md = join(dir, 'REPORT.md');
  if (!existsSync(md)) return null;
  const text = readFileSync(md, 'utf8');
  return /^\s*(PASS|FAIL)\b/.exec(text)?.[1] ?? /Verdict:\s*(PASS|FAIL)/.exec(text)?.[1] ?? null;
}

function summarise(file, r, dir, ctx) {
  if (typeof r?.id !== 'string' || typeof r.variant !== 'string') throw new InputError(`${file}: not a uiaudit result (needs "id" and "variant")`);
  const count = (sev) => (r.findings ?? []).filter((f) => f.severity === sev).length;
  const look = { id: r.id, look: r.variant, status: r.status ?? 'unknown', errors: count('error'), warnings: count('warn'), notes: count('info'), shot: null };
  const abs = r.shot ? locate(r.shot, [dir]) : null;
  if (abs) look.shot = place(abs, { outDir: ctx.outDir, copy: ctx.copy, folder: 'uiaudit', name: `${r.id}__${r.variant}` });
  return look;
}

/** ctx: { outDir, copy }. Returns { verdict, looks: [..] } sorted by screen id then look. */
export function loadUiaudit(input, ctx) {
  const dir = reportDir(input);
  const dataDir = join(dir, 'data');
  const looks = readdirSync(dataDir).filter((f) => f.endsWith('.json')).sort()
    .map((f) => summarise(join(dataDir, f), readJson(join(dataDir, f)), dir, ctx));
  looks.sort((a, b) => byText('id')(a, b) || LOOKS.indexOf(a.look) - LOOKS.indexOf(b.look));
  return { verdict: verdictOf(dir), looks };
}
