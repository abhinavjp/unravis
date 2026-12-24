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
  // Each agent on this PC writes agents/<its name>.json. Every one that could be running counts, not only the usual "local".
  let names;
  try { names = fs.readdirSync(path.join(store, 'agents')).filter((n) => /\.json$/iu.test(n)); } catch { names = []; }
  const beats = names.map((name) => ({ name, beat: readJson(path.join(store, 'agents', name)) }));
  const unreadable = beats.find(({ beat }) => !beat || typeof beat !== 'object');
  if (unreadable) return `the CI agent heartbeat ${unreadable.name} cannot be read, so nothing shows that it refuses factory branches`;
  const running = beats.filter(({ beat }) => Number.isSafeInteger(beat.pid) && beat.pid > 0 && isAlive(beat.pid));
  if (!running.length) return 'no CI agent with a heartbeat is running on this PC, so nothing shows that it refuses factory branches';
  // A program that is still there but stopped writing can pick up work again, so an old heartbeat is a problem and not "gone".
  const old = running.find(({ beat }) => !fresh(beat.lastSeen, now, HEARTBEAT_MAX_AGE_MS));
  if (old) return `the CI agent heartbeat ${old.name} is old, so nothing shows that it refuses factory branches`;
  const willing = running.find(({ beat }) => beat.refusesFactoryBranches !== true);
  if (willing) return `a CI agent running on this PC (${willing.name}) does not refuse factory branches (it is older than that rule)`;
  const fleet = readJson(path.join(store, 'fleet', 'agents.json'));
  if (!Array.isArray(fleet?.agents) || !fresh(fleet.updated, now, HEARTBEAT_MAX_AGE_MS)) return 'the list of CI agents on other PCs is missing or old';
  const here = new Set(running.map(({ beat }) => beat.fleetId).filter(Boolean));
  const other = fleet.agents.find((a) => !here.has(a?.id) && !(Date.parse(a?.lastHeard ?? '') < now - FLEET_MEMORY_MS));
  if (other || other === null) return `another PC runs a CI agent (${other?.id ?? 'no name'}), and nothing shows that it refuses factory branches`;
  return null;
}
