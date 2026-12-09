#!/usr/bin/env node
// Builds GRAPH.md from graph-edges.json. Plain node, no dependencies.
//   node docs/research/rc-agent-grooming/build-graph.mjs
// Exit code 0 = graph is sound and GRAPH.md was written. Exit code 1 = a problem (message on stderr).
//
// Edge modes (field "mode", default "start"):
//   start  "to" cannot START before "from" is merged. Counts for rounds.
//   merge  "to" may start, but cannot MERGE before "from" (owner decision, fidelity waiver). Not counted for rounds.
//   step   "to" needs "from" at one step inside the packet (typed message). Not counted for rounds.
//   soft   partial need (one step of "to" needs "from"). Not counted for rounds; listed in GRAPH.md.
// Rounds: a packet's round = the latest "available round" of its start-edge predecessors.
//   A packet is available one round after it starts (round + 1). A gate node (owner, approval) takes no time:
//   it is available when its own predecessors are, or at 0 when it has none.

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const IN = process.argv[2] ? path.resolve(process.argv[2]) : path.join(HERE, 'graph-edges.json'); // optional: another edge file (for tests)
const OUT = path.join(HERE, 'GRAPH.md');
const EXPECTED_PACKETS = 141;
const APPROVAL = 'BL-1011 prototype approval';
// later = deferred last (owner, 8 Dec 2026: no central Unravis for now). held = superseded, kept for reference, not built.
const RELEASES = new Set(['rc.84', 'rc.85', 'later', 'held', 'gate']);
const RISKS = new Set(['low', 'medium', 'high']);
const KINDS = new Set(['build', 'prototype', 'review', 'live-proof', 'docs', 'measure', 'gate']);
const MODES = new Set(['start', 'merge', 'step', 'soft']);

const problems = [];
const fail = (msg) => { problems.push(msg); };
const die = () => {
  console.error('build-graph: FAILED\n  - ' + problems.join('\n  - '));
  process.exit(1);
};

// ---------- load and validate shape
let data;
try { data = JSON.parse(fs.readFileSync(IN, 'utf8')); }
catch (err) { console.error(`build-graph: cannot read ${IN}: ${err.message}`); process.exit(1); }

const nodes = data.nodes || [];
const edges = data.edges || [];
const notes = data.notes || [];
const lanes = data.lanes || {};
const byId = new Map();
for (const n of nodes) {
  if (!n.id || typeof n.id !== 'string') { fail(`a node has no id: ${JSON.stringify(n)}`); continue; }
  if (byId.has(n.id)) { fail(`duplicate node id: ${n.id}`); continue; }
  if (!RELEASES.has(n.release)) fail(`node "${n.id}": release must be rc.84, rc.85, later, held or gate (got ${n.release})`);
  if (!RISKS.has(n.risk)) fail(`node "${n.id}": risk must be low, medium or high (got ${n.risk})`);
  if (!KINDS.has(n.kind)) fail(`node "${n.id}": kind is not one of ${[...KINDS].join('|')} (got ${n.kind})`);
  if (!n.title) fail(`node "${n.id}": no title`);
  else if (n.release !== 'gate' && n.title.trim().split(/\s+/).length > 8) fail(`node "${n.id}": title is longer than 8 words`);
  if ((n.release === 'gate') !== (n.kind === 'gate')) fail(`node "${n.id}": release gate and kind gate must go together`);
  byId.set(n.id, n);
}
const isGate = (id) => byId.get(id)?.release === 'gate';
const packets = nodes.filter((n) => n.release !== 'gate');
const gates = nodes.filter((n) => n.release === 'gate');
if (packets.length !== EXPECTED_PACKETS) fail(`expected ${EXPECTED_PACKETS} packet nodes, found ${packets.length}`);
if (!byId.has(APPROVAL)) fail(`the gate node "${APPROVAL}" is missing`);

