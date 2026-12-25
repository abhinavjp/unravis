// PreToolUse Bash: PR creation, pushes, merges and release scripts must pass the completeness gate.
// A push or PR command is refused when the check fails, runs out of time, or cannot be done. "Not checked" is never a pass.
import fs from 'node:fs';
import path from 'node:path';
import { runHook, run, guard, limitTo, PROJECT, checkerPath, runChecker, runCheckerIn, formatQuestions, bodyFile } from './lib.mjs';
import { CURRENT_BRANCH, SHELL, gitCommand, parse, pushSources, shellPath, steps } from './command.mjs';

const RELEASE_SCRIPT = /(?:Release|Promote-Develop|Invoke-RcSlot|Prepare-WhatsNew)\.ps1/i;
const RUNNER = /^(?:pwsh|powershell)(?:\.exe)?$|^&$|^\.?[\\/.]|\.ps1$/i;
const BASE = 'origin/develop';
const CHECKER = 'tools/completeness/check.mjs';
const RELEASE_MS = 9500;
const PR_VERBS = new Set(['create', 'new', 'ready', 'merge']);
const MUTATIONS = /createPullRequest\b|mergePullRequest|markPullRequestReadyForReview|enablePullRequestAutoMerge|enqueuePullRequest|mergeBranch\b|createCommitOnBranch|(?:create|update)Refs?\b/;
const MAX_LENGTH = 200_000; // characters; a longer command that names a push or PR is refused unread

/** The words of a gh command without the options that only choose the repository. Null when it is not gh. */
function ghWords(toks) {
  if (!/^gh(?:\.exe)?$/i.test(toks[0] ?? '')) return null;
  return toks.filter((t, i) => !/^(?:-R|--repo(?:=|$))/.test(t) && !/^(?:-R|--repo)$/.test(toks[i - 1] ?? ''));
}

