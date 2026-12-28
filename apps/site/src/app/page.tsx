import { Button } from '@gruent/libs/frontend/components/core/button'
import OpenModalButton from '@gruent/libs/frontend/components/OpenModalButton'
import { APP_URL, DISCORD_URL, GITHUB_URL } from '@gruent/libs/frontend/util/siteLinks'
import { cn } from 'cn'
import { Metadata } from 'next'
import type { ReactNode } from 'react'
import AiExamples from '../components/AiExamples'
import ExampleChannel from '../components/ExampleChannel'
import { ChannelPanel, ConnectionPanel, ModelPanel } from '../components/ProductPanels'
import RunsCalculator from '../components/RunsCalculator'
import RunTimeline from '../components/RunTimeline'

const title = 'Gruent | Connect two systems without building a third'
const description =
  'Gruent is an open-core platform for building backend software visually. Security, scaling and monitoring are built in, and you pay for resources instead of runs.'

export const metadata: Metadata = {
  title,
  description,
  openGraph: {
    type: 'website',
    url: 'https://gruent.io',
    title,
    description,
    images: ['https://gruent.io/img/logos/app-icon-primary.png'],
  },
}

/** What people usually have to learn and set up, and what a channel does without it. */
const DEFAULTS = [
  {
    name: 'Security',
    usual: 'Normally you’d set up a secret store, safe queries and log filtering.',
    gruent:
      'Passwords stay in a vault. Values reach your database as parameters, never as SQL. Fields you mark as sensitive are redacted from logs.',
  },
  {
    name: 'Scalability',
    usual: 'Normally you’d work out limits and what to do with the overflow.',
    gruent:
      'Choose how many runs can happen at once. When a spike goes past that, extra requests are told to try again later, so the channel stays up.',
  },
  {
    name: 'Performance',
    usual: 'Normally you’d keep servers warm and write your own load tests.',
    gruent:
      'Each channel has its own worker, already running when work arrives. Load testing is built in, so you can check before you ship.',
  },
  {
    name: 'Availability',
    usual: 'Normally you’d write restart rules and time your deploys.',
    gruent:
      'A worker that crashes is started again. When you publish a new version, runs already in progress get to finish.',
  },
  {
    name: 'Monitoring',
    usual: 'Normally you’d collect logs and add tracing to your code.',
    gruent: 'Every run has its own trace and logs. Open one to see which step failed and why.',
  },
]

const GOOD_FITS = [
  'APIs that check, reshape and store data',
  'Keeping two or more systems in sync',
  'Reacting to events, messages and sensors',
  'Jobs that run on a schedule',
]

const POOR_FITS = [
  'Game engines and graphics',
  'Drivers and other low-level code',
  'Your product’s own interface',
]

/** The input schedules a channel test can run, as rate over time. */
const TEST_SCHEDULES = [
  { name: 'Constant', d: 'M0 48 V12 H96 V48' },
  { name: 'Linear', d: 'M0 48 L96 8' },
  { name: 'Slow start', d: 'M0 48 Q48 48 96 8' },
  { name: 'Fast start', d: 'M0 48 Q48 8 96 8' },
]

const Section = ({ children, className }: { children: ReactNode; className?: string }) => (
  <section className={cn('py-20 sm:py-28', className)}>
    <div className="mx-auto max-w-6xl px-5 sm:px-8">{children}</div>
  </section>
)

const SectionHeading = ({ children }: { children: ReactNode }) => (
  <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-4xl">
    {children}
  </h2>
)

