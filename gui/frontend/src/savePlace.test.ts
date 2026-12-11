import { afterEach, describe, expect, it, vi } from 'vitest';
import { createT } from './i18n';
import { savePlace } from './savePlace';

const en = createT('en');
const es = createT('es');
const IPHONE_UA = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148';
const IPAD_UA = 'Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148';
const MAC_UA = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15';
const ANDROID_UA = 'Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Mobile Safari/537.36';
const IOS_DOCS = '/var/mobile/Containers/Data/Application/6F2C41D8/Documents';
const ANDROID_FOLDER = '/storage/emulated/0/Download/Manga Downloader';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('savePlace', () => {
  it('is null on the desktop, which shows the path', () => {
    expect(savePlace('desktop', '/home/reader/Downloads', '/home/reader/Downloads', en, MAC_UA)).toBeNull();
  });

  it('names the iPhone folder as the Files app does', () => {
    expect(savePlace('ios', IOS_DOCS, IOS_DOCS, en, IPHONE_UA)).toBe('Files › On My iPhone › Manga Downloader');
    expect(savePlace('ios', IOS_DOCS, IOS_DOCS, es, IPHONE_UA)).toBe('Archivos › En mi iPhone › Manga Downloader');
  });

  it('names the iPad by its user agent', () => {
    expect(savePlace('ios', IOS_DOCS, IOS_DOCS, en, IPAD_UA)).toBe('Files › On My iPad › Manga Downloader');
  });

  it('names an iPad that asks for the desktop site by its touch screen', () => {
    vi.stubGlobal('navigator', { maxTouchPoints: 5 });
    expect(savePlace('ios', IOS_DOCS, IOS_DOCS, en, MAC_UA)).toBe('Files › On My iPad › Manga Downloader');
  });

  it('names the Download folder on Android, in every language', () => {
    expect(savePlace('android', ANDROID_FOLDER, ANDROID_FOLDER, en, ANDROID_UA)).toBe('Download › Manga Downloader');
    expect(savePlace('android', ANDROID_FOLDER, ANDROID_FOLDER, es, ANDROID_UA)).toBe('Download › Manga Downloader');
  });

  it('adds the series folders under the output folder', () => {
    expect(savePlace('ios', IOS_DOCS, `${IOS_DOCS}/One Piece/Vol. 01`, en, IPHONE_UA)).toBe(
      'Files › On My iPhone › Manga Downloader › One Piece › Vol. 01',
    );
  });

  it('ignores a trailing slash on the output folder, and a folder outside it', () => {
    expect(savePlace('android', `${ANDROID_FOLDER}/`, `${ANDROID_FOLDER}/Series`, en, ANDROID_UA)).toBe(
      'Download › Manga Downloader › Series',
    );
    expect(savePlace('ios', IOS_DOCS, '/elsewhere', en, IPHONE_UA)).toBe('Files › On My iPhone › Manga Downloader');
  });

  it('is null with no folder yet, so the caller shows its own empty text', () => {
    expect(savePlace('ios', '', '', en, IPHONE_UA)).toBeNull();
  });
});
