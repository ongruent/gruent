import { fromMarkdoc } from '../content/fromMarkdoc'
import { reader } from '../content/reader'
import type { DocSection, DocsSource } from './types'

const getSections = async (): Promise<DocSection[]> => {
  const { sections } = await reader.singletons.docsMenu.readOrThrow()
  return Promise.all(
    sections.map(async ({ title, description, articles }) => ({
      title,
      description,
      articles: await Promise.all(
        articles.map(async (slug) => {
          const article = await reader.collections.docs.read(slug)
          if (!article)
            throw new Error(`content/docs-menu.yaml lists “${slug}”, which isn’t in content/docs`)
          return {
            slug,
            title: article.title,
            summary: article.summary,
            isPlanned: article.isPlanned,
          }
        }),
      ),
    })),
  )
}

const getSlugs = async () => {
  // Unfinished articles open in development so they can be previewed
  if (process.env.NODE_ENV !== 'production') return reader.collections.docs.list()
  return (await getSections())
    .flatMap(({ articles }) => articles)
    .filter(({ isPlanned }) => !isPlanned)
    .map(({ slug }) => slug)
}

/** Docs from apps/site/content. Write them at /keystatic while the site runs in development. */
export const contentSource: DocsSource = {
  getSections,
  getSlugs,
  getArticle: async (slug) => {
    if (!(await getSlugs()).includes(slug)) return null
    const article = await reader.collections.docs.read(slug, { resolveLinkedFiles: true })
    if (!article) return null

    return {
      slug,
      title: article.title,
      summary: article.summary,
      isPlanned: article.isPlanned,
      blocks: fromMarkdoc(article.content.node, `docs/${slug}.mdoc`),
    }
  },
}
