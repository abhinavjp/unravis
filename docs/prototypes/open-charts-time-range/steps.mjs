const sit = (v) => async (page) => { await page.selectOption('#sit', v); };
export const states = {
  'Last 7 days': sit('real'),
  'Custom form open': async (page) => { await page.selectOption('#sit', 'real'); await page.click('[data-preset="custom"]'); },
  'Before recording': sit('before'),
  'Older than saved': sit('older'),
  'Loading': sit('loading'),
  'Stopped early': sit('cut'),
  'What happened': async (page) => { await page.selectOption('#sit', 'real'); await page.click('[data-view="happened"]'); },
  'From after To': sit('order'),
};
