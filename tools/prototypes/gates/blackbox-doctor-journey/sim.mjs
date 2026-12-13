// The simulated PC of the approved prototype, for the built side of the gate.
// docs/prototypes/blackbox-doctor-journey/src/data.js is the prototype's own registry (the closed list of checks, their sentences and steps) and its
// machine states (SCEN). It is loaded as it is, so the built screen is asked the very same questions the prototype answers; nothing is retyped here.
// What a command does to the machine (execCmd in app.js) is the small part below: the eight changes the recorder can make after consent.
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const data = readFileSync(new URL('../../../../docs/prototypes/blackbox-doctor-journey/src/data.js', import.meta.url), 'utf8');
const world = vm.runInNewContext(data + '\n({ evalChecks, SCEN, BASE, CMD, PORT_FOUND, ORDER })', { Date });
export const { evalChecks, SCEN, BASE, PORT_FOUND, ORDER } = world;

/** The prototype's "the check behaves like" choices, as the recorder's route would answer them (reasons are the ones failKind reads). */
export const SPEED_ANSWERS = {
  rate: { status: 429, body: { reason: 'rate', error: 'Too many tries in a minute.' } },
  blocked: { status: 503, body: { reason: 'doctor-blocked', error: 'blocked' } },
  timeout: { status: 504, body: { reason: 'doctor-timeout', error: 'timeout' } },
  unreadable: { status: 200, body: { nothing: 'a report' } },
  old: { status: 200, body: { supported: false, say: 'The Blackbox on this PC is too old to run the check.' } },
  unavailable: { status: 503, body: { reason: 'unavailable', error: 'unavailable' } }
};

/** One machine per page: the prototype's scenario, then what the recorder is asked to change. */
export function createMachine(fixture) {
  const pc = { ...BASE, ...SCEN[fixture.scen].pc, elevatedApp: fixture.admin === 'yes' };
  const machine = { pc, adminKeep: null, calls: [] };
  machine.report = (elevated = false) => {
    let checks = evalChecks(pc, elevated);
    if (elevated) {
      machine.adminKeep = {};
      for (const check of checks) if (['sql-install-record', 'program-folder-rights', 'elevation'].includes(check.id)) machine.adminKeep[check.id] = check;
    } else if (machine.adminKeep) {
      checks = checks.map((check) => check.state === 'skipped' && check.reason === 'needs-admin' && machine.adminKeep[check.id] ? machine.adminKeep[check.id] : check);
    }
    return { supported: true, version: '0.9.1', at: '2026-12-11T14:32:00.000Z', verdict: 'ok', checks };
  };
  /** Runs what the person approved. Returns { outcome, say } like the recorder, after the run mode of the fixture. */
  machine.fix = (action, port) => {
    if (fixture.win === 'no') return { outcome: 'cancelled', reason: 'declined', say: 'The Windows approval box was closed, so nothing was changed. Press the button again and choose Yes.', next: 'Press the button again and choose Yes when Windows asks.' };
    if (fixture.mode === 'noadmin') return { outcome: 'not-permitted', reason: 'no-admin', say: 'This account cannot approve administrator changes.', next: 'Sign in as an administrator, or use the pack and set the Blackbox up on the server by hand.' };
    if (fixture.mode === 'refused') return { outcome: 'refused', reason: 'refused', say: '', next: '' };
    if (fixture.mode === 'timeout') return { outcome: 'timed-out', reason: 'timed-out', say: 'The change did not finish in time. The change may or may not have happened; the check below shows which.', next: 'Wait a moment and check the status below before trying again.' };
    if (action === 'start-recorder') {
      pc.stuck = false;
      if (pc.host === 'running' || pc.host === 'stopped') pc.host = 'running';
      if (pc.host === 'none' || pc.host === 'disabled') return { outcome: 'failed', reason: 'failed', say: 'The change did not finish.', next: 'Check the Blackbox status to see what state it is in, then try again.' };
      if (pc.folder === 'missing') pc.folder = 'ok';
    } else if (action === 'install-sql') {
      if (pc.sqlSvc === 'none') pc.sqlSvc = 'stopped';
    } else if (action === 'set-sql-port') {
      if (!Number.isInteger(port) || port < 1 || port > 65535) return { outcome: 'failed', reason: 'bad-port', say: 'The port must be a number from 1 to 65535.' };
      pc.port = 'ok';
    } else if (action === 'update-recorder') {
      // The prototype's execCmd has no version field or update branch; only refuse when not installed.
      if (pc.host === 'none') return { outcome: 'refused', reason: 'not-installed', say: 'The Blackbox recorder is not installed on this PC, so there is nothing to update.', next: 'Install the Blackbox recorder first, then try again.' };
    } else if (action === 'apply-settings') {
      if (pc.host === 'none') return { outcome: 'refused', reason: 'not-installed', say: 'The Blackbox recorder is not installed on this PC, so there is nothing to save settings for.', next: 'Install the Blackbox recorder first, then try again.' };
      pc.stuck = false;
      pc.settings = 'ok';
    } else if (action === 'enable-sql') {
      if (pc.sqlSvc === 'none') return { outcome: 'refused', reason: 'sql-not-installed', say: 'The SQL reader service is not installed on this PC, so there is nothing to turn on.', next: 'Add the SQL reader service first.' };
      pc.sqlSvc = 'running';
    } else if (action === 'repair-service') {
      // The prototype's sc.exe config moves a disabled service to stopped; sc.exe failure and failureflag have no pc field in data.js.
      if (pc.host === 'none') return { outcome: 'refused', reason: 'not-installed', say: 'The Blackbox recorder service is not installed on this PC, so there is nothing to repair.', next: 'Install the Blackbox recorder first, then try again.' };
      if (pc.host === 'disabled') pc.host = 'stopped';
    } else if (action === 'repair-sql-service') {
      // SQL equivalent of repair-service; data.js has no disabled or restart-on-failure field for sqlSvc.
      if (pc.sqlSvc === 'none') return { outcome: 'refused', reason: 'not-installed', say: 'The SQL reader service is not installed on this PC, so there is nothing to repair.', next: 'Install the SQL reader service first, then try again.' };
      if (pc.sqlSvc === 'disabled') pc.sqlSvc = 'stopped';
    }
    if (fixture.mode === 'partial' && action !== 'full-check') { pc.stuck = true; return { outcome: 'partial', reason: 'partial', say: '', next: '' }; }
    return { outcome: 'done', reason: '', say: '' };
  };
  return machine;
}