const seenEdge = new Set();
for (const e of edges) {
  const label = `edge ${e.from} -> ${e.to}`;
  if (!byId.has(e.from)) fail(`${label}: unknown node "${e.from}"`);
  if (!byId.has(e.to)) fail(`${label}: unknown node "${e.to}"`);
  if (e.from === e.to) fail(`${label}: an edge to itself`);
  if (!e.why || !String(e.why).trim()) fail(`${label}: "why" is empty`);
  e.mode = e.mode || 'start';
  if (!MODES.has(e.mode)) fail(`${label}: mode must be start|merge|step|soft (got ${e.mode})`);
  const key = `${e.from}\u0000${e.to}`;
  if (seenEdge.has(key)) fail(`${label}: listed twice`);
  seenEdge.add(key);
  if (byId.has(e.to) && isGate(e.to) && !isGate(e.from) && e.to !== APPROVAL && e.mode === 'start' && !e.to.startsWith('OWNER')) {
    fail(`${label}: a packet may only feed a gate that is an owner gate or the approval gate`);
  }
}
for (const [lane, strands] of Object.entries(lanes)) {
  for (const s of strands) for (const id of (s.ids || s)) if (!byId.has(id)) fail(`lane ${lane}: unknown node "${id}"`);
}
if (problems.length) die();

// ---------- adjacency
const out = new Map(nodes.map((n) => [n.id, []]));
const inn = new Map(nodes.map((n) => [n.id, []]));
for (const e of edges) { out.get(e.from).push(e); inn.get(e.to).push(e); }

// ---------- cycle check over every edge (soft included: a partial need must not hide a loop)
function findCycle() {
  const WHITE = 0, GREY = 1, BLACK = 2;
  const colour = new Map(nodes.map((n) => [n.id, WHITE]));
  const stack = [];
  let found = null;
  const visit = (id) => {
    colour.set(id, GREY); stack.push(id);
    for (const e of out.get(id)) {
      if (found) return;
      const c = colour.get(e.to);
      if (c === GREY) { found = [...stack.slice(stack.indexOf(e.to)), e.to]; return; }
      if (c === WHITE) visit(e.to);
    }
    stack.pop(); colour.set(id, BLACK);
  };
  for (const n of nodes) { if (found) break; if (colour.get(n.id) === WHITE) visit(n.id); }
  return found;
}
const cycle = findCycle();
if (cycle) {
  fail('CYCLE: ' + cycle.join('  ->  '));
  for (let i = 0; i < cycle.length - 1; i++) {
    const e = edges.find((x) => x.from === cycle[i] && x.to === cycle[i + 1]);
    fail(`  ${cycle[i]} -> ${cycle[i + 1]}: ${e.why} [${e.mode}]`);
  }
  die();
}

// ---------- hard check: nothing in rc.84 may wait for rc.85 work or for the prototype approval
function ancestors(id) {
  const seen = new Set(); const todo = [id];
  while (todo.length) {
    const cur = todo.pop();
    for (const e of inn.get(cur)) if (e.mode !== 'soft' && !seen.has(e.from)) { seen.add(e.from); todo.push(e.from); }
  }
  return seen;
}
for (const n of packets.filter((x) => x.release === 'rc.84')) {
  const bad = [...ancestors(n.id)].filter((a) => byId.get(a).release === 'rc.85' || a === APPROVAL);
  if (bad.length) fail(`rc.84 packet "${n.id}" waits (directly or not) for: ${bad.join(', ')}`);
}
for (const n of packets.filter((x) => x.release === 'rc.85')) {
  const bad = [...ancestors(n.id)].filter((a) => byId.get(a).release === 'later');
  if (bad.length) fail(`rc.85 packet "${n.id}" waits (directly or not) for deferred-last work: ${bad.join(', ')}`);
}
for (const n of packets.filter((x) => x.release !== 'held')) {
  const bad = [...ancestors(n.id)].filter((a) => byId.get(a).release === 'held');
  if (bad.length) fail(`packet "${n.id}" waits (directly or not) for a held (superseded) packet: ${bad.join(', ')}`);
}
for (const n of packets.filter((x) => x.release === 'held')) {
  const e = edges.filter((x) => x.from === n.id || x.to === n.id);
  if (e.length) fail(`held packet "${n.id}" must carry no edge (found ${e.length})`);
}
if (problems.length) die();

