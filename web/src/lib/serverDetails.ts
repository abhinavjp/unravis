// The "Server details" screen (BL-1325): the hourly server facts of a window, as POST /api/blackbox/{id}/facts answers them.
// The same answer 'unravis blackbox facts', the MCP tool and Code mode read, so the screen adds nothing they cannot see.
import { forgetSession, readSessionToken } from './api';
import { SD_TEXT as T } from './copy/serverDetailsCopy';
import { noteRefused, reportedFetch } from './livenessCore';

export interface SetFact { count: number; hash: string }
export interface FactsLatest {
  t: string; os?: string; iis?: string; zone?: string; dotNetRelease?: number; pendingReboot: boolean; bootTime?: string;
  sql: { instance: string; version: string }[];
  services: { name: string; state: string; start: string }[];
  certificates: { id: string; notAfter: string; daysLeft: number; state: 'ok' | 'ends-soon' | 'expired' }[];
  hotfixes?: string[]; scheduledTasks?: SetFact; firewall?: SetFact; dns?: SetFact; iisBindings?: SetFact; iisPools?: SetFact;
  unread: string[];
  // Newer blocks; each is absent from an older recorder.
  host?: {
    cpuModel?: string; logicalCpus?: number; physicalCores?: number; sockets?: number; memoryBytes?: number; biosVersion?: string; biosDate?: string;
    licence?: string; graceDays?: number; licenceEnds?: string; timeSource?: string; powerPlan?: string; dateFormat?: string; decimalSep?: string; proxySet?: boolean;
    listeners?: { port: number; program?: string; loopbackOnly?: boolean }[]; hostsEntries?: number; hostsMatches?: { name: string; address: string }[];
  };
  expiry?: {
    chains: { id: string; notAfter: string; daysLeft: number; state: string; issuer?: boolean; partial?: boolean }[];
    bindings: { id: string; port: number; sni?: boolean; notAfter?: string; daysLeft: number; state: string }[];
  };
  platform?: {
    hypervisor?: boolean; hypervisorVendor?: string; hostPartition?: boolean; platform?: string; container?: boolean;
    watched?: { target: string; inJob?: boolean; cpuLimitPct?: number; recyclePrivateMB?: number; recycleVirtualMB?: number }[];
    events?: { kind: string; count: number; last?: string }[];
  };
  security?: {
    builtInAv?: { realtime?: string; tamper?: string; signatureVersion?: string; signatureDate?: string; exclusions?: SetFact };
    services?: { role: string; state: string; start: string }[];
    filters?: { id: string; class: string; loaded: boolean }[];
    events?: { kind: string; count: number; last?: string }[];
  };
  apps?: { app: string; role: string; name: string; version?: string; commit?: string }[];
  software?: SetFact; drivers?: SetFact;
  serviceStarts?: { name: string; delayed: boolean; recovery: string }[];
}
export interface FactsChange { t: string; what: string; app?: string; name?: string; from?: string; to?: string }
/**
 * One watched path of the newest paths reading (BL-1178). `name` is the path of the recorder's fixed list, or "added path N" for a
 * path added in the settings (its text is never served). It is recorded text: show it as plain text, never as HTML or a link.
 */
export interface FactsPath { name: string; title?: string; exists: boolean; folder: boolean; bytes: number; modified?: string; problem?: string; logFolder?: boolean; added?: boolean }
export interface FactsAnswer {
  missing: boolean;
  facts: { readings: number; latest: FactsLatest | null; changes: FactsChange[]; changesMore: number };
  /** Absent when the window holds no paths reading: the paths collector is off, or the recorder is older than it. */
  paths?: FactsPath[]; pathsAt?: string;
}

export type Span = '24h' | '7d';
export const spanMs: Record<Span, number> = { '24h': 24 * 3600_000, '7d': 7 * 24 * 3600_000 };

export async function readServerDetails(id: string, span: Span, now: number = Date.now()): Promise<FactsAnswer> {
  const token = readSessionToken();
  if (!token) throw new Error(T.readError);
  const body = { start: new Date(now - spanMs[span]).toISOString(), end: new Date(now).toISOString() };
  let response: Response;
  try {
    response = await reportedFetch(() => fetch('/api/blackbox/' + encodeURIComponent(id) + '/facts', {
      method: 'POST', credentials: 'same-origin', headers: { 'X-Audit-Token': token, 'Content-Type': 'application/json' }, body: JSON.stringify(body)
    }));
  } catch {
    throw new Error(T.readError);
  }
  if (response.status === 401) { noteRefused(); forgetSession(); }
  if (!response.ok) {
    const refused = (await response.json().catch(() => ({}))) as { error?: string; what?: string; next?: string };
    // The server's own "what happened, what to do" words win over its short error text.
    throw new Error(refused.what ? [refused.what, refused.next].filter(Boolean).join(' ') : refused.error ?? T.readError);
  }
  return (await response.json()) as FactsAnswer;
}

