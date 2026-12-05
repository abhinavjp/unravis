import { readdirSync, readFileSync, existsSync } from 'node:fs';
import { resolve, join, relative, isAbsolute } from 'node:path';
import { pathToFileURL } from 'node:url';
export function checkDrift(root) {
  const dir = join(root, 'docs/prototypes/drift');
  const entries = [];
  for (const file of readdirSync(dir).filter(f => f.endsWith('.md'))) {
    const text = readFileSync(join(dir, file), 'utf8');
    const front = text.match(/^---\s*\r?\n([\s\S]*?)\r?\n---\s*(?:\r?\n|$)/);
    if (!front || !/^id\s*:/m.test(front[1])) continue;
    const row = Object.fromEntries(front[1].split(/\r?\n/).map(line => line.match(/^([\w-]+):\s*(.*?)\s*$/)).filter(Boolean).map(m => [m[1], m[2].replace(/\s+#.*$/, '').replace(/^['"]|['"]$/g, '').trim()]));
    entries.push({ ...row, file });
  }
  const exists = value => {
    if (!value) return false;
    if (/^https?:\/\//i.test(value)) return true;
    const full = resolve(root, value), rel = relative(root, full);
    return !rel.startsWith('..') && !isAbsolute(rel) && existsSync(full);
  };
  let bad = false;
  for (const e of entries) {
    if (e.status === 'open') { console.log(`OPEN ${e.id}: ${e.screen} (${e.cause})`); bad = true; }
    else if (e.status === 'closed') { if (!exists(e['check-added'])) { console.error(`${e.id}: closed strike has no existing check-added`); bad = true; } }
    else { console.error(`${e.id}: invalid or missing status`); bad = true; }
    if (!e.cause || !e.screen || !e.date || !e.id) { console.error(`${e.file}: incomplete strike front matter`); bad = true; }
  }
  const causes = new Map();
  for (const e of entries) if (e.cause) causes.set(e.cause, [...(causes.get(e.cause) ?? []), e]);
  for (const [cause, rows] of causes) if (rows.length >= 2 && !rows.some(e => exists(e['check-added']))) { console.error(`${cause}: ${rows.length} strikes require a process-fix check`); bad = true; }
  if (!bad) console.log('drift gate: no blocking strikes');
  return bad ? 1 : 0;
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) { try { process.exitCode = checkDrift(process.argv[2] ? resolve(process.argv[2]) : resolve('.')); } catch (e) { console.error(`drift gate could not run: ${e.message}`); process.exitCode = 1; } }
