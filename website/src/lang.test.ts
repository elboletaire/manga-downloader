import { describe, expect, it } from 'vitest'
import { langCookie, withHash } from './lang'

describe('langCookie', () => {
  it.each([
    ['en', 'md_lang=en; Path=/; Max-Age=31536000; SameSite=Lax; Secure'],
    ['ja', 'md_lang=ja; Path=/; Max-Age=31536000; SameSite=Lax; Secure'],
  ] as const)('stores %s as %s', (lang, want) => {
    expect(langCookie(lang)).toBe(want)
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
