// Shared pieces of the live-verify harness: seeded dataset, the stand-in RESP server, a tiny RESP client.
import net from 'node:net';
import crypto from 'node:crypto';

export const sha256 = (buf) => crypto.createHash('sha256').update(buf).digest('hex');

// mulberry32: the same seed always gives the same sequence on every machine.
export function prng(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// The dataset: one INFO figure set per recorder round, fixed by (seed, n). A spike sits in rounds spikeFrom..spikeTo-1
// so a time window can be asserted to include or exclude it.
export function redisDataset({ seed = 20261222, n = 40, spikeFrom = 20, spikeTo = 25 } = {}) {
  const rnd = prng(seed);
  const rows = [];
  for (let i = 0; i < n; i++) {
    const spike = i >= spikeFrom && i < spikeTo;
    rows.push({
      i,
      connected_clients: 5 + Math.floor(rnd() * 10),
      used_memory: 1_000_000 + i * 1000 + Math.floor(rnd() * 500),
      instantaneous_ops_per_sec: spike ? 9000 : 100 + Math.floor(rnd() * 200),
      keyspace_hits: 1000 * (i + 1),
      keyspace_misses: 10 * (i + 1),
    });
  }
  return { seed, n, spikeFrom, spikeTo, rows };
}

const bulk = (s) => `$${Buffer.byteLength(s)}\r\n${s}\r\n`;

function infoText(r) {
  return [
    '# Server', 'redis_version:7.2.4', 'redis_mode:standalone', 'role:master', 'uptime_in_seconds:' + (3600 + r.i * 15),
    '# Clients', 'connected_clients:' + r.connected_clients, 'blocked_clients:0', 'maxclients:10000',
    '# Memory', 'used_memory:' + r.used_memory, 'used_memory_rss:' + (r.used_memory + 4096), 'maxmemory:0',
    '# Stats', 'total_connections_received:' + (50 + r.i), 'total_commands_processed:' + (r.i + 1) * 500,
    'instantaneous_ops_per_sec:' + r.instantaneous_ops_per_sec, 'keyspace_hits:' + r.keyspace_hits, 'keyspace_misses:' + r.keyspace_misses,
    'expired_keys:0', 'evicted_keys:0', 'rejected_connections:0',
    '# Keyspace', 'db0:keys=1000,expires=10,avg_ttl=0', '',
  ].join('\r\n');
}

// A stand-in that speaks RESP and answers INFO from the seeded dataset (one dataset row per INFO call). It is NOT Redis:
// evidence from it is tier "emulated" and can never promote a backlog item to live-verified.
export function startEmulatedRedis(dataset) {
  let infoCalls = 0;
  const server = net.createServer((sock) => {
    let buf = '';
    sock.on('data', (d) => {
      buf += d.toString('latin1');
      for (;;) {
        const args = parseCommand(buf);
        if (!args) return;
        buf = buf.slice(args.used);
        const cmd = args.argv[0].toUpperCase();
        if (process.env.LV_DEBUG) console.error('RESP<-', JSON.stringify(args.argv));
        if (cmd === 'PING') sock.write('+PONG\r\n');
        else if (cmd === 'INFO' && args.argv.length === 1) {
          const row = dataset.rows[Math.min(infoCalls++, dataset.rows.length - 1)];
          sock.write(bulk(infoText(row)));
        } else if (cmd === 'INFO') sock.write(bulk('# Commandstats\r\ncmdstat_get:calls=10,usec=100,usec_per_call=10.00\r\n'));
        else if (cmd === 'SLOWLOG') sock.write('*0\r\n');
        else sock.write('-ERR unknown command\r\n');
      }
    });
    sock.on('error', () => {});
  });
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve({
      port: server.address().port,
      banner: { flavour: 'emulated-resp', redis_version: '7.2.4 (claimed by stand-in)' },
      infoCalls: () => infoCalls,
      stop: () => new Promise((r) => server.close(() => r())),
    }));
  });
}

function parseCommand(s) {
  if (!s.startsWith('*')) return null;
  let p = s.indexOf('\r\n');
  if (p < 0) return null;
  const n = parseInt(s.slice(1, p), 10);
  p += 2;
  const argv = [];
  for (let k = 0; k < n; k++) {
    if (s[p] !== '$') return null;
    const e = s.indexOf('\r\n', p);
    if (e < 0) return null;
    const len = parseInt(s.slice(p + 1, e), 10);
    const start = e + 2;
    if (s.length < start + len + 2) return null;
    argv.push(s.slice(start, start + len));
    p = start + len + 2;
  }
  return { argv, used: p };
}

// Minimal RESP client for seeding and banner reads against a REAL server.
export function respCall(port, argv, timeoutMs = 3000) {
  return new Promise((resolve, reject) => {
    const sock = net.connect(port, '127.0.0.1');
    let data = '';
    const t = setTimeout(() => { sock.destroy(); reject(new Error('resp timeout')); }, timeoutMs);
    sock.on('connect', () => sock.write(`*${argv.length}\r\n` + argv.map((a) => bulk(String(a))).join('')));
    sock.on('data', (d) => { data += d.toString('latin1'); if (/\r\n$/.test(data)) { clearTimeout(t); sock.end(); resolve(data); } });
    sock.on('error', (e) => { clearTimeout(t); reject(e); });
  });
}
