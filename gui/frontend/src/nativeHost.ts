// Whether the page runs in a Wails host: the same bridges the runtime's
// system.ts looks for. A plain browser has none, so the mock takes over.
export function isNativeHost(): boolean {
  return Boolean(
    window.chrome?.webview?.postMessage ||
      window.webkit?.messageHandlers?.external?.postMessage ||
      window.wails?.invoke,
  );
}

// The runtime tells the host the page is ready, which ExecJS waits for, so a
// mock page inside the app loads it too. A plain browser never does.
export async function announceToHost(): Promise<void> {
  if (isNativeHost()) {
    await import('@wailsio/runtime');
  }
}
