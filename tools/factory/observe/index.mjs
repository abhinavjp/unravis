import { pathToFileURL } from 'node:url';
import { Budget, createRunner, guard, unknown } from './lib.mjs';
import { readGit } from './git.mjs';
import { readGithub } from './github.mjs';
import { readHubJobs } from './hub.mjs';
import { readUsage } from './usage.mjs';
import { readSessions } from './sessions.mjs';
import { loadLocalHub, loadRemoteHub } from '../sweep/hub-jobs.mjs';

export async function observe({ budgetMs = 60000, readers = {}, runner, hubs } = {}) {
  const budget = new Budget(budgetMs);
  runner ??= createRunner({ budget });
  const run = (fn, timeoutMs = 15000) => guard(fn, { budget, timeoutMs });
  const githubPromise = run(() => (readers.github ?? readGithub)({ runner, closedHorizonDays: 7 }), 30000);
  // Each hub has its own guard below (bounded by the budget): an outer guard would fire first and hide a healthy hub.
  const hubPromise = (async () => {
    let sources = hubs;
    try { sources ??= { local: loadLocalHub(), remote: loadRemoteHub().hub }; } catch { return unknown('hub config unreadable'); }
    return Object.fromEntries(await Promise.all(Object.entries(sources).map(async ([name, hub]) => [name,
      hub ? await run(() => (readers.hub ?? readHubJobs)(hub, { budget })) : unknown('hub unavailable'),
    ])));
  })();
  const usagePromise = run(() => (readers.usage ?? readUsage)({ budget }));
  const sessionsPromise = run(() => (readers.sessions ?? readSessions)());
  let github = await githubPromise;
  if (github.value?.pulls?.unknown && github.value?.advisoryWorkflows?.unknown) github = github.value.pulls;
  const pulls = github.value?.pulls;
  const heads = Array.isArray(pulls) ? pulls.filter((pr) => pr.state === 'open' && pr.head?.sha)
    .map((pr) => ({ ref: pr.head.sha, branch: pr.head.ref })) : [];
  const gitPromise = run(() => (readers.git ?? readGit)({ heads, runner }), 30000);
  const [gitRead, hub, usage, sessions] = await Promise.all([gitPromise, hubPromise, usagePromise, sessionsPromise]);
  // Without the PR list no PR head was read: say so instead of letting 'no heads' read as 'no divergence'.
  const git = Array.isArray(pulls) || !gitRead || gitRead.unknown ? gitRead : { ...gitRead, headsUnknown: unknown('github unreadable') };
  return { generatedAt: new Date().toISOString(), git, github, hub, usage, sessions };
}

async function main() {
  const args = process.argv.slice(2);
  const index = args.indexOf('--budget');
  const inline = args.find((arg) => arg.startsWith('--budget='));
  const seconds = Number(inline ? inline.slice(9) : index < 0 ? (process.env.FACTORY_OBSERVE_BUDGET ?? 60) : args[index + 1]);
  if (!Number.isFinite(seconds) || seconds <= 0) throw new Error('invalid budget');
  process.stdout.on('error', (error) => { if (error.code !== 'EPIPE') throw error; });
  process.stdout.write(`${JSON.stringify(await observe({ budgetMs: seconds * 1000 }), null, 2)}\n`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error) => { process.stderr.write(`${error.message}\n`); process.exitCode = 1; });
}