export type ChangeKind = 'restart' | 'software' | 'service' | 'settings' | 'certificate';
export const changeKind = (what: string): ChangeKind =>
  what === 'boot-time' || what === 'pending-reboot' || what === 'clock-step' || what.startsWith('hotfix-') || what.startsWith('restart-') ? 'restart'
    : what === 'deploy' || what === 'web-config' || what === 'installed-software' || what === 'drivers' || what.startsWith('software-') ? 'software'
      : what.startsWith('service-') || what.startsWith('security-service-') ? 'service'
        : what.startsWith('certificate-') || what.startsWith('tls-binding-') || what === 'chain-end' ? 'certificate'
          : 'settings';

// The facts are read once an hour: a reading older than two hours means at least one was missed.
export const isStale = (lastIso: string, now: number): boolean => now - Date.parse(lastIso) > 2 * 3600_000;

export function dotNetName(release: number): string {
  const known: [number, string][] = [[533320, '4.8.1'], [528040, '4.8'], [461808, '4.7.2'], [461308, '4.7.1'], [460798, '4.7'], [394802, '4.6.2']];
  return known.find(([min]) => release >= min)?.[1] ?? T.release(release);
}

/** One change in a sentence. `when` formats a time the way the rest of the app does. */
export function changeSentence(c: FactsChange, when: (iso: string) => string): string {
  const name = c.name ?? '';
  const from = c.from || T.nothing;
  const to = c.to || T.nothing;
  switch (c.what) {
    case 'boot-time': return T.restarted(c.to ? when(c.to) : '');
    case 'pending-reboot': return c.to === 'yes' ? T.rebootWaiting : T.rebootDone;
    case 'hotfix-added': return T.hotfixAdded(name);
    case 'hotfix-removed': return T.hotfixRemoved(name);
    case 'os': return T.changed(T.windows, from, to);
    case 'iis': return T.changed(T.iis, from, to);
    case 'time-zone': return T.changed(T.timeZone, from, to);
    case 'dotnet': return T.changed(T.dotnet, c.from ? dotNetName(Number(c.from)) : T.nothing, c.to ? dotNetName(Number(c.to)) : T.nothing);
    case 'sql-version': return T.changed(T.sqlOf(name), from, to);
    case 'service-state': return T.serviceState(name, T.state(from), T.state(to));
    case 'service-start': return T.serviceStart(name, T.start(from), T.start(to));
    case 'service-added': return T.serviceAdded(name);
    case 'service-removed': return T.serviceRemoved(name);
    case 'certificate-added': return T.certAdded(name);
    case 'certificate-removed': return T.certRemoved(name);
    case 'scheduled-tasks': return T.setChanged(T.tasks, from, to);
    case 'firewall-rules': return T.setChanged(T.firewall, from, to);
    case 'dns-settings': return T.setChanged(T.dns, from, to);
    case 'iis-bindings': return T.setChanged(T.bindings, from, to);
    case 'iis-pools': return T.setChanged(T.pools, from, to);
    case 'deploy': case 'web-config': return T.deployed(c.app ?? '', name, c.from ?? '', c.to ?? '');
    case 'installed-software': return T.setChanged(T.software, from, to);
    case 'drivers': return T.setChanged(T.drivers, from, to);
    case 'service-delayed-start': return T.delayedStart(name, c.to === 'yes');
    case 'service-recovery': return T.recovery(name, from, to);
    case 'restart-requested': return T.restartRequested(c.to ?? '');
    case 'restart-unexpected': return T.restartUnexpected;
    case 'clock-step': return T.clockStep;
    case 'software-installed': return T.msi('installed');
    case 'software-removed': return T.msi('removed');
    case 'software-updated': return T.msi('updated');
    case 'service-installed': return T.serviceInstalled;
    case 'cpu-model': return T.changed(T.processor, from, to);
    case 'cpu-count': return T.changed(T.processors, from, to);
    case 'memory': return T.changed(T.memory, from, to);
    case 'bios': return T.changed(T.bios, from, to);
    case 'licence': return T.changed(T.licence, T.licenceWords[from] ?? from, T.licenceWords[to] ?? to);
    case 'time-source': return T.changed(T.timeSource, from, to);
    case 'power-plan': return T.changed(T.powerPlan, from, to);
    case 'date-format': return T.changed(T.dateFormat, from, to);
    case 'decimal-separator': return T.changed(T.decimal, from, to);
    case 'system-proxy': return T.changed(T.proxy, c.from === 'yes' ? T.set : T.notSet, c.to === 'yes' ? T.set : T.notSet);
    case 'hosts-file': return T.setChanged(T.hosts, from, to);
    case 'hosts-match-added': return T.changed(T.hostsFor(name), T.nothing, to);
    case 'hosts-match-removed': return T.changed(T.hostsFor(name), from, T.nothing);
    case 'listener-added': return T.listenerAdded(name, to);
    case 'listener-removed': return T.listenerRemoved(name, from);
    case 'listener-program': return T.listenerProgram(name, from, to);
    case 'chain-end': return T.chainEnd(name, c.from ? when(c.from) : T.nothing, c.to ? when(c.to) : T.nothing);
    case 'tls-binding-added': return T.tlsAdded(name, to);
    case 'tls-binding-removed': return T.tlsRemoved(name);
    case 'tls-binding-certificate': return T.tlsCertificate(name, from, to);
    case 'platform': return T.changed(T.platform, T.platformWords[from] ?? from, T.platformWords[to] ?? to);
    case 'hypervisor-vendor': return T.changed(T.hypervisor, T.platformWords[from] ?? from, T.platformWords[to] ?? to);
    case 'container': return T.changed(T.container, from, to);
    case 'process-limits': return T.limitsChanged(targetName(name));
    case 'platform-event': return T.eventSeen(T.eventWords[name] ?? name, c.to ? when(c.to) : '');
    case 'code-integrity-block': return T.eventSeen(T.integrity, c.to ? when(c.to) : '');
    case 'av-realtime': return T.changed(T.avRealtime, from, to);
    case 'av-tamper': return T.changed(T.avTamper, from, to);
    case 'av-signatures': return T.changed(T.avSignatures, from, to);
    case 'av-exclusions': return T.setChanged(T.exclusions, from, to);
    case 'security-service-state': return T.changed(T.roles[name] ?? name, T.state(from), T.state(to));
    case 'security-service-start': return T.changed(T.roles[name] ?? name, T.start(from), T.start(to));
    case 'filter-added': return T.filterAdded(T.classes[to] ?? to, name);
    case 'filter-removed': return T.filterRemoved(T.classes[from] ?? from, name);
    case 'filter-loaded': return T.filterLoaded(name, c.to === 'yes');
    default: return c.what;
  }
}

