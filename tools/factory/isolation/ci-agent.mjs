// Does the CI agent that is running on this PC refuse the worker's branches? (BL-1238, finding C1 of the review of 24 Dec 2026.)
// The agent runs as the owner and tests same-repository pull requests on this PC. A factory branch looks like the owner's own, so only the
// rule in internal/localci/factory_branch.go keeps its code out of the owner's account. That rule counts only in the program that is
// running, not in the source: the agent says so itself in its heartbeat. Silence, a stale heartbeat or an older agent is a problem.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const HEARTBEAT_MAX_AGE_MS = 5 * 60_000;
const FLEET_MEMORY_MS = 7 * 24 * 3_600_000; // another PC's agent that is off today can be back tomorrow

export const ciStoreOf = (env = process.env) => path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'ci', 'store');
const readJson = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } };
const alive = (pid) => { try { process.kill(pid, 0); return true; } catch (error) { return error.code === 'EPERM'; } };
const fresh = (at, now, maxAge) => { const t = Date.parse(at ?? ''); return Number.isFinite(t) && t <= now + 60_000 && now - t <= maxAge; };

/** Null when every agent that could pick up a pull request refuses factory branches, else why that is not known. */
export function ciAgentProblem({ store = ciStoreOf(), now = Date.now(), isAlive = alive } = {}) {
  const beat = readJson(path.join(store, 'agents', 'local.json'));
  if (!beat) return 'the CI agent on this PC has no readable heartbeat, so nothing shows that it refuses factory branches';
  if (!fresh(beat.lastSeen, now, HEARTBEAT_MAX_AGE_MS)) return 'the CI agent\'s heartbeat is old, so nothing shows that it refuses factory branches';
  if (!Number.isSafeInteger(beat.pid) || beat.pid <= 0 || !isAlive(beat.pid)) return 'the CI agent named in the heartbeat is not running';
  if (beat.refusesFactoryBranches !== true) return 'the CI agent running on this PC does not refuse factory branches (it is older than that rule)';
  const fleet = readJson(path.join(store, 'fleet', 'agents.json'));
  if (!Array.isArray(fleet?.agents) || !fresh(fleet.updated, now, HEARTBEAT_MAX_AGE_MS)) return 'the list of CI agents on other PCs is missing or old';
  const other = fleet.agents.find((a) => !beat.fleetId || a?.id !== beat.fleetId);
  if (other && !(Date.parse(other.lastHeard ?? '') < now - FLEET_MEMORY_MS)) return `another PC runs a CI agent (${other.id}), and nothing shows that it refuses factory branches`;
  return null;
}
