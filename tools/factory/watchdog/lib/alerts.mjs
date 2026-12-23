// Tells the owner, once per event, what stopped and needs a person (BL-1254): a failed release slot, a work packet that gave up, a release
// that stands still, and a pull request whose required check stayed red. A Windows notification from the scheduled watchdog pass, so it works
// with no conversation open. It only tells: nothing here starts, retries, merges or fixes anything.
import fs from 'node:fs';
import path from 'node:path';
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
const recent = (at, now) => { const t = Date.parse(at ?? ''); return Number.isFinite(t) && now - t <= DAY; };

/** The last slot run, when it failed. One event per reason: the same failure at every slot, also of a newer commit, is told once. */
export function slotAlerts(status, now) {
  if (status?.outcome !== 'failed' || !recent(status.at, now)) return [];
  const reason = line(status.reason, 160);
  // Commit ids are not part of the cause. A slot that only waits for a stopped release packet has the cause of that packet's step.
  const id = `slot:${reason.replace(/\b[0-9a-f]{7,40}\b/gu, '#')}`;
  const packet = /\brc packet (rc-[\w-]+) .*?needs a person at step ([\w-]+)/u.exec(String(status.reason ?? ''));
  return [{ id, cause: packet ? `${packet[1]}:${packet[2]}` : id, title: 'Unravis release did not go out', text: reason || 'The release slot failed.', url: null }];
}

const EPISODE_TITLES = {
  'packet-escalated': 'An Unravis Factory job stopped', 'release-stalled': 'Unravis releases are standing still',
  'release-needs-person': 'An Unravis release needs a person',
};
/** Open watchdog episodes that wait for a person. Releases that stand still count for as long as they do: such an episode may have been kept
 * quiet behind its cause for longer than a day. `since` is part of the id, so an episode that closed and came back is told again. */
export function episodeAlerts(open, now) {
  return open.filter((e) => Object.hasOwn(EPISODE_TITLES, e.class) && (e.class === 'release-stalled' || recent(e.since, now))).map((e) => ({
    id: `${e.id}@${e.since}`, title: EPISODE_TITLES[e.class], cause: /^packet:(rc-[\w-]+:[\w-]+)$/u.exec(e.id)?.[1] ?? e.id, since: e.since, symptom: e.class === 'release-stalled',
    text: line(`${e.id.replace(/^(packet|rcstall|release):/u, '')}: ${e.suggestedAction ?? ''}`, 180), url: null,
  }));
}

/** The shared claims (tools/factory/lib/claims.mjs) of the main checkout, read as plain files: the installed watchdog does not carry that
 * library's imports, and an alert only needs the branch, pull request and thread. None when there is no store. */
export function claimedThreads(repo) {
  const dir = path.join(repo ?? '', '.git', 'factory', 'claims');
  let names = [];
  try { names = repo ? fs.readdirSync(dir) : []; } catch { /* no store yet */ }
  return names.filter((n) => n.endsWith('.json')).map((n) => readJson(path.join(dir, n))).filter((c) => c?.thread);
}

/** Pull requests to develop whose newest fast-build failed at least RED_GRACE and at most a day ago. null = GitHub could not be read. */
export async function redPullAlerts({ now, exec = run, claims = [] }) {
  const r = await exec('gh', ['pr', 'list', '-R', REPO, '--base', 'develop', '--state', 'open', '--limit', '100', '--json', 'number,title,headRefName,headRefOid,isDraft,url,statusCheckRollup']);
  let pulls;
  try { pulls = JSON.parse(r.out); } catch { return null; }
  if (r.code !== 0 || !Array.isArray(pulls)) return null;
  return pulls.filter((p) => !p.isDraft).flatMap((p) => {
    const checks = (p.statusCheckRollup ?? []).filter((c) => c.name === 'fast-build');
    // A run that is going on (a re-run, a newer push) answers by itself: nothing to tell yet.
    if (!checks.length || checks.some((c) => c.status !== 'COMPLETED')) return [];
    const last = checks.toSorted((a, b) => Date.parse(b.completedAt) - Date.parse(a.completedAt))[0];
    const age = now - Date.parse(last.completedAt);
    if (!['FAILURE', 'TIMED_OUT', 'STARTUP_FAILURE'].includes(last.conclusion) || !(age >= RED_GRACE && age <= DAY)) return [];
    const owner = claims.find((c) => c.branch === p.headRefName || String(c.pr ?? '') === String(p.number));
    const who = owner?.thread ? ` Being built in: ${line(owner.thread, 60)}.` : '';
    return [{ id: `pr:${p.number}:${p.headRefOid}`, title: `Unravis pull request ${p.number} is red`, text: line(`${line(p.title, 90)}.${who} Its fix needs a Claude session.`, 200), url: p.url }];
  });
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
  if (known) for (const i of symptoms) { if (!has(i) || seen[quiet(i)]) seen[quiet(i)] = new Date(now).toISOString(); }
  else if (symptoms.length && !symptoms.some((i) => has(i) && !seen[quiet(i)]) && !symptoms.some((i) => now - Date.parse(seen[quiet(i)]) < QUIET)) {
    send.push(symptoms[0]);
    for (const i of symptoms) delete seen[quiet(i)];
  } else {
    // One that appears during that wait was not told either: it waits with the others.
    const mark = symptoms.map((i) => seen[quiet(i)]).filter(Boolean).sort().at(-1);
    if (mark) for (const i of symptoms) if (!has(i)) seen[quiet(i)] = mark;
  }
  return send;
}

