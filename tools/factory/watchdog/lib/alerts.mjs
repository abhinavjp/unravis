// Tells the owner, once per event, what stopped and needs a person (BL-1254): a failed release slot, a work packet that gave up, a release
// that stands still, and a pull request whose required check stayed red. A Windows notification from the scheduled watchdog pass, so it works
// with no conversation open. When the problem is over the notification is withdrawn (BL-1322). It only tells: nothing here starts, retries,
// merges or fixes anything.
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { ATTEMPT_DELAYS } from './episodes.mjs';
import { readJson } from './jobs.mjs';
import { run } from './release-stall.mjs';

const MINUTE = 60_000;
const DAY = 24 * 60 * MINUTE;
/** A red check gets this long to be fixed by whoever is working on it before the owner hears about it. */
export const RED_GRACE = 30 * MINUTE;
const KEEP = 30 * DAY;
/** So many passes try to show one alert before it is given up; every try is in watchdog.log. */
const TRIES = 3;
const REPO = 'abhinavjp/unravis';
const line = (text, max) => { const s = String(text ?? '').replace(/[\s\p{Cc}]+/gu, ' ').trim(); return s.length > max ? `${s.slice(0, max - 3)}...` : s; };
/** The words of a finding without the command or the folder it ends with: the owner is told what happened, not what to type. */
const plain = (text) => String(text ?? '').replace(/[\s:;,.(]*(?:\b(?:to continue|then|rerun|run|read)\b:?\s*)*\b(?:(?:node|pwsh|powershell)(?:\.exe)?\s+\S*[\\/.]\S*|(?:packet|job|factory)\.mjs\s|(?<=\brun:?\s+)\S+\.ps1\b)[\s\S]*$/iu, '')
  .replace(/\b[A-Za-z]:[\\/]\S*/gu, 'a folder on this PC');
/** "rc-0-1-0-rc-100-9e61b81:release" as "RC 100, step release". */
const jobName = (id) => {
  const [packet, step] = id.split(':');
  const rc = /^rc-[\d-]+-rc-(\d+)-/u.exec(packet); const pr = /^merge-pr-(\d+)-/u.exec(packet);
  return `${rc ? `RC ${rc[1]}` : pr ? `Merging pull request ${pr[1]}` : packet}${step ? `, step ${step}` : ''}`;
};
const recent = (at, now) => { const t = Date.parse(at ?? ''); return Number.isFinite(t) && now - t <= DAY; };

/** Commit ids are not part of the cause. */
const slotId = (status) => `slot:${line(status.reason, 160).replace(/\b[0-9a-f]{7,40}\b/gu, '#')}`;
/** The packet step a slot failure waits for, as "rc-...:promote"; also read from a slot id, where commit ids are '#'. */
const waitsFor = (text) => { const m = /\brc packet (rc-[\w#-]+) .*?needs a person at step ([\w-]+)/u.exec(text); return m ? `${m[1]}:${m[2]}` : null; };
/** The last slot run, when it failed. One event per reason: the same failure at every slot, also of a newer commit, is told once. */
export function slotAlerts(status, now) {
  if (status?.outcome !== 'failed' || !recent(status.at, now)) return [];
  const reason = line(status.reason, 160);
  // A slot that only waits for a stopped release packet has the cause of that packet's step.
  const id = slotId(status);
  return [{ id, cause: waitsFor(String(status.reason ?? '')) ?? id, title: 'Unravis release did not go out', text: line(plain(status.reason), 160) || 'The release slot failed.', url: null }];
}

const EPISODE_TITLES = {
  'packet-escalated': 'An Unravis Factory job stopped', 'release-stalled': 'Unravis releases are standing still',
  'release-needs-person': 'An Unravis release needs a person', 'pulse-quiet': 'An Unravis Factory task has stopped',
  'cleanup-stopped': 'Unravis disk cleanup has stopped', 'cleanup-ineffective': 'A drive is nearly full',
  'cleanup-outdated': 'Unravis disk cleanup could not update itself',
};
/** A release packet that an already published newer release made history: v0.1.0-rc.102 is out, so rc-0-1-0-rc-100-... needs nobody. */
export function overtaken(id, latest) {
  const p = /^(?:packet|rcstall:packet):rc-(\d+)-(\d+)-(\d+)-rc-(\d+)-/u.exec(id); const l = /^v?(\d+)\.(\d+)\.(\d+)-rc\.(\d+)$/u.exec(latest ?? '');
  return Boolean(p && l && p.slice(1, 4).join() === l.slice(1, 4).join() && Number(p[4]) < Number(l[4]));
}

// Starting the cleanup again usually helps: the owner hears of it only when the last of the three starts had its time and did not.
const START_TIME = 10 * 60_000;
const stillTrying = (e, now) => ['cleanup-stopped', 'cleanup-outdated'].includes(e.class) && !(e.attempts >= ATTEMPT_DELAYS.length && now - Date.parse(e.lastAttemptAt) >= START_TIME);

/** Open watchdog episodes that wait for a person. Releases that stand still count for as long as they do: such an episode may have been kept
 * quiet behind its cause for longer than a day. `since` is part of the id, so an episode that closed and came back is told again. */
export function episodeAlerts(open, now, latest = null) {
  return open.filter((e) => Object.hasOwn(EPISODE_TITLES, e.class) && !overtaken(e.id, latest) && !stillTrying(e, now) && (e.class === 'release-stalled' || recent(e.since, now))).map((e) => ({
    id: `${e.id}@${e.since}`, title: EPISODE_TITLES[e.class], cause: /^packet:(rc-[\w-]+:[\w-]+)$/u.exec(e.id)?.[1] ?? e.id, since: e.since, symptom: e.class === 'release-stalled',
    text: episodeText(e), url: null,
  }));
}

function episodeText(e) {
  const why = line(plain((e.evidence ?? []).find((x) => !/^cause class:/u.test(x)) ?? e.suggestedAction), 120);
  const name = e.id.startsWith('packet:') ? `${jobName(e.id.slice(7))}: ` : e.id.startsWith('release:') ? `${e.id.slice(8)}: ` : '';
  if (e.class === 'cleanup-ineffective') return line(`${why.replace(/[.\s]+$/u, '')}. You choose what may go: open a Claude chat and ask what fills it.`, 260);
  return line(`${name}${why.replace(/[.\s]+$/u, '')}. You have nothing to run: a Claude session has to look at it.`, 220);
}

/** The shared claims (tools/factory/lib/claims.mjs) of the main checkout, read as plain files: the installed watchdog does not carry that
 * library's imports, and an alert only needs the branch, pull request and thread. None when there is no store. */
export function claimedThreads(repo, dir = path.join(repo ?? '', '.git', 'factory', 'claims')) {
  let names = [];
  try { names = repo ? fs.readdirSync(dir) : []; } catch { /* no store yet */ }
  return names.filter((n) => n.endsWith('.json')).map((n) => readJson(path.join(dir, n))).filter((c) => c?.thread);
}

const PULL_LIMIT = 100;
const fastBuilds = (p) => (p.statusCheckRollup ?? []).filter((c) => c.name === 'fast-build');
const newest = (checks) => checks.toSorted((a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt))[0];

/** The open pull requests to develop. null = GitHub could not be read. */
export async function openPulls(exec = run) {
  const r = await exec('gh', ['pr', 'list', '-R', REPO, '--base', 'develop', '--state', 'open', '--limit', String(PULL_LIMIT), '--json', 'number,title,headRefName,headRefOid,isDraft,url,statusCheckRollup']);
  let pulls;
  try { pulls = JSON.parse(r.out); } catch { return null; }
  return r.code === 0 && Array.isArray(pulls) ? pulls : null;
}

/** Those whose newest fast-build failed at least RED_GRACE and at most a day ago. */
export function redPullAlerts({ now, pulls, claims = [] }) {
  return (pulls ?? []).filter((p) => !p.isDraft).flatMap((p) => {
    const checks = fastBuilds(p);
    // A run that is going on (a re-run, a newer push) answers by itself: nothing to tell yet.
    if (!checks.length || checks.some((c) => c.status !== 'COMPLETED')) return [];
    const last = newest(checks);
    const age = now - Date.parse(last.completedAt);
    if (!['FAILURE', 'TIMED_OUT', 'STARTUP_FAILURE'].includes(last.conclusion) || !(age >= RED_GRACE && age <= DAY)) return [];
    const owner = claims.find((c) => c.branch === p.headRefName || String(c.pr ?? '') === String(p.number));
    const who = owner?.thread ? ` Being built in: ${line(owner.thread, 60)}.` : '';
    return [{ id: `pr:${p.number}:${p.headRefOid}`, title: `Unravis pull request ${p.number} is red`, text: line(`${line(p.title, 90)}.${who} Its fix needs a Claude session.`, 200), url: p.url }];
  });
}

/** Whether the problem a notification told about is over. Only a fact that was read can end it: with `pulls` null (GitHub could not be read) or
 * no slot status, the notification stays. A slot or a check that is running again has not answered yet, so it stays then too, and so does a slot
 * failure that only got other words for the same stopped packet step. `subjects` are the watchdog's remembered episodes, not only the open ones:
 * it keeps an episode there while its source cannot be read. */
export function isOver(id, { status, subjects, pulls, latest = null }) {
  if (id.startsWith('slot:')) {
    if (!status?.outcome || ['running', 'busy'].includes(status.outcome)) return false;
    if (status.outcome !== 'failed') return true;
    const now = slotId(status); const step = waitsFor(id);
    return now !== id && !(step && waitsFor(now) === step);
  }
  if (id.startsWith('pr:')) {
    const [, number, head] = id.split(':');
    if (!pulls) return false;
    const p = pulls.find((x) => String(x.number) === number);
    if (!p) return pulls.length < PULL_LIMIT;
    const checks = fastBuilds(p);
    return p.headRefOid !== head || (checks.length > 0 && checks.every((c) => c.status === 'COMPLETED') && newest(checks).conclusion === 'SUCCESS');
  }
  const at = id.lastIndexOf('@');
  return overtaken(id, latest) || subjects[id.slice(0, at)]?.firstSeen !== Date.parse(id.slice(at + 1));
}

const QUIET = 3 * 60 * 60_000;

/** One notification per cause. A release that stopped shows up as the stopped packet step, the failed slot that waits for it and the "no
 * release for hours" episodes (symptoms). The first item of a cause speaks for it; a symptom only speaks when no cause is known. An item
 * whose cause was already told is remembered as told too. Another cause is always told. */
function oneCause(items, seen, now) {
  const has = (i) => Object.hasOwn(seen, i.id);
  // A packet step that stopped again is new, also while the slot failure about the time before is still there.
  const told = (list) => {
    const packets = list.filter((i) => i.id.startsWith('packet:'));
    if (!packets.length) return list.some(has);
    return packets.every((p) => has(p) || list.some((i) => i !== p && has(i) && Date.parse(seen[i.id]) >= Date.parse(p.since)));
  };
  const causes = Map.groupBy(items.filter((i) => !i.symptom), (i) => i.cause ?? i.id);
  const symptoms = items.filter((i) => i.symptom);
  const send = [...causes.values()].filter((list) => !told(list)).map((list) => list.find((i) => i.id.startsWith('packet:')) ?? list[0]);
  const known = items.some((i) => !i.symptom && !i.id.startsWith('pr:') && /^(?:slot:|release:|packet:rc-)/u.test(i.id));
  // Behind a known cause a symptom stays quiet. Still there QUIET after that cause went away, it is told after all.
  const quiet = (i) => `quiet:${i.id}`;
  // One that was told still speaks while its source cannot be read: it is not open then, but remembered until it is known to be over.
  const speaking = Object.keys(seen).some((id) => id.startsWith('rcstall:') && !seen[`quiet:${id}`]);
  if (known) for (const i of symptoms) { if (!has(i) || seen[quiet(i)]) seen[quiet(i)] = new Date(now).toISOString(); }
  else if (symptoms.length && !speaking && !symptoms.some((i) => now - Date.parse(seen[quiet(i)]) < QUIET)) {
    send.push(symptoms[0]);
    delete seen[quiet(symptoms[0])];
    // The others stand behind the one that speaks: when it ends and they do not, one of them is told.
    for (const i of symptoms.slice(1)) seen[quiet(i)] = new Date(now).toISOString();
  } else {
    // One that appears later was not told either: it waits with the others, or behind the one that speaks.
    const mark = symptoms.map((i) => seen[quiet(i)]).filter(Boolean).sort().at(-1) ?? new Date(now).toISOString();
    for (const i of symptoms) if (!has(i)) seen[quiet(i)] = mark;
  }
  return send;
}

/** Which events are new. The first run (no state yet) only remembers what is already there, so old trouble never arrives as a burst. */
export function planAlerts(state, items, now, { slotPassed = false, over = () => false } = {}) {
  const first = state?.schema !== 1 || !state.seen || typeof state.seen !== 'object' || Array.isArray(state.seen);
  const seen = {};
  // A release that got through ends the old slot failures, and every other problem that is over is forgotten too: its notification is gone, so
  // the same problem after that is a new event.
  if (!first) for (const [id, at] of Object.entries(state.seen)) if (now - Date.parse(at) <= KEEP && !(slotPassed && id.startsWith('slot:')) && (id.startsWith('quiet:') || !over(id))) seen[id] = at;
  // What Windows did not show last time goes first, unless the problem is over by now.
  const waiting = !first && Array.isArray(state.waiting) ? state.waiting.filter((i) => i?.id && i.title && !(i.covers ?? [i]).every((c) => over(c.id))) : [];
  const send = first ? [] : [...waiting, ...oneCause(items, seen, now)];
  for (const i of items) seen[i.id] ??= new Date(now).toISOString();
  // Windows drops a notification after three days by itself.
  const shown = first ? {} : Object.fromEntries(Object.entries(state.shown ?? {}).filter(([, s]) => now - Date.parse(s?.at) <= 3 * DAY));
  const withdraw = Object.keys(shown).filter((id) => (shown[id].covers ?? [id]).every(over));
  return { send, withdraw, state: { schema: 1, seen, shown } };
}

/** The state with these notifications as on screen. Written before they are shown: a crash in between leaves one that is not there, which
 * withdrawing takes as done, instead of one that nobody can withdraw. */
export const keepShown = (state, items, now) => ({ ...state, shown: { ...state.shown,
  ...Object.fromEntries(items.map((i) => [i.id, { at: new Date(now).toISOString(), ...(i.covers ? { covers: i.covers.map((c) => c.id) } : {}) }])) } });

/** The state after showing: alerts Windows did not show wait for the next pass, up to TRIES times each. */
export const keepUnshown = (state, unshown) => ({ ...state, waiting: unshown.map((i) => ({ ...i, tries: (i.tries ?? 0) + 1 })).filter((i) => i.tries < TRIES) });

/** At most three notifications a pass; more become one that counts them and stands for all of them (`covers`). */
export const bundle = (send) => (send.length <= 3 ? send : [{ id: `many:${send.map((i) => i.id).join('|')}`, covers: send, title: `${send.length} things in Unravis stopped`, text: line(send.map((i) => i.title.replace(/^(An )?Unravis /u, '')).join('; '), 200), url: null }]);

// Windows PowerShell 5.1 can show a notification without any module. Title, text and link travel as environment variables and are escaped
// as XML there, so nothing from a pull request title is ever run or read as markup. It stays on screen until dismissed. Setting is empty
// until the first notification of this app id was shown, so only a clear Disabled stops it; 'shown' means Windows lists it afterwards.
// The tag comes from the event's id, so a later pass finds the notification again; Windows only removes one that has a group.
const HEAD = `$ErrorActionPreference='Stop'
[void][Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]
$a='{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe'
$g='unravis'
`;
const SCRIPT = `${HEAD}[void][Windows.Data.Xml.Dom.XmlDocument,Windows.Data.Xml.Dom,ContentType=WindowsRuntime]
$e={param($s)[System.Security.SecurityElement]::Escape($s)}
$l=if($env:UNRAVIS_ALERT_URL){' activationType="protocol" launch="'+(& $e $env:UNRAVIS_ALERT_URL)+'"'}else{''}
$x=New-Object Windows.Data.Xml.Dom.XmlDocument
$x.LoadXml('<toast scenario="reminder"'+$l+'><visual><binding template="ToastGeneric"><text>'+(& $e $env:UNRAVIS_ALERT_TITLE)+'</text><text>'+(& $e $env:UNRAVIS_ALERT_TEXT)+'</text></binding></visual><actions><action activationType="system" arguments="dismiss" content="Dismiss"/></actions></toast>')
$n=[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($a)
if("$($n.Setting)" -like 'Disabled*'){[Console]::Out.Write('off: '+$n.Setting);exit 3}
$t=New-Object Windows.UI.Notifications.ToastNotification $x
$t.Tag=$env:UNRAVIS_ALERT_TAG
$t.Group=$g
$n.Show($t)
Start-Sleep -Milliseconds 700
if(@([Windows.UI.Notifications.ToastNotificationManager]::History.GetHistory($a)|Where-Object{$_.Tag -eq $t.Tag}).Count -ne 1){[Console]::Out.Write('not in the notification centre');exit 4}
[Console]::Out.Write('shown')`;

const REMOVE = `${HEAD}$h=[Windows.UI.Notifications.ToastNotificationManager]::History
$left={@($h.GetHistory($a)|Where-Object{$_.Tag -eq $env:UNRAVIS_ALERT_TAG -and $_.Group -eq $g}).Count}
if((& $left) -gt 0){$h.Remove($env:UNRAVIS_ALERT_TAG,$g,$a);Start-Sleep -Milliseconds 300}
if((& $left) -gt 0){[Console]::Out.Write('still there');exit 4}
[Console]::Out.Write('withdrawn')`;

const tag = (id) => createHash('sha256').update(String(id)).digest('hex').slice(0, 16);
const powershell = (script, env, exec) => exec(`${process.env.SystemRoot ?? 'C:\\Windows'}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe`,
  ['-NoProfile', '-NonInteractive', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')], { env: { ...process.env, ...env } });

/** Takes one notification off the screen and out of the notification centre. One the owner already dismissed counts as withdrawn. */
export async function withdrawToast(id, exec = run) {
  const r = await powershell(REMOVE, { UNRAVIS_ALERT_TAG: tag(id) }, exec);
  return r.code === 0 && r.out.trim() === 'withdrawn' ? 'withdrawn' : `not withdrawn (${line(r.timedOut ? 'timed out' : r.out || `exit ${r.code}`, 60)})`;
}

/** Shows one Windows notification. Answers 'shown', or why not. */
export async function showToast(item, exec = run) {
  const env = { UNRAVIS_ALERT_TAG: tag(item.id), UNRAVIS_ALERT_TITLE: item.title, UNRAVIS_ALERT_TEXT: item.text, UNRAVIS_ALERT_URL: /^https:\/\/github\.com\//u.test(item.url ?? '') ? item.url : '' };
  const r = await powershell(SCRIPT, env, exec);
  return r.code === 0 && r.out.trim() === 'shown' ? 'shown' : `not shown (${line(r.timedOut ? 'timed out' : r.out || `exit ${r.code}`, 60)})`;
}
