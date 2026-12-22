import { defineConfig } from '@playwright/test';
import base from './playwright.config';

// The real-build journeys only (REACH-8, docs/prototypes/REAL-BUILD-JOURNEYS.md), one spec per journey in ./journeys. They are kept out of
// ./specs so the nightly suite and its skip limit stay as they are: several journeys are skipped on purpose until their screen is built.
// Everything else (workers, retries, viewport, the reporter) comes from the base config; run-e2e.ps1 -Journeys sets E2E_REPORT to
// report/journeys.json. Point it at an installed build with -Exe (it sets UNRAVIS_EXE, which support/launcher.ts starts with --demo).
export default defineConfig({ ...base, testDir: './journeys' });
