import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { buildQueue } from '../queue.mjs';
import { buildJudgeBundle } from '../attest/bundle.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { listItems, readState } from '../lib/state.mjs';
import { runCommand } from '../lib/control.mjs';
import { actionKey } from './actions.mjs';

const maxBacklog = 4 * 1024 * 1024;
const unsafe = /(?:^|[^a-z])(?:ui|security|secure|crypto(?:graphy)?|auth|password|secret|release|promotion|promote|delet(?:e|ion|ing)|purge|wipe)(?:[^a-z]|$)/iu;
const safePath = (value) => /^(?:tools|tests|docs)\/[A-Za-z0-9][A-Za-z0-9._/-]*$/u.test(value) &&
  !value.split('/').some((part) => !part || part === '.' || part === '..') &&
  !unsafe.test(value) && !/(?:^|\/)(?:web|ui|dist|releases?)(?:\/|$)/iu.test(value) &&
  !/^(?:tools\/(?:factory|ci)|docs\/factory\/vision)(?:\/|$)/iu.test(value) &&
  /\.[A-Za-z0-9]+$/u.test(value);
const sha = (value) => /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value ?? '');
const safeProof = (value) => /^node --test(?: --test-reporter=tap)?(?: (?:tools|tests)\/[A-Za-z0-9._/-]+)*$/u.test(value) &&
  !value.split(' ').some((part) => part.split('/').includes('..'));

// The queue supplies one flattened backlog line. Require explicit, unambiguous
// fields rather than guessing scope or executable proof from prose.
function fields(row) {
  const match = /^(.+?);\s*write scope:\s*([^;]+);\s*definition of done:\s*([^;]+);\s*proof:\s*([^;]+)\s*$/iu.exec(row.body);
  if (!match) return null;
  const [, rawTitle, rawScope, done, proof] = match;
  const title = rawTitle.replace(/^\s*(?:\[[^\]]+\]\s*)?(?:P[0-3]:\s*)?/iu, '').trim();
  const writeScope = rawScope.split(',').map((entry) => entry.trim().replace(/^`|`$/gu, ''));
  if (!title || title.length > 1000 || !done.trim() || done.length > 4000 || !safeProof(proof.trim()) ||
      unsafe.test(`${title} ${done} ${proof}`) ||
      !writeScope.length || !writeScope.every(safePath)) return null;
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
    const queue = buildQueue({ backlogText: fs.readFileSync(file, 'utf8'), items, limit: 1000 });
    if (queue.counts.ready > queue.ready.length) return unknown('Ready queue is incomplete');
    const github = facts?.github?.value ?? facts?.github;
    if (!Array.isArray(requests) || requests.some((request) => request?.kind === 'implement' &&
          !/^[a-z0-9][a-z0-9-]*$/u.test(request.context?.item ?? '')) ||
        !github || github.unknown || !Array.isArray(github.pulls) ||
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
    const remote = run('git', ['ls-remote', '--heads', 'origin', 'refs/heads/claude/*'], root);
    const base = run('git', ['rev-parse', '--verify', 'origin/develop^{commit}'], root);
    if (refs?.status !== 0 || typeof refs.stdout !== 'string' || refs.stdout.length > 1024 * 1024 ||
        remote?.status !== 0 || typeof remote.stdout !== 'string' || remote.stdout.length > 1024 * 1024 ||
        base?.status !== 0 || !sha(base.stdout?.trim())) return unknown('Branches or develop revision are unknown');
    const branches = refs.stdout.split(/\r?\n/u).filter(Boolean).map((value) => value.replace(/^origin\//u, ''));
    for (const line of remote.stdout.split(/\r?\n/u).filter(Boolean)) {
      const match = /^([a-f0-9]{40}|[a-f0-9]{64})\trefs\/heads\/(claude\/[A-Za-z0-9._/-]+)$/u.exec(line);
      if (!match) return unknown('Remote branch list is malformed');
      branches.push(match[2]);
    }
    const candidates = [];
    const secrets = Object.fromEntries(Object.entries(env).filter(([key, value]) =>
      /token|secret|password|passwd|pwd|api[_-]?key|auth|credential|cookie|private/iu.test(key) &&
      typeof value === 'string' && value.length >= 8));
    for (const row of queue.ready) {
      const parsed = fields(row);
      if (!parsed || !/^[A-Z][A-Z0-9]*-\d+[a-z]?$/u.test(row.id)) {
        findings.push({ kind: 'starter-unknown', reason: `${row.id}: missing or unsafe Stage A facts`, evidence: ['docs/BACKLOG.md'] });
        continue;
      }
      const bundle = buildJudgeBundle({ title: parsed.title, definitionOfDone: parsed.definitionOfDone }, { env: secrets });
      const clean = JSON.parse(bundle.quoted);
      if (bundle.truncated || clean.title !== parsed.title || clean.definitionOfDone !== parsed.definitionOfDone) {
        findings.push({ kind: 'starter-unknown', reason: `${row.id}: backlog facts cannot be disclosed`, evidence: ['docs/BACKLOG.md'] });
        continue;
      }
      const item = row.id.toLowerCase();
      try {
        fillPrompt('implement', { actionKey: actionKey('backlog', row.id, 'implement'),
          context: { item, packet: row.id, rev: base.stdout.trim(),
            writeScope: parsed.writeScope, proof: parsed.proof } }, { env });
      } catch {
        findings.push({ kind: 'starter-unknown', reason: `${row.id}: implementation facts are invalid or redacted`, evidence: ['docs/BACKLOG.md'] });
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
    return { items: candidates, findings };
  } catch {
    return unknown('Ready queue could not be read');
  }
}
