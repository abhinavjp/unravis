// The body of the scheduled task Unravis-ReleaseResume (started by the watchdog when a release was cut off; see lib/release-resume.mjs).
//   node resume-release.mjs --release-repo <a folder of the repository> [--release-data <dir>]
// Looks at the release files again, refuses when nothing is interrupted or something already runs, otherwise runs Release.ps1 for the
// same rc version and waits for it. Prints one JSON line. Exit code: Release.ps1's, or 0 when there was nothing to do.
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { FactoryError } from '../lib/cli-util.mjs';
import { buildPaths } from './lib/paths.mjs';
import { runResume } from './lib/release-resume.mjs';

export async function main(args, { env = process.env, print = console.log, ...options } = {}) {
  const paths = buildPaths(args, env);
  if (!paths.releaseRepo) throw new FactoryError('Pass --release-repo <a folder of the repository>');
  const result = await runResume({
    dataDir: paths.releaseData, repoHint: paths.releaseRepo, now: paths.now(), testScript: paths.testScript, env, ...options,
  });
  print(JSON.stringify(result));
  return result;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    const result = await main(process.argv.slice(2));
    process.exitCode = result.started ? result.exitCode : 0;
  } catch (error) {
    console.error(error instanceof FactoryError ? error.message : 'Release resume could not complete');
    process.exitCode = error instanceof FactoryError ? 2 : 1;
  }
}
