// Renders groomed.json as one standalone HTML page (data embedded). Usage: node docs/backlog/groom/report.mjs <out.html>
import { readFileSync, writeFileSync } from 'node:fs';
const data = JSON.parse(readFileSync('docs/backlog/groom/groomed.json', 'utf8'));
const page = readFileSync('docs/backlog/groom/report.tpl.html', 'utf8');
const safe = JSON.stringify(data).replaceAll('<', '\\u003c');
writeFileSync(process.argv[2] ?? 'docs/backlog/groom/backlog-report.html', page.replace('__DATA__', () => safe));
