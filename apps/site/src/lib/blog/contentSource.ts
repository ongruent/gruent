import { getReadingMinutes } from '../content/blocks'
import { fromMarkdoc } from '../content/fromMarkdoc'
import { reader } from '../content/reader'
import type { BlogSource, Post } from './types'

const readPost = async (slug: string): Promise<Post | null> => {
  const entry = await reader.collections.posts.read(slug, { resolveLinkedFiles: true })
  if (!entry) return null

  const blocks = fromMarkdoc(entry.content.node, `blog/${slug}.mdoc`)
  return {
    slug,
    title: entry.title,
    summary: entry.summary,
    publishedAt: entry.publishedAt,
    author: { name: entry.author },
    category: entry.category,
    cover: entry.cover ? { src: entry.cover, alt: entry.coverAlt } : undefined,
    readingMinutes: getReadingMinutes(blocks),
    isDraft: entry.isDraft,
    blocks,
  }
}

const getPosts = async () => {
  const slugs = await reader.collections.posts.list()
  const posts = await Promise.all(slugs.map(readPost))
  return posts
    .filter((post) => post !== null)
    .filter(({ isDraft }) => !isDraft)
    .map(({ blocks: _blocks, ...summary }) => summary)
    .sort((a, b) => b.publishedAt.localeCompare(a.publishedAt))
}

/** Posts from apps/site/content/blog. Write them at /keystatic while the site runs in development. */
export const contentSource: BlogSource = {
  getPosts,
  getSlugs: async () =>
    process.env.NODE_ENV === 'production'
      ? (await getPosts()).map(({ slug }) => slug)
      : reader.collections.posts.list(),
  getPost: async (slug) => {
    const post = await readPost(slug)
    return post?.isDraft && process.env.NODE_ENV === 'production' ? null : post
  },
}
