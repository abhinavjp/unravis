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
  ["fold('overview-queue', 'Queue', `${queueCounts(running, waiting)}${lastDone ? ` · last ${lastDone}` : ''}`, `<p><a href=\"#/queue\">Open the queue</a></p>",
   "fold('overview-queue', 'Queue', queueCounts(running, waiting), `<p><a href=\"#/queue\">Open the queue</a>${lastDone ? ` · Last job ${lastDone}.` : ''}</p>"],
  ["'stable unknown (feed unreachable)'", "'stable unknown'"],
  ["${feedLine ? `<p class=\"muted\">${esc(feedLine)}</p>` : ''}",
   "${feedLine ? `<p class=\"muted\"${stable?.status === 'ok' ? '' : ' title=\"The stable feed could not be reached from this PC, so its version is not known here.\"'}>${esc(feedLine)}</p>` : ''}"],
  ["${esc(branch)}</a>: failed ${esc(rel(finished.end || finished.start))}${again ? `, <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking</a>` : reason ? ` (${esc(reason)})` : ''}`;",
   "${esc(branch)}</a> failed ${esc(rel(finished.end || finished.start))}${again ? `, <a href=\"#/run/${encodeURIComponent(run.id)}\">re-checking</a>` : reason ? ` (${esc(reason)})` : ''}`;"],
]);
console.log('ok');
