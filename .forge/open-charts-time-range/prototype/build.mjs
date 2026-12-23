import fs from 'node:fs';
const u = f => new URL(f, import.meta.url);
fs.writeFileSync(u('index.html'), fs.readFileSync(u('template.html'), 'utf8').replace('/*DATA*/null', () => fs.readFileSync(u('data.json'), 'utf8')));
