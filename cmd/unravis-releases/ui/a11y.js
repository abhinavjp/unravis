'use strict';
// Keyboard and focus helpers for the page (W-22, W-23). They draw nothing and change no look; they only decide which key does
// what and where focus goes. They read the document through the names $ and $$ from util.js, so a test can run them alone.
const A11y = (() => {
  const FOCUSABLE = 'a[href],button:not([disabled]),input:not([disabled]):not([type="hidden"]),select:not([disabled]),textarea:not([disabled]),summary,[tabindex]:not([tabindex="-1"])';

  // Enter and Space both activate a row that is a tab stop. Enter keeps going to the callback from anything inside the row (the
  // callback skips links and buttons itself). Space is taken only when the row itself has focus, so a button or field inside the
  // row keeps its own Space; Space also must not scroll the page, so its default is cancelled. A held key does not repeat.
  function onActivate(el, fn) {
    el.onkeydown = (e) => {
      const space = e.key === ' ' || e.key === 'Spacebar';
      if (e.key !== 'Enter' && !space) return;
      if (space) {
        if (e.target !== el || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
        e.preventDefault();
      }
      if (e.repeat) return;
      fn(e);
    };
  }

  // Tab and Shift+Tab stay inside one dialog: from the last control Tab goes to the first, from the first Shift+Tab goes to the
  // last, and focus that is somewhere behind the dialog is pulled back in. Returns true when it moved focus.
  function trapTab(e, dlg) {
    if (e.key !== 'Tab' || !dlg) return false;
    const stops = [...dlg.querySelectorAll(FOCUSABLE)].filter((x) => x.offsetParent !== null);
    if (!stops.length) { e.preventDefault(); return true; }
    const first = stops[0]; const last = stops[stops.length - 1]; const at = document.activeElement; const inside = dlg.contains(at);
    if (e.shiftKey && (at === first || !inside)) { e.preventDefault(); last.focus(); return true; }
    if (!e.shiftKey && (at === last || !inside)) { e.preventDefault(); first.focus(); return true; }
    return false;
  }

  // A way to find the same control again after the page around it was redrawn: its id, or else its tag with all its data-
  // attributes (a row is "tr data-href=...", a button "button data-ops=... data-id=..."). null when it has neither.
  function focusKey(el, root) {
    if (!el || !root || el === document.body || !root.contains(el)) return null;
    if (el.id) return { id: el.id };
    const names = typeof el.getAttributeNames === 'function' ? el.getAttributeNames().filter((n) => n.startsWith('data-') && String(el.getAttribute(n)).length <= 120) : [];
    if (!names.length) return null;
    const q = (v) => String(v).replace(/["\\]/g, '\\$&').replace(/\n/g, '\\a ');
    return { sel: el.tagName.toLowerCase() + names.map((n) => `[${n}="${q(el.getAttribute(n))}"]`).join('') };
  }
  function focusBack(key, root) {
    if (!key) return null;
    try { return key.id ? document.getElementById(key.id) : (root || document).querySelector(key.sel); } catch (e) { return null; }
  }

  // The page's dialogs (the release action, the keyboard list). One is open at a time, inside #layer next to the toasts.
  // Opening remembers what had focus; closing, by Escape, the button or a click outside, gives focus back to it, or to the
  // same control found again when the page was redrawn meanwhile.
  const Layer = (() => {
    let previous = null; let prevKey = null; let after = null;
    const host = () => document.getElementById('layer');
    const scrim = () => { const h = host(); return h ? h.querySelector('.scrim') : null; };
    const isOpen = () => !!scrim();
    function release() { const s = scrim(); if (s) s.remove(); const f = after; after = null; if (f) f(); }
    function open(html, opts) {
      const o = opts || {};
      if (isOpen()) release(); else { previous = document.activeElement; prevKey = focusKey(previous, document.body); }
      after = o.onClose || null;
      host().insertAdjacentHTML('beforeend', html);
      const s = scrim();
      s.onclick = (e) => { if (e.target === s) close(); };
      const x = s.querySelector('#dlgc'); if (x) x.onclick = () => close();
      const first = s.querySelector(o.focus || '#dlgc'); if (first) first.focus();
      return s;
    }
    function close(restore) {
      if (!isOpen()) return false;
      release();
      const back = previous; const key = prevKey; previous = null; prevKey = null;
      if (restore !== false) {
        const target = back && back.isConnected !== false ? back : focusBack(key, document.body);
        if (target && typeof target.focus === 'function') target.focus();
      }
      return true;
    }
    // Escape closes the open dialog and says so, so the page does not also act on the same key press.
    const escape = () => close();
    const onTab = (e) => { if (isOpen()) trapTab(e, scrim().querySelector('.dlg') || scrim()); };
    if (typeof document.addEventListener === 'function') document.addEventListener('keydown', onTab);
    return { open, close, escape, isOpen, onTab };
  })();

  return { onActivate, trapTab, focusKey, focusBack, Layer, FOCUSABLE };
})();
