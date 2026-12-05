import type { RedisConnectionInput } from './types';
import { parseAddress } from './wizardSources';

/**
 * What the case step "add Redis" saves to the Redis list when the person also typed a user name, a password or a name (BBST-8).
 * Nothing typed means nothing is saved: the address alone is only added to the case. A password typed here is kept sealed on this
 * computer and is passed to exactly one call; it is never shown again.
 */
export function redisSaveInput(address: string, user: string, password: string, name: string): RedisConnectionInput | null {
  if (user.trim() === '' && password === '' && name.trim() === '') return null;
  const parsed = parseAddress(address, 6379);
  if (!parsed.ok) return null;
  return { label: name.trim() || parsed.host, host: parsed.host, port: parsed.port, username: user.trim(), password, rememberPassword: password !== '' };
}
