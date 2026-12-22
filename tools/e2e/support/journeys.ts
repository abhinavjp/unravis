// Helpers for the real-build journeys (REACH-8, docs/prototypes/REAL-BUILD-JOURNEYS.md): every journey starts at the home screen and
// opens the header entries from the More menu, which is how the journeys are written ("Home > More > ...") and works at any width.
// The More menu exists below 1100 px (AppHeader.svelte), so a journey narrows the window to JOURNEY_WIDTH once it is home.
import { expect, type Page } from '@playwright/test';
import { goHome } from './ui';

/** Narrower than the 1100 px where the header folds its entries into More; wide enough for every drawer. */
export const JOURNEY_WIDTH = 1000;

/** The More button of the header. Its name grows ("More: a panel is open", "More, 2 theories in the ledger"), so it is matched by its start. */
export const moreButton = (page: Page) => page.locator('header.topbar').getByRole('button', { name: /^More(?=$|[:,])/ });

/** Opens the home screen (the case list) and narrows the window so the header shows More. */
export async function startAtHome(page: Page): Promise<void> {
  await goHome(page);
  await page.setViewportSize({ width: JOURNEY_WIDTH, height: 900 });
  await expect(moreButton(page)).toBeVisible();
  await expect(page.locator('#start-title')).toBeVisible();
}

/** Opens one entry of the More menu by its visible label, for example "Blackbox", "AI access", "Add files" or "Lock". */
export async function fromMore(page: Page, label: string): Promise<void> {
  await moreButton(page).click();
  const menu = page.getByRole('menu', { name: 'More' });
  await expect(menu).toBeVisible();
  await menu.getByRole('menuitem', { name: label, exact: true }).click();
}

/** Back to the home screen from anywhere: the page's own "All cases" button where it has one, else More > All cases. */
export async function backHome(page: Page): Promise<void> {
  const title = page.locator('#start-title');
  if (await title.isVisible()) return;
  const direct = page.getByRole('button', { name: /^All cases/ }).first();
  if (await direct.isVisible()) await direct.click();
  else await fromMore(page, 'All cases');
  await expect(title).toBeVisible();
}

/** Opens a case from the home screen by its title: the row's Open button ("Open case <title>"). */
export async function openCaseFromHome(page: Page, title: string): Promise<void> {
  await expect(page.locator('#start-title')).toBeVisible();
  await page.getByRole('button', { name: 'Open case ' + title, exact: true }).click();
  // The case page names the case in its heading.
  await expect(page.getByRole('heading', { level: 2, name: title, exact: true })).toBeVisible();
}
