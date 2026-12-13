// Reads cached project-chat pages (raw tool-result text) into a flat message list.
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
export function loadChat(dir) {
  const msgs = new Map();
  for (const f of readdirSync(dir).filter(f => f.endsWith('.txt')).sort()) {
    const t = readFileSync(join(dir, f), 'utf8');
    const s = t.indexOf('{"messages"'); if (s < 0) continue;
    let j; try { j = JSON.parse(t.slice(s, t.lastIndexOf('}') + 1)); } catch { continue; }
    for (const m of j.messages) msgs.set(m.id, m);
  }
  return [...msgs.values()].sort((a, b) => a.created_at.localeCompare(b.created_at));
}