// ---------- rounds
// Topological order over all non-soft edges (soft edges are partial needs).
function topo(nodeSet, edgeFilter) {
  const indeg = new Map([...nodeSet].map((id) => [id, 0]));
  for (const id of nodeSet) for (const e of out.get(id)) if (nodeSet.has(e.to) && edgeFilter(e)) indeg.set(e.to, indeg.get(e.to) + 1);
  const q = [...nodeSet].filter((id) => indeg.get(id) === 0).sort();
  const order = [];
  while (q.length) {
    const id = q.shift(); order.push(id);
    for (const e of out.get(id)) if (nodeSet.has(e.to) && edgeFilter(e)) {
      indeg.set(e.to, indeg.get(e.to) - 1);
      if (indeg.get(e.to) === 0) q.push(e.to);
    }
  }
  return order;
}

/** Rounds for the sub-graph made of `nodeSet`. rootGates: gate ids treated as roots (their incoming edges ignored). */
function computeRounds(nodeSet, rootGates = new Set(), skip = () => false) {
  const keep = (e) => e.mode === 'start' && !rootGates.has(e.to) && !skip(e);
  const order = topo(nodeSet, keep);
  const round = new Map(); const avail = new Map(); const via = new Map();
  for (const id of order) {
    let r = 0; let best = null;
    for (const e of inn.get(id)) {
      if (!nodeSet.has(e.from) || !keep(e)) continue;
      const a = avail.get(e.from);
      if (best === null || a > r || (a === r && e.from < best.from)) { r = a; best = e; }
    }
    via.set(id, best);
    if (isGate(id)) { round.set(id, null); avail.set(id, r); }
    else { round.set(id, r); avail.set(id, r + 1); }
  }
  return { round, avail, via, order };
}

const allIds = new Set(nodes.map((n) => n.id));
const g = computeRounds(allIds);                                   // whole graph
const ids84 = new Set(nodes.filter((n) => n.release === 'rc.84' || n.release === 'gate').map((n) => n.id));
const r84 = computeRounds(ids84);
const ids85 = new Set(nodes.filter((n) => n.release === 'rc.85' || n.release === 'gate').map((n) => n.id));
const r85 = computeRounds(ids85, new Set([APPROVAL]));            // rc.84 assumed merged, approval given = root
const idsL = new Set(nodes.filter((n) => n.release === 'later' || n.release === 'gate').map((n) => n.id));
const rL = computeRounds(idsL, new Set([APPROVAL]));              // rc.84 and rc.85 assumed merged, approval given = root

// ---------- helpers for output
const itemOf = (id) => id.slice(0, 7);
const sid = (id) => `${id.slice(3, 7)}.${id.slice(10)}`;           // 1002.01
const ref = (id) => (isGate(id) ? id : sid(id));
const cmpId = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
const items = [...new Set(packets.map((n) => itemOf(n.id)))].sort();

function markers(id) {
  const m = new Set();
  for (const e of inn.get(id)) {
    if (!isGate(e.from) || e.mode === 'soft') continue;
    if (e.from === APPROVAL) m.add('A');
    else if (e.mode === 'merge') m.add('M');
    else if (e.mode === 'step') m.add('T');
    else m.add('O');
  }
  return [...m].sort().map((x) => `[${x}]`).join('');
}
const cell = (n) => `${n.id} ${n.title} (${n.risk}) ${markers(n.id)}`.trim();
const mdEsc = (s) => String(s).replace(/\|/g, '\\|');

