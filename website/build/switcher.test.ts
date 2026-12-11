import { describe, expect, it } from 'vitest'
import { switcher } from './switcher'

describe('switcher', () => {
  it('renders the pill and the narrow-screen menu, each with four links', () => {
    const html = switcher('es', '/')
    expect(html.match(/data-lang=/g)).toHaveLength(8)
    expect(html).toContain('<div class="lang-switch">')
    expect(html).toContain('<details class="lang-menu">')
  })

  it('marks the current language as the page in both the pill and the menu', () => {
    const html = switcher('es', '/')
    expect(html.match(/aria-current="page"/g)).toHaveLength(2)
    expect(html.match(/<a href="\/es\/"[^>]*aria-current="page"/g)).toHaveLength(2)
  })

  it('names the current language in the menu summary', () => {
    const html = switcher('es', '/')
    expect(html).toContain('<summary><span aria-hidden="true">ES</span><span class="visually-hidden">Español</span>')
  })

  it('prefixes every link with the base path', () => {
    expect(switcher('en', '/x/')).toContain('href="/x/ja/"')
  })

  it('links English to /en/, under the base path too', () => {
    expect(switcher('es', '/')).toContain('<a href="/en/" hreflang="en"')
    expect(switcher('es', '/manga-downloader/')).toContain('<a href="/manga-downloader/en/" hreflang="en"')
  })
})
