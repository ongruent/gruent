import type { ContentBlock } from '../content/types'

export type PostSummary = {
  slug: string
  title: string
  summary: string
  /** Such as 2026-12-28 */
  publishedAt: string
  author: { name: string; imageUrl?: string }
  /** What kind of post it is, such as Guide */
  category: string
  cover?: { src: string; alt: string }
  readingMinutes: number
  /** Not listed anywhere, and only opens in development */
  isDraft?: boolean
}

export type Post = PostSummary & { blocks: ContentBlock[] }

/** What the blog pages need from a content system. */
export type BlogSource = {
  /** Every published post, newest first */
  getPosts: () => Promise<PostSummary[]>
  /** Every post that can be opened, which includes drafts in development */
  getSlugs: () => Promise<string[]>
  /** A post with its content, or null if it doesn't exist or isn't published */
  getPost: (slug: string) => Promise<Post | null>
}
