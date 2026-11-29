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
patch('util.js', [[
  "const fold = (id, label, summary, body) => `<details class=\"disclosure\" id=\"${esc(id)}\" data-cover>",
  "const fold = (id, label, summary, body, open) => `<details class=\"disclosure\" id=\"${esc(id)}\" data-cover${open ? ' open data-open-default' : ''}>"]]);
patch('app.js', [
  ["data-later=\"${esc(why)}\" ${extra || ''}>${icon}${label}</button>`;",
   "data-later=\"${esc(why)}\" title=\"Not available yet. ${esc(why)}\" ${extra || ''}>${icon}${label}</button>`;"],
  ["state: 'failed', title: 'Not safe to ship',", "state: 'failed', title: 'A main branch is failing',"],
  ["state: 'running', title: 'Checking now',", "state: 'running', title: 'A main branch is being checked',"],
  ["return { state: 'passed', title: 'Safe to ship: every main branch passed its last full check.' };",
   "return { state: 'passed', title: 'Main branches pass their last full check', detail: 'A release also needs its own check and no hold.' };"],
  ["${state === 'running' ? (Ops.stoppedReporting(r.agent || queueRequest(r)?.claimedBy) || '') :",
   "${state === 'running' ? `${Ops.stoppedReporting(r.agent || queueRequest(r)?.claimedBy) || ''}${b.finished && b.finished.id !== r.id ? `<small>Last full check ${norm(b.finished.status)} ${when(b.finished.end || b.finished.start)}</small>` : ''}` :"],
  ["title=\"Recent pushes, oldest first. Green passed, orange failed, grey stopped, blue running.\"",
   "title=\"Recent pushes to this branch, oldest first. Green passed, orange failed, grey stopped, blue running. Holds do not change these.\""],
  ["const shadowSummary = sh.available ? `${sh.agree || 0} agree, ${sh.disagree || 0} disagree` : 'Comparison unavailable';",
   "const shadowSummary = sh.available ? `Advisory: ${sh.agree || 0} agree, ${sh.disagree || 0} disagree` : 'Comparison unavailable';"],
  ["<p>GitHub decides merges until ${sh.gate || 20} pull requests in a row agree.</p>`",
   "<p>These checks are advisory. GitHub decides merges until ${sh.gate || 20} pull requests in a row agree.</p>`"],
  ["fold('overview-queue', 'Queue', queueCounts(running, waiting),",
   "fold('overview-queue', 'Queue', `${queueCounts(running, waiting)}${lastDone ? ` · last job ${lastDone}` : ''}`,"],
  ["  const claims = runningClaims();\n  return `<div class=\"overview\">",
   "  const claims = runningClaims();\n  const lastJob = [...(q?.done || [])].sort((a, b) => (ts(b.finishedAt) || 0) - (ts(a.finishedAt) || 0))[0];\n  const lastDone = lastJob ? `${({ success: 'passed', failure: 'failed', error: 'failed', cancelled: 'stopped', superseded: 'replaced' })[lastJob.conclusion] || 'finished'} ${when(lastJob.finishedAt)}` : '';\n  const feedLine = snap ? `Release feeds, read ${when(snap.at)}: ${rc?.status === 'ok' && rc.version ? `${rcName(rc.version)}${candidate?.verify === 'passed' ? ' verified' : ' on the feed'}` : 'rc unknown'} · ${stable?.status === 'ok' && stable.version ? `stable ${stable.version}` : 'stable unknown (not reachable from this PC)'}.` : '';\n  return `<div class=\"overview\">"],
  ["<h1>${esc(verdict.title)}</h1>${verdict.detail ? `<p>${verdict.detail}</p>` : ''}",
   "<h1>${esc(verdict.title)}</h1>${verdict.detail ? `<p>${verdict.detail}</p>` : ''}${feedLine ? `<p class=\"muted\">${esc(feedLine)}</p>` : ''}"],
  ["  const openCovers = samePage ? $$('details[data-cover][open]', main).map((d) => d.id) : [];",
   "  const openCovers = samePage ? $$('details[data-cover][open]', main).map((d) => d.id) : [];\n  const closedDefaults = samePage ? $$('details[data-open-default]:not([open])', main).map((d) => d.id) : [];"],
  ["  for (const id of openCovers) {\n    const details = document.getElementById(id);\n    if (details) details.open = true;\n  }",
   "  for (const id of openCovers) {\n    const details = document.getElementById(id);\n    if (details) details.open = true;\n  }\n  for (const id of closedDefaults) {\n    const details = document.getElementById(id);\n    if (details) details.open = false;\n  }"],
]);
patch('ops.js', [
  ["title=\"Stop machines from starting new jobs. Jobs already running finish.\"",
   "title=\"Stop every project on this PC from starting new jobs. Jobs already running finish.\""],
  ["'End the hold now, so Promote is allowed again'", "'End the hold now. Promote is no longer held by it'"],
  ["<b>No hold is active.</b> Promotion is allowed.</div>",
   "<b>No hold is active.</b> Holds stop Promote only; checks keep running. Other conditions can still block Promote.</div>"],
  ["${offline ? `, but it stopped reporting (${lastSeen(offline)})` : r.claimedAt ? `, started ${when(r.claimedAt)}` : ''}${r.attempts > 1 ? `, attempt ${esc(r.attempts)}` : ''}.</span>`;",
   "${offline ? `, but it stopped reporting (${lastSeen(offline)})` : r.claimedAt ? `, started ${when(r.claimedAt)}` : ''}${r.attempts > 1 ? `, attempt ${esc(r.attempts)}` : ''}.</span>${r.claimedAt && r.enqueuedAt ? `<span class=\"why\">Waited ${esc(dur(ts(r.claimedAt) - ts(r.enqueuedAt)))} · running ${esc(dur(Date.now() - ts(r.claimedAt)))}</span>` : ''}`;"],
  ["${r.claimedBy ? `<span class=\"why\">ran on ${machineLink(r.claimedBy)}</span>` : ''}${covering}",
   "${r.claimedBy ? `<span class=\"why\">ran on ${machineLink(r.claimedBy)}</span>` : ''}${r.claimedAt && r.enqueuedAt && r.finishedAt ? `<span class=\"why\">Waited ${esc(dur(ts(r.claimedAt) - ts(r.enqueuedAt)))} · ran ${esc(dur(ts(r.finishedAt) - ts(r.claimedAt)))}</span>` : ''}${covering}"],
  ["    ${fold('queue-finished', 'Recently finished', plural(done.length, 'job', 'jobs'),\n      done.length ? `<table class=\"tbl qt\"><thead><tr><th class=\"w-st\">Result</th><th>Job</th><th>What happened</th><th class=\"num hide-s\">Finished</th><th>Actions</th></tr></thead><tbody>${done.map(doneRow).join('')}</tbody></table>` : '<p>No job has finished here yet.</p>')}",
   "    ${fold('queue-finished', 'Recently finished', plural(done.length, 'job', 'jobs'),\n      done.length ? `${doneTable(done.slice(0, 10))}${done.length > 10 ? `<details class=\"cover-more\" id=\"queue-finished-older\" data-cover><summary><span>Show ${done.length - 10} older</span><span>Show fewer</span></summary>${doneTable(done.slice(10))}</details>` : ''}` : '<p>No job has finished here yet.</p>', true)}"],
  ["  function viewQueue() {",
   "  const doneTable = (rows) => `<table class=\"tbl qt\"><thead><tr><th class=\"w-st\">Result</th><th>Job</th><th>What happened</th><th class=\"num hide-s\">Finished</th><th>Actions</th></tr></thead><tbody>${rows.map(doneRow).join('')}</tbody></table>`;\n  function viewQueue() {"],
  ["<p class=\"note\">Pull requests start before pushes.",
   "<p class=\"note\">A passed check is not a finished release. Releases are on the Releases page.</p>\n      <p class=\"note\">Pull requests start before pushes."],
]);
patch('components.css', [[".overview{max-width:1100px;", ".overview{max-width:1240px;"]]);
console.log('ok');
