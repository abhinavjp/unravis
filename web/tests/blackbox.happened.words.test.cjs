// The "What happened" and "Latest compared" sentences, against the golden file the Go package internal/blackboxwords also reads,
// so the command line, the MCP tool and Code mode say what the screen says. After a wording change: UPDATE_GOLDEN=1 node --test
// tests/blackbox.happened.words.test.cjs, then run the Go tests.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const golden = path.join(__dirname, '..', '..', 'internal', 'blackboxwords', 'testdata', 'happened_golden.json');
const { readSeriesAnswer, alignedRequest } = loadTypeScript('src/lib/blackboxSeries.ts');
const { happenedText } = loadTypeScript('tests/helpers/blackboxHappenedText.ts');

test('the screen sentences match the golden file', () => {
  const file = JSON.parse(fs.readFileSync(golden, 'utf8'));
  for (const c of file.cases) {
    const got = happenedText(readSeriesAnswer(c.answer), c.firstSample, c.lastSample);
    if (process.env.UPDATE_GOLDEN) c.want = got;
    else assert.deepEqual(got, c.want, c.name);
  }
  // The request the view sends for a chart of the server's full 600 buckets.
  for (const a of file.aligned) {
    const got = alignedRequest(a.in[0], a.in[1], a.in[2], 600);
    if (process.env.UPDATE_GOLDEN) a.want = [got.startMs, got.endMs, got.points];
    else assert.deepEqual([got.startMs, got.endMs, got.points], a.want, JSON.stringify(a.in));
  }
  if (process.env.UPDATE_GOLDEN) fs.writeFileSync(golden, JSON.stringify(file) + '\n');
});

// The helper repeats these lines of the component. Change one there and this fails: change the helper and the Go package too.
const PINNED = [
  "{[facts?.firstSample && facts?.lastSample ? T.recordedSpan(shownTime(facts.firstSample, timeZone.zone), shownTime(facts.lastSample, timeZone.zone)) : '',",
  "const chips = $derived(statusChips(answer));",
  "{#each chips as c (c.id)}<li><span class=\"bbc-chip {c.id}\" title={c.hint}>{c.text}<span class=\"bbc-sr\">. {c.hint}</span></span></li>{/each}",
  "{#if evDots.more}<p class=\"bbc-note\">{T.drawnMore(evDots.more)}</p>{/if}",
  "return keys.map((k) => byKey.get(k)).filter((l): l is SeriesLine => !!l && !isIisLogLine(l)).slice(0, MAX_LINES)",
  "const MAX_LINES = 24;",
  "keys = defaultSelection(a.lines)",
  "const levelWord = (l: number) => l === 1 ? 'Critical' : l === 2 ? 'Error' : l === 3 ? 'Warning' : 'Information';",
  "const slackMs = $derived(Math.max(60_000, (answer?.bucketSeconds ?? 0) * 1000));",
  "{#if answer.samples === 0}<p class=\"bbc-note\">{T.noSamples}</p>{/if}",
  "{#if verdict.ok || verdict.problem}",
  "<p class=\"bbc-verdict\">{verdict.ok ? T.verdictOk : verdict.problem}</p>",
  "<p class=\"bbc-note\">{T.verdictScope}</p>",
  "{T.rangeBefore(clock(firstReading), timeZone.named(firstReading))}",
  "<p><strong>{T.shows}</strong> · {T.showsText}</p>",
  "{#if held.count}<p>{T.heldDefinition}</p>{/if}",
  "{T.heldCount(held.count)}",
  "{T.heldSplit(x.chip, x.count)}",
  "{T.byDesignTitle}</span><span class=\"bbc-tag\">{T.byDesignChip}</span>",
  "{T.byDesignSub}",
  "{T.byDesignIgnored(happened.byDesign.ignored)}",
  "{#if !happened.items.length}<p class=\"bbc-note\">{T.happenedEmpty}</p>",
  "{@const near = nearbyEventTimes(it, evDots.dots, slackMs)}",
  "{#if it.chip}<span class=\"bbc-tag\">{it.chip}</span>{/if}",
  "{it.detail || T.heldUnknownHelp}",
  "{:else if (it.kind === 'restart' || it.kind === 'crash') && it.end}",
  "<div class=\"bbc-sub\">{T.gapVerdict(clock(it.t), clock(it.end), lengthWords((it.end - it.t) / 1000))}{#if it.clean} {T.gapClean}{/if}</div>",
  "{T.showNear(andList(near.map(clock)))}",
  "{:else if it.detail}<div class=\"bbc-sub\">{it.detail}</div>{/if}",
  "{#if happened.more}<p class=\"bbc-note\">{T.happenedMore(happened.more)}</p>{/if}",
  "<p class=\"bbc-note\">{T.untrustedHint}</p>",
  "<td>{r.log}</td><td>{r.level}</td><td class=\"num\">{r.eventId}</td><td class=\"num\">{r.count}</td><td>{r.meaning}</td>",
  "{#if evRows.more}<p class=\"bbc-note\">{T.happenedMore(evRows.more)}</p>{/if}",
  "{whenText(e.t)} · {T.eventTimeRow(levelWord(e.level), e.count)}",
  "{#each health as h (h.label)}",
  "<p class=\"bbc-note\">{T.latestHelp} {#if zoom}{T.latestZoomed}{/if}</p>",
  "{#if !compared.length}<p class=\"bbc-note\">{T.latestEmpty}</p>",
  "aria-label={d.title + ': ' + POSITION_WORDS[c.position] + '. ' + formatValue(d.unit, c.last) + ' now. Lowest ' + formatValue(d.unit, c.min) + ', highest ' + formatValue(d.unit, c.max) + '.'}",
  "<span>{formatValue(d.unit, c.min)}</span><strong>{formatValue(d.unit, c.last)} · {POSITION_WORDS[c.position]}</strong><span>{formatValue(d.unit, c.max)}</span>",
  "{:else}<p class=\"bbc-note\">{T.notRead}</p>{/if}",
  "const clock = (ms: number) => chartTime(ms, timeZone.zone, { seconds: false, zone: false, date: false });",
  "const whenText = (ms: number | null | undefined) => ms == null ? '' : chartTime(ms, timeZone.zone, { seconds: false });",
];

test('the component still joins its sentences the way the helper does', () => {
  const v = fs.readFileSync(path.join(__dirname, '..', 'src/components/BlackboxCharts.svelte'), 'utf8').replace(/\r\n/g, '\n');
  for (const line of PINNED) assert.ok(v.includes(line), line);
});
