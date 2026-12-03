import { describe, expect, it } from 'vitest';
import { isMobile, packAsOf, platformOf } from './platform';
import type { PackAs } from './types';

describe('platformOf', () => {
  it('takes a missing platform for the desktop', () => {
    expect(platformOf({})).toBe('desktop');
  });

  it('keeps the platform the backend sends', () => {
    expect(platformOf({ platform: 'desktop' })).toBe('desktop');
    expect(platformOf({ platform: 'android' })).toBe('android');
    expect(platformOf({ platform: 'ios' })).toBe('ios');
  });
});

describe('isMobile', () => {
  it('is false for the desktop and for a missing platform', () => {
    expect(isMobile({})).toBe(false);
    expect(isMobile({ platform: 'desktop' })).toBe(false);
  });

  it('is true for Android and iOS', () => {
    expect(isMobile({ platform: 'android' })).toBe(true);
    expect(isMobile({ platform: 'ios' })).toBe(true);
  });
});

describe('packAsOf', () => {
  const options = (packAs: PackAs) => ({ options: { packAs } });

  it('keeps the saved Pack as on the desktop, one file included', () => {
    expect(packAsOf({ platform: 'desktop', ...options('bundle') })).toBe('bundle');
    expect(packAsOf({ ...options('volumes') })).toBe('volumes');
  });

  it('packs a saved one file as chapters on a phone, and keeps the other choices', () => {
    expect(packAsOf({ platform: 'android', ...options('bundle') })).toBe('chapters');
    expect(packAsOf({ platform: 'ios', ...options('parts') })).toBe('parts');
    expect(packAsOf({ platform: 'android', ...options('volumes') })).toBe('volumes');
  });
});
