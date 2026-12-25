// Preloaded into every Node process of a traced tool test (NODE_OPTIONS=--import <this file>). It records which repository files the
// process reads and which child processes it starts. It appends a START line at load and an END line at exit to INSTANT_TRACE_OUT; a process
// that never writes its END line (killed) makes the whole trace incomplete, and an incomplete trace is never recorded (memo.mjs).
// Recording is a Set insert per call. Never throws into the traced program.
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import childProcess from 'node:child_process';
import { syncBuiltinESMExports, registerHooks } from 'node:module';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const out = process.env.INSTANT_TRACE_OUT;
const root = (process.env.INSTANT_TRACE_ROOT || '').replace(/\\/g, '/').replace(/\/$/, '');
if (out && root) {
  const lower = process.platform === 'win32';
  const norm = (p) => { try { return path.resolve(String(p)).replace(/\\/g, '/'); } catch { return ''; } };
  const rel = (abs) => {
    const a = lower ? abs.toLowerCase() : abs, r = lower ? root.toLowerCase() : root;
    return a === r ? '.' : a.startsWith(r + '/') ? abs.slice(root.length + 1) : null;
  };
  const reads = new Set(), dirs = new Set(), trees = new Set(), opaque = new Set(), envNames = new Set(), ext = new Set();
  const nodeDir = norm(path.dirname(process.execPath));
  const tmp = norm(os.tmpdir());
  const rec = (set, p) => { try { if (typeof p !== 'string' && !(p instanceof URL) && !Buffer.isBuffer(p)) return; const abs = p instanceof URL ? norm(fileURLToPath(p)) : (typeof p === 'string' && p.startsWith('file:')) ? norm(fileURLToPath(p)) : norm(p); const r = rel(abs); if (r !== null) { if (!r.startsWith('.git/')) set.add(r); } else if (!abs.startsWith(tmp) && !abs.startsWith(nodeDir) && abs.length > 3) ext.add(path.basename(abs)); /* state outside the repository: the run cannot be proven repeatable */ } catch { /* never break the program */ } };

  const SKIP_ENV = new Set(['PWD', 'OLDPWD', 'INIT_CWD', 'INSTANT_TRACE_ROOT', 'INSTANT_TRACE_OUT', 'NODE_OPTIONS', '_', 'PATH', 'Path', 'npm_config_local_prefix', 'npm_package_json']);
  const recursive = (rest) => rest.some((x) => x && typeof x === 'object' && x.recursive === true);
  const wrap = (obj, name, set, treeIfRecursive) => {
    const orig = obj[name];
    if (typeof orig !== 'function') return;
    const wrapped = function (p, ...rest) { rec(treeIfRecursive && recursive(rest) ? trees : set, p); return orig.call(this, p, ...rest); };
    if (orig.native) { wrapped.native = orig.native; wrap(wrapped, 'native', set); } // fs.realpathSync.native and fs.realpath.native are reads too
    obj[name] = wrapped;
  };
  for (const n of ['readFileSync', 'openSync', 'statSync', 'lstatSync', 'existsSync', 'accessSync', 'createReadStream', 'realpathSync', 'readlinkSync', 'openAsBlob', 'copyFileSync',
    'readFile', 'open', 'stat', 'lstat', 'access', 'exists', 'realpath', 'readlink', 'copyFile']) wrap(fs, n, reads);
  for (const n of ['readdirSync', 'readdir', 'opendirSync', 'opendir']) wrap(fs, n, dirs, true);
  for (const n of ['cpSync', 'cp']) wrap(fs, n, reads, true); // a recursive copy reads the whole subtree
  for (const n of ['readFile', 'open', 'stat', 'lstat', 'access', 'copyFile', 'realpath', 'readlink']) wrap(fs.promises, n, reads);
  wrap(fs.promises, 'readdir', dirs, true); wrap(fs.promises, 'opendir', dirs, true); wrap(fs.promises, 'cp', reads, true);

  // A child that is not Node is opaque (we cannot see what it reads) unless it works outside the repository and is not handed a repository path.
  const inRepo = (p) => rel(norm(p)) !== null;
  // git shapes whose inputs memo.mjs models; any other question put to git is its own unmodelled label (it may depend on refs, the index, the network)
  const LSFILES_OK = new Set(['-z', '-c', '-o', '--cached', '--others', '--exclude-standard', '--full-name', '--']);
  const REVPARSE_OK = new Set(['HEAD', '--show-toplevel', '--git-dir', '--abbrev-ref', '--is-inside-work-tree', '--short', '--verify', '-q', '--quiet']);
  const gitLabel = (argv) => {
    const i = argv.findIndex((x) => !x.startsWith('-') && !/[\\/]/.test(x) && !/^\d+$/.test(x));
    const sub = i < 0 ? '' : argv[i], rest = i < 0 ? [] : argv.slice(i + 1);
    if (sub === 'ls-files' && rest.every((x) => LSFILES_OK.has(x) || (!x.startsWith('-') && !path.isAbsolute(x) && !x.startsWith('..')))) return 'git:ls-files';
    if (sub === 'rev-parse' && rest.every((x) => REVPARSE_OK.has(x))) return 'git:rev-parse-head';
    return `git:${sub || '?'}!`;
  };
  // A Node child keeps the tracer only if its env still carries it; one given its own env without it is invisible.
  const tracedEnv = (env) => !env || (env.INSTANT_TRACE_OUT && String(env.NODE_OPTIONS || '').includes('trace.mjs'));
  const note = (cmd, args, opts, isFork) => {
    try {
      const c = String(cmd);
      const base = path.basename(c).toLowerCase().replace(/\.exe$/, '');
      const argv = Array.isArray(args) ? args.map(String) : [];
      const isNode = isFork || norm(c) === norm(process.execPath) || base === 'node';
      if (isNode) { // its script is a read; the child is traced through NODE_OPTIONS
        const script = isFork ? c : argv.find((x) => !x.startsWith('-'));
        if (script) rec(reads, path.resolve(opts?.cwd || process.cwd(), script));
        if (!tracedEnv(opts?.env)) opaque.add('node-untraced');
        return;
      }
      const cwd = opts?.cwd ? norm(opts.cwd) : norm(process.cwd());
      // handed the repository: a repository path as the command, in an argument, or in an environment variable it is given
      const mentions = (x) => { const v = String(x).replace(/\\/g, '/'); return (lower ? v.toLowerCase() : v).includes(lower ? root.toLowerCase() : root); };
      const handed = mentions(c) || argv.some(mentions) || (opts?.env && Object.entries(opts.env).some(([k, v]) => !SKIP_ENV.has(k) && typeof v === 'string' && v.length < 2000 && mentions(v)));
      if (inRepo(cwd) || handed) opaque.add(base === 'git' ? gitLabel(argv) : base);
    } catch { /* ignore */ }
  };
  for (const n of ['spawn', 'spawnSync', 'execFile', 'execFileSync']) {
    const orig = childProcess[n];
    childProcess[n] = function (cmd, args, opts) {
      if (!Array.isArray(args)) { opts = args; args = []; }
      note(cmd, args, opts, false);
      return orig.apply(this, arguments);
    };
  }
  { const orig = childProcess.fork; childProcess.fork = function (mod, args, opts) { if (!Array.isArray(args)) { opts = args; args = []; } note(mod, args, opts, true); return orig.apply(this, arguments); }; }
  for (const n of ['exec', 'execSync']) {
    const orig = childProcess[n];
    childProcess[n] = function (cmd, opts) { opaque.add(`shell:${String(cmd).split(/\s+/)[0]}`); return orig.apply(this, arguments); };
  }
  // util.promisify(execFile) and (exec) use a custom promisified form that calls the ORIGINAL function: without this, a wrapped function
  // would resolve to a bare string (breaking `const { stdout } = await run(...)`) and the child would never be noted.
  for (const n of ['execFile', 'exec']) {
    const wrapped = childProcess[n];
    Object.defineProperty(wrapped, promisify.custom, { configurable: true, value: (...args) => {
      const { promise, resolve, reject } = Promise.withResolvers();
      promise.child = wrapped(...args, (err, stdout, stderr) => { if (err !== null) { err.stdout = stdout; err.stderr = stderr; reject(err); } else resolve({ stdout, stderr }); });
      return promise;
    } });
  }
  // Modules (import and require) are read by the loader, not through fs: record each repository module and the package.json files that decide how it loads.
  try {
    registerHooks({
      load(url, context, nextLoad) {
        try {
          if (url.startsWith('file:')) {
            const file = fileURLToPath(url);
            rec(reads, file);
            let d = path.dirname(file);
            for (let i = 0; i < 12 && inRepo(d); i++) { rec(reads, path.join(d, 'package.json')); const up = path.dirname(d); if (up === d) break; d = up; }
          }
        } catch { /* ignore */ }
        return nextLoad(url, context);
      },
    });
  } catch { /* an older Node: the fs reads still show most of it */ }
  // Environment variables the program looks at are inputs too. A copy (`{ ...process.env }`, Object.keys) asks for each property descriptor first; a real read does not.
  try {
    const real = process.env;
    let pending = null;
    process.env = new Proxy(real, {
      getOwnPropertyDescriptor(t, k) { pending = k; queueMicrotask(() => { pending = null; }); return Reflect.getOwnPropertyDescriptor(t, k); },
      get(t, k, r) { if (pending === k) pending = null; else if (typeof k === 'string' && !k.startsWith('INSTANT_TRACE') && k !== 'NODE_OPTIONS') envNames.add(k); return Reflect.get(t, k, r); },
      has(t, k) { if (typeof k === 'string') envNames.add(k); return Reflect.has(t, k); },
      // Writes go straight to the real environment: through the proxy as receiver they would try to define an accessor-like property, which process.env refuses.
      set(t, k, v) { t[k] = v; return true; },
      defineProperty(t, k, d) { if ('value' in d) { t[k] = d.value; return true; } return false; },
      deleteProperty(t, k) { delete t[k]; return true; },
    });
  } catch { /* ignore */ }
  syncBuiltinESMExports();

  const emit = (o) => { try { fs.appendFileSync(out, JSON.stringify({ pid: process.pid, ...o }) + '\n'); } catch { /* ignore */ } };
  emit({ start: true });
  process.on('exit', () => emit({ end: true, reads: [...reads].sort(), dirs: [...dirs].sort(), trees: [...trees].sort(), opaque: [...opaque].sort(), env: [...envNames].sort(), ext: [...ext].sort().slice(0, 20) }));
}
