import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { pathToFileURL } from 'node:url';
import { createStore } from '../dispatch/store.mjs';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';
import { effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';
import { createStatuses } from '../lib/statuses.mjs';
import { isVerifierRequest } from '../actors/verify.mjs';

const gates = new Set(['goal-recorded', 'goldfish-review', 'owner-approved', 'spec-complete', 'plan-complete', 'merge-sentinel']);
const hex64 = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value);
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const identifier = (value) => typeof value === 'string' && /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/u.test(value);
const refused = (reason) => ({ result: 'refused', reason });
const maxResultBytes = 1024 * 1024;
const maxArtifactBytes = 64 * 1024 * 1024;
const maxArtifacts = 64;
const maxArtifactPath = 260;
const localTransports = new Set(['local', 'session']);
export const verifierAttestation = Symbol('verifier attestation');

// This is also the on-disk contract for the future dispatcher.
export function resultPath(id, env = process.env) {
  if (!hex64(id)) throw new Error('invalid request id');
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory', 'results', id, 'result.json');
}

export function validResult(value) {
  const keys = ['requestId', 'gate', 'rev', 'status', 'attests', 'artifacts', 'transport', 'lane', 'model', 'hubJobId', 'sessionId', 'hmac'];
  if (!value || typeof value !== 'object' || Array.isArray(value) ||
      Object.keys(value).some((key) => !keys.includes(key)) ||
      !hex64(value.requestId) || !gates.has(value.gate) || !sha(value.rev) ||
      !['done', 'needs', 'failed'].includes(value.status) || !hex64(value.hmac) ||
      !identifier(value.transport) || !identifier(value.lane) || !identifier(value.model) ||
      (Object.hasOwn(value, 'hubJobId') === Object.hasOwn(value, 'sessionId')) ||
      !identifier(value.hubJobId ?? value.sessionId) ||
      !Array.isArray(value.attests) || !Array.isArray(value.artifacts) || value.artifacts.length > maxArtifacts) return false;
  if (value.status === 'done' ? value.attests.length !== 1 || value.attests[0] !== value.gate || !value.artifacts.length
    : value.attests.length !== 0) return false;
  return value.artifacts.every((artifact) => artifact && typeof artifact === 'object' && !Array.isArray(artifact) &&
    Object.keys(artifact).length === 2 && typeof artifact.path === 'string' && artifact.path.length > 0 &&
    Array.from(artifact.path).length <= maxArtifactPath && hex64(artifact.sha256));
}

function readResult(file) {
  if (!fs.lstatSync(file).isFile()) throw new Error('result is not a regular file');
  const fd = fs.openSync(file, 'r');
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > maxResultBytes) throw new Error('result is not a regular file within the size limit');
    const buffer = Buffer.allocUnsafe(maxResultBytes + 1);
    let length = 0;
    while (length < buffer.length) {
      const bytes = fs.readSync(fd, buffer, length, buffer.length - length, null);
      if (!bytes) break;
      length += bytes;
    }
    if (length > maxResultBytes) throw new Error('result exceeds the size limit');
    return { value: JSON.parse(buffer.toString('utf8', 0, length)), mtimeMs: stat.mtimeMs };
  } finally {
    fs.closeSync(fd);
  }
}

function artifactMatches(directory, artifact) {
  // Relative, portable paths only; reject traversal and symlinks, including intermediate ones.
  const parts = artifact.path.split('/');
  if (artifact.path.includes('\\') || parts.some((part) => !part || part === '.' || part === '..' || part.includes(':'))) return false;
  let file = directory;
  for (const part of parts) {
    file = path.join(file, part);
    if (fs.lstatSync(file).isSymbolicLink()) return false;
  }
  const fd = fs.openSync(file, 'r');
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > maxArtifactBytes) return false;
    const hash = createHash('sha256');
    const buffer = Buffer.allocUnsafe(64 * 1024);
    let total = 0;
    for (;;) {
      const bytes = fs.readSync(fd, buffer, 0, buffer.length, null);
      if (!bytes) break;
      total += bytes;
      if (total > maxArtifactBytes) return false;
      hash.update(buffer.subarray(0, bytes));
    }
    return hash.digest('hex') === artifact.sha256;
  } finally {
    fs.closeSync(fd);
  }
}

