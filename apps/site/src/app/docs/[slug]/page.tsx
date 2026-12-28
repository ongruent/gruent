import { DISCORD_URL } from '@gruent/libs/frontend/util/siteLinks'
import { cn } from 'cn'
import { ChevronDownIcon } from 'lucide-react'
import { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'
import ContentBlocks from '../../../components/ContentBlocks'
import DocsNav from '../../../components/DocsNav'
import { DocsSearchButton } from '../../../components/DocsSearch'
import OnThisPage from '../../../components/OnThisPage'
import { getHeadings } from '../../../lib/content/blocks'
import { docsSource } from '../../../lib/docs'

type DocPageProps = { params: Promise<{ slug: string }> }

export const generateStaticParams = async () => {
  const sections = await docsSource.getSections()
  return sections
    .flatMap(({ articles }) => articles)
    .filter(({ isPlanned }) => !isPlanned)
    .map(({ slug }) => ({ slug }))
}

export const generateMetadata = async ({ params }: DocPageProps): Promise<Metadata> => {
  const { slug } = await params
  const article = await docsSource.getArticle(slug)
  if (!article) return {}

  const title = `${article.title} | Gruent Docs`
  return {
    title,
    description: article.summary,
    openGraph: {
      type: 'article',
      url: `https://gruent.io/docs/${slug}`,
      title,
      description: article.summary,
      images: ['https://gruent.io/img/logos/app-icon-primary.png'],
    },
  }
}

const DocPage = async ({ params }: DocPageProps) => {
  const { slug } = await params
  const [article, sections] = await Promise.all([
    docsSource.getArticle(slug),
    docsSource.getSections(),
  ])
  if (!article) notFound()

  const headings = getHeadings(article.blocks)
  const section = sections.find(({ articles }) => articles.some((a) => a.slug === slug))
  const readable = sections.flatMap(({ articles }) => articles).filter((a) => !a.isPlanned)
  const position = readable.findIndex((a) => a.slug === slug)
  const previous = readable[position - 1]
  const next = readable[position + 1]

  return (
    <div className="mx-auto max-w-6xl px-5 pt-16 sm:px-8">
      <div className="grid grid-cols-[minmax(0,1fr)] lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-12 xl:grid-cols-[14rem_minmax(0,1fr)_11rem]">
        <aside className="hidden lg:block">
          <div className="sticky top-0 max-h-screen overflow-y-auto py-10 [scrollbar-width:none]">
            <DocsSearchButton className="mb-8" />
            <DocsNav sections={sections} current={slug} />
          </div>
        </aside>

        <div className="mt-6 flex flex-col gap-3 lg:hidden">
          <DocsSearchButton />
          {/* The key closes the menu when another article opens */}
          <details key={slug} className="group rounded-lg border bg-card">
            <summary className="flex h-10 cursor-pointer list-none items-center justify-between px-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
              All articles
              <ChevronDownIcon className="size-4 transition-transform group-open:rotate-180" />
            </summary>
            <div className="border-t py-4">
              <DocsNav sections={sections} current={slug} />
            </div>
          </details>
        </div>

        <main className="max-w-2xl py-10 pb-20 lg:pb-28">
          <article>
            {section && <p className="text-sm text-muted-foreground">{section.title}</p>}
            <h1 className="mt-2 text-4xl font-extrabold tracking-tight text-balance sm:text-5xl">
              {article.title}
            </h1>
            <p className="mt-4 text-lg text-pretty text-muted-foreground">{article.summary}</p>
            <div className="mt-8 border-t pt-4">
              <ContentBlocks blocks={article.blocks} />
            </div>
          </article>

          <p className="mt-16 text-sm text-muted-foreground">
            This is an early draft. If something’s wrong or missing,{' '}
            <a
              href={DISCORD_URL}
              className="text-foreground underline decoration-gray-400 underline-offset-4 hover:decoration-foreground"
            >
              tell us on Discord
            </a>
            .
          </p>
          <nav
            aria-label="Next and previous"
            className="mt-6 grid gap-4 border-t pt-6 sm:grid-cols-2"
          >
            {[
              { label: 'Previous', link: previous },
              { label: 'Next', link: next },
            ].map(
              ({ label, link }) =>
                link && (
                  <Link
                    key={label}
                    href={`/docs/${link.slug}`}
                    className={cn(
                      'rounded-xl border bg-card p-4 transition-shadow hover:shadow-md',
                      label === 'Next' && 'sm:col-start-2 sm:text-right',
                    )}
                  >
                    <span className="block text-sm text-muted-foreground">{label}</span>
                    <span className="mt-0.5 block font-medium">{link.title}</span>
                  </Link>
                ),
            )}
          </nav>
        </main>

        <aside className="hidden xl:block">
          {headings.length > 1 && (
            <div className="sticky top-0 max-h-screen overflow-y-auto py-10">
              <OnThisPage headings={headings} />
            </div>
          )}
        </aside>
      </div>
    </div>
  )
}

export default DocPage
