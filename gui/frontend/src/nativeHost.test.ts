import { afterEach, describe, expect, it, vi } from 'vitest';
import { isNativeHost } from './nativeHost';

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
