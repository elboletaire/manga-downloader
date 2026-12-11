import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isNativeHost } from './nativeHost';

const runtimeImports = vi.hoisted(() => ({ count: 0 }));

vi.mock('@wailsio/runtime', () => {
  runtimeImports.count += 1;
  return {};
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('isNativeHost', () => {
  it('is false in a plain browser', () => {
    vi.stubGlobal('window', {});

    expect(isNativeHost()).toBe(false);
  });

  it('detects the WebView2 bridge', () => {
    vi.stubGlobal('window', { chrome: { webview: { postMessage: () => {} } } });

    expect(isNativeHost()).toBe(true);
  });

  it('detects the WKWebView bridge', () => {
    vi.stubGlobal('window', { webkit: { messageHandlers: { external: { postMessage: () => {} } } } });

    expect(isNativeHost()).toBe(true);
  });

  it('detects the Android bridge', () => {
    vi.stubGlobal('window', { wails: { invoke: () => {} } });

    expect(isNativeHost()).toBe(true);
  });

  it('ignores a handler without its postMessage', () => {
    vi.stubGlobal('window', { webkit: { messageHandlers: {} } });

    expect(isNativeHost()).toBe(false);
  });
});

describe('announceToHost', () => {
  beforeEach(() => {
    vi.resetModules();
    runtimeImports.count = 0;
  });

  it('does not load the runtime in a plain browser', async () => {
    vi.stubGlobal('window', {});
    const { announceToHost } = await import('./nativeHost');

    await announceToHost();

    expect(runtimeImports.count).toBe(0);
  });

  it('loads the runtime in a Wails host', async () => {
    vi.stubGlobal('window', { wails: { invoke: () => {} } });
    const { announceToHost } = await import('./nativeHost');

    await announceToHost();

    expect(runtimeImports.count).toBe(1);
  });
});
