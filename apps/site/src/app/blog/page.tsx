import { Button } from '@gruent/libs/frontend/components/core/button'
import { DISCORD_URL } from '@gruent/libs/frontend/util/siteLinks'
import { Metadata } from 'next'
import Link from 'next/link'
import PostDetails from '../../components/PostDetails'
import { Section, SectionHeading } from '../../components/Section'
import { blogSource } from '../../lib/blog'

const title = 'Blog | Gruent'
const description =
  'Guides to building backend software, and updates on how Gruent is coming along.'

export const metadata: Metadata = {
  title,
  description,
  openGraph: {
    type: 'website',
    url: 'https://gruent.io/blog',
    title,
    description,
    images: ['https://gruent.io/img/logos/app-icon-primary.png'],
  },
}

const BlogPage = async () => {
  const [latest, ...earlier] = await blogSource.getPosts()

  return (
    <main className="pt-16">
      <section className="pt-16 pb-20 sm:pt-24 sm:pb-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h1 className="max-w-4xl text-[2.625rem] leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl lg:text-7xl">
            The Gruent blog
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            {description}
          </p>
          {latest ? (
            <article className="relative mt-14 grid overflow-hidden rounded-xl border bg-card transition-shadow hover:shadow-md lg:grid-cols-[3fr_2fr]">
              {latest.cover && (
                <img
                  src={latest.cover.src}
                  alt={latest.cover.alt}
                  className="aspect-[7/5] size-full border-b object-cover lg:border-r lg:border-b-0"
                />
              )}
              <div className="flex flex-col justify-center p-6 sm:p-8">
                <PostDetails post={latest} />
                <h2 className="mt-4 text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
                  <Link href={`/blog/${latest.slug}`} className="after:absolute after:inset-0">
                    {latest.title}
                  </Link>
                </h2>
                <p className="mt-4 text-lg text-pretty text-muted-foreground">{latest.summary}</p>
              </div>
            </article>
          ) : (
            <p className="mt-14 text-lg">No posts yet. Check back soon.</p>
          )}
        </div>
      </section>

      {earlier.length > 0 && (
        <Section className="border-t bg-sidebar">
          <SectionHeading>Earlier posts</SectionHeading>
          <ul className="mt-12 border-t">
            {earlier.map((post) => (
              <li
                key={post.slug}
                className="grid gap-x-8 gap-y-3 border-b py-8 md:grid-cols-[2fr_5fr] lg:gap-x-16"
              >
                <PostDetails post={post} />
                <div>
                  <h3 className="text-2xl font-bold text-balance">
                    <Link
                      href={`/blog/${post.slug}`}
                      className="decoration-gray-400 underline-offset-4 hover:underline"
                    >
                      {post.title}
                    </Link>
                  </h3>
                  <p className="mt-2 text-pretty text-muted-foreground">{post.summary}</p>
                </div>
              </li>
            ))}
          </ul>
        </Section>
      )}

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            What should we write about next?
          </h2>
          <p className="mt-5 max-w-xl text-lg text-pretty text-gray-300">
            Tell us on Discord what you’re building or where you’re stuck.
          </p>
          <Button size="lg" variant="secondary" className="mt-8" asChild>
            <a href={DISCORD_URL}>Join the Discord</a>
          </Button>
        </div>
      </section>
    </main>
  )
}

export default BlogPage
