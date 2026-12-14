import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';
import { judgeLaunchSpec } from '../attest/bundle.mjs';
import { loadRemoteHub } from '../sweep/hub-jobs.mjs';
import { independentLane } from '../actors/verify.mjs';

const reference = (id) => `FACTORY-REF: ${id}`;
const implementSpec = Object.freeze({ executor: 'hub-delegate', worktree: 'isolated', network: false,
  secrets: false, push: false, merge: false });
const defaultLanes = ['droid-jayeshk-gpt-6-1-terra', 'droid-jayeshk2-gpt-6-1-terra',
  'droid-jayeshk-kimi-k3-1-pro', 'droid-jayeshk2-kimi-k3-1-pro'];
const banned = new Set(['battle-sonnet', 'master-opus', 'feedback-haiku']);
const validLane = (lane) => typeof lane === 'string' && /^[A-Za-z0-9._-]{1,128}$/u.test(lane) &&
  !banned.has(lane.toLowerCase());
const laneFor = (env) => {
  const allowed = env.FACTORY_HUB_ALLOWED_LANES === undefined ? defaultLanes
    : String(env.FACTORY_HUB_ALLOWED_LANES).split(',').map((lane) => lane.trim());
  const lane = env.FACTORY_HUB_IMPLEMENT_LANE ?? env.FACTORY_HUB_JUDGE_LANE ?? defaultLanes[0];
  return allowed.every(validLane) && validLane(lane) && allowed.includes(lane) ? lane : null;
};
const verifierLaneFor = (env, implementer) => {
  const allowed = env.FACTORY_HUB_ALLOWED_LANES === undefined ? defaultLanes
    : String(env.FACTORY_HUB_ALLOWED_LANES).split(',').map((lane) => lane.trim());
  const judges = env.FACTORY_HUB_JUDGE_LANE === undefined ? allowed
    : String(env.FACTORY_HUB_JUDGE_LANE).split(',').map((lane) => lane.trim());
  if (!allowed.every(validLane) || !judges.every(validLane) || judges.some((lane) => !allowed.includes(lane))) return null;
  return judges.find((lane) => independentLane(implementer, lane)) ?? null;
};
const own = (job) => !Object.hasOwn(job, 'owner') || job.owner === 'claude-code';
const matches = (job, ref) => [job?.prompt, job?.title].some((text) =>
  typeof text === 'string' && (text === ref || text.startsWith(`${ref}\n`) || text.startsWith(`${ref}\r\n`)));
const validId = (id) => typeof id === 'string' && /^[A-Za-z0-9._-]{1,128}$/u.test(id) || Number.isSafeInteger(id);
const notSubmitted = () => Object.assign(new Error('authority unavailable'), { code: 'FACTORY_NOT_SUBMITTED' });
const maxJsonBytes = 1024 * 1024;

// hub-job.mjs does not export its helpers. This follows its credentials,
// single-commit bundle, upload and job submission protocol, but snapshots the
// requested commit rather than copying potentially dirty worktree files.
// Asynchronous on purpose. The bundle holds the whole tree (tens of MB) and took seconds to build; a synchronous
// git run blocked the event loop that long, so fetch could not retire the keep-alive connection that an earlier
// hub call left in its pool. The hub had closed it meanwhile, the upload went out on it and failed with "fetch
// failed" (ECONNRESET). With the loop running, idle connections are retired before the hub's keep-alive timeout.
function git(cwd, args, input) {
  return new Promise((resolve, reject) => {
    const child = execFile('git', args, { cwd, encoding: 'buffer', maxBuffer: 256 * 1024 * 1024, windowsHide: true },
      (error, stdout) => (error ? reject(error) : resolve(stdout)));
    child.stdin?.on('error', () => {}); // git may exit before reading its input; the exit code reports that
    child.stdin?.end(input);
  });
}

async function slimBundle(root, rev) {
  if (typeof rev !== 'string' || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(rev)) throw new Error('invalid revision');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'hubjob-'));
  const work = path.join(tmp, 'repo');
  try {
    fs.mkdirSync(work);
    const commit = (await git(root, ['cat-file', 'commit', rev])).toString('utf8');
    const tree = commit.match(/^tree ([a-f0-9]+)$/mu)?.[1];
    const author = commit.match(/^author .+$/mu)?.[0];
    const committer = commit.match(/^committer .+$/mu)?.[0];
    if (!tree || !author || !committer) throw new Error('invalid commit');
    const format = (await git(root, ['rev-parse', '--show-object-format'])).toString().trim();
    const objects = (await git(root, ['rev-parse', '--path-format=absolute', '--git-path', 'objects'])).toString().trim();
    if (objects.includes('\n')) throw new Error('invalid object path');
    await git(work, ['init', '-q', `--object-format=${format}`]);
    fs.writeFileSync(path.join(work, '.git', 'objects', 'info', 'alternates'), `${objects}\n`);
    // Preserve the source commit's identity, without changing Git configuration.
    const snapshot = `tree ${tree}\n${author}\n${committer}\n\nSnapshot\n`;
    const oid = (await git(work, ['hash-object', '-t', 'commit', '-w', '--stdin'], snapshot)).toString().trim();
    await git(work, ['update-ref', 'refs/heads/main', oid]);
    await git(work, ['symbolic-ref', 'HEAD', 'refs/heads/main']);
    const bundle = path.join(tmp, 'repo.bundle');
    await git(work, ['bundle', 'create', bundle, 'HEAD']);
    return { bundle, tmp };
  } catch (error) {
    fs.rmSync(tmp, { recursive: true, force: true });
    throw error;
  }
}

