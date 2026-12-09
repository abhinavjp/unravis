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

function meaningful(value) {
  if (typeof value !== 'string' || !value.replace(/[\s|*_`~#:[\]()-]/gu, '')) return false;
  const plain = value.replace(/^[\s`*_~]+|[\s\p{P}`~]+$/gu, '');
  return plain.length > 0 && !/^(?:unknown|tbd|todo|n\/a|na|none|tbc|pending|to be decided)$/iu.test(plain);
}

// The repository spec has REQ sections with Verification table rows, followed
// by a separate "Acceptance scenarios" section of Given/when/then bullets.
export function lintSpec(spec) {
  const errors = [];
  if (typeof spec !== 'string') return { ok: false, errors: ['spec must be text'] };
  const text = withoutFences(spec);
  const headings = [...text.matchAll(/^ {0,3}(#{1,6})[ \t]+([^\r\n]*)$/gmu)];
  const criteria = /^(?:\d+(?:\.\d+)*[.)]?[ \t]+)?acceptance (?:criteria|scenarios)[ \t]*#*[ \t]*$/iu;
  let hasCriteria = false;
  for (let i = 0; i < headings.length; i++) {
    const heading = headings[i];
    if (!criteria.test(heading[2])) continue;
    const body = text.slice(heading.index + heading[0].length, headings[i + 1]?.index);
    if (body.split('\n').some((line) => !/^\s*#/u.test(line) && meaningful(line))) hasCriteria = true;
  }
  if (!hasCriteria) errors.push('missing acceptance criteria');
  let hasRequirements = false;
  for (let i = 0; i < headings.length; i++) {
    const heading = headings[i];
    const requirements = heading[2].match(/REQ-\d+/giu) ?? [];
    if (!requirements.length) continue;
    hasRequirements = true;
    const next = headings.slice(i + 1).find((other) =>
      other[1].length <= heading[1].length || /REQ-\d+/iu.test(other[2]));
    const body = text.slice(heading.index + heading[0].length, next?.index);
    const rows = [...body.matchAll(/^\s*\|\s*Verification\s*\|([^|\r\n]*)\|\s*$/gimu)];
    if (!rows.some((row) => meaningful(row[1]))) {
      for (const requirement of requirements) errors.push(`${requirement}: missing verification`);
    }
  }
  if (!hasRequirements) errors.push('no requirements found');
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
