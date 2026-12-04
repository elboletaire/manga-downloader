import { beforeEach, describe, expect, it, vi } from 'vitest';

const runtime = vi.hoisted(() => ({
  on: vi.fn(),
  clipboardText: vi.fn(),
}));

vi.mock('@wailsio/runtime', () => ({
  Events: { On: runtime.on },
  Clipboard: { Text: runtime.clipboardText },
}));

const bound = vi.hoisted(() => ({
  Load: vi.fn(),
  Selection: vi.fn(),
  State: vi.fn(),
  OpenURL: vi.fn(),
  ShareLast: vi.fn(),
  AddToBooks: vi.fn(),
  OpenInFiles: vi.fn(),
  SetKeepAliveText: vi.fn(),
}));

vi.mock('../bindings/github.com/elboletaire/manga-downloader/gui/app', () => bound);

import { call, createWailsApi, rejectionOf } from './api';

// the shape a RuntimeError has when the Go method returned a Message error
const messageError = (message: object) => Object.assign(new Error('busy'), { cause: message });

describe('rejectionOf', () => {
  it('sends the Message JSON when the cause is a Message', () => {
    const msg = { key: 'errors.busy', args: {}, text: 'busy' };

    expect(rejectionOf(messageError(msg))).toBe(JSON.stringify(msg));
  });

  it('sends the plain message for an error without a Message cause', () => {
    expect(rejectionOf(new Error('disk full'))).toBe('disk full');
  });

  it('sends the plain message when the cause is not an object', () => {
    expect(rejectionOf(Object.assign(new Error('disk full'), { cause: 'oops' }))).toBe('disk full');
  });

  it('sends a thrown string as it is', () => {
    expect(rejectionOf('no runtime')).toBe('no runtime');
  });
});

describe('call', () => {
  it('resolves with the value', async () => {
    await expect(call(Promise.resolve(3))).resolves.toBe(3);
  });

  it('rejects with the reason string, not an Error', async () => {
    await expect(call(Promise.reject(new Error('nope')))).rejects.toBe('nope');
  });
});

describe('createWailsApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('rejects a bound call with the Message JSON', async () => {
    const msg = { key: 'errors.busy', args: {}, text: 'busy' };
    bound.Load.mockRejectedValue(messageError(msg));

    await expect(createWailsApi().load('https://example.com')).rejects.toBe(JSON.stringify(msg));
  });

  it('turns a null selection into an empty array', async () => {
    bound.Selection.mockResolvedValue(null);

    await expect(createWailsApi().selection()).resolves.toEqual([]);
  });

  it('passes the event data, not the WailsEvent, to the callback', async () => {
    const state = { busy: false };
    const cb = vi.fn();
    createWailsApi().onState(cb);

    const handler = runtime.on.mock.calls.find(([name]) => name === 'state')?.[1] as (ev: unknown) => void;
    handler({ name: 'state', data: state });

    expect(cb).toHaveBeenCalledWith(state);
  });

  it('opens the link through the backend', async () => {
    bound.OpenURL.mockResolvedValue(undefined);

    createWailsApi().openURL('https://example.com');
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(bound.OpenURL).toHaveBeenCalledWith('https://example.com');
  });

  it('shares the last run through the backend', async () => {
    bound.ShareLast.mockResolvedValue(undefined);

    await expect(createWailsApi().shareLast()).resolves.toBeUndefined();
    expect(bound.ShareLast).toHaveBeenCalledOnce();
  });

  it('hands one file to Books through the backend', async () => {
    bound.AddToBooks.mockResolvedValue(undefined);

    await expect(createWailsApi().addToBooks('Ch 1.epub')).resolves.toBeUndefined();
    expect(bound.AddToBooks).toHaveBeenCalledWith('Ch 1.epub');
  });

  it('opens the downloads folder in Files through the backend', async () => {
    bound.OpenInFiles.mockResolvedValue(undefined);

    await expect(createWailsApi().openInFiles()).resolves.toBeUndefined();
    expect(bound.OpenInFiles).toHaveBeenCalledOnce();
  });

  it('sends the keep-alive text through the backend', async () => {
    bound.SetKeepAliveText.mockResolvedValue(undefined);

    await expect(createWailsApi().setKeepAliveText('Downloading', 'Downloading: {{done}} of {{total}} done')).resolves.toBeUndefined();
    expect(bound.SetKeepAliveText).toHaveBeenCalledWith('Downloading', 'Downloading: {{done}} of {{total}} done');
  });

  it('rejects a share with nothing left to share with the Message JSON', async () => {
    const msg = { key: 'errors.nothingToShare', args: {}, text: 'nothing' };
    bound.ShareLast.mockRejectedValue(messageError(msg));

    await expect(createWailsApi().shareLast()).rejects.toBe(JSON.stringify(msg));
  });

  it('logs a failed open instead of rejecting', async () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    bound.OpenURL.mockRejectedValue(new Error('only http and https links can be opened'));

    createWailsApi().openURL('file:///etc/passwd');
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(error).toHaveBeenCalledWith('could not open the URL:', 'only http and https links can be opened');
    error.mockRestore();
  });
});
