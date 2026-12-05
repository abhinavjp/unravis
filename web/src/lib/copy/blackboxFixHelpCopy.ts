import type { LintEntry } from './copylint';

/** Words for the step-by-step fix help on a card that needs a permission, a login or a stopped service (BBST-7). */
export const BBF_TEXT = {
  open: 'Show me how to fix it',
  hide: 'Hide the steps',
  intro: 'Do one step at a time. The script is safe to run twice, and it never holds a password.',
  stepOf: (n: number, total: number): string => 'Step ' + n + ' of ' + total,
  copy: 'Copy the script',
  copied: 'Copied. Paste it where the step says.',
  copyFailed: 'Could not copy. Select the script text and copy it yourself.',
  scriptLabel: 'The script to run',
  next: 'Next',
  previous: 'Previous',
  check: 'I ran it, check again',
  checking: 'Checking...',
  passed: 'It works now. Recording can use it.',
  stillNot: 'Not yet. Run the script again, or read the answer above and try the next step.',
  checkFailed: 'The check could not be run. Try again in a moment.',
  steps: {
    grant: ['Open SQL Server Management Studio. Sign in as an admin.', 'Copy the script and run it there. It gives the recorder’s login the right to read.', 'Come back here and check again.'],
    stopped: ['Open PowerShell as an administrator.', 'Copy the script and run it there. It starts the recorder’s SQL service only when it is stopped.', 'Come back here and check again.'],
    redis: ['Open redis-cli as an administrator. Choose a password of your own and keep it to yourself.', 'Copy the script, replace the placeholder with that password, and run it. Never type the password into Unravis here.', 'Come back here, press Change the whole connection, type the password there, and check again.'],
    mongo: ['Open mongosh as an administrator.', 'Copy the script and run it. mongosh asks you for the new user’s password, so it is never written in the script.', 'Come back here and check again.']
  },
  // Starts the recorder's own SQL service only when it is not already running. Safe to run twice.
  stoppedScript: "# Run in PowerShell as an administrator.\n# Safe to run again: the service is started only when it is stopped.\n$svc = Get-Service -Name 'UnravisBlackboxSql' -ErrorAction SilentlyContinue\nif ($svc -and $svc.Status -ne 'Running') { Start-Service -Name 'UnravisBlackboxSql' }"
};

/** One sample of every string, for the copy lint. */
export function blackboxFixHelpCopyEntries(): LintEntry[] {
  const T = BBF_TEXT;
  const out: LintEntry[] = [];
  for (const [id, value] of Object.entries(T)) {
    if (id === 'stoppedScript' || id === 'steps') continue;
    out.push({ id: 'fixhelp.' + id, text: typeof value === 'string' ? value : T.stepOf(1, 3) });
  }
  for (const [k, list] of Object.entries(T.steps)) list.forEach((s, i) => out.push({ id: 'fixhelp.steps.' + k + '.' + i, text: s }));
  return out;
}
