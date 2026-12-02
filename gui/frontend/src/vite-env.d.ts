/// <reference types="vite/client" />

// The bridges a Wails host injects (see isNativeHost); none exists in a plain browser
interface Window {
  chrome?: { webview?: { postMessage?: unknown } };
  webkit?: { messageHandlers?: { external?: { postMessage?: unknown } } };
  wails?: { invoke?: unknown };
}

// Set VITE_MOCK=1 at build time to include the mock API and One Piece dataset
// in a production bundle, e.g. for the screenshot capture build (pass via
// wails.json's frontend:build env or VITE_MOCK=1 wails build).
interface ImportMetaEnv {
  readonly VITE_MOCK?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
