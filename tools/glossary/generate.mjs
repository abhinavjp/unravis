// BL-1068: writes internal/glossary/glossary.json from the screen's own glossary (web/src/lib/copy/deck.ts), so the
// command line and the AI tools say the same words as the Help drawer. Run after editing the deck: node tools/glossary/generate.mjs
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';

const root = new URL('../../', import.meta.url);
export const OUTPUT = new URL('internal/glossary/glossary.json', root);

export async function render() {
  const source = fs.readFileSync(new URL('web/src/lib/copy/deck.ts', root), 'utf8');
  // The deck is plain data: only its type import and type note have to go for Node to load it.
  const script = source.replace(/^import type .*$/m, '').replace('export const deck: Deck =', 'export const deck =');
  const { deck } = await import('data:text/javascript,' + encodeURIComponent(script));
  const terms = [...deck.terms].sort((a, b) => a.term.localeCompare(b.term, 'en', { sensitivity: 'base', numeric: true }));
  return JSON.stringify(terms.map(({ id, term, hint, definition, notMeaning, aliases = [] }) => ({ id, term, hint, definition, notMeaning, aliases })), null, 1) + '\n';
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) fs.writeFileSync(OUTPUT, await render());
