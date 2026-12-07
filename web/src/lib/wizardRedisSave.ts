import type { RedisConnectionInput } from './types';
import { parseAddress } from './wizardSources';
import { SOURCES_TEXT, addressProblemText } from './copy/wizardSourcesCopy';

export type RedisCaseField = 'host' | 'port' | 'user' | 'password';
export type RedisCaseCheck =
  | { ok: true; input: RedisConnectionInput; address: string }
  | { ok: false; field: RedisCaseField; message: string };

/**
 * What the case card "Redis connection" saves to the Redis list. It always saves (the address is also added to the case by the caller).
 * Checks, in this order: a server name with no spaces, a port from 1 to 65535, a user name needs a password. A password typed here is kept
 * sealed on this computer and is passed to exactly one call; it is never shown again and never put into a sentence.
 */
export function redisSaveInput(host: string, port: string, user: string, password: string, name: string): RedisCaseCheck {
  const h = host.trim(), p = port.trim(), u = user.trim(), label = name.trim();
  if (h === '' || /\s/.test(h)) return { ok: false, field: 'host', message: SOURCES_TEXT.redisHostBad };
  const portNumber = /^\d{1,5}$/.test(p) ? Number(p) : 0;
  if (portNumber < 1 || portNumber > 65535) return { ok: false, field: 'port', message: SOURCES_TEXT.redisPortBad };
  if (u !== '' && password === '') return { ok: false, field: 'password', message: SOURCES_TEXT.redisNeedPassword };
  const parsed = parseAddress(h + ':' + portNumber, 6379);
  if (!parsed.ok) return { ok: false, field: 'host', message: addressProblemText(parsed.problem) };
  return {
    ok: true,
    address: parsed.host + ':' + parsed.port,
    input: { label: label || 'Redis on ' + parsed.host + ':' + parsed.port, host: parsed.host, port: parsed.port, username: u, password, rememberPassword: password !== '' }
  };
}
