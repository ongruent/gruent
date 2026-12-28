import { getReadingMinutes } from '../content/blocks'
import { chooseADatabase } from './posts/chooseADatabase'
import { startWithPostgres } from './posts/startWithPostgres'
import type { BlogSource, Post } from './types'

/** Posts kept in memory until the content system is ready. */
const POSTS: Post[] = [
  {
    // The longer original of the post below. Publish one or the other.
    slug: 'how-to-choose-a-database-for-your-next-project',
    title: 'How to choose a database for your next project',
    summary: 'The main types of databases, where to host them, and how to pick one that fits.',
    publishedAt: '2026-12-28',
    author: { name: 'Michael Warner' },
    category: 'Guide',
    cover: {
      src: '/img/blog/how-to-choose-a-database-for-your-next-project/cover.webp',
      alt: 'Logos of popular databases around a database icon',
    },
    readingMinutes: getReadingMinutes(chooseADatabase),
    isDraft: true,
    blocks: chooseADatabase,
  },
  {
    slug: 'which-database-should-you-use',
    title: 'Which database should you use? Start with Postgres',
    summary: 'A simple default, the reasons to pick something else, and where to run it.',
    publishedAt: '2026-12-28',
    author: { name: 'Michael Warner' },
    category: 'Guide',
    cover: {
      src: '/img/blog/how-to-choose-a-database-for-your-next-project/cover.webp',
      alt: 'Logos of popular databases around a database icon',
    },
    readingMinutes: getReadingMinutes(startWithPostgres),
    blocks: startWithPostgres,
  },
]

export const sampleSource: BlogSource = {
  getPosts: async () =>
    POSTS.filter(({ isDraft }) => !isDraft)
      .map(({ blocks: _blocks, ...summary }) => summary)
      .sort((a, b) => b.publishedAt.localeCompare(a.publishedAt)),
  getPost: async (slug) => {
    const post = POSTS.find((p) => p.slug === slug)
    if (!post || (post.isDraft && process.env.NODE_ENV === 'production')) return null
    return post
  },
}
