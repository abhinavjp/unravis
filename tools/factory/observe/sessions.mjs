import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { observed, unknown } from './lib.mjs';

export function readSessions({ stateDir = path.join(process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory'), staleAfterMs = 30 * 60 * 1000, now = Date.now } = {}) {
  function read(name, valid) {
    const file = path.join(stateDir, name);
    try {
      if (!fs.existsSync(file)) return unknown(`${name} missing`);
      const value = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (!valid(value)) return unknown(`${name} invalid`);
      const timestamp = Object.hasOwn(value, 'generatedAt')
        ? (typeof value.generatedAt === 'string' ? Date.parse(value.generatedAt) : NaN)
        : fs.statSync(file).mtimeMs;
      if (!Number.isFinite(timestamp)) return unknown(`${name} timestamp unknown`);
      const ageMs = Math.max(0, Math.round(now() - timestamp));
      if (!Number.isFinite(ageMs)) return unknown(`${name} timestamp unknown`);
      if (ageMs > staleAfterMs) return { ...unknown(`${name} stale`), stale: true, ageMs };
      return { ...observed(value, file), stale: false, ageMs };
    } catch {
      return unknown(`${name} unreadable`);
    }
  }
  return {
    episodes: read('watchdog.json', (value) => value?.schema === 1 && value.subjects && typeof value.subjects === 'object' && !Array.isArray(value.subjects) && Array.isArray(value.history) && Object.values(value.subjects).every((entry) => {
      if (!entry || typeof entry !== 'object' || Array.isArray(entry) || typeof entry.class !== 'string') return false;
      if ('id' in entry && typeof entry.id !== 'string') return false;
      return ['firstSeen', 'lastSeen', 'nextAttemptAt', 'nextEscalationAt', 'lastAttemptAt', 'lastEscalatedAt', 'consecutive', 'attempts', 'escalations', 'unknownRuns'].every((key) =>
        !(key in entry) || (['lastAttemptAt', 'lastEscalatedAt'].includes(key) && entry[key] === null) || (typeof entry[key] === 'number' && Number.isFinite(entry[key])));
    })),
    escalation: read('escalation.json', (value) => value?.schema === 1 && Array.isArray(value.open) && Array.isArray(value.unknown)),
  };
}
