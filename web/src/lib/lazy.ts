import type { Component } from 'svelte';
import LazyHost from './components/LazyHost.svelte';
import { loadCode } from './livenessCore';

/**
 * Wraps a dynamic import so a component can be used in a template exactly like a static import: <Panel onClose={...} />.
 * The panel's code (and the copy text only it uses) is fetched the first time it renders and is then kept. Nothing is drawn while it loads.
 * `preload` fetches it before that.
 */
export function lazyComponent<T extends Component<any>>(importer: () => Promise<{ default: T }>): T & { preload: () => Promise<T> } {
  let pending: Promise<T> | null = null;
  let resolved: T | null = null;
  const load = (): Promise<T> => pending ??= loadCode(importer).then(module => { resolved = module.default; return resolved; }, error => { pending = null; throw error; });
  const wrapper = (anchor: Parameters<T>[0], props: Record<string, unknown>) => {
    return LazyHost(anchor, { load, get props() { return props; }, ready: resolved });
  };
  return Object.assign(wrapper, { preload: load }) as unknown as T & { preload: () => Promise<T> };
}