/** Which events are new. The first run (no state yet) only remembers what is already there, so old trouble never arrives as a burst. */
export function planAlerts(state, items, now, { slotPassed = false } = {}) {
  const first = state?.schema !== 1 || !state.seen || typeof state.seen !== 'object' || Array.isArray(state.seen);
  const seen = {};
  // A release that got through ends the old slot failures: the same reason after it is a new event.
  if (!first) for (const [id, at] of Object.entries(state.seen)) if (now - Date.parse(at) <= KEEP && !(slotPassed && id.startsWith('slot:'))) seen[id] = at;
  // What Windows did not show last time goes first, also when its cause is gone by now: the owner still has not heard of it.
  const waiting = !first && Array.isArray(state.waiting) ? state.waiting.filter((i) => i?.id && i.title) : [];
  const send = first ? [] : [...waiting, ...oneCause(items, seen, now)];
  for (const i of items) seen[i.id] ??= new Date(now).toISOString();
  return { send, state: { schema: 1, seen } };
}

/** The state after showing: alerts Windows did not show wait for the next pass, up to TRIES times each. */
export const keepUnshown = (state, unshown) => ({ ...state, waiting: unshown.map((i) => ({ ...i, tries: (i.tries ?? 0) + 1 })).filter((i) => i.tries < TRIES) });

/** At most three notifications a pass; more become one that counts them and stands for all of them (`covers`). */
export const bundle = (send) => (send.length <= 3 ? send : [{ id: 'many', covers: send, title: `${send.length} things in Unravis need you`, text: line(send.map((i) => i.title.replace(/^(An )?Unravis /u, '')).join('; '), 200), url: null }]);

// Windows PowerShell 5.1 can show a notification without any module. Title, text and link travel as environment variables and are escaped
// as XML there, so nothing from a pull request title is ever run or read as markup. It stays on screen until dismissed. Setting is empty
// until the first notification of this app id was shown, so only a clear Disabled stops it; 'shown' means Windows lists it afterwards.
const SCRIPT = `$ErrorActionPreference='Stop'
[void][Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]
[void][Windows.Data.Xml.Dom.XmlDocument,Windows.Data.Xml.Dom,ContentType=WindowsRuntime]
$e={param($s)[System.Security.SecurityElement]::Escape($s)}
$l=if($env:UNRAVIS_ALERT_URL){' activationType="protocol" launch="'+(& $e $env:UNRAVIS_ALERT_URL)+'"'}else{''}
$x=New-Object Windows.Data.Xml.Dom.XmlDocument
$x.LoadXml('<toast scenario="reminder"'+$l+'><visual><binding template="ToastGeneric"><text>'+(& $e $env:UNRAVIS_ALERT_TITLE)+'</text><text>'+(& $e $env:UNRAVIS_ALERT_TEXT)+'</text></binding></visual><actions><action activationType="system" arguments="dismiss" content="Dismiss"/></actions></toast>')
$a='{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe'
$n=[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($a)
if("$($n.Setting)" -like 'Disabled*'){[Console]::Out.Write('off: '+$n.Setting);exit 3}
$t=New-Object Windows.UI.Notifications.ToastNotification $x
$t.Tag=[guid]::NewGuid().ToString('N').Substring(0,16)
$n.Show($t)
Start-Sleep -Milliseconds 700
if(@([Windows.UI.Notifications.ToastNotificationManager]::History.GetHistory($a)|Where-Object{$_.Tag -eq $t.Tag}).Count -ne 1){[Console]::Out.Write('not in the notification centre');exit 4}
[Console]::Out.Write('shown')`;

/** Shows one Windows notification. Answers 'shown', or why not. */
export async function showToast(item, exec = run) {
  const exe = `${process.env.SystemRoot ?? 'C:\\Windows'}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe`;
  const env = { ...process.env, UNRAVIS_ALERT_TITLE: item.title, UNRAVIS_ALERT_TEXT: item.text, UNRAVIS_ALERT_URL: /^https:\/\/github\.com\//u.test(item.url ?? '') ? item.url : '' };
  const r = await exec(exe, ['-NoProfile', '-NonInteractive', '-EncodedCommand', Buffer.from(SCRIPT, 'utf16le').toString('base64')], { env });
  return r.code === 0 && r.out.trim() === 'shown' ? 'shown' : `not shown (${line(r.timedOut ? 'timed out' : r.out || `exit ${r.code}`, 60)})`;
}
