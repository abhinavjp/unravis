// Writes the small sample files the specs import and compare against.
// Run:  node fixtures/make-fixtures.mjs           (from tools/e2e) writes them
//       node fixtures/make-fixtures.mjs --check   compares the checked-in files with what this script makes; exit 1 on any difference
// The files are checked in; this script is the one place that says how they were made.
// Everything is fixed text: no clock, no random numbers, so a re-run changes no byte.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, 'files');
const check = process.argv.includes('--check');
/** Every file this script makes, by name, in the order it makes them. */
const made = new Map();
const make = (path, text) => made.set(path, Buffer.from(text, 'utf8'));

// An nginx access log in the combined format with the two timing fields the importer reads.
// Twenty-four requests, two seconds apart, on 20 Oct 2026, UTC (the 12 samples below repeat twice).
const paths = [
  ['GET', '/api/v1/orders/12345?page=2', 200, 1200, '0.125', '0.120'],
  ['POST', '/api/v1/orders', 201, 310, '0.310', '0.300'],
  ['GET', '/api/v1/orders/12346', 200, 1180, '0.098', '0.090'],
  ['GET', '/api/v1/customers/77', 200, 640, '0.045', '0.040'],
  ['GET', '/api/v1/orders/12347', 404, 90, '0.012', '0.010'],
  ['PUT', '/api/v1/orders/12345', 200, 400, '0.220', '0.210'],
  ['GET', '/api/v1/customers/78', 200, 650, '0.051', '0.048'],
  ['GET', '/api/v1/orders/12348?page=1', 200, 1210, '0.640', '0.630'],
  ['POST', '/api/v1/orders', 500, 120, '1.250', '1.240'],
  ['GET', '/api/v1/orders/12349', 200, 1190, '0.101', '0.095'],
  ['GET', '/api/v1/customers/79', 200, 655, '0.047', '0.044'],
  ['DELETE', '/api/v1/orders/12350', 204, 0, '0.060', '0.055']
];

function line(i, time, p) {
  const [method, path, status, bytes, rt, urt] = p;
  const ip = '192.0.2.' + (10 + (i % 4));
  return `${ip} - - [${time}] "${method} ${path} HTTP/1.1" ${status} ${bytes} "-" "synthetic-agent/1.0" ${rt} ${urt}`;
}

const N = 24;
const stamp = (i) => `20/Oct/2026:08:00:${String(6 + i * 2).padStart(2, '0')} +0000`;
const pick = (i) => paths[i % paths.length];
const good = Array.from({ length: N }, (_, i) => line(i, stamp(i), pick(i)));
make(join(out, 'access-good.log'), good.join('\n') + '\n');

// The same file with a time the calendar does not have in the third line (31 February).
// One bad row in 24 is under the 5 percent refusal limit, so it imports with one rejected row.
const bad = Array.from({ length: N }, (_, i) => line(i, i === 2 ? '31/Feb/2026:08:00:16 +0000' : stamp(i), pick(i)));
make(join(out, 'access-bad-time.log'), bad.join('\n') + '\n');

// A file with nothing in it.
make(join(out, 'empty.log'), '');

// One line longer than the 64 KiB line limit the access-log importer holds (a small stand-in
// for an oversized file: the real byte cap is 2 GiB and cannot be built in a test).
const longPath = '/api/v1/search?q=' + 'x'.repeat(70 * 1024);
make(join(out, 'access-long-line.log'), [good[0], line(1, '20/Oct/2026:08:00:11 +0000', ['GET', longPath, 200, 10, '0.010', '0.010']), good[2]].join('\n') + '\n');

// Expected CSV of the report for a new case named "Snapshot Case" before any analysis: a byte order
// mark, LF line ends, cells quoted only where they hold a comma or a quote. {CASE} stands for the case id.
const bom = String.fromCharCode(0xfeff);
const csv = [
  'section,item,status,normal stretch,slow stretch,text',
  'case,Snapshot Case,,,,"Case {CASE}, report made 20 Oct 2026 09:00 UTC"',
  'notice,,Cannot test yet,,,"Nothing has been analysed in this case yet. Pick a slow stretch and a normal stretch in Guided analysis, then export again."',
  'note,,,,,"Typed notes are printed as written, with secrets removed."',
  'footer,,,,,"No request payloads, no user ids, no connection details, no passwords. Dates in UTC. Unravis only reads."'
];
make(join(out, 'report-empty.csv'), bom + csv.join('\n') + '\n');

