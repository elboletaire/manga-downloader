// Whether the page runs in a Wails host: the same bridges the runtime's
// system.ts looks for. A plain browser has none, so the mock takes over.
export function isNativeHost(): boolean {
  return Boolean(
    window.chrome?.webview?.postMessage ||
      window.webkit?.messageHandlers?.external?.postMessage ||
      window.wails?.invoke,
  );
}
