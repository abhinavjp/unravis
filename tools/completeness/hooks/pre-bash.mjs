// PreToolUse Bash: PR creation, pushes, merges and release scripts must pass the completeness gate.
import { runHook, changedFiles, runChecker, formatQuestions, segments, stripEnv, tokens, bodyFile } from './lib.mjs';

const RELEASE_SCRIPT = /(?:Release|Promote-Develop|Invoke-RcSlot|Prepare-WhatsNew)\.ps1/i;
const RUNNER = /^(?:pwsh|powershell)(?:\.exe)?$|^&$|^\.?[\\/.]|\.ps1$/i;

/** Classifies one command segment: 'pr' | 'push' | 'release' | null. */
export function classify(seg) {
  const s = stripEnv(seg);
  const toks = tokens(s);
  const [a, b, c] = toks;
  if (a === 'gh' && b === 'pr' && ['create', 'ready', 'merge'].includes(c)) return 'pr';
  if (a === 'gh' && b === 'api' && /\/pulls\b/.test(s)) {
    const method = toks.findIndex((t) => /^(-X|--method)$/i.test(t));
    const m = method >= 0 ? String(toks[method + 1]).toUpperCase() : null;
    const fields = toks.some((t) => /^(-f|-F|--field|--raw-field|--input)$/.test(t));
    if (m === 'POST' || (!m && fields)) return 'pr';
  }
  if (a === 'git' && b === 'push') {
    if (toks.some((t) => /^(--delete|-d)$/.test(t) || /^:\S/.test(t))) return null;
    return 'push';
  }
  if (RELEASE_SCRIPT.test(s) && RUNNER.test(a || '')) return 'release';
  return null;
}

await runHook(async (ev) => {
  if (ev.tool_name !== 'Bash') return;
  const cmd = String(ev.tool_input?.command || '');
  if (!/\bgh\b|\bgit\b|\.ps1/.test(cmd)) return; // cheap exit
  let kind = null, prToks = null;
  for (const seg of segments(cmd)) {
    const k = classify(seg);
    if (!k) continue;
    if (k === 'release') kind = 'release';
    else if (kind !== 'release') kind = k === 'pr' ? 'pr' : (kind || 'push');
    if (k === 'pr' && !prToks) prToks = tokens(stripEnv(seg));
  }
  if (!kind) return;
  if (kind === 'push') {
    const files = changedFiles();
    if (files && files.length === 0) return; // nothing to publish
  }
  const body = kind === 'pr' && prToks ? bodyFile(prToks) : null;
  try {
    const mode = kind === 'release' ? 'release' : 'pr';
    const res = await runChecker(mode, body ? ['--pr-body-file', body.file] : []);
    if (!res || res.ok) return;
    return { block: formatQuestions(`COMPLETENESS GATE (${mode} mode) blocks this command. Answer these first:`, res.questions) };
  } finally { body?.cleanup(); }
});
