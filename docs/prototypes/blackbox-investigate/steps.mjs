const go = (screen, state, layout = 'A', then) => async (page) => {
  await page.selectOption('#p-screen', screen);
  if (screen === 'charts') await page.selectOption('#p-layout', layout);
  await page.selectOption('#p-sit', state);
  if (then) await then(page);
};
export const states = {
  'First time': go('charts', 'first'),
  'Things stand out': go('charts', 'found'),
  'Marks on the chart': go('charts', 'found', 'A', (p) => p.click('[data-act="show:hostDisk"]')),
  'Answer cleared by a new range': go('charts', 'found', 'A', (p) => p.click('[data-act="preset:15m"]')),
  'Nothing stands out': go('charts', 'quiet'),
  'SQL checks are off': go('charts', 'sqloff'),
  'No permission for SQL': go('charts', 'locked'),
  'Part could not be read': go('charts', 'partial'),
  'Recorder was stopped': go('charts', 'stale'),
  'Time too long': go('charts', 'toolong'),
  'From after To': go('charts', 'order'),
  'Reading': go('charts', 'loading'),
  'Read failed': go('charts', 'failed'),
  'Layout B card on top': go('charts', 'found', 'B'),
  'Layout C own view': go('charts', 'found', 'C'),
  'Events with sources': go('happened', 'events'),
  'Events from an older recording': go('happened', 'old'),
  'No events': go('happened', 'none'),
  'Files and folders folded': go('details', 'paths'),
  'Files and folders open': go('details', 'paths', 'A', (p) => p.click('details[data-fold=paths] > summary')),
  'Files and folders not recorded': go('details', 'nopaths'),
  'Logs opened from a finding': go('charts', 'found', 'A', (p) => p.click('[data-act="logs:webRequests"]')),
  'Charts closed': go('status', 'status'),
};
