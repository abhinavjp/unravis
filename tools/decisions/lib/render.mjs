// The engine is in tools/decide, so that every project can use it. This name stays for the factory code that imports it.
// engine 9dd6367a2e244866 (conduct.mjs reads this file to notice changed rules; test-decisions.mjs keeps the number right)
export * from '../../decide/lib/render.mjs';
