import { Button } from '@gruent/libs/frontend/components/core/button'
import { DISCORD_URL } from '@gruent/libs/frontend/util/siteLinks'
import { Metadata } from 'next'
import Link from 'next/link'
import { DocsSearchButton } from '../../components/DocsSearch'
import { ChannelPanel } from '../../components/ProductPanels'
import { Section, SectionHeading } from '../../components/Section'
import { docsSource } from '../../lib/docs'

const title = 'Docs | Gruent'
const description =
  'Learn how to build with Gruent: set up connections and models, publish your first channel, and run it anywhere.'

export const metadata: Metadata = {
  title,
  description,
  openGraph: {
    type: 'website',
    url: 'https://gruent.io/docs',
    title,
    description,
    images: ['https://gruent.io/img/logos/app-icon-primary.png'],
  },
}

const DocsPage = async () => {
  const sections = await docsSource.getSections()

  return (
    <main className="pt-16">
      <section className="pt-16 pb-20 sm:pt-24 sm:pb-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h1 className="max-w-4xl text-[2.625rem] leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl lg:text-7xl">
            Learn to build with Gruent
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            Start with a small channel, then look up the rest as you need it.
          </p>
          <DocsSearchButton className="mt-8 h-12 max-w-xl px-4 text-base" />
          <p className="mt-4 max-w-xl text-sm text-pretty text-muted-foreground">
            Gruent is pre-alpha, so these docs are an early draft. Articles marked “Planned” aren’t
            written yet.
          </p>

          <div className="mt-14 grid gap-6 md:grid-cols-2">
            <div className="relative flex flex-col rounded-xl border bg-card p-6 transition-shadow hover:shadow-md sm:p-8">
              <h2 className="text-2xl font-bold tracking-tight">
                <Link href="/docs/your-first-channel" className="after:absolute after:inset-0">
                  Build your first channel
                </Link>
              </h2>
              <p className="mt-2 mb-8 text-pretty text-muted-foreground">
                Two steps, no connections. Publish it and see each run.
              </p>
              <div className="mt-auto">
                <ChannelPanel
                  title="My first channel"
                  steps={[
                    { name: 'Every minute', category: 'source' },
                    { name: 'Write to the log', category: 'action' },
                  ]}
                />
              </div>
            </div>
            <div className="relative flex flex-col rounded-xl border bg-card p-6 transition-shadow hover:shadow-md sm:p-8">
              <h2 className="text-2xl font-bold tracking-tight">
                <Link href="/docs/run-locally" className="after:absolute after:inset-0">
                  Run Gruent on your computer
                </Link>
              </h2>
              <p className="mt-2 mb-8 text-pretty text-muted-foreground">
                Get the code and start the whole platform with one command.
              </p>
              <pre className="mt-auto flex min-h-40 flex-col justify-center overflow-x-auto rounded-xl bg-primary p-5 font-mono text-sm leading-7 text-primary-foreground">
                {'pnpm install\npnpm nx start platform'}
              </pre>
            </div>
          </div>
        </div>
      </section>

      <Section className="border-t bg-sidebar">
        <SectionHeading>All articles</SectionHeading>
        <div className="mt-12 border-t">
          {sections.map((section) => (
            <section
              key={section.title}
              className="grid gap-x-8 gap-y-6 border-b py-10 md:grid-cols-[2fr_5fr] lg:gap-x-16"
            >
              <div>
                <h3 className="text-2xl font-bold">{section.title}</h3>
                <p className="mt-2 text-pretty text-muted-foreground">{section.description}</p>
              </div>
              <ul className="grid gap-x-10 gap-y-7 sm:grid-cols-2">
                {section.articles.map(({ slug, title, summary, isPlanned }) => (
                  <li key={slug}>
                    {isPlanned ? (
                      <p className="font-medium text-muted-foreground">
                        {title} <span className="ml-1 text-sm font-normal">Planned</span>
                      </p>
                    ) : (
                      <Link
                        href={`/docs/${slug}`}
                        className="font-medium underline decoration-gray-400 underline-offset-4 hover:decoration-foreground"
                      >
                        {title}
                      </Link>
                    )}
                    <p className="mt-1 text-pretty text-muted-foreground">{summary}</p>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </Section>

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            Can’t find what you need?
          </h2>
          <p className="mt-5 max-w-xl text-lg text-pretty text-gray-300">
            Ask on Discord. Your question helps us decide what to write next.
          </p>
          <Button size="lg" variant="secondary" className="mt-8" asChild>
            <a href={DISCORD_URL}>Join the Discord</a>
          </Button>
        </div>
      </section>
    </main>
  )
}

export default DocsPage
