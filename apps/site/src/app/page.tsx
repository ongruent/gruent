import { Button } from '@gruent/libs/frontend/components/core/button'
import OpenModalButton from '@gruent/libs/frontend/components/OpenModalButton'
import { APP_URL, DISCORD_URL, GITHUB_URL } from '@gruent/libs/frontend/util/siteLinks'
import { cn } from 'cn'
import { Metadata } from 'next'
import type { ReactNode } from 'react'
import ExampleChannel from '../components/ExampleChannel'

const title = 'Gruent | Connect two systems without building a third'
const description =
  'Gruent is an open-source platform for building integrations visually. Draw the steps, write code where you need it, and run it in the cloud or on your own servers.'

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

const COMPARISON = [
  {
    topic: 'Getting started',
    workflow: 'Connect your accounts and go',
    custom: 'Set up a project, a server and a deployment',
    gruent: 'Draw the steps and publish',
  },
  {
    topic: 'When the logic gets odd',
    workflow: 'Work around what the tool allows',
    custom: 'Write whatever you like',
    gruent: 'Write code for that one step',
  },
  {
    topic: 'When something breaks',
    workflow: 'Check the run history',
    custom: 'Hope you added enough logging',
    gruent: 'Open the trace and logs for that run',
  },
  {
    topic: 'As usage grows',
    workflow: 'Hosted plans often charge by the run',
    custom: 'Pay for servers and the time to run them',
    gruent: 'Use our cloud, or self-host with no per-run fee',
  },
]

const AI_TASKS = [
  {
    ask: '“When an order is paid, create an invoice in QuickBooks.”',
    result: 'A channel, with its steps already connected',
  },
  {
    ask: '“Here are the docs for our supplier’s API.”',
    result: 'Models for the data it sends, and a connection to it',
  },
  {
    ask: '“I need a step that talks to our label printer.”',
    result: 'A custom step you can reuse in any channel',
  },
  {
    ask: '“Group these line items by tax rate.”',
    result: 'A script step in JavaScript or Python',
  },
]

/** The input schedules a channel test can run, as rate over time. */
const TEST_SCHEDULES = [
  { name: 'Constant', d: 'M0 48 V12 H96 V48' },
  { name: 'Linear', d: 'M0 48 L96 8' },
  { name: 'Slow start', d: 'M0 48 Q48 48 96 8' },
  { name: 'Fast start', d: 'M0 48 Q48 8 96 8' },
]

const SAFEGUARDS = [
  {
    name: 'Mistakes show up before you publish',
    text: 'You describe your data once as a model. Gruent checks every step against it and points to the field that doesn’t fit.',
  },
  {
    name: 'Every run leaves a trace',
    text: 'See which steps ran, what they logged and where one failed. Fields you mark as sensitive are redacted.',
  },
  {
    name: 'Channels stay out of each other’s way',
    text: 'Each published channel runs in its own worker, with its own memory and concurrency limits.',
  },
  {
    name: 'Secrets stay secret',
    text: 'Passwords and keys live in a vault. Channels refer to them by name and never store the value.',
  },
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
            Gruent is an open-source platform for building integrations visually. Draw the steps,
            write code where you need it, and run it in our cloud or on your own servers.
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
        <SectionHeading>Some ideas don’t need to become a whole product</SectionHeading>
        <p className="mt-5 max-w-2xl text-lg text-pretty text-muted-foreground">
          Sometimes you just want QuickBooks to know about your orders. Workflow tools get you there
          quickly until you outgrow them. Custom code can do anything, once you’ve built and
          deployed it. Gruent sits between the two.
        </p>
        <div role="table" aria-label="Ways to build an integration" className="mt-12">
          <div
            role="row"
            className="hidden border-b pb-3 text-sm font-medium md:grid md:grid-cols-4 md:gap-8"
          >
            <span role="columnheader">
              <span className="sr-only">Topic</span>
            </span>
            <span role="columnheader">Workflow tools</span>
            <span role="columnheader">Custom code</span>
            <span role="columnheader">Gruent</span>
          </div>
          {COMPARISON.map(({ topic, workflow, custom, gruent }) => (
            <div
              key={topic}
              role="row"
              className="grid gap-3 border-b py-6 md:grid-cols-4 md:gap-8 md:py-5"
            >
              <span role="rowheader" className="font-medium">
                {topic}
              </span>
              <span role="cell" className="text-muted-foreground">
                <span className="block text-sm md:hidden">Workflow tools</span>
                {workflow}
              </span>
              <span role="cell" className="text-muted-foreground">
                <span className="block text-sm md:hidden">Custom code</span>
                {custom}
              </span>
              <span role="cell" className="font-medium">
                <span className="block text-sm font-normal text-muted-foreground md:hidden">
                  Gruent
                </span>
                {gruent}
              </span>
            </div>
          ))}
        </div>
      </Section>

      <Section className="border-t">
        <div className="grid gap-12 lg:grid-cols-[2fr_3fr] lg:gap-16">
          <div>
            <SectionHeading>Say what you need, then edit what you get</SectionHeading>
            <p className="mt-5 text-lg text-pretty text-muted-foreground">
              We’re building AI into every part of Gruent. It writes ordinary channels, models and
              steps, so you can open them, change them and see how they work.
            </p>
          </div>
          <ul className="flex flex-col gap-4">
            {AI_TASKS.map(({ ask, result }) => (
              <li key={ask} className="rounded-xl border p-5 sm:p-6">
                <p className="text-lg font-medium text-pretty text-foreground">{ask}</p>
                <p className="mt-1 text-muted-foreground">{result}</p>
              </li>
            ))}
          </ul>
        </div>
      </Section>

      <Section className="border-t bg-sidebar">
        <SectionHeading>Ready for real traffic</SectionHeading>
        <div className="mt-12 grid gap-12 lg:grid-cols-2 lg:gap-16">
          <div className="rounded-xl border bg-card p-6 sm:p-8">
            <h3 className="text-xl font-bold">Test at the rate you expect</h3>
            <p className="mt-2 text-pretty text-muted-foreground">
              Send a channel a burst of generated inputs and choose how the traffic builds. You get
              a saved report of what was accepted, what was rejected and how long it took.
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
          <dl className="flex flex-col justify-between gap-8">
            {SAFEGUARDS.map(({ name, text }) => (
              <div key={name}>
                <dt className="text-lg font-semibold">{name}</dt>
                <dd className="mt-1 text-pretty text-muted-foreground">{text}</dd>
              </div>
            ))}
          </dl>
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