// Files for the "Import files" panel of the wizard: an IIS W3C log (UTC), an HTTP.sys error log (server local time) and a text file no kind fits.
const iisHead = [
  '#Software: Microsoft Internet Information Services 10.0',
  '#Version: 1.0',
  '#Date: 2026-10-20 08:00:00',
  '#Fields: date time s-sitename s-computername cs-method cs-uri-stem cs-uri-query s-port cs-username sc-status sc-substatus sc-win32-status time-taken'
].join('\n') + '\n';
const w3c = Array.from({ length: 12 }, (_, i) => {
  const p = pick(i);
  return `2026-10-20 08:00:${String(6 + i * 2).padStart(2, '0')} W3SVC1 WEB-A ${p[0]} ${p[1].split('?')[0]} - 443 - ${p[2]} 0 0 ${Math.round(Number(p[4]) * 1000)}`;
});
make(join(out, 'u_ex261020.log'), iisHead + w3c.join('\n') + '\n');
const httperrHead = [
  '#Software: Microsoft HTTP API 2.0',
  '#Version: 1.0',
  '#Date: 2026-10-20 08:00:00',
  '#Fields: date time c-ip c-port s-ip s-port cs-version cs-method cs-uri sc-status s-siteid s-reason s-queuename'
].join('\n') + '\n';
make(join(out, 'httperr1.log'), httperrHead + [
  '2026-10-20 08:00:10 192.0.2.50 51000 192.0.2.10 443 HTTP/1.1 GET /api/v1/orders/42 503 1 QueueFull DefaultAppPool',
  '2026-10-20 08:00:20 192.0.2.51 51001 192.0.2.10 443 HTTP/1.1 - - - - Connection_Dropped -',
  '2026-10-20 08:00:30 192.0.2.52 51002 192.0.2.10 443 HTTP/1.1 POST /api/v1/orders 400 2 BadRequest DefaultAppPool'
].join('\n') + '\n');
make(join(out, 'notes.txt'), 'Notes from the call. Nothing here is a log.\n');

// An application log in log4net "blocks" (the importer log4net-blocks): forty blocks seven seconds and 13 ms apart on 19 Oct 2026, CRLF line ends,
// a blank line between blocks. Block 9 is a Redis timeout (WARN), block 10 an unhandled SQL timeout with a stack line (ERROR), block 23 has a time
// nobody can read, block 40 is Application_End (FATAL). Its name does not say "log"; its first lines do (wizard-import-files.spec.ts).
const l4nStart = Date.UTC(2026, 9, 19, 9, 57, 0);
const l4nTime = (n) => new Date(l4nStart + n * 7013).toISOString().replace('T', ' ').slice(0, 23);
const l4nBlock = (n) => {
  const special = {
    9: { logger: 'StackExchange.Redis.ConnectionMultiplexer', type: 'WARN', ip: 14, text: [`Timeout performing GET (5000ms), next: GET session:key-${n}, inst: 0, qu: 0, qs: 41, in: 8192, serverEndpoint: redis-a.example.test:6379, v: 2.6.122.38350`] },
    10: { type: 'ERROR', ip: 13, text: [`Unhandled error for order-${n}`, 'System.TimeoutException: The operation has timed out. ---> System.Data.SqlClient.SqlException: Timeout expired.', '   at Synthetic.Api.OrdersController.Get(Int32 id) in C:\\src\\Synthetic\\OrdersController.cs:line 42'] },
    23: { ip: 14, time: 'not a time at all', text: ['Block with a time nobody can read'] },
    40: { logger: 'Synthetic.Api.Global', type: 'FATAL', ip: 16, text: ['Application_End'] }
  }[n] ?? {};
  const time = special.time ?? l4nTime(n);
  return [
    'Logger name: ' + (special.logger ?? 'Synthetic.Api.OrdersController'),
    'Type: ' + (special.type ?? 'INFO'),
    'Server Time: ' + time,
    'UTC Time: ' + time,
    'Application URL: https://app.example.test/api/orders/' + n,
    'User IP: 192.0.2.' + (special.ip ?? 10 + (n % 5)),
    ...(special.text ?? [`Request handled for order-${n}`])
  ].join('\r\n');
};
make(join(out, 'app-log4net.txt'), Array.from({ length: 40 }, (_, i) => l4nBlock(i + 1)).join('\r\n\r\n') + '\r\n');

make(join(out, 'README.txt'), 'Made by make-fixtures.mjs. Do not edit by hand.\n');

if (check) {
  const differ = [...made].filter(([path, bytes]) => !existsSync(path) || !readFileSync(path).equals(bytes)).map(([path]) => path);
  if (differ.length) {
    console.error('these checked-in fixtures differ from what make-fixtures.mjs makes (run it and commit the result):\n  ' + differ.join('\n  '));
    process.exit(1);
  }
  console.log(made.size + ' fixtures match make-fixtures.mjs');
} else {
  mkdirSync(out, { recursive: true });
  for (const [path, bytes] of made) writeFileSync(path, bytes);
  console.log('fixtures written to ' + out);
}