// confirmOwner is supplied only by the in-process board action, after its
// same-origin, token, snapshot and interactive confirmation checks. A CLI
// argument or a job cannot install this verifier.
export async function attest(id, { root = process.cwd(), env = process.env, run = runCommand,
  store = createStore({ env }), file = resultPath(id, env), by, build, confirmToken, confirmOwner,
  now = Date.now, verifierAuthorization } = {}) {
  const level = by === 'owner-desk' ? 1 : 2;
  const authority = () => {
    if (isPaused(env)) return refused('paused');
    if (effectiveLevel({ root, run }) < level) return refused(`effective autonomy below level ${level}`);
    return isPaused(env) ? refused('paused') : null;
  };
  try {
    if (!hex64(id)) return refused('invalid request id');
    if (by !== undefined && by !== 'owner-desk') return refused('invalid attestation author');
    if (by !== 'owner-desk' && (build !== undefined || confirmToken !== undefined)) return refused('owner options require owner-desk');
    let blocked = authority();
    if (blocked) return blocked;
    const request = await store.getRequest(id);
    if (isVerifierRequest(request) && verifierAuthorization !== verifierAttestation) {
      return refused('verifier request: use attestVerifier');
    }
    if (!request || request.id !== id || request.state !== 'running' || request.status !== 'Working' || request.consumed ||
        !request.lease || !Number.isSafeInteger(request.lease.expiresAt) || request.lease.expiresAt <= now()) return refused('request is not running');
    const { value, mtimeMs } = readResult(file);
    if (!validResult(value)) return refused('invalid result');
    if (value.requestId !== id || value.gate !== request.context?.gate || value.rev !== request.context?.rev) {
      return refused('result does not match request');
    }
    const created = Date.parse(request.createdAt);
    if (!Number.isFinite(created) || !Number.isFinite(mtimeMs) || mtimeMs < created) return refused('result predates request');
    if (!store.verify(value)) return refused('invalid result signature');
    if (request.jobId == null
      ? !localTransports.has(value.transport) || !identifier(value.sessionId) || Object.hasOwn(value, 'hubJobId')
      : request.jobId !== (value.hubJobId ?? value.sessionId)) return refused('result does not match launched job');
    if (!value.artifacts.every((artifact) => artifactMatches(path.dirname(file), artifact))) return refused('artifact digest mismatch');
    if (by === 'owner-desk') {
      if (value.gate !== 'owner-approved' || value.status !== 'done' || !hex64(build) ||
          !value.artifacts.some((artifact) => artifact.sha256 === build) ||
          typeof confirmToken !== 'string' || !confirmToken || typeof confirmOwner !== 'function' ||
          await confirmOwner({ token: confirmToken, request, build }) !== true) return refused('owner confirmation required');
    } else if (value.gate === 'owner-approved') return refused('owner approval requires the desk');
    blocked = authority();
    if (blocked) return blocked;
    if (!await store.markConsumed(id)) return refused('result already consumed');
    const current = await store.getRequest(id);
    if (!current || current.state !== 'running' || current.lease?.token !== request.lease.token ||
        current.lease.expiresAt <= now() || current.context?.gate !== value.gate || current.context?.rev !== value.rev) {
      return refused('request changed after consumption');
    }
    blocked = authority();
    if (blocked) return blocked;
    if (value.status !== 'done') {
      const status = value.status === 'needs' ? 'Needs you' : 'Failed';
      const updated = await store.setStatus(id, status, { token: current.lease.token, result: value });
      return updated ? { result: value.status, requestId: id } : refused('request could not be updated');
    }
    // The status writer checks L1 at publication. Recheck this gate's own
    // level at the actual POST as well, after its potentially slow read.
    const guardedRun = (command, args, cwd) => {
      if (command === 'gh' && args.includes('POST') && authority()) return { status: 1, stdout: '' };
      return run(command, args, cwd);
    };
    const outcome = createStatuses({ root, run: guardedRun, env, act: true }).setStatus(value.rev, value.gate, 'success',
      `attested ${value.gate}`, pathToFileURL(path.resolve(file)).href);
    return { ...outcome, ...(outcome.result === 'written' || outcome.result === 'unchanged' ? { verified: value } : {}) };
  } catch {
    return refused('result or request unavailable');
  }
}

export async function main(args, options = {}) {
  const { positionals: [id], values } = parseArgs(args, { result: 'value', by: 'value', build: 'value', 'confirm-token': 'value', help: 'flag' }, [0, 1]);
  if (values.help) return { help: 'Usage: factory attest <request-id> [--result <file>] [--by owner-desk --build <sha256> --confirm-token <token>]' };
  if (!id) return refused('request id required');
  const root = findRoot(values.root, options.env?.FACTORY_ROOT);
  return attest(id, { ...options, root, ...(values.result ? { file: path.resolve(values.result) } : {}),
    by: values.by, build: values.build, confirmToken: values['confirm-token'] });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((outcome) => {
    if (outcome.help) process.stdout.write(`${outcome.help}\n`);
    else {
      const printable = outcome.verified ? { ...outcome, verified: { ...outcome.verified } } : outcome;
      if (printable.verified) delete printable.verified.hmac;
      process.stdout.write(`${JSON.stringify(printable)}\n`);
      if (!['written', 'unchanged', 'needs', 'failed'].includes(outcome.result)) process.exitCode = 1;
    }
  }).catch(() => { process.stderr.write('attest: invalid arguments or root\n'); process.exitCode = 2; });
}
