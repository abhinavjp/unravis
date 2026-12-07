import { defineConfig } from '@playwright/test';

// Same browser settings as the screenshot harness: one Chromium, a fixed viewport,
// UTC, en-GB, no motion. One worker and no retries: a test that needs a retry to pass
// is a flaky test and has to be fixed, not hidden.
// E2E_MAX_FAILURES is a non-negative integer (nightly: 6); 0 or unset means no limit.
// A shard stopped by this limit is incomplete and always fails the nightly verdict.
const failureLimit = process.env.E2E_MAX_FAILURES;
const maxFailures = failureLimit === undefined ? 0 : Number(failureLimit);
if (failureLimit !== undefined && (!/^(0|[1-9]\d*)$/.test(failureLimit) || failureLimit.trim() !== failureLimit || !Number.isSafeInteger(maxFailures))) {
  throw new Error('E2E_MAX_FAILURES must be a non-negative safe integer');
}
export default defineConfig({
  testDir: './specs',
  testMatch: '*.spec.ts',
  workers: 1,
  fullyParallel: false,
  retries: 0,
  maxFailures,
  forbidOnly: true,
  reporter: [['list'], ['json', { outputFile: process.env.E2E_REPORT || 'report/results.json' }]],
  outputDir: './test-results',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: {
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    timezoneId: 'UTC',
    locale: 'en-GB',
    reducedMotion: 'reduce',
    colorScheme: 'dark',
    acceptDownloads: true,
    browserName: 'chromium',
    trace: 'off',
    screenshot: process.env.E2E_EVIDENCE === '1' ? 'on' : 'off'
  }
});
