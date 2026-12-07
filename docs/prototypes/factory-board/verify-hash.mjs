// Prints the SHA-256 of the prototype with its build record removed. It must equal the "Build hash" shown on the approval page.
import fs from 'node:fs';
import crypto from 'node:crypto';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const here = path.dirname(fileURLToPath(import.meta.url));
const file = process.argv[2] ?? path.join(here, 'factory-board-prototype.html');
const html = fs.readFileSync(file, 'utf8');
const core = html.replace(/<script id="build-meta">[\s\S]*?<\/script>/, '<!--BUILD-META-->');
const hash = crypto.createHash('sha256').update(core).digest('hex');
const m = /"hash":"([0-9a-f]{64})"/.exec(html)?.[1];
console.log(hash);
console.log(m === hash ? 'MATCH: equals the build hash recorded in the file' : `MISMATCH: the file records ${m ?? 'no hash'}`);
process.exit(m === hash ? 0 : 1);
