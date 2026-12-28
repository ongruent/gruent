import { Button } from '@gruent/libs/frontend/components/core/button'
import { ChevronDownIcon } from 'lucide-react'
import { Metadata } from 'next'
import Link from 'next/link'
import { notFound } from 'next/navigation'
import ContentBlocks from '../../../components/ContentBlocks'
import OnThisPage from '../../../components/OnThisPage'
import PostDetails from '../../../components/PostDetails'
import { blogSource } from '../../../lib/blog'
import { getHeadings } from '../../../lib/content/blocks'

type PostPageProps = { params: Promise<{ slug: string }> }

// The content files aren't deployed, so every page has to be built ahead of time
export const dynamicParams = false

export const generateStaticParams = async () =>
  (await blogSource.getSlugs()).map((slug) => ({ slug }))

export const generateMetadata = async ({ params }: PostPageProps): Promise<Metadata> => {
  const { slug } = await params
  const post = await blogSource.getPost(slug)
  if (!post) return {}

  // Link previews can't show SVG covers
  const hasPreviewCover = post.cover && !post.cover.src.endsWith('.svg')
  return {
    title: `${post.title} | Gruent Blog`,
    description: post.summary,
    openGraph: {
      type: 'article',
      url: `https://gruent.io/blog/${slug}`,
      title: post.title,
      description: post.summary,
      publishedTime: post.publishedAt,
      images: [
        new URL(
          hasPreviewCover && post.cover ? post.cover.src : '/img/logos/app-icon-primary.png',
          'https://gruent.io',
        ),
      ],
    },
  }
}

const PostPage = async ({ params }: PostPageProps) => {
  const { slug } = await params
  const post = await blogSource.getPost(slug)
  if (!post) notFound()

  const headings = getHeadings(post.blocks)

  return (
    <main className="mx-auto max-w-6xl px-5 pt-16 sm:px-8">
      <article className="pt-10 sm:pt-16">
        <Link
          href="/blog"
          className="text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          All posts
        </Link>
        <h1 className="mt-6 max-w-4xl text-4xl leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl">
          {post.title}
        </h1>
        <p className="mt-5 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
          {post.summary}
        </p>
        <div className="mt-8 flex flex-wrap items-center gap-x-4 gap-y-2">
          <p className="flex items-center gap-2.5 text-sm font-medium text-foreground">
            {post.author.imageUrl && (
              <img src={post.author.imageUrl} alt="" className="size-8 rounded-full object-cover" />
            )}
            By {post.author.name}
          </p>
          <PostDetails post={post} />
        </div>

        <div className="grid grid-cols-[minmax(0,1fr)] lg:grid-cols-[minmax(0,42rem)_14rem] lg:justify-between lg:gap-12">
          <div className="pt-8 pb-20 sm:pb-28 lg:pt-10">
            {post.cover && (
              <img
                src={post.cover.src}
                alt={post.cover.alt}
                className="mb-8 w-full rounded-xl border"
              />
            )}
            {headings.length > 1 && (
              <details className="group mb-8 rounded-lg border bg-card lg:hidden">
                <summary className="flex h-10 cursor-pointer list-none items-center justify-between px-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
                  On this page
                  <ChevronDownIcon className="size-4 transition-transform group-open:rotate-180" />
                </summary>
                <ul className="flex flex-col border-t p-3 text-sm">
                  {headings.map(({ id, text, level }) => (
                    <li key={id} className={level === 3 ? 'pl-4' : undefined}>
                      <a href={`#${id}`} className="block py-1.5 text-gray-700">
                        {text}
                      </a>
                    </li>
                  ))}
                </ul>
              </details>
            )}
            <div className="text-lg">
              <ContentBlocks blocks={post.blocks} />
            </div>
            <aside className="mt-16 rounded-xl border bg-card p-6 sm:p-8">
              <h2 className="text-2xl font-bold tracking-tight">Put your data to work</h2>
              <p className="mt-2 mb-6 text-pretty text-muted-foreground">
                Gruent connects your databases, APIs and devices without a new backend to maintain.
                Your first channel takes two steps.
              </p>
              <Button size="lg" asChild>
                <Link href="/docs/your-first-channel">Build your first channel</Link>
              </Button>
            </aside>
          </div>
          <aside className="hidden lg:block">
            {headings.length > 1 && (
              <div className="sticky top-0 max-h-screen overflow-y-auto py-12 [scrollbar-width:none]">
                <OnThisPage headings={headings} />
              </div>
            )}
          </aside>
        </div>
      </article>
    </main>
  )
}

export default PostPage
