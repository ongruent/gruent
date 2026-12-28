import { getReadingMinutes } from '../content/blocks'
import { chooseADatabase } from './posts/chooseADatabase'
import type { BlogSource, Post } from './types'

/** Posts kept in memory until the content system is ready. */
const POSTS: Post[] = [
  {
    slug: 'how-to-choose-a-database-for-your-next-project',
    title: 'How to choose a database for your next project',
    summary: 'The main types of databases, where to host them, and how to pick one that fits.',
    publishedAt: '2026-12-28',
    author: { name: 'Gruent' },
    category: 'Guide',
    cover: {
      src: '/img/blog/how-to-choose-a-database-for-your-next-project/cover.webp',
      alt: 'Logos of popular databases around a database icon',
    },
    readingMinutes: getReadingMinutes(chooseADatabase),
    blocks: chooseADatabase,
  },
]

export const sampleSource: BlogSource = {
  getPosts: async () =>
    POSTS.map(({ blocks: _blocks, ...summary }) => summary).sort((a, b) =>
      b.publishedAt.localeCompare(a.publishedAt),
    ),
  getPost: async (slug) => POSTS.find((post) => post.slug === slug) ?? null,
}