const targetName = (target: string): string => target.replace(/^pool:/, 'app pool ').replace(/^svc:/, 'service ');

/** The recorder's "could not read" words as everyday names, each once. */
export function unreadWords(list: readonly string[]): string {
  return [...new Set(list.map((u) => T.unreadWords[u] ?? T.unreadWords[u.replace(/:.*$/, '')] ?? u.replace(/^service /, 'service ')))].join(', ');
}

/* ------------------------------------------------------------ the newer blocks of a reading (BL-1055) */

export type Tone = '' | 'warn' | 'bad';
export type FactRow = [label: string, value: string, tone?: Tone];
export interface FactGroup { key: 'host' | 'expiry' | 'platform' | 'security' | 'apps'; title: string; rows: FactRow[]; note: string }

const cap = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1);
const endTone = (state: string): Tone => (state === 'ends-soon' ? 'warn' : state === 'expired' || state === 'missing' ? 'bad' : '');
const onOff = (word?: string): string => (word === 'on' ? T.on : word === 'off' ? T.off : T.notRead);

/** One group per block, all of them always listed, so a block that was not recorded says so. Empty when the recorder recorded none. */
export function factGroups(l: FactsLatest, when: (iso: string) => string, day: (iso: string) => string): FactGroup[] {
  if (!l.host && !l.expiry && !l.platform && !l.security && !l.apps && !l.software && !l.drivers && !l.serviceStarts) return [];
  const group = (key: FactGroup['key'], rows: FactRow[], note = ''): FactGroup => ({ key, title: T.group[key], rows, note });
  const add = (rows: FactRow[], label: string, value: string | undefined | false, tone: Tone = '') => { if (value) rows.push([label, value, tone]); };

  const host: FactRow[] = [];
  const h = l.host;
  if (h) {
    add(host, T.processor, h.cpuModel);
    add(host, T.processors, h.logicalCpus ? T.cpus(h.sockets ?? 0, h.physicalCores ?? 0, h.logicalCpus) : '');
    add(host, T.memory, h.memoryBytes ? T.memoryGB(h.memoryBytes) : '');
    add(host, T.bios, [h.biosVersion, h.biosDate].filter(Boolean).join(', '));
    const licence = h.licence ? [T.licenceWords[h.licence] ?? h.licence, h.graceDays ? T.graceDays(h.graceDays) : '', h.licenceEnds ? day(h.licenceEnds) : ''].filter(Boolean).join(', ') : '';
    add(host, T.licence, licence, h.licence && h.licence !== 'licensed' ? 'warn' : '');
    add(host, T.timeSource, h.timeSource);
    add(host, T.powerPlan, h.powerPlan && cap(h.powerPlan.replace('-', ' ')));
    add(host, T.dateFormat, h.dateFormat);
    add(host, T.decimal, h.decimalSep);
    add(host, T.proxy, h.proxySet === undefined ? '' : h.proxySet ? T.set : T.notSet);
    add(host, T.hosts, h.hostsEntries === undefined ? '' : String(h.hostsEntries));
    for (const m of h.hostsMatches ?? []) add(host, T.hostsFor(m.name), m.address);
    add(host, T.listeners, (h.listeners ?? []).map((p) => T.port(p.port, p.program ?? '', !!p.loopbackOnly)).join('; '));
  }

  const expiry: FactRow[] = [];
  for (const c of l.expiry?.chains ?? []) add(expiry, T.chain(c.id), [T.certificate(day(c.notAfter), c.daysLeft), c.issuer ? T.chainIssuer : '', c.partial ? T.chainPartial : ''].filter(Boolean).join(', '), endTone(c.state));
  for (const b of l.expiry?.bindings ?? []) add(expiry, T.binding(b.port, !!b.sni), b.state === 'missing' || !b.notAfter ? T.bindingMissing(b.id) : T.bindingCert(b.id, T.certificate(day(b.notAfter), b.daysLeft)), endTone(b.state));
  if (l.expiry && !expiry.length) expiry.push([T.chains, T.none]);

  const platform: FactRow[] = [];
  const p = l.platform;
  if (p) {
    add(platform, T.platform, p.platform && (T.platformWords[p.platform] ?? p.platform));
    add(platform, T.hypervisor, p.hostPartition ? T.hostPartition : p.hypervisorVendor ? T.platformWords[p.hypervisorVendor] ?? p.hypervisorVendor : p.hypervisor === undefined ? '' : p.hypervisor ? T.yes : T.no);
    add(platform, T.container, p.container ? T.yes : T.no);
    for (const w of p.watched ?? []) add(platform, cap(targetName(w.target)), [w.cpuLimitPct ? T.cpuLimit(w.cpuLimitPct) : '', w.recyclePrivateMB ? T.recycle(w.recyclePrivateMB) : '', w.recycleVirtualMB ? T.recycleVirtual(w.recycleVirtualMB) : '', w.inJob ? T.inJob : ''].filter(Boolean).join(', ') || T.noLimit);
    for (const e of p.events ?? []) add(platform, T.eventWords[e.kind] ?? e.kind, T.tally(e.count, e.last ? when(e.last) : ''), 'warn');
  }

  const security: FactRow[] = [];
  const s = l.security;
  if (s) {
    const av = s.builtInAv;
    if (av) {
      add(security, T.avRealtime, onOff(av.realtime), av.realtime === 'off' ? 'warn' : '');
      add(security, T.avTamper, onOff(av.tamper), av.tamper === 'off' ? 'warn' : '');
      add(security, T.avSignatures, av.signatureVersion && T.version(av.signatureVersion, av.signatureDate ? day(av.signatureDate) : ''));
      add(security, T.avExclusions, av.exclusions && T.items(av.exclusions.count));
    } else add(security, T.roles.antivirus, T.notRead);
    for (const v of s.services ?? []) add(security, T.roles[v.role] ?? v.role, T.service(v.state, v.start));
    for (const f of s.filters ?? []) add(security, T.filter(T.classes[f.class] ?? f.class, f.id), f.loaded ? T.loaded : T.notLoaded);
    for (const e of s.events ?? []) add(security, T.integrity, T.tally(e.count, e.last ? when(e.last) : ''), 'warn');
  }

  const apps: FactRow[] = [];
  for (const a of l.apps ?? []) add(apps, a.app + ': ' + a.name, [T.roleWords[a.role] ?? a.role, a.version, a.commit ? T.commit(a.commit) : ''].filter(Boolean).join(', '));
  add(apps, T.software, l.software && T.items(l.software.count));
  add(apps, T.drivers, l.drivers && T.items(l.drivers.count));
  for (const v of l.serviceStarts ?? []) add(apps, v.name, T.serviceStartSetting(v.delayed, v.recovery));

  return [group('host', host), group('expiry', expiry), group('platform', platform), group('security', security, T.securityNames), group('apps', apps)];
}