async function jsonResponse(response) {
  if (!response.ok) throw new Error('hub unavailable');
  const length = Number(response.headers.get('content-length'));
  if (length > maxJsonBytes) { await response.body?.cancel(); throw new Error('hub response too large'); }
  if (!response.body) throw new Error('invalid hub response');
  const reader = response.body.getReader();
  const chunks = [];
  let size = 0;
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > maxJsonBytes) { await reader.cancel(); throw new Error('hub response too large'); }
      chunks.push(value);
    }
  } finally { reader.releaseLock(); }
  return JSON.parse(Buffer.concat(chunks).toString('utf8'));
}

export function createHubClient({ env = process.env, root = process.cwd() } = {}) {
  const hub = () => loadRemoteHub(env).hub;
  async function call(method, route, body) {
    const source = hub();
    if (!source) throw new Error('hub unavailable');
    const headers = { Authorization: `Bearer ${source.token}`, 'User-Agent': 'ClaudeCodeHubClient/1.0' };
    if (body !== undefined) headers['Content-Type'] = Buffer.isBuffer(body) ? 'application/octet-stream' : 'application/json';
    const response = await fetch(`${source.url}${route}`, { method, headers,
      body: body === undefined || Buffer.isBuffer(body) ? body : JSON.stringify(body), signal: AbortSignal.timeout(15000) });
    return jsonResponse(response);
  }
  return {
    async listJobs() {
      const jobs = [];
      const ids = new Set();
      for (let pageNumber = 0; pageNumber < 5; pageNumber++) {
        // The repo's hub documentation does not specify an owner filter; hubs
        // that support this parameter can reduce the returned page size.
        const data = await call('GET', `/api/jobs?limit=60&offset=${pageNumber * 60}&owner=claude-code`);
        const page = Array.isArray(data) ? data : data?.items;
        if (!Array.isArray(page) || page.length > 60) throw new Error('invalid hub list');
        let added = 0;
        for (const job of page) {
          if (!job || !validId(job.id)) throw new Error('invalid hub list');
          if (!ids.has(String(job.id))) { ids.add(String(job.id)); jobs.push(job); added++; }
        }
        if (data?.complete === false) return { jobs, complete: false };
        if (!added && page.length || Number.isSafeInteger(data?.total) && ids.size >= data.total ||
            page.length < 60 && (!Number.isSafeInteger(data?.total) || ids.size >= data.total)) return { jobs, complete: true };
      }
      return { jobs, complete: false };
    },
    async poll(id) {
      const route = `/api/jobs/${encodeURIComponent(id)}`;
      const job = await call('GET', route);
      if (job?.status !== 'done') return job;
      return { ...job, result: await call('GET', `${route}/result`) };
    },
    async submit({ request, prompt, timeoutMs, authorize }) {
      const lane = request.context?.mustDifferFrom
        ? verifierLaneFor(env, request.context.mustDifferFrom) : laneFor(env);
      if (request.context?.mustDifferFrom && !lane) {
        throw Object.assign(new Error('no independent lane'), { code: 'FACTORY_NOT_SUBMITTED' });
      }
      if (!hub() || !lane) throw new Error('hub lane unavailable');
      const bundle = await slimBundle(root, request.context?.rev);
      try {
        if (typeof authorize !== 'function' || authorize() !== true) throw notSubmitted();
        const upload = await call('POST', '/api/uploads', fs.readFileSync(bundle.bundle));
        const uploadId = upload?.id ?? upload?.upload_id ?? upload;
        if (!validId(uploadId)) throw new Error('invalid hub upload');
        if (typeof authorize !== 'function' || authorize() !== true) throw notSubmitted();
        const job = await call('POST', '/api/jobs', { lane, prompt, repo: `upload:${uploadId}`,
          timeout: Math.ceil(timeoutMs / 1000), owner: 'claude-code', remote_id: request.id });
        return job?.id;
      } finally { fs.rmSync(bundle.tmp, { recursive: true, force: true }); }
    },
    canEnforce: () => false,
    canImplement: () => Boolean(hub() && laneFor(env)),
    identity: () => {
      const source = hub();
      return source ? createHash('sha256').update(source.url).digest('hex') : null;
    },
  };
}