function roundTable(sub, release) {
  const rows = new Map();
  for (const n of packets.filter((x) => x.release === release)) {
    const r = sub.round.get(n.id);
    if (!rows.has(r)) rows.set(r, []);
    rows.get(r).push(n);
  }
  const lines = ['| Round | How many | Packets that can run in parallel in this round (item P-nn, title, risk, gates) |', '|---|---|---|'];
  let total = 0;
  for (const r of [...rows.keys()].sort((a, b) => a - b)) {
    const list = rows.get(r).sort((a, b) => cmpId(a.id, b.id));
    total += list.length;
    lines.push(`| ${r} | ${list.length} | ${list.map((n) => mdEsc(cell({ ...n, id: n.id }))).join('<br>')} |`);
  }
  lines.push(`| total | ${total} | ${rows.size} rounds |`);
  return { text: lines.join('\n'), rounds: rows.size, total };
}

function longestPath(sub, release, skip = () => false) {
  const set = new Set(packets.filter((n) => n.release === release).map((n) => n.id));
  const memo = new Map();
  const best = (id) => {
    if (memo.has(id)) return memo.get(id);
    let top = { len: 1, prev: null, edge: null };
    for (const e of inn.get(id)) {
      if (e.mode !== 'start' || skip(e)) continue;
      // walk through gates (zero length) to the packets behind them
      const stack = [[e.from, e]];
      while (stack.length) {
        const [f, viaEdge] = stack.pop();
        if (isGate(f)) { for (const e2 of inn.get(f)) if (e2.mode === 'start' && !skip(e2)) stack.push([e2.from, viaEdge]); continue; }
        if (!set.has(f)) continue;
        const b = best(f);
        if (b.len + 1 > top.len || (b.len + 1 === top.len && top.prev !== null && cmpId(f, top.prev) < 0)) top = { len: b.len + 1, prev: f, edge: viaEdge };
      }
    }
    memo.set(id, top); return top;
  };
  let end = null;
  for (const id of [...set].sort()) { const b = best(id); if (!end || b.len > best(end).len) end = id; }
  const chain = [];
  for (let cur = end; cur; cur = memo.get(cur).prev) chain.unshift({ id: cur, edge: memo.get(cur).edge });
  return chain;
}
const cp84 = longestPath(r84, 'rc.84');
const cp85 = longestPath(r85, 'rc.85');
const cpL = longestPath(rL, 'later');
const isAssumed = (e) => !!e.assumption;
const assumedEdges = edges.filter(isAssumed);
const r85b = computeRounds(ids85, new Set([APPROVAL]), isAssumed);
const alt85 = { rounds: new Set(packets.filter((n) => n.release === 'rc.85').map((n) => r85b.round.get(n.id))).size, cp: longestPath(r85b, 'rc.85', isAssumed) };

// ---------- lane picture
function lanePicture() {
  const names = { S: 'S  series route', D: 'D  doors (MCP, CLI, Code mode, Salt)', C: 'C  coverage', K: 'K  clicap matrix and parity', U: 'U  web screens (rc.85, after approval)' };
  const out2 = [];
  const mark = (id) => `${sid(id)}${byId.get(id).release === 'rc.85' ? '*' : byId.get(id).release === 'later' ? '~' : ''}`;
  for (const lane of ['S', 'D', 'C', 'K', 'U']) {
    const strands = lanes[lane]; if (!strands) continue;
    out2.push(`Lane ${names[lane]}`);
    strands.forEach((s, i) => {
      const label = s.label ? `${s.label}: ` : (strands.length > 1 ? `strand ${i + 1}: ` : '');
      const ids = (s.ids || s).map(mark);
      let line = '  ' + label; const pad = ' '.repeat(line.length + 2);
      ids.forEach((x, k) => {
        const piece = `[${x}]` + (k < ids.length - 1 ? '--' : '');
        if (line.length + piece.length > 96) { out2.push(line); line = pad; }
        line += piece;
      });
      out2.push(line);
    });
    out2.push('');
  }
  return out2.join('\n');
}

