/**
 * One piece of an article. Blocks are plain JSON, so any content system can store them as they are.
 * Text supports `code`, **bold** and [links](/docs/channels).
 */
export type DocBlock =
  | { type: 'paragraph'; text: string }
  | { type: 'heading'; level: 2 | 3; text: string }
  | { type: 'list'; ordered?: boolean; items: string[] }
  | { type: 'code'; title?: string; code: string }
  | { type: 'callout'; text: string }
  | { type: 'table'; columns: string[]; rows: string[][] }
  /** One of the interactive channels from the front page */
  | { type: 'exampleChannel'; channelId: string }
  /** A small picture of something in the hub */
  | { type: 'panel'; panel: 'connection' | 'model' | 'channel' }

export type DocSummary = {
  slug: string
  title: string
  summary: string
  /** Listed so readers know it's coming, but there's nothing to open yet */
  isPlanned?: boolean
}

export type DocSection = {
  id: string
  title: string
  description: string
  articles: DocSummary[]
}

export type DocArticle = DocSummary & { blocks: DocBlock[] }

/** What the docs pages need from a content system. */
export type DocsSource = {
  /** Every section and its articles, in reading order */
  getSections: () => Promise<DocSection[]>
  /** An article with its content, or null if it doesn't exist or isn't written yet */
  getArticle: (slug: string) => Promise<DocArticle | null>
}
