// Runtime half of the "Every button is clicked" gate (docs/ci/THREAD-GATE.md). The static half is tools/ci/check-button-coverage.mjs.
//
// What it does: lists every control a person can see and press inside one part of the page, then lets a click-matrix spec keep score,
// so the spec fails when it saw a control in some state and never clicked it.
//
// API (small on purpose):
//
//   const seen = await enumerateControls(page, '[data-testid="bb-panel"]');
//     -> Control[]  { key, text, hook, tag, box }   every VISIBLE button, link and [role=button] under the root
//        key   a stable name: the hook if it has one, else "tag text" (so a control without a hook is still tracked)
//        hook  the first data-testid / data-check-* / data-card-* / data-fix-* / data-act / ... it carries, as "data-testid=x", or null
//        box   its bounding box in the page, or null if it has none
//
//   const tally = new ClickTally();            one per test (or one per state you walk through)
//   await tally.see(page, root, 'state name'); enumerate and remember what was on screen in this state
//   tally.clicked(keyOrControl);               call it right after your click (or use clickAndMark below)
//   await tally.clickAndMark(page, control);   click by hook/text, then mark it
//   tally.unclicked()                          controls seen but never clicked, minus tally.skip(key, reason)
//   tally.assertAllClicked();                  throws a readable Error listing state, text and hook of each unclicked control
//
// A control that must not be clicked in this state (it deletes real data, say) is listed with tally.skip(key, 'why'). The reason is
// printed and a skip is never silent, so a reviewer can see it. Keep skips rare.
//
// This file has no dependency on @playwright/test beyond the Page type, so a spec imports it like any other helper:
//   import { ClickTally, enumerateControls } from '../support/enumerateControls';

import type { Locator, Page } from '@playwright/test';

export interface Box { x: number; y: number; width: number; height: number }

export interface Control {
  key: string;
  text: string;
  hook: string | null;
  tag: string;
  box: Box | null;
}

/** Attributes that are state or styling, not a way to find a control. Keep this in step with NON_HOOK_ATTRS in check-button-coverage.mjs. */
const NON_HOOK = new Set(['data-tone', 'data-state', 'data-status', 'data-kind', 'data-label', 'data-tour', 'data-pending', 'data-locked', 'data-check-state', 'data-check-scope', 'data-verdict', 'data-word', 'data-today', 'data-tz', 'data-echo']);

const SELECTOR = 'button, a[href], [role="button"], [role="link"], [role="menuitem"], [role="tab"], input[type="button"], input[type="submit"]';

/** Every visible button, link and [role=button] under `rootSelector` ('body' for the whole page). */
export async function enumerateControls(page: Page, rootSelector: string): Promise<Control[]> {
  const raw = await page.locator(rootSelector).first().evaluate((root, args) => {
    const { selector, nonHook } = args as { selector: string; nonHook: string[] };
    const skip = new Set(nonHook);
    const visible = (el: Element): boolean => {
      const s = getComputedStyle(el);
      if (s.visibility === 'hidden' || s.display === 'none' || Number(s.opacity) === 0) return false;
      const r = (el as HTMLElement).getBoundingClientRect();
      return r.width > 0 && r.height > 0;
    };
    const out: Array<{ tag: string; text: string; hook: string | null; box: { x: number; y: number; width: number; height: number } | null }> = [];
    for (const el of Array.from(root.querySelectorAll(selector))) {
      if (!visible(el)) continue;
      let hook: string | null = null;
      const tid = el.getAttribute('data-testid');
      if (tid) hook = `data-testid=${tid}`;
      else {
        for (const a of Array.from(el.attributes)) {
          if (a.name.startsWith('data-') && !skip.has(a.name)) { hook = a.value ? `${a.name}=${a.value}` : a.name; break; }
        }
      }
      const r = (el as HTMLElement).getBoundingClientRect();
      const text = ((el as HTMLElement).innerText || el.getAttribute('aria-label') || el.getAttribute('title') || (el as HTMLInputElement).value || '').replace(/\s+/g, ' ').trim();
      out.push({ tag: el.tagName.toLowerCase(), text, hook, box: { x: r.x, y: r.y, width: r.width, height: r.height } });
    }
    return out;
  }, { selector: SELECTOR, nonHook: [...NON_HOOK] });

  const seen = new Map<string, number>();
  return raw.map((c) => {
    const base = c.hook ?? `${c.tag} ${c.text}`;
    const n = (seen.get(base) ?? 0) + 1;
    seen.set(base, n);
    return { key: n === 1 ? base : `${base} #${n}`, ...c };
  });
}

/** Keeps score of which seen controls a spec clicked. */
export class ClickTally {
  private seenIn = new Map<string, { control: Control; states: Set<string> }>();
  private done = new Set<string>();
  private skips = new Map<string, string>();

  /** Enumerate `rootSelector` now and remember it as seen in `state`. Returns the list so the spec can click through it. */
  async see(page: Page, rootSelector: string, state: string): Promise<Control[]> {
    const list = await enumerateControls(page, rootSelector);
    for (const c of list) {
      const e = this.seenIn.get(c.key);
      if (e) e.states.add(state); else this.seenIn.set(c.key, { control: c, states: new Set([state]) });
    }
    return list;
  }

  /** Mark a control as clicked (pass the control or its key). */
  clicked(c: Control | string): void { this.done.add(typeof c === 'string' ? c : c.key); }

  /** Say why a control is deliberately not clicked. The reason shows up in the failure message of anything else that is left. */
  skip(key: string, reason: string): void {
    if (!reason.trim()) throw new Error(`ClickTally.skip("${key}") needs a reason`);
    this.skips.set(key, reason);
  }

  /** Click a control found by `enumerateControls` (by hook, else by text) and mark it. */
  async clickAndMark(page: Page, c: Control, root = 'body'): Promise<void> {
    await this.locate(page, c, root).click();
    this.clicked(c);
  }

  private locate(page: Page, c: Control, root: string): Locator {
    const scope = page.locator(root).first();
    if (c.hook) {
      const [attr, ...rest] = c.hook.split('=');
      const value = rest.join('=');
      return (value ? scope.locator(`[${attr}="${value.replace(/"/g, '\\"')}"]`) : scope.locator(`[${attr}]`)).first();
    }
    return scope.locator(c.tag, { hasText: c.text }).first();
  }

  /** Seen but never clicked and not skipped. */
  unclicked(): Array<{ control: Control; states: string[] }> {
    const out: Array<{ control: Control; states: string[] }> = [];
    for (const [key, e] of this.seenIn) if (!this.done.has(key) && !this.skips.has(key)) out.push({ control: e.control, states: [...e.states] });
    return out;
  }

  /** Throws, listing each control that was on screen but never clicked. Call it at the end of the spec. */
  assertAllClicked(): void {
    const left = this.unclicked();
    if (!left.length) return;
    const lines = left.map(({ control: c, states }) => `  - [${c.text || '(no text)'}] ${c.hook ?? '(no data-* hook: add one)'} seen in: ${states.join(', ')}`);
    const skipped = [...this.skips].map(([k, why]) => `  - ${k}: ${why}`);
    throw new Error(
      `${left.length} control(s) were on screen but never clicked:\n${lines.join('\n')}` +
      (skipped.length ? `\nSkipped on purpose:\n${skipped.join('\n')}` : '') +
      '\nClick each one in this spec, or call skip(key, reason).',
    );
  }
}
