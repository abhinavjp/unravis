import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';

export const gitIdentity = {
  GIT_AUTHOR_NAME: 'Factory Test',
  GIT_AUTHOR_EMAIL: 'factory-test@example.invalid',
  GIT_COMMITTER_NAME: 'Factory Test',
  GIT_COMMITTER_EMAIL: 'factory-test@example.invalid',
};

export function installGitIdentity() {
  const previous = Object.fromEntries(Object.keys(gitIdentity).map((key) => [key, process.env[key]]));
  Object.assign(process.env, gitIdentity);
  return () => {
    for (const [key, value] of Object.entries(previous)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  };
}

export function configureGitIdentity(cwd, env = process.env) {
  for (const [key, value] of [
    ['user.name', gitIdentity.GIT_AUTHOR_NAME],
    ['user.email', gitIdentity.GIT_AUTHOR_EMAIL],
    ['commit.gpgsign', 'false'],
  ]) {
    const result = spawnSync('git', ['config', '--local', key, value], { cwd, env, encoding: 'utf8', windowsHide: true });
    assert.equal(result.status, 0, `git config ${key}: ${result.stderr || result.error}`);
  }
}
