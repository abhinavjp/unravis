const fs=require('fs');
function sub(file,a,b,all){let t=fs.readFileSync(file,'utf8');if(!t.includes(a)){console.error('MISS',file,a.slice(0,70));process.exit(1)}t=all?t.split(a).join(b):t.replace(a,b);fs.writeFileSync(file,t)}
process.chdir('src');
// O1 verdict title says what is known
sub('app.js',"title: 'A main branch is failing',","title: 'A main branch failed its last full check',");
// state for the change search
sub('app.js',"logQ: '', logHit: 0,","logQ: '', cq: '', logHit: 0,");
// O2 branch table: last full check and current attempt are separate
const oldStart=fs.readFileSync('app.js','utf8');
const a=oldStart.indexOf('  const branchRow = (b) => {');const b=oldStart.indexOf('  const pullRow = (r) => {');
if(a<0||b<0){console.error('MISS branchRow');process.exit(1)}
const newBranch=`  const branchRow = (b) => {
    const r = b.run, f = b.finished;
    if (!r) return \`<tr><td colspan="4" class="muted">\${esc(b.branch)} has no recorded run yet.</td></tr>\`;
    const shown = f || r;
    const failed = f && norm(f.status) === 'failed';
    const red = failed ? redSince(b.branch, f.workflow) : null;
    const redText = red ? (red.sure ? \`Failing for \${dur(Date.now() - ts(red.since))}\` : \`No pass in the last \${red.n} checks (at least \${dur(Date.now() - ts(red.since))})\`) : '';
    const last = f ? \`\${st(f.status)}<small>\${esc(rel(f.end || f.start))}\${redText ? '<br>' + esc(redText) : ''}</small>\` : st('unknown', 'No full check yet');
    const request = queueRequest(r);
    const now = f && r.id === f.id ? '<span class="muted">Idle</span>'
      : \`<a class="rl" href="#/run/\${encodeURIComponent(r.id)}">\${st(r.status, norm(r.status) === 'running' ? (f ? 'Re-checking' : 'Checking') : null)}</a><small>started \${when(r.start)}</small>\${norm(r.status) === 'running' ? (Ops.stoppedReporting(r.agent || request?.claimedBy) || '') : ''}\`;
    const reason = failed && f.reason ? \`<tr class="branch-reason"><td></td><td colspan="3">\${whereHtml(f)}</td></tr>\` : '';
    return \`<tr class="row" tabindex="0" data-href="#/run/\${encodeURIComponent(shown.id)}"><td>\${last}</td>
      <td><a class="rl title" href="#/run/\${encodeURIComponent(shown.id)}">\${esc(b.branch)}</a> <span class="mono muted">\${esc(short(shown.headSha || shown.sha))}</span>\${shown.release ? \` <span class="chip mono">\${ico('tag')}\${esc(shown.release)}</span>\` : ''}\${coverChip(r, request)}
        <small>\${esc(wfName(shown.workflow))} · took \${esc(dur(shown.ms))}</small>\${runLocation(shown)}</td>
      <td>\${now}</td>
      <td class="hide-s">\${branchHist(b.branch)}</td></tr>\${reason}\`;
  };
`;
fs.writeFileSync('app.js',oldStart.slice(0,a)+newBranch+oldStart.slice(b));
sub('app.js','<table class="tbl"><thead><tr><th>Result</th><th>Branch</th><th class="hide-s">Failing for</th><th class="hide-s" title="Recent checks on this branch, oldest first. Green passed, orange failed, grey stopped, blue running. Holds do not change these.">Checks</th><th class="num">Started</th></tr></thead>',
 '<table class="tbl"><thead><tr><th title="The newest finished check of this branch. A re-check that is still running does not replace it.">Last full check</th><th>Branch</th><th title="A check running on this branch right now.">Now</th><th class="hide-s" title="Recent checks on this branch, oldest first. Green passed, orange failed, grey stopped, blue running. Holds do not change these.">Checks</th></tr></thead>');
sub('app.js',"'<tr><td colspan=\"5\" class=\"muted\">This project lists no main branches.</td></tr>'","'<tr><td colspan=\"4\" class=\"muted\">This project lists no main branches.</td></tr>'");
// O3 pull request rows: author, search text
sub('app.js',`    const d = disFor(r);
    return \`<tr class="row" tabindex="0" data-href="#/run/\${encodeURIComponent(r.id)}"><td class="w-st">\${st(r.status)}</td>
      <td><a class="rl title" href="#/run/\${encodeURIComponent(r.id)}">PR \${esc(r.pr)}</a><small class="mono" title="\${esc(r.branch)}">\${esc(r.branch)}</small>\${runLocation(r)}</td>`,
`    const d = disFor(r);
    const hay = [r.pr, r.author, r.branch, short(r.headSha || r.sha), norm(r.status), WORD[norm(r.status)], r.reason, wfName(r.workflow)].join(' ').toLowerCase();
    return \`<tr class="row" tabindex="0" data-href="#/run/\${encodeURIComponent(r.id)}" data-q="\${esc(hay)}"><td class="w-st">\${st(r.status)}</td>
      <td><a class="rl title" href="#/run/\${encodeURIComponent(r.id)}">PR \${esc(r.pr)}</a><small>\${r.author ? \`by \${esc(r.author)} · \` : ''}<span class="mono" title="\${esc(r.branch)}">\${esc(r.branch)}</span></small>\${runLocation(r)}</td>`);