export interface DayGroup { day: string; changes: FactsChange[] }

/** Newest first, cut to `limit`, grouped by the day `dayOf` gives. */
export function groupByDay(changes: readonly FactsChange[], limit: number, dayOf: (iso: string) => string): DayGroup[] {
  const out: DayGroup[] = [];
  const newest = [...changes].sort((a, b) => Date.parse(b.t) - Date.parse(a.t)).slice(0, limit);
  for (const c of newest) {
    const day = dayOf(c.t);
    const last = out[out.length - 1];
    if (last?.day === day) last.changes.push(c);
    else out.push({ day, changes: [c] });
  }
  return out;
}

/* ------------------------------------------------------------ logs and settings files (BL-1178) */

export type PathState = 'found' | 'unread' | 'missing';
/** One line of the files list. `path` is empty for a path added in the settings; `note` says why a path could not be read. */
export interface PathRow { key: string; state: PathState; title: string; path: string; modified?: string; note: string; hint: string; tip: string }
export interface PathsModel { recorded: boolean; found: PathRow[]; unread: PathRow[]; missing: PathRow[]; summary: string }

/** Recorded text as one plain line: no control or direction-changing characters, cut short. The screen prints it as text. */
export function plainPath(raw: unknown, max = 260): string {
  if (typeof raw !== 'string') return '';
  // eslint-disable-next-line no-control-regex
  const s = raw.replace(/[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g, ' ').replace(/\s+/g, ' ').trim();
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}

export function sizeWords(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '';
  if (bytes < 1024) return bytes + ' bytes';
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = bytes / 1024, i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return (v >= 100 || Number.isInteger(v) ? Math.round(v) : v.toFixed(1)) + ' ' + units[i];
}

/**
 * The files list in three groups, each in the recorder's order: found, could not be read (unreadable, or a link that is not
 * followed), not found. A path that could not be looked at is never listed as not found. `recorded` is false when the answer
 * holds no paths reading at all.
 */
export function pathsModel(paths: readonly FactsPath[] | undefined | null): PathsModel {
  const model: PathsModel = { recorded: Array.isArray(paths), found: [], unread: [], missing: [], summary: '' };
  if (!Array.isArray(paths)) return model;
  paths.forEach((p, i) => {
    if (!p || typeof p !== 'object' || typeof p.name !== 'string') return;
    const added = p.added === true || /^added path \d+$/.test(p.name);
    const state: PathState = p.problem ? 'unread' : p.exists ? 'found' : 'missing';
    const title = added ? T.extraPath(p.name.replace(/\D+/g, '') || String(i + 1)) : plainPath(p.title, 80) || T.pathNoTitle;
    const kind = p.folder ? T.folder : T.file(sizeWords(p.bytes));
    model[state].push({
      key: i + ':' + p.name, state, title, path: added ? '' : plainPath(p.name),
      modified: state === 'found' && typeof p.modified === 'string' && Number.isFinite(Date.parse(p.modified)) ? p.modified : undefined,
      note: state !== 'unread' ? '' : p.problem === 'link' ? T.pathLink : T.pathUnread,
      hint: added ? T.pathPrivate : state === 'found' && p.folder && p.logFolder ? T.openNewest : '',
      tip: state !== 'found' ? '' : added ? kind + '. ' + T.addedInSettings : kind
    });
  });
  model.summary = T.pathsSummary(model.found.length, model.unread.length, model.missing.length);
  return model;
}
