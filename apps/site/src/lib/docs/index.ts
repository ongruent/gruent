import { getHeadings, toPlainText } from '../content/blocks'
import { sampleSource } from './sampleSource'
import type { DocsSource } from './types'

/** Where the docs come from. Replace this with the real content system once it's ready. */
export const docsSource: DocsSource = sampleSource

export type SearchEntry = {
  slug: string
  title: string
  section: string
  summary: string
  headings: string
  text: string
}

/** Everything the search box looks through, for articles that can be opened. */
export const getSearchEntries = async (): Promise<SearchEntry[]> => {
  const sections = await docsSource.getSections()
  const entries = await Promise.all(
    sections.flatMap((section) =>
      section.articles.map(async ({ slug, title, summary }) => {
        const article = await docsSource.getArticle(slug)
        if (!article) return null
        return {
          slug,
          title,
          summary,
          section: section.title,
          headings: getHeadings(article.blocks)
            .map(({ text }) => text)
            .join(' '),
          text: toPlainText(article.blocks),
        }
      }),
    ),
  )
  return entries.filter((entry) => entry !== null)
}
