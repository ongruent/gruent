import type { ContentBlock } from '../content/types'

export type DocSummary = {
  slug: string
  title: string
  summary: string
  /** Listed so readers know it's coming, but there's nothing to open yet */
  isPlanned?: boolean
}

export type DocSection = {
  title: string
  description: string
  articles: DocSummary[]
}

export type DocArticle = DocSummary & { blocks: ContentBlock[] }

/** What the docs pages need from a content system. */
export type DocsSource = {
  /** Every section and its articles, in reading order */
  getSections: () => Promise<DocSection[]>
  /** Every article that can be opened, which includes unfinished ones in development */
  getSlugs: () => Promise<string[]>
  /** An article with its content, or null if it doesn't exist or isn't written yet */
  getArticle: (slug: string) => Promise<DocArticle | null>
}
