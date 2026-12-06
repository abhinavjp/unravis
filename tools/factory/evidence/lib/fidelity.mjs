// Approved design fidelity: which registered screens have a committed attestation file. Reads the file only to quote what it records.
import { existsSync } from 'node:fs';
import { join } from 'node:path';
import { byText, readJson } from './util.mjs';

/** A value the attestation states about itself, quoted as written. Nothing is concluded from it. */
function recorded(json) {
  for (const key of ['status', 'result', 'verdict', 'match']) {
    if (typeof json?.[key] === 'string' || typeof json?.[key] === 'boolean') return `${key}: ${json[key]}`;
  }
  return null;
}

export function loadFidelity(root) {
  const registry = join(root, 'docs', 'prototypes', 'registry.json');
  if (!existsSync(registry)) return { registry: null, screens: [] };
  const json = readJson(registry);
  const screens = (json.screens ?? []).map((s) => {
    const file = s.attestation ? join(root, s.attestation) : null;
    const present = !!file && existsSync(file);
    return {
      slug: s.slug, prototype: s.prototype ?? null, contract: s.contract ?? null, attestationPath: s.attestation ?? null,
      attestation: present ? 'present' : 'missing', recorded: present ? recorded(readJson(file)) : null
    };
  }).sort(byText('slug'));
  return { registry: 'docs/prototypes/registry.json', screens };
}
