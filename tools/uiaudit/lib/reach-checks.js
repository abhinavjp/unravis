// Three "does the screen tell the truth and make sense to a first-time person" checks (BACKLOG REACH-6).
// Works in two places: injected into the page as plain text (it sets window.__uiauditReach, and lib/page-checks.js calls it), and loaded by
// node (tests/reach-checks.test.mjs, module.exports). The checks themselves are pure functions over words, so they are tested on fixture HTML
// without a browser. Severity is "warn" for all three: the first full audit on a real build decides whether any of them becomes an error (REACH-7).
//
//   1. contradictions(text)       one item (a row, a card, a list entry) says two opposite things about the same state ("Imported" and "Not imported").
//   2. timeZoneFamilies(text)     one screen shows times in two different families of zone (UTC and "your local time", or UTC and a named zone).
//   3. unexplainedNumbers(...)    a duration over 120 minutes written in minutes, and a bare count label (a badge, a chip) with no words that say what it counts.
(function (root, factory) {
  var api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.__uiauditReach = api;
})(typeof window !== 'undefined' ? window : null, function () {
  'use strict';

  // ---------- 1. contradictory status text ----------
  // Each pair: [name, positive words, negative words]. The negative phrase is cut out of the text first, so "not imported" never counts as "imported".
  var PAIRS = [
    ['imported', ['imported'], ['not imported', 'failed to import', 'could not be imported', 'import failed']],
    ['connected', ['connected'], ['not connected', 'disconnected', 'cannot connect', 'could not connect', 'connection failed']],
    ['reachable', ['reachable'], ['unreachable', 'not reachable', 'cannot reach', 'could not reach']],
    ['running', ['running'], ['not running', 'stopped']],
    ['recording', ['recording'], ['not recording', 'recording stopped']],
    ['installed', ['installed'], ['not installed', 'uninstalled']],
    ['working', ['works', 'working'], ['not working', 'does not work', 'broken']],
    ['intact', ['intact'], ['broken at', 'chain is broken', 'tampered']],
    ['accepted', ['accepted'], ['rejected', 'refused', 'login refused']],
    ['up to date', ['up to date', 'newest version'], ['update available', 'newer version']],
    ['locked', ['locked'], ['unlocked']],
    ['enabled', ['enabled'], ['disabled']],
    ['complete', ['complete', 'completed'], ['incomplete', 'not complete']],
    ['found', ['found'], ['not found']]
  ];

  function norm(s) { return String(s || '').toLowerCase().replace(/[‘’]/g, "'").replace(/\s+/g, ' '); }
  function esc(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }
  function phraseRe(list) { return new RegExp('(^|[^a-z])(' + list.map(esc).join('|') + ')(?![a-z])', 'g'); }
  var compiled = PAIRS.map(function (p) { return { name: p[0], pos: phraseRe(p[1]), neg: phraseRe(p[2]), negList: p[2] }; });

  /** Names of the pairs that one item's text contradicts itself on: ['imported', ...]. Text that only lists a heading word plus a status is the caller's job to leave out. */
  function contradictions(text) {
    var t = norm(text);
    var out = [];
    compiled.forEach(function (p) {
      p.neg.lastIndex = 0; p.pos.lastIndex = 0;
      var hasNeg = p.neg.test(t);
      if (!hasNeg) return;
      p.neg.lastIndex = 0;
      var rest = t.replace(p.neg, '$1 ');
      p.pos.lastIndex = 0;
      if (p.pos.test(rest)) out.push(p.name);
    });
    return out;
  }

  // ---------- 2. mixed time-zone families ----------
  // Family utc: UTC, GMT, Z-suffixed ISO times, "UTC+0". Family local: the words for the person's own clock. Family named: a place or an abbreviation or an offset.
  var NAMED_ABBR = 'BST|CET|CEST|EET|EEST|IST|GST|PST|PDT|MST|MDT|CST|CDT|EST|EDT|AEST|AEDT|JST|SGT|HKT|WET|WEST|MSK|SAST|EAT|WAT|PKT|KST';
  var RE_UTC = /(^|[^A-Za-z])(UTC|GMT)(?![A-Za-z+\-]|[+\-]\s?\d)|\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?\s?Z(?![A-Za-z])/;
  var RE_LOCAL = /\b(local time|your local time|your time zone|your timezone|browser time|your time|this computer's time|system time)\b/i;
  var RE_NAMED = new RegExp('(^|[^A-Za-z])(' + NAMED_ABBR + ')(?![A-Za-z])|\\b(UTC|GMT)\\s?[+\\u2212-]\\s?\\d{1,2}(?::\\d{2})?\\b|\\b[+-]\\d{2}:\\d{2}\\b|\\b(Europe|Asia|America|Africa|Australia|Pacific|Atlantic|Indian)/[A-Z][A-Za-z_]+|\\b(Gulf|British|Central European|Eastern|Pacific|Mountain|India|Greenwich)( Standard| Summer| Daylight)? Time\\b');

  /** The zone families named in one screen's text: a sorted subset of ['local', 'named', 'utc']. Mixed when it holds two or more. */
  function timeZoneFamilies(text) {
    var s = String(text || '');
    var fam = [];
    // "UTC+4" is a named offset, not plain UTC: look at named first, then remove it before looking for plain UTC.
    var named = RE_NAMED.test(s);
    var plain = s.replace(/\b(UTC|GMT)\s?[+−-]\s?\d{1,2}(?::\d{2})?\b/g, ' ');
    if (RE_UTC.test(plain)) fam.push('utc');
    if (RE_LOCAL.test(s)) fam.push('local');
    if (named) fam.push('named');
    return fam.sort();
  }

  // ---------- 3. unexplained numbers ----------
  var MINUTES = /(^|[^\d.,])(\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?\s?(minutes|minute|mins|min)\b/gi;
  /** Durations written in minutes that are over `limit` (default 120): [{value, text}]. A person reads "3 h 4 min", not "184 minutes". */
  function longMinutes(text, limit) {
    var max = limit || 120;
    var out = [];
    var s = String(text || '');
    var m;
    MINUTES.lastIndex = 0;
    while ((m = MINUTES.exec(s))) {
      var v = parseInt(m[2].replace(/,/g, ''), 10);
      if (v > max) out.push({ value: v, text: m[0].replace(/^[^\d]/, '') });
    }
    return out;
  }

  var COUNT_NOUN = /^(?:\(|\[)?\+?\d[\d,]*(?:\)|\])?(?:\s+(?:more|new|open|total|items?|results?|files?|rows?|records?|sources?|errors?|warnings?|events?|calls?|cases?|matches|hits|others?))?$/i;
  /**
   * A count label with nothing that says what it counts. `badge` is {text, title, aria, described, context}:
   *   text      the words of the badge itself,
   *   title / aria / described   its title, aria-label, or the text of what aria-describedby points to,
   *   context   the words of the element just before it inside the same parent (the label it hangs on), "" when there is none.
   * A bare number ("12", "(3)", "+4 more") is explained when it has a title, an aria-label, a describedby, or a label with words next to it.
   * A count that carries its own noun ("12 sources") is explained by that noun, except the vague ones ("12 items", "3 results").
   */
  function unexplainedCount(badge) {
    var t = String(badge.text || '').replace(/\s+/g, ' ').trim();
    if (!t || t.length > 14) return false;
    if (!/\d/.test(t) || !COUNT_NOUN.test(t)) return false;
    if (String(badge.title || badge.aria || badge.described || '').replace(/\s+/g, '').length >= 3) return false;
    var ctx = String(badge.context || '').replace(/\s+/g, ' ').trim();
    var noun = /^[\(\[]?\+?\d[\d,]*[\)\]]?\s+([a-z]+)/i.exec(t);
    if (noun && !/^(items?|results?|others?|more|new|open|total|rows?|records?|hits)$/i.test(noun[1])) return false;
    if (/[A-Za-z]{3,}/.test(ctx)) return false;
    return true;
  }

  // ---------- reading the page (browser only) ----------
  var ITEM_SEL = 'li,tr,article,[role=listitem],[role=row],[class*=card],[class*=row],[class*=item]';
  var BADGE_SEL = '[class*=badge],[class*=chip],[class*=pill],[class*=count],[class*=tag],sup';

  function words(el) { return (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim(); }

  /**
   * Findings for the visible elements of a page: [{check, severity, message, el}]. `vis` is the list of visible elements page-checks.js already built.
   * The item that holds a contradiction is the innermost one: an outer list whose rows contradict is not reported again.
   */
  function pageFindings(vis, doc) {
    var out = [];
    var d = doc || document;
    var visible = new Set(vis);
    var hit = new Set();
    var items = vis.filter(function (el) { return el.matches && el.matches(ITEM_SEL); });
    items.forEach(function (el) {
      var t = words(el);
      if (t.length > 400) return;
      var c = contradictions(t);
      if (c.length) { hit.add(el); out.push({ check: 'contradictory-status', severity: 'warn', message: 'One item says opposite things about "' + c[0] + '": a person cannot tell which is true. Show the one state that is true.', el: el }); }
    });
    // Drop an outer item when one of its own items already contradicts.
    out = out.filter(function (f) { return !Array.from(hit).some(function (o) { return o !== f.el && f.el.contains(o); }); });

    var body = d.body;
    var screenText = words(body);
    // A zone chooser (<select>) lists every zone family on purpose: offering the choice is not showing mixed times. Its option words are not read.
    vis.forEach(function (el) {
      if (!el.matches || !el.matches('select')) return;
      var chooser = words(el);
      if (chooser) screenText = screenText.split(chooser).join(' ');
    });
    var fam = timeZoneFamilies(screenText);
    if (fam.length > 1) out.push({ check: 'mixed-time-zones', severity: 'warn', message: 'This screen uses ' + fam.length + ' kinds of time zone (' + fam.join(' and ') + '). Show one family, and say which, next to the first time.', el: d.documentElement || body });

    vis.forEach(function (el) {
      var own = '';
      for (var n = el.firstChild; n; n = n.nextSibling) if (n.nodeType === 3) own += n.nodeValue;
      own = own.replace(/\s+/g, ' ').trim();
      if (own && /\d/.test(own)) {
        var long = longMinutes(own);
        if (long.length) out.push({ check: 'unexplained-number', severity: 'warn', message: '"' + long[0].text + '" is more than 120 minutes. Write it in hours and minutes.', el: el });
      }
      if (el.matches && el.matches(BADGE_SEL) && visible.has(el)) {
        var prev = el.previousElementSibling;
        var ctx = prev ? words(prev) : (el.parentElement ? (el.parentElement.firstChild && el.parentElement.firstChild.nodeType === 3 ? el.parentElement.firstChild.nodeValue : '') : '');
        var desc = '';
        var ids = el.getAttribute('aria-describedby');
        if (ids) desc = ids.split(/\s+/).map(function (i) { var x = d.getElementById(i); return x ? words(x) : ''; }).join(' ');
        if (unexplainedCount({ text: words(el), title: el.getAttribute('title') || el.getAttribute('data-tip') || '', aria: el.getAttribute('aria-label') || '', described: desc, context: ctx })) {
          out.push({ check: 'unexplained-number', severity: 'warn', message: 'A number with no words that say what it counts. Add a label ("12 sources") or a tooltip that says what is counted.', el: el });
        }
      }
    });
    return out;
  }

  return { PAIRS: PAIRS, contradictions: contradictions, timeZoneFamilies: timeZoneFamilies, longMinutes: longMinutes, unexplainedCount: unexplainedCount, pageFindings: pageFindings, ITEM_SEL: ITEM_SEL, BADGE_SEL: BADGE_SEL };
});
