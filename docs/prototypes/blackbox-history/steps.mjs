// One entry per screen state, for tools/prototypes/viewport-run.mjs.
const show = (name) => async (page) => { await page.selectOption('#proto', name); };
export const states = Object.fromEntries([
  'results', 'web server', 'sql locked', 'everything recorded', 'older than kept', 'not read yet',
  'not reachable', 'too many reads', 'bad range', 'loading', 'first visit', 'blackbox list',
].map((n) => [n, show(n)]));
