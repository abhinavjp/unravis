import { escapeRegExp, linesOf, mentions } from './backlog.mjs';

const MANIFEST = 'internal/capdata/capabilities.json';
const SESSION_PROOF = 'internal/sessionproof/sessionproof.go';
const GO_STRING = '"(?:\\\\.|[^"\\\\\\n])*"|' + String.fromCharCode(96) + '[^' + String.fromCharCode(96) + ']*' + String.fromCharCode(96);
const GO_VALUE = '(' + GO_STRING + '|[\\w.]+)';
const ROUTE = new RegExp('\\bpattern\\s*:\\s*' + GO_VALUE
  + '|\\b(?:bbRoute|srvRoute|HandleFunc|Handle)\\s*\\(\\s*' + GO_VALUE
  + '|\\b(?:r|req)\\.URL\\.Path\\s*==\\s*' + GO_VALUE, 'g');
const METHOD = /\bhttp\.Method([A-Z][a-z]+)\s*:|\bbbM\(\s*http\.Method([A-Z][a-z]+)|\bmethods\s*:\s*(get|post|put|patch|delete|head|options)\s*\(/g;
const LEXEME = new RegExp(GO_STRING + '|//[^\\r\\n]*|/\\*[\\s\\S]*?\\*/', 'g');
const NUMBER_OF_LINES = (text, offset) => linesOf(text.slice(0, offset)).length;
const isLiteral = (value) => value?.startsWith('"') || value?.startsWith(String.fromCharCode(96));
const unquote = (value) => value.slice(1, -1);

export const scanRoots = [
  'internal/server', 'internal/mcp', 'internal/clicore/cmdtree',
  'internal/blackbox', 'internal/bbsql', MANIFEST, SESSION_PROOF,
];
export const consumerRoots = ['web/src', 'internal/clicore', 'internal/mcp', 'cmd', 'desktop'];

const testFile = (file) => /(?:_test\.go$|[./_-](?:tests?|specs?|testdata|fixtures|__tests__|__mocks__)(?:[./_-]|$))/i.test(file);
export const registrationFile = (file) => file === MANIFEST || file === SESSION_PROOF || (
  file.endsWith('.go') && !testFile(file) && scanRoots.some((root) => file.startsWith(root + '/'))
);
export const consumerFile = (file) => consumerRoots.some((root) => file.startsWith(root + '/'))
  && !testFile(file) && !/(?:^|\/)(?:docs?|node_modules|dist|generated)(?:\/|$)/i.test(file)
  && /\.(?:go|mjs|cjs|[jt]sx?|svelte|html|cs|rs|ps1|py|sh|json)$/i.test(file);

function goSource(source) {
  const strings = [];
  const exemptions = [];
  const code = source.replace(LEXEME, (token, offset) => {
    if (token.startsWith('/')) {
      if (/^\/\/\s*completeness:\s*api-only\s+\S/.test(token)) exemptions.push(NUMBER_OF_LINES(source, offset));
      return token.replace(/[^\r\n]/g, ' ');
    }
    strings.push([offset, offset + token.length]);
    return token;
  });
  return { code, strings, exemptions };
}

function constants(files) {
  const values = new Map();
  const declaration = new RegExp('^[\\t ]*(?:const\\s+)?(\\w+)\\s*=\\s*(' + GO_STRING + ')', 'gm');
  for (const [file, code, scopes] of files) {
    for (const match of code.matchAll(declaration)) {
      const key = file === SESSION_PROOF ? 'sessionproof.' + match[1] : match[1];
      values.set(key, { value: unquote(match[2]), scope: scopes(match.index) });
    }
  }
  return values;
}

function throughClose(code, offset, opening) {
  const closing = opening === '{' ? '}' : ')';
  let depth = 1;
  const tokens = new RegExp(GO_STRING + '|[{}()]', 'g');
  tokens.lastIndex = offset;
  for (let token; (token = tokens.exec(code));) {
    if (token[0] === opening) depth++;
    if (token[0] === closing && --depth === 0) return token.index + 1;
  }
  return offset;
}

function routeMatches(code, values) {
  const matches = [];
  for (const match of code.matchAll(ROUTE)) {
    const token = match[1] ?? match[2] ?? match[3];
    const constant = values.get(token);
    const pattern = isLiteral(token) ? unquote(token) : constant?.value;
    const route = /^(?:([A-Z]+)\s+)?(\/api\/[^\s"']+)$/.exec(pattern ?? '');
    if (!route) continue;
    const [, explicitMethod, name] = route;
    const start = match.index;
    const tokenEnd = start + match[0].length;
    const end = match[1] ? throughClose(code, start, '{')
      : match[2] ? throughClose(code, start + match[0].indexOf('(') + 1, '(')
        : start + match[0].length;
    const methods = [...code.slice(start, end).matchAll(METHOD)];
    if (explicitMethod || !methods.length) {
      matches.push({ name, method: explicitMethod, start, end: tokenEnd, extra: constant?.scope });
    }
    for (const method of methods) {
      matches.push({
        name, method: (method[1] ?? method[2] ?? method[3]).toUpperCase(), start,
        end: tokenEnd, extra: constant?.scope,
        methodStart: start + method.index,
      });
    }
  }
  return matches;
}

function mcpMatches(file, code, values) {
  const registrations = [];
  const add = (value, start, end, extra) => registrations.push({ name: value, start, end, extra });
  if (/\/(?:schema|blackbox)\.go$/.test(file)) {
    for (const match of code.matchAll(/^\s*\{\s*"([a-z][\w-]+)"\s*,\s*"/gm)) {
      const start = match.index + match[0].indexOf('{');
      add(match[1], start, start + match[0].trimStart().length);
    }
  }
  const inline = new RegExp('(?:(?:^[\\t ]*|\\bmap\\[string\\]any)\\{\\s*"name"\\s*:\\s*' + GO_VALUE
    + '|\\bAddTool\\s*\\([^{}]*\\{\\s*Name\\s*:\\s*' + GO_VALUE + ')', 'gm');
  for (const match of code.matchAll(inline)) {
    const token = match[1] ?? match[2];
    const constant = values.get(token);
    const name = isLiteral(token) ? unquote(token) : constant?.value;
    if (name) add(name, match.index, match.index + match[0].length, constant?.scope);
  }
  return registrations;
}

function cliMatches(code) {
  return [...code.matchAll(/\b(?:Use|use)\s*:\s*"([a-z][\w-]*)(?:\s[^"]*)?"/g)]
    .filter((match) => match[1] !== 'unravis')
    .map((match) => {
      const before = code.slice(code.lastIndexOf('\n', match.index) + 1, match.index);
      const start = match.index;
      const end = start + match[0].length;
      const body = code.slice(end, throughClose(code, end, '{'));
      const annotation = /\b(?:online|emitting)\(\s*"([\w.-]+)"|\bopAnnotation:\s*"([\w.-]+)"/.exec(body);
      const op = /\bop:\s*"([\w.-]+)"/.exec(before)?.[1] ?? annotation?.[1] ?? annotation?.[2];
      return { name: op ? op.replaceAll('.', ' ') : match[1], start, end };
    });
}

function collectorMatches(file, code, values) {
  if (file.startsWith('internal/blackbox/')) {
    return [...code.matchAll(/\bRegisterGroup\s*\(\s*"([\w-]+)"/g)]
      .map((match) => ({ name: match[1], start: match.index, end: match.index + match[0].length }));
  }
  const kindPattern = new RegExp('func\\s*\\((?:\\w+\\s+)?\\*?(\\w+)\\)\\s*Kind\\(\\)\\s*string\\s*\\{\\s*return\\s*' + GO_VALUE, 'g');
  const kinds = new Map([...code.matchAll(kindPattern)]
    .map((match) => [match[1], match]));
  return [...code.matchAll(/\b(?:RegisterSamplerFactory|RegisterExtraFactory|registerTextFactory)\s*\([^{}]*\{\s*return\s*&?(\w+)\s*\{/g)]
    .flatMap((match) => {
      const kind = kinds.get(match[1]);
      const constant = values.get(kind?.[2]);
      const name = isLiteral(kind?.[2]) ? unquote(kind[2]) : constant?.value;
      return name ? [{
        name, extra: constant?.scope, start: match.index, end: match.index + match[0].length,
        kindStart: kind.index, kindEnd: kind.index + kind[0].length,
      }] : [];
    });
}

function manifestMatches(code) {
  const bindings = JSON.parse(code).codeMode?.bindings ?? [];
  return bindings.map(({ name }) => {
    const match = new RegExp('"name"\\s*:\\s*' + escapeRegExp(JSON.stringify(name))).exec(code);
    return { name, start: match.index, end: match.index + match[0].length };
  });
}

function insideString(strings, offset) {
  let low = 0;
  let high = strings.length;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (strings[middle][1] <= offset) low = middle + 1;
    else high = middle;
  }
  return low < strings.length && strings[low][0] <= offset;
}

export function registrations(read, files) {
  const source = files.filter(registrationFile).map((file) => {
    const raw = read(file) ?? '';
    const scope = (start) => ({ file, line: NUMBER_OF_LINES(raw, start) });
    const { code, strings, exemptions } = file === MANIFEST
      ? { code: raw, strings: [], exemptions: [] } : goSource(raw);
    return [file, code, scope, strings, exemptions];
  });
  const routeConstants = constants(source.filter(([file]) => file.startsWith('internal/server/') || file === SESSION_PROOF));
  const mcpConstants = constants(source.filter(([file]) => file.startsWith('internal/mcp/')));
  const samplerConstants = constants(source.filter(([file]) => file.startsWith('internal/bbsql/')));
  const entries = [];
  for (const [file, code, scope, strings, exemptions] of source) {
    if (file === SESSION_PROOF) continue;
    let kind;
    let matches;
    if (file.startsWith('internal/server/')) {
      kind = 'route';
      matches = routeMatches(code, routeConstants);
    } else if (file.startsWith('internal/mcp/')) {
      kind = 'MCP tool';
      matches = mcpMatches(file, code, mcpConstants);
    } else if (file.startsWith('internal/clicore/')) {
      kind = 'CLI verb';
      matches = cliMatches(code);
    } else if (file === MANIFEST) {
      kind = 'capability';
      matches = manifestMatches(code);
    } else {
      kind = 'collector';
      matches = collectorMatches(file, code, samplerConstants);
    }
    for (const match of matches) {
      const { name, method, start, end, extra, kindStart, kindEnd } = match;
      if (insideString(strings, start)) continue;
      const { line } = scope(start);
      const endLine = scope(end).line;
      const apiOnly = exemptions.some((commentLine) => Math.abs(commentLine - line) <= 2);
      const subject = kind === 'route' ? [method, name].filter(Boolean).join(' ') : kind + ' ' + name;
      entries.push({
        kind, name, subject, file, line, endLine, apiOnly, extra,
        methodLine: match.methodStart === undefined ? undefined : scope(match.methodStart).line,
        kindLines: kindStart === undefined ? undefined : [scope(kindStart).line, scope(kindEnd).line],
      });
    }
  }
  return entries;
}

const pathAlphabet = 'A-Za-z0-9_/{}.-';
const normalizeRoute = (text) => text.replace(/\$\{[^}\n]+\}|\{[\w.]+\}/g, '{id}');

export function mentionsCapability(text, entry) {
  if (entry.kind === 'route') {
    const route = normalizeRoute(entry.name);
    const template = route.includes('{id}');
    if (!text.includes(template ? route.split('{id}')[0] : route)) return false;
    const candidate = (template ? normalizeRoute(text) : text).replace(/\.(?=\s|$)/g, '');
    return mentions(candidate, route, pathAlphabet);
  }
  return mentions(text, entry.name);
}

export function namesCapability(text, entry) {
  if (entry.kind === 'route' || entry.kind === 'MCP tool' || entry.kind === 'capability') {
    return mentionsCapability(text, entry);
  }
  return text.includes(String.fromCharCode(96) + entry.name + String.fromCharCode(96))
    || (entry.kind === 'CLI verb' && mentions(text, 'unravis ' + entry.name));
}

function jsonStrings(value) {
  if (typeof value === 'string') return [value];
  if (Array.isArray(value)) return value.flatMap(jsonStrings);
  if (value && typeof value === 'object') return Object.entries(value).flatMap(([key, val]) => [key, ...jsonStrings(val)]);
  return [];
}

export function missingEntries(entries, mapping, read, files) {
  const map = mapping === undefined ? undefined : jsonStrings(mapping);
  const consumers = map === undefined
    ? files.filter(consumerFile).map((file) => [file, read(file) ?? ''])
    : [];
  // The map names a collector by its catalogue ID ("host.diskcpu"); the code registers its group ("diskCpu"). Join them through the catalogue.
  const groupIds = new Map();
  if (map) {
    for (const row of (read('internal/blackbox/catalogue.go') ?? '').matchAll(/\{ID:\s*"([^"]+)"[^\n]*?\bGroup:\s*"([^"]+)"/g)) {
      groupIds.set(row[2], [...(groupIds.get(row[2]) ?? []), row[1]]);
    }
  }
  return entries.filter((entry) => {
    if (entry.apiOnly) return false;
    if (map) {
      const aliases = entry.kind === 'collector' ? (groupIds.get(entry.name) ?? []) : [];
      return !map.some((text) => mentionsCapability(text, entry) || aliases.includes(text));
    }
    return !consumers.some(([file, text]) => file !== entry.file && mentionsCapability(text, entry));
  });
}
