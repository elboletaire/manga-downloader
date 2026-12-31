import { describe, expect, it } from 'vitest'
import { matchSite } from './sites'

const plain = { search: 'mangadex.org mangadex', browser: false, nsfw: false }
const browser = { search: 'toonily.com', browser: true, nsfw: false }
const adult = { search: 'x.com mostly nsfw', browser: false, nsfw: true }
const both = { search: 'y.com nsfw', browser: true, nsfw: true }
const none = { browser: false, nsfw: false }
const all = { browser: true, nsfw: true }

describe('matchSite', () => {
  it('shows every site with no terms and no boxes', () => {
    expect(matchSite(plain, [], none)).toBe('shown')
    expect(matchSite(both, [], none)).toBe('shown')
  })

  it('leaves a site out whatever the boxes say when a term misses', () => {
    expect(matchSite(plain, ['zzzz'], none)).toBe('none')
    expect(matchSite(browser, ['zzzz'], all)).toBe('none')
  })

  it('hides a browser site only with the browser box', () => {
    expect(matchSite(browser, [], { browser: true, nsfw: false })).toBe('hidden')
    expect(matchSite(browser, [], { browser: false, nsfw: true })).toBe('shown')
  })

  it('hides an NSFW site only with the NSFW box', () => {
    expect(matchSite(adult, [], { browser: true, nsfw: true })).toBe('hidden')
    expect(matchSite(adult, [], { browser: true, nsfw: false })).toBe('shown')
  })

  it('hides a site that is both with either box', () => {
    expect(matchSite(both, [], { browser: true, nsfw: false })).toBe('hidden')
    expect(matchSite(both, [], { browser: false, nsfw: true })).toBe('hidden')
  })

  it('reports a site a term finds but a box hides as hidden, not none', () => {
    expect(matchSite(adult, ['nsfw'], { browser: false, nsfw: true })).toBe('hidden')
  })
})
