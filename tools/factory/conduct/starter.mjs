import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { readReservations, reservedIds } from '../lib/reservations.mjs';
import { heldIds } from '../lib/claims.mjs';
import { buildQueue, parseDependencies } from '../queue.mjs';
import { buildJudgeBundle } from '../attest/bundle.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { listItems, readState } from '../lib/state.mjs';
import { runCommand } from '../lib/control.mjs';
import { actionKey } from './actions.mjs';

const maxBacklog = 4 * 1024 * 1024;
export const FACTORY_FIELDS_HELP = 'Opt in with: Write scope: <paths>; Definition of done: <outcome>; Proof: node --test ...';
const unsafe = /(?:^|[^a-z])(?:ui|security|secure|crypto(?:graphy)?|auth|password|secret|release|promotion|promote|delet(?:e|ion|ing)|purge|wipe)(?:[^a-z]|$)/iu;
const safePath = (value) => /^(?:tools\/(?:completeness|decisions|maint|screens|whatsnew)|tests|docs)(?:\/[A-Za-z0-9][A-Za-z0-9._/-]*)?$/u.test(value) &&
  !value.split('/').some((part) => !part || part === '.' || part === '..') &&
  !unsafe.test(value) && !/(?:^|\/)(?:web|ui|dist|releases?)(?:\/|$)/iu.test(value) &&
  !/^docs\/(?:factory\/vision|release[^/]*)(?:\/|$)/iu.test(value);
export function safeScopePath(root, value) {
  if (typeof value !== 'string' || !safePath(value)) return false;
  let current = root;
  try {
    for (const part of value.split('/')) {
      current = path.join(current, part);
      if (fs.lstatSync(current, { throwIfNoEntry: false })?.isSymbolicLink()) return false;
    }
    return true;
  } catch { return false; }
}
const sha = (value) => /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value ?? '');
const safeProof = (value) => /^node --test(?: --test-reporter=tap)?(?: (?:tools|tests)\/[A-Za-z0-9._/-]+)*$/u.test(value) &&
  !value.split(' ').some((part) => part.split('/').includes('..'));

// The queue supplies one flattened backlog line. Require explicit, unambiguous
// fields rather than guessing scope or executable proof from prose.
function fields(row, root) {
  const match = /^(.+?);\s*write scope:\s*([^;]+);\s*definition of done:\s*([^;]+);\s*proof:\s*([^;]+)\s*$/iu.exec(row.body);
  if (!match) return null;
  const [, rawTitle, rawScope, done, proof] = match;
  const title = rawTitle.replace(/^\s*(?:\[[^\]]+\]\s*)?(?:P[0-3]:\s*)?/iu, '').trim();
  const writeScope = rawScope.split(',').map((entry) => entry.trim().replace(/^`|`$/gu, ''));
  if (!title || title.length > 1000 || !done.trim() || done.length > 4000 || !safeProof(proof.trim()) ||
      unsafe.test(`${title} ${done} ${proof}`) ||
      !writeScope.length || !writeScope.every((entry) => safeScopePath(root, entry))) return null;
  return { title, definitionOfDone: done.trim(), writeScope, proof: proof.trim() };
}