const HomePage = () => {
  return (
    <main className="pt-16">
      <section className="pt-16 pb-20 sm:pt-24 sm:pb-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h1 className="max-w-4xl text-[2.625rem] leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl lg:text-7xl">
            Connect two systems without building a third
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            Gruent is an open-core platform for building backend software visually. Draw the
            steps, write code where you need it, and get security, scaling and monitoring without
            setting them up.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <Button size="lg" asChild>
              <a href={APP_URL}>Create an account</a>
            </Button>
            <Button size="lg" variant="outline" asChild>
              <a href={GITHUB_URL}>View the code on GitHub</a>
            </Button>
          </div>
          <p className="mt-4 text-sm text-muted-foreground">
            Gruent is pre-alpha. We’re building it in the open, and some of what’s on this page is
            still in progress.
          </p>
          <div className="mt-14">
            <ExampleChannel />
          </div>
        </div>
      </section>

      <Section className="border-t bg-sidebar">
        <SectionHeading>Connecting with clarity</SectionHeading>
        <div className="mt-12 grid gap-12 md:grid-cols-3 md:gap-8">
          <div className="flex flex-col">
            <div className="md:h-60">
              <ConnectionPanel />
            </div>
            <h3 className="mt-6 text-2xl font-bold">Connections</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              A connection is a system you work with, such as a database, API, message queue, or a physical device.
              Set it up once and use it in any channel.
            </p>
          </div>
          <div className="flex flex-col">
            <div className="md:h-60">
              <ModelPanel />
            </div>
            <h3 className="mt-6 text-2xl font-bold">Models</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              A model describes your data: its fields, their types and which ones are sensitive.
              Gruent uses it to catch mistakes before you publish.
            </p>
          </div>
          <div className="flex flex-col">
            <div className="md:h-60">
              <ChannelPanel />
            </div>
            <h3 className="mt-6 text-2xl font-bold">Channels</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              A channel is what happens to the data. Select a trigger and set up steps to check,
              modify, and use the inputs like a program would. Publish it and it’s live.
            </p>
          </div>
        </div>
      </Section>

      <Section className="border-t">
        <SectionHeading>The hard parts of a backend, already done</SectionHeading>
        <p className="mt-5 max-w-2xl text-lg text-pretty text-muted-foreground">
          Running software in production usually takes years of specialist knowledge. In Gruent,
          these are the defaults for every channel.
        </p>
        <dl className="mt-12 border-t">
          {DEFAULTS.map(({ name, usual, gruent }) => (
            <div
              key={name}
              className="grid gap-x-8 gap-y-2 border-b py-7 md:grid-cols-[2fr_5fr] lg:gap-x-16"
            >
              <dt className="font-title text-2xl font-bold">{name}</dt>
              <dd>
                <p className="text-lg text-pretty text-foreground">{gruent}</p>
                <p className="mt-2 text-muted-foreground">{usual}</p>
              </dd>
            </div>
          ))}
        </dl>
      </Section>

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            Pay for resources, not runs
          </h2>
          <p className="mt-5 max-w-2xl text-lg text-pretty text-gray-300">
            Workflow tools often charge by how much your automations run. With Gruent, you choose
            how much memory a channel gets and how many runs it can handle at once. How often it
            runs is up to you.
          </p>
          <div className="mt-12">
            <RunsCalculator />
          </div>
          <p className="mt-6 max-w-2xl text-sm text-pretty text-gray-300">
            Bigger data or slower steps may need more memory or more runs at once. Cloud prices
            aren’t set yet. If you host Gruent yourself, you only pay for your own servers.
          </p>
        </div>
      </section>

      <Section className="bg-sidebar">
        <SectionHeading>Built for speed, not just background jobs</SectionHeading>
        <p className="mt-5 max-w-2xl text-lg text-pretty text-muted-foreground">
          Gruent is designed to sit in the middle of live systems. Run it on your own network, close
          to your machines and databases, and it can take part in realtime work too.
        </p>
        <div className="mt-12 grid gap-6 lg:grid-cols-2">
          <div className="rounded-xl border bg-card p-6 sm:p-8">
            <h3 className="text-xl font-bold">Runs don’t wait in line</h3>
            <p className="mt-2 mb-8 text-pretty text-muted-foreground">
              A channel handles many runs at the same time, and branches within a run work side by
              side. One slow step doesn’t hold up everything else.
            </p>
            <RunTimeline />
          </div>
          <div className="rounded-xl border bg-card p-6 sm:p-8">
            <h3 className="text-xl font-bold">Test at the rate you expect</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              Send a channel generated traffic and choose how it builds. The report shows what was
              accepted, what was rejected and how long it took.
            </p>
            <div className="mt-8 grid grid-cols-2 gap-x-8 gap-y-7">
              {TEST_SCHEDULES.map(({ name, d }) => (
                <figure key={name}>
                  <svg
                    aria-hidden
                    viewBox="-2 0 100 50"
                    className="w-full border-b border-gray-300"
                    fill="none"
                  >
                    <path d={d} strokeWidth="2" className="stroke-foreground" />
                  </svg>
                  <figcaption className="mt-2 text-sm text-muted-foreground">{name}</figcaption>
                </figure>
              ))}
            </div>
          </div>
        </div>
      </Section>

      <Section className="border-t">
        <SectionHeading>Say what you need, then edit what you get</SectionHeading>
        <p className="mt-5 mb-12 max-w-2xl text-lg text-pretty text-muted-foreground">
          We’re building AI into every part of Gruent. It writes ordinary channels, models and
          steps, so you can open them, change them and see how they work.
        </p>
        <AiExamples />
      </Section>

      <Section className="border-t bg-sidebar">
        <div className="grid gap-12 lg:grid-cols-2 lg:gap-16">
          <div>
            <SectionHeading>Some ideas don’t need to become a whole product</SectionHeading>
            <p className="mt-5 text-lg text-pretty text-muted-foreground">
              Integrations often become their own product with a dedicated team. Gruent exists to offload that burden so your team can focus on your mission instead of supporting software.
            </p>
          </div>
          <div className="grid gap-10 sm:grid-cols-2">
            <div>
              <h3 className="text-xl font-bold">Build it with Gruent</h3>
              <ul className="mt-4 flex flex-col gap-3">
                {GOOD_FITS.map((fit) => (
                  <li key={fit}>{fit}</li>
                ))}
              </ul>
            </div>
            <div>
              <h3 className="text-xl font-bold">Write it yourself</h3>
              <ul className="mt-4 flex flex-col gap-3 text-muted-foreground">
                {POOR_FITS.map((fit) => (
                  <li key={fit}>{fit}</li>
                ))}
              </ul>
              <p className="mt-4 text-pretty">Then use Gruent to connect it to everything else.</p>
            </div>
          </div>
        </div>
      </Section>

      <Section className="border-t">
        <SectionHeading>Run it wherever it makes sense</SectionHeading>
        <div className="mt-12 grid gap-6 md:grid-cols-2">
          <div className="flex flex-col rounded-xl border p-6 sm:p-8">
            <h3 className="text-2xl font-bold tracking-tight">Our cloud</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              The quickest way to get something running, and the right choice for most projects.
            </p>
            <ul className="mt-6 mb-8 flex flex-col gap-3">
              <li>Nothing to install or maintain</li>
              <li>Designed for high availability, with SLAs planned</li>
              <li>Managed databases and message queues planned as add-ons</li>
            </ul>
            <Button size="lg" className="mt-auto w-fit" asChild>
              <a href={APP_URL}>Create an account</a>
            </Button>
          </div>
          <div className="flex flex-col rounded-xl border p-6 sm:p-8">
            <h3 className="text-2xl font-bold tracking-tight">Your servers</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              The same platform on your own Kubernetes cluster, for when you need full control.
            </p>
            <ul className="mt-6 mb-8 flex flex-col gap-3">
              <li>Your data stays on your network</li>
              <li>Works with systems that aren’t on the internet</li>
              <li>Local network speed between your systems</li>
            </ul>
            <Button size="lg" variant="outline" className="mt-auto w-fit" asChild>
              <a href={GITHUB_URL}>View the code on GitHub</a>
            </Button>
          </div>
        </div>
        <p className="mt-8 max-w-2xl text-pretty text-muted-foreground">
          <span className="font-medium text-foreground">Next, your devices.</span> We’re planning an
          embedded version of the runtime, so a channel can run on the hardware itself.
        </p>
      </Section>

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            What would you connect first?
          </h2>
          <p className="mt-5 max-w-xl text-lg text-pretty text-gray-300">
            Tell us on Discord and help shape what we build. Or leave your email, and we’ll let you
            know when Gruent is ready to try.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <Button size="lg" variant="secondary" asChild>
              <a href={DISCORD_URL}>Join the Discord</a>
            </Button>
            <OpenModalButton
              modalId="betaSignup"
              size="lg"
              variant="outline"
              className="border-gray-600 bg-transparent hover:bg-gray-800 hover:text-white"
            >
              Get launch updates
            </OpenModalButton>
          </div>
        </div>
      </section>
    </main>
  )
}

export default HomePage