// ---------- check that every lane step is really ordered in the graph
const reach = (from, to) => {
  const seen = new Set([from]); const todo = [from];
  while (todo.length) {
    const cur = todo.pop(); if (cur === to) return true;
    for (const e of out.get(cur)) if (e.mode !== 'soft' && !seen.has(e.to)) { seen.add(e.to); todo.push(e.to); }
  }
  return false;
};
for (const [lane, strands] of Object.entries(lanes)) {
  for (const s of strands) {
    const ids = s.ids || s;
    for (let i = 0; i + 1 < ids.length; i++) if (!reach(ids[i], ids[i + 1])) fail(`lane ${lane}: "${ids[i]}" is not ordered before "${ids[i + 1]}" by any path`);
  }
}
if (problems.length) die();

// ---------- tables: totals
const count = (pred) => packets.filter(pred).length;
const totals = ['| Item | rc.84 | rc.85 | deferred last | held | Total | low | medium | high |', '|---|---|---|---|---|---|---|---|---|'];
for (const it of items) {
  const p = packets.filter((n) => itemOf(n.id) === it);
  totals.push(`| ${it} | ${p.filter((n) => n.release === 'rc.84').length} | ${p.filter((n) => n.release === 'rc.85').length} | ${p.filter((n) => n.release === 'later').length} | ${p.filter((n) => n.release === 'held').length} | ${p.length} | ${p.filter((n) => n.risk === 'low').length} | ${p.filter((n) => n.risk === 'medium').length} | ${p.filter((n) => n.risk === 'high').length} |`);
}
totals.push(`| **All packets** | ${count((n) => n.release === 'rc.84')} | ${count((n) => n.release === 'rc.85')} | ${count((n) => n.release === 'later')} | ${count((n) => n.release === 'held')} | ${packets.length} | ${count((n) => n.risk === 'low')} | ${count((n) => n.risk === 'medium')} | ${count((n) => n.risk === 'high')} |`);
const perRelease = ['| Release | Packets | Notes |', '|---|---|---|',
  `| rc.84 | ${count((n) => n.release === 'rc.84')} | backend, doors, recorder, docs and the six prototypes for the BL-1011 round |`,
  `| rc.85 | ${count((n) => n.release === 'rc.85')} | screens, lanes, BL-1006 (bulk add and its source manager) and BL-1007 (the B switch) builds, BL-1010 P-06 (audit actor helper), live proofs of rc.85 items |`,
  `| deferred last (later) | ${count((n) => n.release === 'later')} | the central pull of BL-1010 (a PC Unravis copying Blackbox files from many servers); not scheduled, the owner re-opens it |`,
  `| held | ${count((n) => n.release === 'held')} | BL-1007 packets written for decision D-1 A (superseded by the B plan) and BL-1006 P-01, P-03, P-04, P-05 (the Bulk add screen, dropped by the owner 2026-12-08); kept for reference, never built |`,
  `| gates | ${gates.length} | not packets: owner decisions, prototype approval, fidelity waiver, typed remote messages, Salt permission |`];
const kinds = ['| Kind | Packets |', '|---|---|'];
for (const k of ['build', 'prototype', 'review', 'live-proof', 'docs', 'measure']) kinds.push(`| ${k} | ${count((n) => n.kind === k)} |`);
const perRisk = ['| Risk | rc.84 | rc.85 | deferred last | held | Total |', '|---|---|---|---|---|---|'];
for (const r of ['low', 'medium', 'high']) perRisk.push(`| ${r} | ${count((n) => n.risk === r && n.release === 'rc.84')} | ${count((n) => n.risk === r && n.release === 'rc.85')} | ${count((n) => n.risk === r && n.release === 'later')} | ${count((n) => n.risk === r && n.release === 'held')} | ${count((n) => n.risk === r)} |`);

