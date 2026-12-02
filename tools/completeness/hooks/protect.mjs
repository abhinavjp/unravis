// PreToolUse (Edit|Write|MultiEdit|NotebookEdit and Bash): the gate guards itself.
import { runHook, HUMAN, DENY_REASON, isProtectedPath, PROTECTED_RE, PROTECTED_SRC, segments, stripQuoted } from './lib.mjs';

const WRITE_VERB = /(^|[\s("'])(tee|mv|cp|rm|del|erase|ren|rename|truncate|ln|Set-Content|Out-File|Add-Content|Remove-Item|Move-Item|Copy-Item|Clear-Content|New-Item)(\s|$)|\bsed\s+(-[A-Za-z]*i|--in-place)|\bperl\s+-[A-Za-z]*i|\bgit\s+(checkout\s+(\S+\s+)?--(?=\s|$)|(restore|rm|mv|apply)\b)|\bnode\b.*\s(-e|--eval|-p)\s.*(write|append|unlink|rename|copy|rm)/i;
const REDIRECT = new RegExp('>>?\\s*["\']?[^\\s|;&"\']*' + PROTECTED_SRC, 'i');

export function bashViolation(cmd) {
  const bare = stripQuoted(cmd);
  if (/\bgit\b[^;&|\n]*\bcommit\b[^;&|\n]*(\s--no-verify\b|\s-[A-Za-z]*n[A-Za-z]*(\s|$))/.test(bare)) return 'git commit --no-verify skips the gate';
  if (/\bgit\b[^;&|\n]*\bconfig\b[^;&|\n]*core\.hooks?path/i.test(cmd)) return 'git config core.hooksPath bypasses the hooks';
  if (/\bCOMPLETENESS_[A-Z_]+\s*=|\$env:COMPLETENESS_|\bsetx?\s+COMPLETENESS_|\bexport\s+COMPLETENESS_/i.test(bare)) return 'setting COMPLETENESS_* variables is reserved for the human';
  for (const seg of segments(cmd)) {
    if (!PROTECTED_RE.test(seg)) continue;
    if (REDIRECT.test(seg)) return 'a write to a protected path';
    const withoutPaths = stripQuoted(seg).replace(new RegExp(PROTECTED_SRC + '\\S*', 'gi'), 'P');
    if (WRITE_VERB.test(withoutPaths) || WRITE_VERB.test(seg.replace(new RegExp(PROTECTED_SRC + '\\S*', 'gi'), 'P'))) return 'a write to a protected path';
  }
  // "echo x | tee path" is split by segments(); look at the whole command for a pipe into tee
  if (/\btee\b/.test(bare) && PROTECTED_RE.test(cmd)) return 'a write to a protected path';
  return null;
}

await runHook(async (ev) => {
  if (HUMAN) return;
  const t = ev.tool_name, i = ev.tool_input || {};
  let why = null;
  if (t === 'Bash') why = bashViolation(String(i.command || ''));
  else if (/^(Edit|Write|MultiEdit|NotebookEdit)$/.test(t || '') && isProtectedPath(i.file_path || i.notebook_path || i.path)) why = 'an edit of a protected file';
  if (why) return { block: `BLOCKED (${why}): ${DENY_REASON}.` };
});
