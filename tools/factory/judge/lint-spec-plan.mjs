// Deterministic checks for judge-produced specs and plans.
// Usage: node tools/factory/judge/lint-spec-plan.mjs spec <spec.md> | plan <plan dir>
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { lint, loadPlan } from '../plan/lint.mjs';

// Headings and verification rows inside examples are not part of the spec.
function withoutFences(text) {
  let fence = null;
  return text.split(/\r?\n/u).map((line) => {
    const opening = /^\s{0,3}(`{3,}|~{3,})/u.exec(line);
    if (fence) {
      if (new RegExp(`^\\s{0,3}${fence.char}{${fence.length},}\\s*$`, 'u').test(line)) fence = null;
      return '';
    }
    if (opening) {
      fence = { char: opening[1][0], length: opening[1].length };
      return '';
    }
    return line.replace(/<!--.*?-->/gu, '');
  }).join('\n').replace(/<!--[\s\S]*?-->/gu, '');
}

const meaningful = (value) => typeof value === 'string' &&
  value.replace(/[\s|*_`~#:[\]()-]/gu, '').length > 0;

// Specs use a dedicated acceptance section and REQ headings with a Verification
// table row, as in .forge/factory-complete/spec.md.
export function lintSpec(spec) {
  const errors = [];
  if (typeof spec !== 'string') return { ok: false, errors: ['spec must be text'] };
  const text = withoutFences(spec);
  const criteria = /^#{1,6}[ \t]+(?:\d+(?:\.\d+)*[.)]?[ \t]+)?acceptance criteria[ \t]*#*[ \t]*$/gimu;
  let hasCriteria = false;
  for (const match of text.matchAll(criteria)) {
    const rest = text.slice(match.index + match[0].length);
    const next = /^#{1,6}[ \t]+/mu.exec(rest);
    const body = next ? rest.slice(0, next.index) : rest;
    if (body.split('\n').some((line) => !/^\s*#/u.test(line) && meaningful(line))) hasCriteria = true;
  }
  if (!hasCriteria) errors.push('missing acceptance criteria');
  const headings = [...text.matchAll(/^#{1,6}[ \t]+(REQ-\d+)\b[^\r\n]*$/gmu)];
  if (!headings.length) errors.push('no requirements found');
  for (const heading of headings) {
    const level = /^#+/u.exec(heading[0])[0].length;
    const rest = text.slice(heading.index + heading[0].length);
    const next = new RegExp(`^#{1,${level}}[ \\t]+`, 'mu').exec(rest);
    const body = next ? rest.slice(0, next.index) : rest;
    const rows = [...body.matchAll(/^\s*\|\s*Verification\s*\|([^|\r\n]*)\|\s*$/gimu)];
    if (!rows.some((row) => meaningful(row[1]))) errors.push(`${heading[1]}: missing verification`);
  }
  return { ok: errors.length === 0, errors };
}

// Preserve the plan linter's proof contract, including structured checks.
export function lintPlan(plan) {
  return lint(plan);
}

function main(args) {
  const [kind, target] = args;
  if (args.length !== 2 || !['spec', 'plan'].includes(kind) || !target) {
    process.stderr.write('usage: lint-spec-plan.mjs spec <spec.md> | plan <plan dir>\n');
    return 2;
  }
  try {
    const result = kind === 'spec' ? lintSpec(fs.readFileSync(target, 'utf8')) : lintPlan(loadPlan(target));
    if (!result.ok) {
      for (const error of result.errors) process.stderr.write(`lint: ${error}\n`);
      return 1;
    }
    process.stdout.write(`lint: ${kind} OK\n`);
    return 0;
  } catch (error) {
    process.stderr.write(`lint: cannot read ${kind}: ${error.message}\n`);
    return 1;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  process.exitCode = main(process.argv.slice(2));
}