// ---------- gates table
const gateRows = ['| Gate | Who decides | What it holds | Blocks |', '|---|---|---|---|'];
const who = (n) => (n.id === APPROVAL ? 'nachi, in the BL-1011 round' : n.id.includes('B prototype') ? 'nachi, looking at the rebuilt BL-1007 prototype' : n.id.includes('typed remote message') ? 'nachi types it himself in chat' : n.id.includes('Salt') ? 'nachi or the Salt master owner' : n.id.includes('Fidelity') ? 'nachi (or a 50-minute re-attest instead)' : 'nachi');
const holdText = (e) => ({ start: 'cannot start', merge: 'cannot merge', step: 'needed at one step', soft: 'partial' }[e.mode]);
for (const n of gates.sort((a, b) => cmpId(a.id, b.id))) {
  const outs = out.get(n.id).filter((e) => !isGate(e.to));
  const grouped = new Map();
  for (const e of outs) { const k = holdText(e); if (!grouped.has(k)) grouped.set(k, []); grouped.get(k).push(sid(e.to)); }
  const blocks = [...grouped.entries()].map(([k, v]) => `${k}: ${v.join(', ')}`).join('; ');
  gateRows.push(`| ${mdEsc(n.id)} | ${who(n)} | ${mdEsc(n.note || '')} | ${blocks} |`);
}
const reviewRows = ['| Packet | Model | Release | Holds | Waits for |', '|---|---|---|---|---|'];
for (const n of packets.filter((x) => x.kind === 'review' && x.release !== 'held').sort((a, b) => cmpId(a.id, b.id))) {
  const waits = inn.get(n.id).filter((e) => e.mode === 'start').map((e) => ref(e.from));
  const holds = out.get(n.id).map((e) => ref(e.to));
  reviewRows.push(`| ${n.id} ${n.title} | Opus, fresh reviewer | ${n.release} | ${mdEsc(n.note || '')}${holds.length ? ` Edges out: ${holds.join(', ')}.` : ''} | ${waits.join(', ') || 'nothing (starts now)'} |`);
}
const opusOther = packets.filter((x) => x.kind !== 'review' && x.release !== 'held' && /Opus/.test(x.note || '')).sort((a, b) => cmpId(a.id, b.id));
for (const n of opusOther) reviewRows.push(`| ${n.id} ${n.title} | ${/Opus only|escalate/.test(n.note) ? 'Sonnet reviewer, Opus only if escalated' : 'Opus (extra step, not a review packet)'} | ${n.release} | ${mdEsc(n.note)} | ${inn.get(n.id).filter((e) => e.mode === 'start').map((e) => ref(e.from)).join(', ')} |`);
const liveRows = ['| Packet | Release | Owner step | Waits for (packets) |', '|---|---|---|---|'];
for (const n of packets.filter((x) => (x.kind === 'live-proof' || x.kind === 'measure') && x.release !== 'held').sort((a, b) => cmpId(a.id, b.id))) {
  const g2 = inn.get(n.id).filter((e) => isGate(e.from)).map((e) => e.from);
  const waits = inn.get(n.id).filter((e) => !isGate(e.from) && e.mode === 'start').length;
  liveRows.push(`| ${n.id} ${n.title} | ${n.release} | ${mdEsc(n.note || '')}${g2.length ? ` Gate: ${mdEsc(g2.join('; '))}.` : ''} | ${waits} packets |`);
}
const softRows = edges.filter((e) => e.mode === 'soft').map((e) => `- ${e.from} -> ${e.to}: ${e.why}.`);

