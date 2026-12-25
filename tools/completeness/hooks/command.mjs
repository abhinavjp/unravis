// Reads a Bash command well enough to answer: does it publish, from which folder, and which commits?
// It is a reader, not a shell. A push or PR written as a plain command is worked out; one written any other way is
// reported as hidden, and the push hook then refuses and asks for the plain form.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const SHELL = /^(?:.*[\\/])?(?:ba|z|da)?sh(?:\.exe)?$/i;
const KEYWORD = /^(?:[{!]|then|do|else|elif|if|while|until|time)$/;
const REDIRECT = /^(?:\d*|&)[<>]/;
const MAX_DEPTH = 40;

/**
 * Splits a command into a list of { op } (; & | && || ( ), f() for a function, broken) and
 * { text, words, subs, inputs }: one command, its words as Bash would split and unquote them, the lists inside its
 * $(...), <(...) and backticks, and the texts of its heredocs. Inside a word, $x and $(...) stay as written.
 */
export function parse(text) {
  let i = 0, depth = 0;
  const list = (closer) => {
    const out = [], waiting = [];
    let part = '', from = 0, subs = [], inputs = [], groups = 0;
    let last = '', words = [], word; // last = the last character of part
    const put = (s) => { word = (word ?? '') + s; };
    const cut = () => { if (word !== undefined) words.push(word); word = undefined; };
    const skip = (n = 1) => { part += text.slice(i, i + n); i = Math.min(i + n, text.length); last = text[i - 1]; };
    const take = (n = 1) => { put(text.slice(i, i + n)); skip(n); };
    const end = (op) => {
      cut();
      if (part.trim()) out.push({ text: part.trim(), words, subs, inputs });
      if (op) out.push({ op });
      part = last = ''; words = []; subs = []; inputs = [];
    };
    const inner = (open, close) => {
      if (depth >= MAX_DEPTH) { out.push({ op: 'broken' }); i = text.length; return; }
      from = i; i += open;
      depth++; subs.push(list(close)); depth--;
      part += text.slice(from, i); put(text.slice(from, i));
      last = text[i - 1];
    };
    // A quote, substitution or heredoc that never ends: this reader lost its place, or Bash will refuse the command.
    const shut = () => { if (i >= text.length) out.push({ op: 'broken' }); else skip(); };
    const doubleQuoted = () => {
      put(''); skip();
      while (i < text.length && text[i] !== '"') {
        if (text[i] === '\\') {
          if (/["\\$`]/.test(text[i + 1] ?? '')) put(text[i + 1]); else if (text[i + 1] !== '\n') put(text.slice(i, i + 2));
          skip(2);
        } else if (text.startsWith('$(', i)) inner(2, ')');
        else if (text[i] === '`') inner(1, '`');
        else take();
      }
      shut();
    };
    const singleQuoted = (escapes) => {
      if (escapes) word = word.slice(0, -1); // the $ of $'...'
      put(''); skip();
      while (i < text.length && text[i] !== "'") {
        if (!escapes || text[i] !== '\\') { take(); continue; }
        put(/[\w]/.test(text[i + 1] ?? '') ? text.slice(i, i + 2) : text[i + 1] ?? '');
        skip(2);
      }
      shut();
    };
    const heredocs = () => {
      for (const { word, tabs, run, live, owner } of waiting.splice(0)) {
        const lines = [];
        let ended = false;
        while (i < text.length) {
          const stop = text.indexOf('\n', i);
          const line = text.slice(i, stop < 0 ? text.length : stop).replace(/\r$/, '');
          i = stop < 0 ? text.length : stop + 1;
          if ((tabs ? line.replace(/^\t+/, '') : line) === word) { ended = true; break; }
          lines.push(line);
        }
        if (!ended) out.push({ op: 'broken' });
        const body = lines.join('\n');
        if (run) out.push({ op: '(' }, ...parse(body), { op: ')' });
        else {
          owner.inputs.push(body);
          if (live && /\$\(|`/.test(body)) owner.subs.push(...(parse('"' + body.replace(/"/g, ' ') + '"')[0]?.subs ?? []));
        }
      }
    };
    while (i < text.length) {
      const c = text[i];
      if (closer && c === closer && !groups) { i++; end(); return out; }
      if (c === '\\') {
        const wrap = /^\\\r?\n/.exec(text.slice(i, i + 3));
        if (wrap) { i += wrap[0].length; continue; }
        put(text[i + 1] ?? '');
        skip(2);
      } else if (c === '"') doubleQuoted();
      else if (c === "'") singleQuoted(last === '$' && word?.endsWith('$'));
      else if (c === '`') inner(1, '`');
      else if (/\s/.test(c) && c !== '\n') { cut(); skip(); }
      else if (c === '#' && (!last || /\s/.test(last))) { while (i < text.length && text[i] !== '\n') i++; }
      else if (text.startsWith('<<<', i)) { cut(); take(3); }
      else if (text.startsWith('<<', i)) {
        const mark = /^<<(-?)\s*(?:'([^']+)'|"([^"]+)"|(\\?)([^\s;&|<>()]+))/.exec(text.slice(i, i + 200));
        if (!mark) { take(2); continue; }
        waiting.push({ word: mark[2] ?? mark[3] ?? mark[5], tabs: mark[1] === '-', live: mark[5] && !mark[4], run: SHELL.test([...words, word ?? ''].findLast((w) => w && !w.startsWith('-') && !REDIRECT.test(w)) ?? ''), owner: { inputs, subs } });
        cut();
        i += mark[0].length;
        part += last = ' ';
      } else if (c === '\n') { i++; end(';'); heredocs(); }
      else if (c === '(') {
        if (word === undefined && words.every((w) => KEYWORD.test(w))) { end(); i++; groups++; out.push({ op: '(' }); }
        else if (/^\(\s*\)/.test(text.slice(i, i + 20)) && [...words, word].filter((w) => w !== undefined && w !== 'function').length === 1) { end(); i = text.indexOf(')', i) + 1; out.push({ op: 'f()' }); }
        else inner(1, ')');
      } else if (c === ')') { i++; end(')'); if (groups) groups--; }
      else if (text.startsWith('&&', i) || text.startsWith('||', i)) { i += 2; end(text.slice(i - 2, i)); }
      else if (c === ';' || c === '|') { i += text.startsWith('|&', i) ? 2 : 1; end(c); }
      else if (c === '&' && last !== '<' && last !== '>' && text[i + 1] !== '>') { i++; end('&'); }
      else if (c === '<' || c === '>' || (c === '&' && text[i + 1] === '>')) { if (!/^(?:\d*|&)[<>]*$/.test(word ?? '') || c === '&') cut(); take(); }
      else take();
    }
    end();
    if (closer) out.push({ op: 'broken' });
    return out;
  };
  return list(null);
}

/** The words of one command, as Bash would split and unquote them. */
export const tokens = (command) => parse(command)[0]?.words ?? [];

const BLOCK = /^(?:[{}!]|if|then|elif|else|fi|for|select|while|until|do|done|case|esac|function)$/;

/** One command's words without what stands in front of it: { toks, sets: its variables, block: true when a shell keyword stood there }. */
export function lead(words) {
  const sets = [];
  let i = 0, block = false;
  const options = (plain, valued) => {
    while (plain.test(words[i + 1] ?? '')) if (valued.test(words[++i])) i++;
  };
  for (; i < words.length; i++) {
    const w = words[i];
    if (/^[A-Za-z_]\w*\+?=/.test(w)) sets.push(w);
    else if (BLOCK.test(w)) block = true;
    else if (w === 'env') options(/^(?:-u|-i|--unset(?:=.*)?|--ignore-environment)$/, /^(?:-u|--unset)$/);
    else if (w === 'timeout') { options(/^-/, /^(?:-[ks]|--signal|--kill-after)$/); i++; } else if (!/^(?:time|command|nohup|exec)$/.test(w)) break;
  }
  return { toks: words.slice(i), sets, block };
}

/** Splits `git [global options] <verb> ...`. dirs = the -C folders; options = the other global options, except --no-pager. */
export function gitCommand(toks) {
  if (!/^git(?:\.exe)?$/i.test(toks[0] ?? '')) return null;
  const dirs = [], options = [];
  let i = 1;
  for (; i < toks.length && toks[i].startsWith('-'); i++) {
    if (toks[i] === '-C') dirs.push(toks[++i] ?? '');
    else if (toks[i] !== '--no-pager') {
      options.push(toks[i]);
      if (/^(?:-c|--git-dir|--work-tree|--namespace|--exec-path|--config-env|--super-prefix)$/.test(toks[i])) i++;
    }
  }
  return { dirs, options, verb: toks[i], args: toks.slice(i + 1) };
}

export const CURRENT_BRANCH = /^\$\(git (?:branch --show-current|rev-parse --abbrev-ref HEAD)\)(?=:|$)/;
const PUSH_FLAG = /^(?:-[ufqvn]+|--(?:set-upstream|force|no-verify|quiet|verbose|dry-run|porcelain|progress|no-progress|follow-tags|atomic|force-with-lease(?:=.*)?|push-option=.*))$/;

/** What `git push <args>` publishes: { deletes } | { everything } | { unknown: word } | { sources: [] } (empty = the current branch). */
export function pushSources(args) {
  const named = [];
  let deletes = false, everything = false, unknown;
  for (let i = 0; i < args.length; i++) {
    const t = args[i];
    if (REDIRECT.test(t)) { if (/[<>]$/.test(t)) i++; } else if (/^(?:-o|--push-option)$/.test(t)) i++;
    else if (t === '--delete' || /^-[ufqvn]*d[ufqvnd]*$/.test(t)) deletes = true;
    else if (/^--(?:all|branches|mirror|tags)$/.test(t)) everything = true;
    else if (t.startsWith('-') && !PUSH_FLAG.test(t)) return { unknown: t };
    else {
      if (/[$`*?[]|(?<!@)\{/.test(t.replace(/^\+/, '').replace(CURRENT_BRANCH, ''))) unknown ??= t;
      if (!t.startsWith('-')) named.push(t);
    }
  }
  if (deletes) return { deletes };
  if (unknown) return { unknown };
  const specs = [];
  for (let i = 1; i < named.length; i++) specs.push(named[i] === 'tag' && named[i + 1] ? 'refs/tags/' + named[++i] : named[i].replace(/^\+/, ''));
  if (everything || specs.includes(':')) return { everything: true };
  const sources = specs.filter((spec) => !spec.startsWith(':')).map((spec) => spec.split(':')[0]);
  if (specs.length && !sources.length) return { deletes: true };
  return { sources: [...new Set(sources)] };
}

/** A path as Bash wrote it, resolved from `from`. Undefined when only the shell could know it. */
export function shellPath(written, from) {
  let p = written;
  if (!p || from === undefined && !isAbsolute(p)) return undefined;
  if (/[$`*?]/.test(p) || p === '-' || /^~[^/]/.test(p)) return undefined;
  if (p[0] === '~') p = path.join(os.homedir(), p.slice(1));
  if (process.platform === 'win32') {
    const drive = /^\/([a-z])(\/.*)?$/i.exec(p);
    if (drive) p = drive[1] + ':' + (drive[2] ?? '/');
    else if (/^\/tmp(?:\/|$)/.test(p)) p = path.join(os.tmpdir(), p.slice(4));
    else if (/^\/(?!\/)/.test(p)) return undefined;
  }
  return path.resolve(from ?? '.', p);
}
const isAbsolute = (p) => /^(?:[\\/~]|[a-z]:[\\/])/i.test(p);

const isFolder = (dir) => Boolean(fs.statSync(dir, { throwIfNoEntry: false })?.isDirectory());

/**
 * Walks a parsed list and yields each command with the folder it runs in: { whole (as written), text, toks, sets, dir, subs, inputs,
 * piped, structure }. dir undefined = only the shell knows it. structure = a group, function, loop or condition started here or before.
 */
export function* steps(items, start) {
  let dir = start, structure = false, before = '';
  let open = false; // && || | with no command after it yet
  let maybe = false; // a cd that ran only if the command before it succeeded
  for (let i = 0; i < items.length; i++) {
    const { op, text: whole, words, subs, inputs } = items[i];
    if (op) {
      if (/[()]/.test(op)) structure = true;
      if (op === ';' && open) continue; // blank and comment lines there do not end the line
      open = /^(?:&&|\|\|?)$/.test(op);
      if (op !== '&&' && maybe) { dir = undefined; maybe = false; }
      before = op;
      continue;
    }
    open = false;
    const { toks, sets, block } = lead(words);
    structure ||= block;
    const piped = before === '|';
    if (toks[0] === 'cd' && !piped && items[i + 1]?.op !== '|') { // in a pipe it runs in a shell of its own
      const to = toks.slice(1).filter((t, n, all) => !REDIRECT.test(t) && !/^(?:\d*|&)[<>]+$/.test(all[n - 1] ?? ''));
      const next = to.length === 1 && before !== '||' ? shellPath(to[0], dir) : undefined;
      dir = next && isFolder(next) ? next : undefined;
      maybe = before === '&&';
    }
    yield { whole, text: toks.join(' '), toks, sets, dir, subs, inputs, piped, structure };
  }
}
