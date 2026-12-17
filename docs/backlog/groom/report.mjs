// Renders groomed.json as one standalone HTML page (data embedded). Usage: node docs/backlog/groom/report.mjs <out.html>
import { readFileSync, writeFileSync } from 'node:fs';
const data = JSON.parse(readFileSync('docs/backlog/groom/groomed.json', 'utf8'));
const allocation = JSON.parse(readFileSync('docs/backlog/groom/allocation.json', 'utf8'));
const owners = new Map(allocation.rows.map((r) => [r.id, r.owner]));
for (const item of data.items) item.owner = owners.get(item.id) ?? 'Not allocated (Could or Won\'t)';
data.allocation = { counts: allocation.counts, problems: allocation.problems, overlaps: allocation.overlaps };
const page = readFileSync('docs/backlog/groom/report.tpl.html', 'utf8');
const safe = JSON.stringify(data).replaceAll('<', '\\u003c');
writeFileSync(process.argv[2] ?? 'docs/backlog/groom/backlog-report.html', page.replace('__DATA__', () => safe));