// ---------- appendix
const appendix = ['| Packet | Title | Release | Risk | Kind | Round (whole graph) | Round (own release) | Starts after (direct) |', '|---|---|---|---|---|---|---|---|'];
for (const n of packets.sort((a, b) => cmpId(a.id, b.id))) {
  const own = n.release === 'rc.84' ? r84.round.get(n.id) : n.release === 'rc.85' ? r85.round.get(n.id) : n.release === 'later' ? rL.round.get(n.id) : '-';
  const preds = inn.get(n.id).filter((e) => e.mode === 'start').map((e) => (isGate(e.from) ? e.from.replace(/^OWNER /, 'owner ') : sid(e.from)));
  appendix.push(`| ${n.id} | ${mdEsc(n.title)} | ${n.release} | ${n.risk} | ${n.kind} | ${g.round.get(n.id)} | ${own} | ${preds.join(', ') || '-'} |`);
}

// ---------- critical path text
const chainText = (chain) => chain.map((c, i) => `${i + 1}. ${c.id} ${byId.get(c.id).title} (${byId.get(c.id).risk})${i > 0 && c.edge ? ` <- ${c.edge.why}` : ''}`).join('\n');

const t84 = roundTable(r84, 'rc.84');
const t85 = roundTable(r85, 'rc.85');
const protoList = packets.filter((n) => n.kind === 'prototype' && n.release === 'rc.84').map((n) => sid(n.id)).join(', ');
const tL = roundTable(rL, 'later');
const approvalRow = `| gate | - | **${APPROVAL}** (owner). Prototypes built in rc.84: ${protoList}. Every packet marked [A] below waits for it. Packets without [A] only wait for rc.84 work. |`;
const t85text = t85.text.replace('|---|---|---|\n', `|---|---|---|\n${approvalRow}\n`);

