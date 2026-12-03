import type { MenuAction, OutbreakScopeApi } from './shared/types';

declare global {
  interface Window {
    /** Provided by the bridge script (go/cmd/buildfrontend/shim.js). */
    outbreakscope: OutbreakScopeApi;
  }
  interface WindowEventMap {
    /** Must match MENU_EVENT_NAME in src/shared/types.ts. */
    'outbreakscope:menu': CustomEvent<MenuAction>;
  }
}