// O4 pull requests become an open section with search; feed line moves to Releases
sub('app.js',"${verdict.detail ? `<p>${verdict.detail}</p>` : ''}${feedLine ? `<p class=\"muted\" title=\"Verified means the release's own smoke test passed. It says nothing about code checks on that commit.${stable?.status === 'ok' ? '' : ' The stable feed could not be reached from this PC, so its version is not known here.'}\">${esc(feedLine)}</p>` : ''}",
 "${verdict.detail ? `<p>${verdict.detail}</p>` : ''}");
const t=fs.readFileSync('app.js','utf8');
const s1=t.indexOf("      ${fold('overview-pulls'");const s2=t.indexOf("      ${fold('overview-releases'");
if(s1<0||s2<0){console.error('MISS pulls fold');process.exit(1)}
fs.writeFileSync('app.js',t.slice(0,s1)+t.slice(s2));
sub('app.js',"    <div class=\"overview-folds\">",`    <section class="sec overview-branches overview-prs"><div class="sh"><h2>Pull requests</h2><span class="muted">\${esc(pullCounts || 'No runs yet')}</span><a href="#/runs?ev=pr">All pull request runs</a></div>
      \${pulls.length ? \`<div class="cq-bar"><label class="field">\${ico('search')}<input id="cq" type="search" placeholder="Search PR, author, branch or commit" value="\${esc(S.cq)}" aria-label="Search these pull requests" title="Searches only the latest run of each pull request shown here. Older runs are under All pull request runs."></label><span class="muted" id="cq-note" role="status"></span></div>
      <table class="tbl qt" id="overview-pr-table"><thead><tr><th>Result</th><th>Pull request</th><th>Where it failed</th><th class="hide-s">GitHub agrees?</th><th class="num">Started</th></tr></thead><tbody>\${pulls.map(pullRow).join('')}<tr class="cq-none" hidden><td colspan="5" class="muted">No pull request here matches.</td></tr></tbody></table>\` : ''}
      <p class="muted">Merge state and release membership are not recorded here yet.</p></section>
    <div class="overview-folds">`);
sub('app.js',"${fold('overview-releases', 'Releases', '',\n        `<p><a href=\"#/releases\">All releases</a></p>","${fold('overview-releases', 'Releases', feedLine,\n        `<p><a href=\"#/releases\">All releases</a></p><p class=\"muted\">Verified means the release's own smoke test passed. It says nothing about code checks on that commit.${stable?.status === 'ok' ? '' : ' The stable feed could not be reached from this PC, so its version is not known here.'}</p>");
// O5 search binding that survives refresh
sub('app.js',"function viewOverview() {",`function applyCq() {
  const input = $('#cq'); if (!input) return;
  const terms = input.value.toLowerCase().split(/\\s+/).filter(Boolean);
  const rows = $$('#overview-pr-table tr.row[data-q]');
  let shown = 0;
  rows.forEach((tr) => { const ok = terms.every((x) => tr.dataset.q.includes(x)); tr.hidden = !ok; if (ok) shown++; });
  const none = $('#overview-pr-table .cq-none'); if (none) none.hidden = !(terms.length && !shown);
  const note = $('#cq-note');
  if (note) note.innerHTML = terms.length ? \`\${shown} of \${rows.length} shown. Older runs: <a href="#/runs?ev=pr&q=\${encodeURIComponent(input.value.trim())}">search all pull request runs</a>\` : '';
}
const bindCq = () => { const input = $('#cq'); if (input) input.oninput = () => { S.cq = input.value; applyCq(); }; applyCq(); };

function viewOverview() {`);
sub('app.js',"if (R.name === 'overview') bindRows();","if (R.name === 'overview') { bindRows(); bindCq(); }");
sub('app.js',"focused === 'lq' ?","['lq', 'cq'].includes(focused) ?",true);
fs.appendFileSync('components.css',`
/* v8: change search and open pull request section */
tr[hidden]{display:none}
.cq-bar{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin:10px 0 4px}
.cq-bar .field{min-width:min(100%,340px)}
.overview-prs .tbl small a{display:inline}
`);
console.log('patched');