let md = '';
md += `# RC Agent package: dependency graph (BL-1002 to BL-1010, BL-1012)\n\n`;
md += `Generated by \`node docs/research/rc-agent-grooming/build-graph.mjs\` from \`graph-edges.json\`. Do not edit by hand. Edit the JSON, run the script.\n\n`;
md += `Result of the last run: ${packets.length} packets, ${gates.length} gates, ${edges.length} edges, no cycle, no rc.84 packet waits for rc.85 work or for the prototype approval, no rc.84 or rc.85 packet waits for deferred-last work, and nothing waits for a held packet.\n\n`;
md += `## How to read this\n\n`;
md += `- A packet starts only when every packet it depends on is merged. Lane order (SHARED-RULES R1) counts as a dependency.\n`;
md += `- **Round 0** = can start now. **Round n** = starts when the packets of round n-1 (and earlier) are merged. All packets in one round can run in parallel.\n`;
md += `- Gates are not work. They take no round. Owner gates: [A] waits for the BL-1011 prototype approval; [O] waits for another owner answer or permission before it can start; [M] can start, but cannot merge before an owner answer; [T] needs the owner's own typed message at one step.\n`;
md += `- Edges marked merge, step or soft do not move a packet to a later round. They are listed in the gates table.\n`;
md += `- rc.84 rounds use rc.84 packets only. rc.85 rounds assume rc.84 is merged and the BL-1011 approval is given (the approval is the root).\n`;
md += `- **Deferred last (label later)**: owner order 8 Dec 2026, there is no central Unravis for now. These packets are not scheduled; their rounds (section c2) assume rc.84 and rc.85 are merged. **Held**: superseded packets, kept for reference, never built as written; they have no edge and no round.\n`;
md += `- The "whole graph" round in the appendix is the honest earliest round if nothing is held back by a release label.\n\n`;
md += `## (a) Totals\n\n### Packets per item, release and risk\n\n${totals.join('\n')}\n\n### Per release\n\n${perRelease.join('\n')}\n\n### Per risk\n\n${perRisk.join('\n')}\n\n### Per kind\n\n${kinds.join('\n')}\n\n`;
md += `## (b) rc.84 builder rounds\n\n${t84.text}\n\nrc.84 needs ${t84.rounds} rounds. Most rc.84 packets wait on the shared lanes S, D, C (see the picture in section f), not on owner gates.\n\n`;
md += `## (c) rc.85 builder rounds\n\n${t85text.replace(`| total | ${t85.total} | ${t85.rounds} rounds |`, `| total | ${t85.total} | ${t85.rounds} rounds (not counting the gate row) |`)}\n\n`;
md += `Packets for BL-1008 P-12 (rc.84 live proof) step 7 and the BL-1009 P-19 chart part also need rc.85 packets. See "Partial needs" below.\n\n`;
md += `## (c2) Deferred last (label later): rounds for reading only\n\n${tL.text}\n\nThese ${tL.total} packets are the central pull of BL-1010 (one PC Unravis copying Blackbox files from many servers). Their critical path is ${cpL.length} packets (starting after rc.84, rc.85 and the BL-1011 approval).\n\n`;
md += `## (d) Critical path\n\n### rc.84: ${cp84.length} packets in a row\n\n${chainText(cp84)}\n\n`;
md += `Of these, ${cp84.filter((c) => byId.get(c.id).kind === 'live-proof').length} are live proofs at the end. Plain words: ${cp84.length} merges must happen one after the other. No amount of parallel builders shortens this chain. The only way to shorten it is to cut a packet from rc.84 or to change the lane order in SHARED-RULES R1.\n\n`;
md += `### rc.85 (after rc.84 is merged and the approval is given): ${cp85.length} packets in a row\n\n${chainText(cp85)}\n\n`;
md += `The rc.85 chain uses ${assumedEdges.length} edges that no packet states. They come from reading SHARED-RULES R1 together with the review packets (assumption A1): ${assumedEdges.map((e) => sid(e.from) + ' -> ' + sid(e.to)).join(', ')}. **Without them rc.85 needs ${alt85.rounds} rounds and the critical path is ${alt85.cp.length} packets** (with them: ${t85.rounds} rounds, ${cp85.length} packets).\n\n`;
md += `## (e) Owner and nachi gates\n\n### Gates in the graph\n\n${gateRows.join('\n')}\n\n### Opus security reviews\n\n${reviewRows.join('\n')}\n\n### Live-proof and live-read packets (they need the owner or a live server)\n\n${liveRows.join('\n')}\n\n`;
md += `### Partial needs (listed, not counted as start edges)\n\n${softRows.join('\n') || '- none'}\n\n`;
md += `## (f) The lanes\n\nA lane is a list of packets that touch the same files. Each one starts after the one before it is merged. \`*\` = rc.85, \`~\` = deferred last. Lane U is one chain per file group (R1 orders by item; these are the real shared files).\n\n\`\`\`\n${lanePicture()}\`\`\`\n\n`;
md += `Cross-lane joins that matter: 1002.03, 1004.02 and 1008.13 sit in both S and D. 1009.17 (the one contract bump) is the LAST packet of lane D and waits for the fixed list of 18 fragment writers (16 required, 2 conditional), then BL-1006 P-10 and P-11 (rc.85) add their own bump after it. BL-1006 P-02 starts lane K (both rows). Append-only files (entrypoints.json additions, registry.json, parity-routes.txt, partial-groups.txt, BACKLOG.md) are not lanes and have no edges (R1b).

`;
if (notes.length) {
  md += `## Findings and assumptions\n\n`;
  for (const n of notes) md += `- **${n.type} ${n.id}: ${n.title}.** ${n.text}\n`;
  md += `\n`;
}
md += `## Appendix: every packet\n\n${appendix.join('\n')}\n`;

if (!process.argv[2]) fs.writeFileSync(OUT, md);
console.log(`build-graph: OK. ${packets.length} packets, ${gates.length} gates, ${edges.length} edges. rc.84 rounds ${t84.rounds}, rc.85 rounds ${t85.rounds}, critical path rc.84 ${cp84.length}, rc.85 ${cp85.length}. ${process.argv[2] ? 'Test input: GRAPH.md NOT written.' : 'Wrote ' + path.relative(process.cwd(), OUT)}${typeof alt85 === 'object' ? ` rc.85 without assumption edges: rounds ${alt85.rounds}, critical path ${alt85.cp.length}.` : ''}`);
