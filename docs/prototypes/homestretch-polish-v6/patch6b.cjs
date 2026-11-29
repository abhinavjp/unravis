const fs = require('fs');
process.chdir(__dirname + '/src');
function patch(file, pairs) {
  let s = fs.readFileSync(file, 'utf8');
  for (const [a, b] of pairs) {
    const n = s.split(a).length - 1;
    if (n !== 1) { console.error('MATCH', n, file, a.slice(0, 70)); process.exit(1); }
    s = s.replace(a, () => b);
  }
  fs.writeFileSync(file, s);
}
patch('app.js', [
  // verdict detail: last completed result plus age, in fewer words
  ["return `<a href=\"#/run/${encodeURIComponent(finished.id)}\">${esc(branch)}</a>: last check failed${again ? `, <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking now</a>` : reason ? ` (${esc(reason)})` : ''}`;",
   "return `<a href=\"#/run/${encodeURIComponent(finished.id)}\">${esc(branch)}</a>: failed ${esc(rel(finished.end || finished.start))}${again ? `, <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking</a>` : reason ? ` (${esc(reason)})` : ''}`;"],
  // branch row: move the note into a tooltip (no first-screen words)
  ["`${Ops.stoppedReporting(r.agent || queueRequest(r)?.claimedBy) || ''}${b.finished && b.finished.id !== r.id ? `<small>Last full check ${norm(b.finished.status)} ${when(b.finished.end || b.finished.start)}</small>` : ''}`",
   "(Ops.stoppedReporting(r.agent || queueRequest(r)?.claimedBy) || '')"],
  ["<a class=\"rl title\" href=\"#/run/${encodeURIComponent(r.id)}\">${esc(b.branch)}</a> <span class=\"mono muted\">${esc(short(r.headSha || r.sha))}</span>",
   "<a class=\"rl title\" href=\"#/run/${encodeURIComponent(r.id)}\"${b.finished && b.finished.id !== r.id ? ` title=\"Last full check ${esc(norm(b.finished.status))} ${esc(rel(b.finished.end || b.finished.start))}\"` : ''}>${esc(b.branch)}</a> <span class=\"mono muted\">${esc(short(r.headSha || r.sha))}</span>"],
  // feed line: plain text, shorter, escaped parts only
  ["const feedLine = snap ? `Release feeds, read ${when(snap.at)}: ${rc?.status === 'ok' && rc.version ? `${rcName(rc.version)}${candidate?.verify === 'passed' ? ' verified' : ' on the feed'}` : 'rc unknown'} · ${stable?.status === 'ok' && stable.version ? `stable ${stable.version}` : 'stable unknown (not reachable from this PC)'}.` : '';",
   "const feedLine = snap ? `${rc?.status === 'ok' && rc.version ? `${rcName(rc.version)}${candidate?.verify === 'passed' ? ' verified' : ' on the feed'}` : 'rc unknown'} · ${stable?.status === 'ok' && stable.version ? `stable ${stable.version}` : 'stable unknown (feed unreachable)'} · read ${rel(snap.at)}` : '';"],
  ["lastDone = lastJob ? `${({ success: 'passed', failure: 'failed', error: 'failed', cancelled: 'stopped', superseded: 'replaced' })[lastJob.conclusion] || 'finished'} ${when(lastJob.finishedAt)}` : '';",
   "lastDone = lastJob ? `${({ success: 'passed', failure: 'failed', error: 'failed', cancelled: 'stopped', superseded: 'replaced' })[lastJob.conclusion] || 'finished'} ${rel(lastJob.finishedAt)}` : '';"],
  ["` · last job ${lastDone}`", "` · last ${lastDone}`"],
  // releases fold: the line above the fold carries rc and stable
  ["fold('overview-releases', 'Releases', `${laneSummary(rc, 'rc')}, ${laneSummary(stable, 'stable')}`,", "fold('overview-releases', 'Releases', '',"],
]);
console.log('ok');