const API_VALUE = /^(?:-X|--method|-f|-F|--field|--raw-field|--input|-H|--header|-q|--jq|-t|--template|--hostname|--cache|-p|--preview)$/;
/** What these gh api words do: 'pr' (open or merge one), 'hidden' (it may, but cannot be read here), 'write' or null (only reads). */
function apiKind(args, raw) {
  let method = '', fields = false, endpoint = '';
  for (let i = 0; i < args.length; i++) {
    const [, flag, attached] = /^(--[\w-]+|-[A-Za-z])(?:=?([\s\S]+))?$/.exec(args[i]) ?? [];
    if (!flag) { endpoint ||= args[i]; continue; }
    const value = attached ?? (API_VALUE.test(flag) ? args[++i] : undefined);
    if (/^(?:-X|--method)$/.test(flag)) method = String(value).toUpperCase();
    if (/^(?:-f|-F|--field|--raw-field|--input)$/.test(flag)) fields = true;
  }
  if (/^\/?graphql$/.test(endpoint)) return MUTATIONS.test(raw) ? 'hidden' : /\bmutation\b/.test(raw) ? 'write' : null;
  const where = endpoint.replace(/[?#][\s\S]*$/, '').replace(/\/+$/, '');
  method ||= fields ? 'POST' : 'GET';
  const may = (verb) => method === verb || method.includes('$');
  if (/\/pulls$/.test(where) && may('POST')) return 'pr';
  if (/\/pulls\/[^/]+\/merge$/.test(where) && may('PUT')) return 'pr';
  if (/^(?:GET|HEAD)$/.test(method)) return null;
  if (method !== 'DELETE' && /^\$\{?\w+\}?$|\/pulls\/[^/]+\/\$|\$.*\/merge$|\/(?:merges|git\/refs|contents)(?:\/|$)/.test(where)) return 'hidden';
  return 'write';
}

/** What one command does: 'pr' | 'push' | 'release' | 'hidden' (it publishes, but what cannot be read here) | null. */
function classify({ toks, text }, raw) {
  const gh = ghWords(toks);
  if (gh?.[1] === 'pr' && PR_VERBS.has(gh[2])) {
    // gh pr create takes no plain word, so a variable standing there can hold any option.
    const loose = /^(?:create|new)$/.test(gh[2]) && gh.some((t, i) => i > 2 && t[0] === '$' && (!/^-/.test(gh[i - 1]) || /=|^(?:-[dfwe]+|--(?:draft|fill|fill-first|fill-verbose|web|editor|dry-run|no-maintainer-edit))$/.test(gh[i - 1])));
    return loose ? 'hidden' : 'pr';
  }
  if (gh?.[1] === 'api') { const kind = apiKind(gh.slice(2), raw); return kind === 'write' ? null : kind; }
  const git = gitCommand(toks);
  if (git?.verb === 'push') return pushSources(git.args).deletes ? null : 'push';
  if (RELEASE_SCRIPT.test(text) && RUNNER.test(toks[0] || '')) return 'release';
  return null;
}

/** Does this text name a push or a PR change anywhere? Each search starts where the one before it ended, so long texts stay cheap. */
function mentionsPublishing(raw) {
  const text = raw.replace(/\\[nrt]/g, ' ');
  const after = (word, from) => { const at = from.search(word); return at < 0 ? '' : from.slice(at + 2); };
  if (/\bpush\b/.test(after(/\bgit\b/, text))) return true;
  const gh = after(/\bgh\b/, text);
  return Boolean(gh) && (/\/pulls\b/.test(text) || MUTATIONS.test(text)) || /\b(?:create|new|ready|merge)\b/.test(after(/\bpr\b/, gh));
}

// Commands whose words are data: "git push" in their text runs nothing. The lists are closed: anything else that names a push or PR is refused.
const READS_ONLY = /^(?:echo|printf|grep|egrep|fgrep|rg|cat|tee|sed|head|tail|jq|cut|tr|wc|ls|cp|mv|rm|mkdir|touch|chmod|diff|sort|true|false|:|test|\[|\[\[|cd|pushd|popd|sleep|export|local|declare|unset|codex|agent|droid)$/;
const GIT_READS = new Set(('add am apply blame branch cat-file check-ignore checkout cherry cherry-pick clean clone commit commit-tree config describe diff diff-index '
  + 'diff-tree fetch for-each-ref format-patch gc grep help init log ls-files ls-remote ls-tree merge merge-base mv notes pull push range-diff reflog remote reset '
  + 'restore rev-list rev-parse revert rm shortlog show show-ref stash status switch symbolic-ref tag update-index update-ref version worktree').split(' '));
const GH_READS = new Set('api auth browse cache config gist help issue label org pr project release repo ruleset run search secret status variable workflow'.split(' '));

/** True when naming a push in this command's words cannot run one. */
function readsOnly({ text, toks, inputs }) {
  const [a] = toks;
  if (!a || READS_ONLY.test(a)) return true; // no word left: only variables were set
  const gh = ghWords(toks);
  if (gh) return GH_READS.has(gh[1]);
  const git = gitCommand(toks);
  if (git) return GIT_READS.has(git.verb) && !/\balias\./.test(text);
  if (/^(?:node|python3?|py)(?:\.exe)?$/i.test(a)) {
    return !toks.some((t) => /^-(?:[a-z]*[cep]|-eval|-print)$/.test(t)) && !inputs.some((body) => /\b(?:exec|spawn|run|system|popen|call|check)\w*\s*\(/i.test(body));
  }
  return false;
}

// The only commands that may run before a push or PR in the same command: none of them can change what is published.
const HARMLESS = /^(?:cd|echo|printf|cat|grep|egrep|fgrep|rg|head|tail|ls|wc|sort|uniq|tr|cut|jq|sleep|true|false|:|test|\[|\[\[|date|pwd|basename|dirname|cygpath|exit|set)$/;
const HARMLESS_GIT = /^(?:add|rev-list|merge-tree|status|log|diff|show|rev-parse|merge-base|ls-remote|push)$/; // push here = one that only deletes, or one already checked
const HARMLESS_GH = /^(?:(?:pr|issue|run|release|repo|auth) (?:view|list|status|checks|diff)|pr (?:comment|create|new|ready))$/;
// Variables that make git or gh read another repository, other settings or another program.
const STEERS = /^(?:GIT_(?!SSH_COMMAND|TERMINAL_PROMPT|TRACE|PAGER)\w*|PATH|CDPATH|HOME|USERPROFILE|XDG_CONFIG_HOME|GH_CONFIG_DIR|GH_REPO|GH_HOST|BASH_ENV)\+?=/;

/** Why this command must not come before a push or PR (or, for the push itself, hold it). Undefined = it may. */
function obstacle({ toks, sets, structure }, publishes) {
  if (structure) return 'It is inside or after a ( ) group, a loop, an if or a function, so what is published depends on how that runs.';
  const steers = sets.find((s) => STEERS.test(s));
  if (steers) return `It sets ${steers.split('=')[0]}, which changes what git or gh works on.`;
  if (publishes || !toks.length || HARMLESS.test(toks[0])) return;
  const gh = ghWords(toks);
  if (gh && (HARMLESS_GH.test(gh.slice(1, 3).join(' ')) || (gh[1] === 'api' && apiKind(gh.slice(2), toks.join(' ')) === null))) return;
  const git = gitCommand(toks);
  if (git && !git.options.length) {
    if (HARMLESS_GIT.test(git.verb) || (git.verb === 'branch' && git.args.join(' ') === '--show-current')) return;
    if (git.verb === 'fetch' && !git.args.some((t) => /^(?:-[a-z]*f|--force$)|:(?!refs\/remotes\/)./.test(t))) return;
  }
  return `"${toks.slice(0, gh ? 3 : 2).join(' ').slice(0, 60)}" runs first in the same command, and it can change what is published.`;
}

/** Reads a whole command. hidden = it seems to publish in a form this hook cannot judge. */
function look(cmd, start) {
  const found = { publishing: [], release: false, hidden: false, background: false };
  const mentioned = mentionsPublishing(cmd);
  if (cmd.length > MAX_LENGTH) return { ...found, hidden: mentioned };
  let blocker, written = false, indirect = false, fetched = false, saved = false;
  const visit = (items, from, nested) => {
    if (items.some((item) => item.op === 'broken') && mentioned) found.hidden = true;
    if (items.some((item) => item.op === '&')) found.background = true;
    for (const step of steps(items, from)) {
      const { whole, text, toks, inputs, piped } = step;
      for (const sub of step.subs) visit(sub, step.dir, true);
      const kind = classify(step, cmd);
      const publishes = kind === 'push' || kind === 'pr';
      const mentions = mentionsPublishing([whole, ...inputs].join(' '));
      if (kind === 'release') found.release = true;
      else if (kind === 'hidden' || (publishes && nested)) found.hidden = true;
      else if (publishes) found.publishing.push({ step, kind, blocker: blocker ?? obstacle(step, true), fetched, saved });
      else if (mentions && !readsOnly(step)) found.hidden = true;
      else if (mentions && !/^g(?:it|h)(?:\.exe)?$/i.test(toks[0])) written = true;
      // A shell that reads what another command wrote, or a command kept in a variable.
      const inVariable = /^\$\{?\w+\}?$/.test(toks[0] ?? '');
      if (inVariable && /\bpush\b|\bpr\s+(?:create|new|ready|merge)\b/.test(text)) found.hidden = true;
      if (inVariable || (piped && SHELL.test(toks[0] ?? '') && !toks.slice(1).some((t) => /^[^-<>\d]/.test(t)))) indirect = true;
      blocker ??= obstacle(step, false);
      if (gitCommand(toks)?.verb === 'fetch') fetched = true;
      if (toks.some((t, i) => /^1?>[>|]?/.test(t) && !/^(?:&|\/dev\/null$)/.test(t.replace(/^1?>[>|]?/, '') || (toks[i + 1] ?? '')))) saved = true;
    }
  };
  visit(parse(cmd), start, false);
  if (written && indirect) found.hidden = true;
  return found;
}
const refuse = (why) => ({ block: `COMPLETENESS GATE could not check this command, so it is refused. ${why}` });

async function git(dir, ...args) {
  const r = await run('git', ['-C', dir, ...args]);
  return { ok: r.code === 0, out: r.out.trim(), err: r.err.trim().slice(0, 300) };
}

/** The branch a new PR is opened from, when the command names one. */
function prHead(toks) {
  if (!toks.some((t) => t === 'create' || t === 'new')) return null;
  const at = toks.findIndex((t) => /^(?:-H|--head(?:=|$))/.test(t));
  if (at < 0) return null;
  return (toks[at].replace(/^(?:-H|--head)=?/, '') || (toks[at + 1] ?? '')).replace(/^[^:]*:/, '');
}

/** Checks one push or PR command. Returns { block } or undefined. */
async function judge({ step, kind, blocker, fetched, saved }) {
  const command = kind === 'push' ? gitCommand(step.toks) : null;
  if (blocker) return refuse(`${blocker} Run the push or PR as its own plain command, for example: git push origin HEAD`);
  if (command?.options.length) return refuse(`It gives git the option ${command.options[0]}, which can change what is pushed. Use: git -C <folder> push ...`);
  let dir = step.dir;
  for (const part of command?.dirs ?? []) dir = shellPath(part, dir);
  if (!dir || !fs.existsSync(dir)) {
    return refuse('The folder it runs in is not known before it runs (a variable, or a folder that does not exist yet). Write the full folder path, or run the push as its own command.');
  }
  const top = await git(dir, 'rev-parse', '--show-toplevel');
  if (!top.ok && kind === 'push') return refuse(`${dir} is not a folder git can push from: ${top.err}`);
  const root = top.ok ? path.resolve(top.out) : PROJECT;

  const base = await git(root, 'rev-parse', '--verify', '--quiet', BASE + '^{commit}');
  if (!fs.existsSync(checkerPath(root))) {
    const known = await Promise.all([BASE, 'HEAD'].map((ref) => git(root, 'cat-file', '-e', `${ref}:${CHECKER}`)));
    if (!known.some((r) => r.ok)) return; // Another project: this gate has nothing to say about it.
    return refuse(`${CHECKER} is missing in ${root}. Restore it: git -C "${root}" checkout ${BASE} -- tools/completeness`);
  }
  if (!base.ok) {
    return refuse(`${BASE} is not in this copy, so there is nothing to compare with. Run this, then try again:\ngit -C "${root}" fetch origin +refs/heads/develop:refs/remotes/origin/develop`);
  }

  const pushed = command ? pushSources(command.args) : { sources: [] };
  if (pushed.unknown) return refuse(`"${pushed.unknown}" is not a form of git push this check knows. Name what to push in full, for example: git push origin HEAD`);
  if (pushed.everything) return refuse('It pushes several branches or tags at once. Name the one to push.');
  const from = kind === 'pr' ? prHead(step.toks) : null;
  if (from) pushed.sources.push(from);
  const heads = [];
  for (const written of pushed.sources) {
    const commitOf = (name) => git(root, 'rev-parse', '--verify', '--quiet', '--end-of-options', name + '^{commit}');
    let source = written;
    if (CURRENT_BRANCH.test(written)) {
      // The inner git reads the folder the command runs in, not the one named with -C.
      source = dir === step.dir ? 'HEAD' : (await git(step.dir || dir, 'rev-parse', '--abbrev-ref', 'HEAD')).out;
      if (!step.dir || !source) return refuse(`The branch ${written} stands for is not known here. Write the branch name in full.`);
    }
    // A fetch moves remote branches, tags and FETCH_HEAD; only a local branch, HEAD or a commit id stays put.
    const named = fetched && !/^[0-9a-f]{7,40}$/.test(source) ? (await git(root, 'rev-parse', '--symbolic-full-name', source.replace(/[~^].*$/, ''))).out : 'HEAD';
    if (!/^(?:HEAD$|refs\/heads\/)/.test(named) || (fetched && source.includes('@{'))) return refuse(`A fetch runs first in the same command, so "${source}" can still change. Run the fetch first, then the push as its own command.`);
    const commit = await commitOf(source);
    if (!commit.ok) return refuse(`"${source}" is not a commit or branch in ${root}. Write the branch name or commit in full.`);
    heads.push(commit.out);
  }
  const body = kind === 'pr' ? bodyFile(step.toks, (file) => shellPath(file, dir)) : null;
  if (kind === 'pr' && saved && step.toks.some((t) => /^(?:-F|--body-file(?:=|$))/.test(t))) return refuse('The PR text comes from a file, and this command writes a file first, so the text cannot be read yet. Write the file first, then run the PR command on its own.');
  if (kind === 'pr' && !body && step.toks[1] !== 'api' && step.toks.some((t) => /^(?:-[dfew]*[bF]|--body(?:-file)?(?:=|$))/.test(t))) return refuse('The PR text cannot be read before the command runs. Write it to a file, then pass it with --body-file <file> in its own command.');
  try {
    for (const head of heads.length ? heads : [undefined]) {
      if (kind === 'push') {
        const ahead = await git(root, 'diff', '--name-only', `${BASE}...${head ?? 'HEAD'}`);
        if (!ahead.ok) return refuse(`Git could not say what changed in ${root}: ${ahead.err}`);
        if (!ahead.out) continue; // nothing to publish; files that are not committed are not pushed
      }
      const res = await runCheckerIn(root, [...(body ? ['--pr-body-file', body.file] : []), '--root', root, ...(head ? ['--head', head] : [])]);
      if (res.failed) return refuse(res.failed);
      if (!res.ok) return { block: formatQuestions('COMPLETENESS GATE (pr mode) blocks this command. Answer these first:', res.questions) };
    }
  } finally { body?.cleanup(); }
}

/** Release scripts run the release gate themselves and stop on it. This early look is a courtesy with a short limit. */
async function releaseLook() {
  limitTo(RELEASE_MS, 'the release check does not fit here, so this is not a result. The release script runs its own gate, and that one decides');
  const res = await runChecker('release');
  if (res && !res.ok) return { block: formatQuestions('COMPLETENESS GATE (release mode) blocks this command. Answer these first:', res.questions) };
}

await runHook(async (ev) => {
  if (ev.tool_name !== 'Bash') return;
  const cmd = String(ev.tool_input?.command || '');
  if (!/\bgh\b|\bgit\b|\.ps1/.test(cmd)) return; // cheap exit
  const { publishing, release, hidden, background } = look(cmd, ev.cwd ? path.resolve(ev.cwd) : PROJECT);
  if (publishing.length || hidden) guard();
  if (hidden) return refuse('It seems to push or to change a PR from inside a script text, a $(...) or another program, where this check cannot see what is published. Run the push or PR as its own plain command, for example: git -C <folder> push origin <branch>');
  if (publishing.length && background) return refuse('It runs something in the background with &, so what happens first is not known. Run the push or PR as its own plain command.');
  for (const one of publishing) {
    const result = await judge(one);
    if (result) return result;
  }
  if (release) return releaseLook();
}, { strict: mentionsPublishing });