export function starter({ root = process.cwd(), env = process.env, facts, requests, run = runCommand } = {}) {
  const findings = [];
  const unknown = (reason) => ({ items: [], findings: [{ kind: 'starter-unknown', reason, evidence: ['docs/BACKLOG.md'] }] });
  try {
    const file = path.join(root, 'docs', 'BACKLOG.md');
    const stat = fs.lstatSync(file);
    if (!stat.isFile() || stat.size > maxBacklog) return unknown('Backlog unavailable or too large');
    const items = listItems(root).map((name) => readState(root, name));
    const queue = buildQueue({ backlogText: fs.readFileSync(file, 'utf8'), items, limit: 1000, reserved: heldIds(root, reservedIds(readReservations(root))) });
    if (queue.counts.ready > queue.ready.length) return unknown('Ready queue is incomplete');
    const github = facts?.github?.value ?? facts?.github;
    if (!Array.isArray(requests) || requests.some((request) => request?.kind === 'implement' &&
          !/^[a-z0-9][a-z0-9-]*$/u.test(request.context?.item ?? '')) ||
        !github || facts?.github?.unknown || github.unknown || !Array.isArray(github.pulls) ||
        github.truncated?.pulls !== false || github.pulls.some((pr) =>
          !pr || !pr.head || typeof pr.head.ref !== 'string' || !['open', 'closed'].includes(pr.state) ||
          typeof pr.title !== 'string' || !(pr.body === null || typeof pr.body === 'string') ||
          !(pr.merged_at === null || typeof pr.merged_at === 'string'))) {
      return unknown('Requests or pull requests are unknown or incomplete');
    }
    const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
    if (!path.isAbsolute(local)) return unknown('Request history location is unknown');
    const requestDir = path.join(local, 'Unravis', 'factory', 'requests');
    try {
      const names = fs.readdirSync(requestDir);
      if (names.length > 10000 || names.some((name) => name.includes('.json.bad-'))) return unknown('Request history is incomplete');
    } catch (error) {
      if (error.code !== 'ENOENT') return unknown('Request history is unreadable');
    }
    const refs = run('git', ['for-each-ref', '--format=%(refname:short)', 'refs/heads/claude', 'refs/remotes/origin/claude'], root);
    const base = run('git', ['rev-parse', '--verify', 'origin/develop^{commit}'], root);
    if (refs?.status !== 0 || typeof refs.stdout !== 'string' || refs.stdout.length > 1024 * 1024 ||
        base?.status !== 0 || !sha(base.stdout?.trim())) return unknown('Branches or develop revision are unknown');
    const branches = refs.stdout.split(/\r?\n/u).filter(Boolean).map((value) => value.replace(/^origin\//u, ''));
    const candidates = [];
    let noFields = 0, invalid = 0;
    const invalidFinding = (reason) => {
      invalid++;
      if (invalid <= 20) findings.push({ kind: 'starter-unknown', reason, evidence: ['docs/BACKLOG.md'] });
    };
    const secrets = Object.fromEntries(Object.entries(env).filter(([key, value]) =>
      /token|secret|password|passwd|pwd|api[_-]?key|auth|credential|cookie|private/iu.test(key) &&
      typeof value === 'string' && value.length >= 8));
    for (const row of queue.ready) {
      // The queue checks backlog ticks, but a tick does not prove a PR merged.
      if (parseDependencies(row.body).some((dep) => dep === row.id || github.pulls.some((pr) =>
        (pr.state === 'open' || !pr.merged_at) &&
        new RegExp(`(?<![a-z0-9])${dep}(?![a-z0-9])`, 'iu').test(`${pr.head.ref} ${pr.title} ${pr.body ?? ''}`)))) continue;
      if (!/(?:^|;)\s*(?:write scope|definition of done|proof)\s*:/iu.test(row.body)) {
        noFields++;
        continue;
      }
      const parsed = fields(row, root);
      if (!parsed || !/^[A-Z][A-Z0-9]*-\d+[a-z]?$/u.test(row.id)) {
        invalidFinding(`${row.id}: missing or unsafe Stage A facts`);
        continue;
      }
      const bundle = buildJudgeBundle({ title: parsed.title, definitionOfDone: parsed.definitionOfDone }, { env: secrets });
      const clean = JSON.parse(bundle.quoted);
      if (bundle.truncated || clean.title !== parsed.title || clean.definitionOfDone !== parsed.definitionOfDone) {
        invalidFinding(`${row.id}: backlog facts cannot be disclosed`);
        continue;
      }
      const item = row.id.toLowerCase();
      try {
        fillPrompt('implement', { actionKey: actionKey('backlog', row.id, 'implement'),
          context: { item, packet: row.id, rev: base.stdout.trim(),
            writeScope: parsed.writeScope, proof: parsed.proof } }, { env });
      } catch {
        invalidFinding(`${row.id}: implementation facts are invalid or redacted`);
        continue;
      }
      const prefix = `claude/${item}-`;
      const begun = branches.some((branch) => branch.toLowerCase().startsWith(prefix)) ||
        github.pulls.some((pr) => (pr.state === 'open' || pr.merged_at) &&
          (pr.head.ref.toLowerCase().startsWith(prefix) ||
           new RegExp(`\\b${row.id}\\b`, 'iu').test(`${pr.title ?? ''} ${pr.body ?? ''}`))) ||
        requests.some((request) => request?.context?.item?.toLowerCase?.() === item ||
          request?.context?.backlog === row.id);
      if (begun) continue;
      candidates.push({ item, id: row.id, title: parsed.title, definitionOfDone: parsed.definitionOfDone, packet: row.id,
        writeScope: parsed.writeScope, proof: parsed.proof, rev: base.stdout.trim(),
        cause: { kind: 'request', evidence: `docs/BACKLOG.md#${row.id}` } });
    }
    if (invalid > 20) findings.push({ kind: 'starter-unknown',
      reason: `${invalid - 20} additional items have invalid Factory fields`, evidence: ['docs/BACKLOG.md'] });
    if (noFields) findings.push({ kind: 'starter-info',
      reason: `starter: ${noFields} ready items have no Factory fields (opt-in). ${FACTORY_FIELDS_HELP}`,
      evidence: ['docs/BACKLOG.md'] });
    return { items: candidates, findings };
  } catch {
    return unknown('Ready queue could not be read');
  }
}
