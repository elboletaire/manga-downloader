import { describe, expect, it } from 'vitest'
import { langCookie, withHash } from './lang'

describe('langCookie', () => {
  // The exact string is the contract the Worker reads, so it is pinned here.
  it('stores the language for a year on every path', () => {
    expect(langCookie('en')).toBe('md_lang=en; Path=/; Max-Age=31536000; SameSite=Lax; Secure')
  })
})

describe('withHash', () => {
  it.each([
    ['/es/', '#faq-old', '/es/#faq-old'],
    ['/es/#sites', '#faq-old', '/es/#faq-old'],
    ['/es/#sites', '', '/es/'],
    ['/', '#', '/'],
  ])('%s with %j gives %s', (href, hash, want) => {
    expect(withHash(href, hash)).toBe(want)
  })
})
