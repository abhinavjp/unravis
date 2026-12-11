// Preloaded into every Node process of a traced tool test (NODE_OPTIONS=--import <this file>). It records which repository files the
// process reads and which child processes it starts, and appends one JSON line to INSTANT_TRACE_OUT when the process exits.
// Recording is a Set insert per call; nothing is written until exit. Never throws into the traced program.
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import childProcess from 'node:child_process';
import { syncBuiltinESMExports, registerHooks } from 'node:module';
import { fileURLToPath } from 'node:url';

const out = process.env.INSTANT_TRACE_OUT;
const root = (process.env.INSTANT_TRACE_ROOT || '').replace(/\\/g, '/').replace(/\/$/, '');
if (out && root) {
  const lower = process.platform === 'win32';
  const norm = (p) => { try { return path.resolve(String(p)).replace(/\\/g, '/'); } catch { return ''; } };
  const rel = (abs) => {
    const a = lower ? abs.toLowerCase() : abs, r = lower ? root.toLowerCase() : root;
    return a === r ? '.' : a.startsWith(r + '/') ? abs.slice(root.length + 1) : null;
  };
  const reads = new Set(), dirs = new Set(), opaque = new Set(), envNames = new Set(), ext = new Set();
  const nodeDir = norm(path.dirname(process.execPath));
  const tmp = norm(os.tmpdir());
  const rec = (set, p) => { try { if (typeof p !== 'string' && !(p instanceof URL) && !Buffer.isBuffer(p)) return; const abs = norm(p instanceof URL ? p.pathname.replace(/^\//, '') : p); const r = rel(abs); if (r !== null) { if (!r.startsWith('.git/')) set.add(r); } else if (!abs.startsWith(tmp) && !abs.startsWith(nodeDir) && abs.length > 3) ext.add(path.basename(abs)); /* state outside the repository: the run cannot be proven repeatable */ } catch { /* never break the program */ } };

  const SKIP_ENV = new Set(['PWD', 'OLDPWD', 'INIT_CWD', 'INSTANT_TRACE_ROOT', 'INSTANT_TRACE_OUT', 'NODE_OPTIONS', '_', 'PATH', 'Path', 'npm_config_local_prefix', 'npm_package_json']);
  const wrap = (obj, name, set) => {
    const orig = obj[name];
    if (typeof orig !== 'function') return;
    obj[name] = function (p, ...rest) { rec(set, p); return orig.call(this, p, ...rest); };
  };
  for (const n of ['readFileSync', 'openSync', 'statSync', 'lstatSync', 'existsSync', 'accessSync', 'createReadStream', 'readFile', 'open', 'stat', 'lstat', 'access', 'realpathSync', 'readlinkSync', 'copyFileSync', 'cpSync']) wrap(fs, n, reads);
  for (const n of ['readdirSync', 'readdir', 'opendirSync', 'opendir']) wrap(fs, n, dirs);
  for (const n of ['readFile', 'open', 'stat', 'lstat', 'access', 'copyFile', 'cp']) wrap(fs.promises, n, reads);
  wrap(fs.promises, 'readdir', dirs); wrap(fs.promises, 'opendir', dirs);

  // A child that is not Node is opaque (we cannot see what it reads) unless it works outside the repository and is not handed a repository path.
  const inRepo = (p) => rel(norm(p)) !== null;
  const note = (cmd, args, opts) => {
    try {
      const c = String(cmd);
      const base = path.basename(c).toLowerCase().replace(/\.exe$/, '');
      const isNode = norm(c) === norm(process.execPath) || base === 'node';
      if (isNode) { // its script is a read; the child is traced through NODE_OPTIONS
        const a = Array.isArray(args) ? args : [];
        const script = a.find((x) => typeof x === 'string' && !x.startsWith('-'));
        if (script) rec(reads, path.resolve(opts?.cwd || process.cwd(), script));
        return;
      }
      const cwd = opts?.cwd ? norm(opts.cwd) : norm(process.cwd());
      const argv = Array.isArray(args) ? args.map(String) : [];
      // handed the repository: a path inside it in an argument, or in an environment variable it is given (relative paths in a temp directory are the copy's own)
      const mentions = (x) => { const v = String(x).replace(/\\/g, '/'); return (lower ? v.toLowerCase() : v).includes(lower ? root.toLowerCase() : root); };
      const handed = argv.some(mentions) || (opts?.env && Object.entries(opts.env).some(([k, v]) => !SKIP_ENV.has(k) && typeof v === 'string' && v.length < 2000 && mentions(v)));
      if (inRepo(cwd) || handed) {
        // name the subcommand: `git ls-files` depends on the file list only, `git diff` on commits (see memo.mjs)
        const sub = base === 'git' ? argv.find((x) => !x.startsWith('-') && !/[\\/]/.test(x) && !/^\d+$/.test(x)) : '';
        opaque.add(sub ? `${base}:${sub}` : base);
      }
    } catch { /* ignore */ }
  };
  for (const n of ['spawn', 'spawnSync', 'execFile', 'execFileSync']) {
    const orig = childProcess[n];
    childProcess[n] = function (cmd, args, opts) {
      if (!Array.isArray(args)) { opts = args; args = []; }
      note(cmd, args, opts);
      return orig.apply(this, arguments);
    };
  }
  for (const n of ['exec', 'execSync']) {
    const orig = childProcess[n];
    childProcess[n] = function (cmd, opts) { opaque.add(`shell:${String(cmd).split(/\s+/)[0]}`); return orig.apply(this, arguments); };
  }
  // Modules (import and require) are read by the loader, not through fs: record each one that resolves to a repository file.
  try {
    registerHooks({
      load(url, context, nextLoad) {
        try { if (url.startsWith('file:')) rec(reads, fileURLToPath(url)); } catch { /* ignore */ }
        return nextLoad(url, context);
      },
    });
  } catch { /* an older Node: the fs reads still show most of it */ }
  // Environment variables the program looks at are inputs too.
  try {
    const real = process.env;
    let skip = 0; // `{ ...process.env }` calls ownKeys and then get for every name: copying the environment is not reading all of it
    process.env = new Proxy(real, {
      ownKeys(t) { const k = Reflect.ownKeys(t); skip = k.length; queueMicrotask(() => { skip = 0; }); return k; },
      get(t, k, r) { if (skip > 0) skip--; else if (typeof k === 'string' && !k.startsWith('INSTANT_TRACE') && k !== 'NODE_OPTIONS') envNames.add(k); return Reflect.get(t, k, r); },
      has(t, k) { if (typeof k === 'string') envNames.add(k); return Reflect.has(t, k); },
    });
  } catch { /* ignore */ }
  syncBuiltinESMExports();

  process.on('exit', () => {
    try {
      fs.appendFileSync(out, JSON.stringify({ pid: process.pid, reads: [...reads].sort(), dirs: [...dirs].sort(), opaque: [...opaque].sort(), env: [...envNames].sort(), ext: [...ext].sort().slice(0, 20) }) + '\n');
    } catch { /* ignore */ }
  });
}
