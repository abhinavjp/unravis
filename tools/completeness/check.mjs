import { pathToFileURL } from 'node:url';

export { analyze } from './lib/analyze.mjs';

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const { runCli } = await import('./lib/cli.mjs');
    process.exitCode = await runCli(process.argv.slice(2));
  } catch (error) {
    console.error('completeness: ' + error.message);
    process.exitCode = 2;
  }
}
