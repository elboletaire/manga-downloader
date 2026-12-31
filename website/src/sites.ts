export type SiteMatch = 'shown' | 'hidden' | 'none'

/** Whether a site is shown, hidden by the filter boxes, or left out by the search. */
export function matchSite(
  site: { search: string; browser: boolean; nsfw: boolean },
  terms: string[],
  hide: { browser: boolean; nsfw: boolean },
): SiteMatch {
  if (!terms.every((t) => site.search.includes(t))) return 'none'
  return (hide.browser && site.browser) || (hide.nsfw && site.nsfw) ? 'hidden' : 'shown'
}