// List caches are scoped to a dispatch cycle. Incomplete lists are unknown,
// never evidence that a job is absent.
export function createHubTransport({ client = createHubClient(), confirmationFile, delay = sleep } = {}) {
  let state = { status: 'fresh' };
  let cache;
  let probeAllowed = false;
  function loadState() {
    if (!confirmationFile) return;
    try {
      const saved = JSON.parse(fs.readFileSync(confirmationFile, 'utf8'));
      const identity = client.identity?.();
      state = identity && saved.identity && identity !== saved.identity ? { status: 'fresh' } : saved;
      if (!['fresh', 'confirmed', 'probing', 'unconfirmed'].includes(state.status)) state = { status: 'unconfirmed' };
    } catch (error) { state = { status: error.code === 'ENOENT' ? 'fresh' : 'unconfirmed' }; }
  }
  loadState();
  function persist(next) {
    state = { ...next, ...(client.identity?.() ? { identity: client.identity() } : {}) };
    if (!confirmationFile) return;
    fs.mkdirSync(path.dirname(confirmationFile), { recursive: true, mode: 0o700 });
    const temp = `${confirmationFile}.${randomUUID()}.tmp`;
    try {
      fs.writeFileSync(temp, `${JSON.stringify(state)}\n`, { flag: 'wx', mode: 0o600, flush: true });
      fs.renameSync(temp, confirmationFile);
    } finally { fs.rmSync(temp, { force: true }); }
  }
  async function list(refresh = false) {
    if (!cache || refresh) cache = (async () => {
      const value = await client.listJobs();
      if (!value || !Array.isArray(value.jobs)) throw new Error('invalid hub list');
      const ids = new Set();
      for (const job of value.jobs) {
        if (!job || !validId(job.id) || ids.has(String(job.id))) throw new Error('invalid hub list');
        ids.add(String(job.id));
      }
      return { kind: value.complete === true ? 'known' : 'unknown', jobs: value.jobs };
    })();
    return cache;
  }
  return {
    beginCycle() { cache = undefined; probeAllowed = false; loadState(); },
    reason() { return state.status === 'unconfirmed' || state.status === 'probing'
      ? 'hub reference unconfirmed after probe' : 'hub reference unavailable'; },
    async ready({ allowProbe = false, running = 0 } = {}) {
      const value = await list();
      if (value.kind === 'unknown') return false;
      if (state.status === 'fresh' && value.jobs.some((job) => own(job) && [job?.prompt, job?.title].some((text) =>
        typeof text === 'string' && /^FACTORY-REF: [a-f0-9]{64}(?:\r?\n|$)/u.test(text)))) persist({ status: 'confirmed' });
      probeAllowed = state.status === 'fresh' && allowProbe && running === 0;
      return state.status === 'confirmed' || probeAllowed;
    },
    async find(id) {
      const value = await list();
      if (value.kind === 'unknown') return { kind: 'unknown' };
      const jobs = value.jobs.filter((job) => own(job) && matches(job, reference(id)));
      if (jobs.length > 1) throw new Error('ambiguous hub reference');
      if (jobs.length && state.status === 'probing' && state.requestId === id) persist({ status: 'confirmed' });
      return jobs.length ? String(jobs[0].id) : null;
    },
    async canEnforce(spec) { return typeof client.canEnforce === 'function' && await client.canEnforce(spec) === true; },
    async canImplement() { return typeof client.canImplement === 'function' && await client.canImplement(implementSpec) === true; },
    async launch({ request, prompt, spec, timeoutMs, authorize }) {
      if (!(state.status === 'confirmed' || state.status === 'fresh' && probeAllowed) ||
          !prompt.startsWith(`${reference(request.id)}\n`)) throw new Error('hub reference not confirmed');
      if (request.kind === 'judge') {
        if (JSON.stringify(spec) !== JSON.stringify(judgeLaunchSpec()) || !await this.canEnforce(spec)) {
          throw new Error('judge launch spec cannot be enforced');
        }
      } else if (request.kind !== 'implement' || !await this.canImplement()) throw new Error('implementation lane unavailable');
      if (typeof client.submit !== 'function') throw new Error('hub submit unavailable');
      if (typeof authorize !== 'function' || authorize() !== true) throw notSubmitted();
      const probe = state.status === 'fresh';
      if (probe) persist({ status: 'probing', requestId: request.id });
      let id;
      const submittedPrompt = probe ? prompt.replace(`${reference(request.id)}\n`,
        `${reference(request.id)}\nFACTORY-PROBE: true\n`) : prompt;
      try { id = await client.submit({ request, prompt: submittedPrompt, spec, timeoutMs, authorize, probe }); }
      catch (error) {
        if (probe && error?.code === 'FACTORY_NOT_SUBMITTED') persist({ status: 'fresh' });
        throw error;
      }
      if (!validId(id)) throw new Error('invalid hub job id');
      if (probe) {
        let confirmed = false;
        for (let attempt = 0; attempt < 3; attempt++) {
          if (attempt) await delay(1000);
          try {
            const value = await list(true);
            if (value.jobs.some((job) => String(job.id) === String(id) && own(job) && matches(job, reference(request.id)))) {
              confirmed = true;
              break;
            }
          } catch { /* A missing or unavailable listing is not confirmation. */ }
        }
        persist({ status: confirmed ? 'confirmed' : 'unconfirmed' });
      }
      return String(id);
    },
    async poll(id) { return client.poll(id); },
  };
}
