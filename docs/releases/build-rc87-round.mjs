// Builds the decision round for the rc.87 plan from rc87-decisions.json. Run from the repository root after build-rc87-plan.mjs.
import fs from 'node:fs';
const q = JSON.parse(fs.readFileSync('docs/releases/rc87-decisions.json', 'utf8'));
const opts = {
  D1: [['off', 'Off for everyone', 'A switch on "What to record", with its measured cost beside it', 'OFF', true], ['live', 'On for Live hosts only', 'On where you marked a host Live', 'LIVE-ONLY'], ['on', 'On everywhere', 'Every recorder records every process', 'ON']],
  D2: [['early', 'Cut once the Must set and counters are merged', 'The chart set follows in rc.88', 'EARLY', true], ['late', 'Wait for the chart set', 'Cut later with the chart screens and their full gates', 'LATE']],
  D3: [['cond', 'Driver only if a MongoDB 3.4 check passes', 'Else take the Go point release alone', 'CONDITIONAL', true], ['go', 'Go point release only', 'Leave the Mongo driver as it is', 'GO-ONLY'], ['defer', 'Defer BL-460', 'The supply-chain scan stays non-blocking', 'DEFER']],
  D4: [['out', 'Yes, out of rc.87', 'Plan it as its own release train', 'OUT', true], ['few', 'Pick a few items', 'Signing, CSP and the refuse-administrator gate for rc.87', 'PICK-FEW']],
  D5: [['r88', 'rc.88', 'Backend and prototype together', 'RC88', true], ['r87', 'rc.87 backend only', 'The screen follows later', 'RC87-BACKEND']]
};
const ids = { D1: 'RC87-RECORD-ALL', D2: 'RC87-CUT-TIME', D3: 'RC87-MONGO-DRIVER', D4: 'RC87-DESKTOP-OUT', D5: 'RC87-SERVICE-RECORDER' };
const strip = (s) => s.replace(/^[A-C]\.\s*/, '').replace(/\s*\(recommended\)\.?$/, '');
const round = {
  storageKey: 'rc87-plan-r1', title: 'rc.87 plan: 5 decisions', subtitle: 'Only you can decide these. The plan itself is in the explorer page.',
  build: 'rc.87 plan round 1, 2026-12-09', purposeLine: 'Settle five things that change what goes into the next release candidate.', minutes: 5,
  steps: ['Read each question and the recommended answer.', 'Pick an option, or write your own, or say not sure.', 'Review and save.'],
  glossary: [['rc', 'A release candidate build, the step before a real release.'], ['Live host', 'A server you marked as the one you investigate for real.'], ['Builder-hour', 'One hour of one builder agent; three work at a time.']],
  coverLine: 'Covers ' + Object.values(ids).join(', '), blockHeader: 'RC.87 PLAN DECISIONS', footerLine: 'End of rc.87 plan decisions.', idOrder: Object.values(ids),
  rounds: [{ id: 'R1', title: 'Round 1 of 1: rc.87', intro: 'Five questions, each with a recommended answer.', questionIds: q.map((x) => x[0].toLowerCase()) }],
  questions: q.map((x) => ({
    id: x[0].toLowerCase(), kind: 'single', ids: [ids[x[0]]], title: x[1], why: x[4], recommendation: strip(x[2]) + '. ' + x[4],
    choices: opts[x[0]].map(([id, label, means, out, rec]) => ({ id, label, means, out, ...(rec ? { recommended: true } : {}) }))
  }))
};
fs.writeFileSync('docs/releases/rc87-round.json', JSON.stringify(round, null, 1));
console.log('round written', round.questions.length);
