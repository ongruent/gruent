import { Button } from '@gruent/libs/frontend/components/core/button'
import OpenModalButton from '@gruent/libs/frontend/components/OpenModalButton'
import { APP_URL, DISCORD_URL, GITHUB_URL } from '@gruent/libs/frontend/util/siteLinks'
import { Metadata } from 'next'
import ConcurrencyEstimator from '../../components/ConcurrencyEstimator'
import RunsCalculator from '../../components/RunsCalculator'
import { Section, SectionHeading } from '../../components/Section'

const title = 'Pricing | Gruent'
const description =
  'Pay for the resources a channel needs, not how often it runs. Use Gruent’s cloud, or host it yourself and only pay for your own servers.'

export const metadata: Metadata = {
  title,
  description,
  openGraph: {
    type: 'website',
    url: 'https://gruent.io/pricing',
    title,
    description,
    images: ['https://gruent.io/img/logos/app-icon-primary.png'],
  },
}

const COSTS = [
  { name: 'Memory', price: 'Paid', detail: 'The amount you set aside for each channel.' },
  { name: 'Runs at once', price: 'Paid', detail: 'The most a channel can handle at one time.' },
  { name: 'Total runs', price: 'Not counted', detail: 'A channel can run as often as you need.' },
  {
    name: 'Steps',
    price: 'Not counted',
    detail: 'Splitting work into more steps isn’t penalized.',
  },
  {
    name: 'Connections, models and secrets',
    price: 'Included',
    detail: 'Set them up once and use them in any channel.',
  },
  { name: 'Team members', price: 'Included', detail: 'Invite the people you build with.' },
  {
    name: 'Data transfer',
    price: 'Paid',
    detail: 'We’ll publish this with the rest of the cloud prices.',
  },
  {
    name: 'Managed databases and queues',
    price: 'Paid add-on',
    detail: 'Optional. You can always connect your own.',
  },
]

const QUESTIONS = [
  {
    question: 'What happens when a channel gets busier than I planned?',
    answer:
      'It keeps working up to the limit you set. Past that, extra web requests are told to try again later and scheduled runs are skipped. Your bill doesn’t grow with the traffic.',
  },
  {
    question: 'Do I pay while a channel is quiet?',
    answer:
      'Yes. Each channel’s worker stays running with its memory reserved, so it’s ready when work arrives. The cost is the same on a quiet day and a busy one.',
  },
  {
    question: 'Can I change a channel’s resources later?',
    answer: 'Yes. Change its memory or its limit on runs at once, then publish it again.',
  },
  {
    question: 'When will cloud prices be ready?',
    answer:
      'Before the cloud opens to everyone. Gruent is still pre-alpha, and we’d rather set prices once we know what channels cost to run.',
  },
]

const PricingPage = () => {
  return (
    <main className="pt-16">
      <section className="pt-16 pb-20 sm:pt-24 sm:pb-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h1 className="max-w-4xl text-[2.625rem] leading-[1.05] font-extrabold tracking-tight text-balance sm:text-6xl lg:text-7xl">
            Pay for resources, not runs
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-pretty text-muted-foreground sm:text-xl">
            Choose how much memory a channel gets and how many runs it can handle at once. That sets
            the cost, however often it runs.
          </p>
          <div className="mt-14 grid gap-6 md:grid-cols-2">
            <div className="flex flex-col rounded-xl border bg-card p-6 sm:p-8">
              <h2 className="text-2xl font-bold tracking-tight">Our cloud</h2>
              <p className="mt-6 font-title text-4xl font-extrabold tracking-tight text-foreground">
                Prices coming soon
              </p>
              <p className="mt-2 text-pretty text-muted-foreground">
                Based on the resources you choose for each channel.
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
            <div className="flex flex-col rounded-xl border bg-card p-6 sm:p-8">
              <h2 className="text-2xl font-bold tracking-tight">Your servers</h2>
              <p className="mt-6 font-title text-4xl font-extrabold tracking-tight text-foreground">
                Free
              </p>
              <p className="mt-2 text-pretty text-muted-foreground">
                You only pay for the servers you run it on.
              </p>
              <ul className="mt-6 mb-8 flex flex-col gap-3">
                <li>Runs on your own Kubernetes cluster</li>
                <li>Your data stays on your network</li>
                <li>Works with systems that aren’t on the internet</li>
              </ul>
              <Button size="lg" variant="outline" className="mt-auto w-fit" asChild>
                <a href={GITHUB_URL}>View the code on GitHub</a>
              </Button>
            </div>
          </div>
        </div>
      </section>

      <Section className="border-t bg-sidebar">
        <SectionHeading>What you pay for in the cloud</SectionHeading>
        <dl className="mt-12 border-t">
          {COSTS.map(({ name, price, detail }) => (
            <div
              key={name}
              className="grid grid-cols-[1fr_auto] gap-x-6 gap-y-1 border-b py-5 md:grid-cols-[2fr_3fr_1fr] md:items-baseline lg:gap-x-16"
            >
              <dt className="font-title text-xl font-bold">{name}</dt>
              <dd className="font-medium md:order-last md:text-right">{price}</dd>
              <dd className="col-span-2 text-pretty text-muted-foreground md:col-span-1">
                {detail}
              </dd>
            </div>
          ))}
        </dl>
      </Section>

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            Growing shouldn’t mean a bigger bill every time
          </h2>
          <p className="mt-5 max-w-2xl text-lg text-pretty text-gray-300">
            Workflow tools often charge by how much your automations run. Move the slider to see
            what each one would count.
          </p>
          <div className="mt-12">
            <RunsCalculator />
          </div>
          <p className="mt-6 max-w-2xl text-sm text-pretty text-gray-300">
            This compares what’s counted, not prices. Bigger data or slower steps may need more
            memory or more runs at once. You can host n8n yourself without an execution limit.
          </p>
        </div>
      </section>

      <Section>
        <SectionHeading>How many runs at once do you need?</SectionHeading>
        <p className="mt-5 mb-12 max-w-2xl text-lg text-pretty text-muted-foreground">
          Usually fewer than you’d think. When runs finish quickly, a small limit can handle a lot
          of traffic.
        </p>
        <ConcurrencyEstimator />
        <p className="mt-6 max-w-2xl text-pretty text-muted-foreground">
          Leave some room above the average for spikes. A load test will show you whether the limit
          holds.
        </p>
      </Section>

      <Section className="border-t bg-sidebar">
        <SectionHeading>Pricing questions</SectionHeading>
        <dl className="mt-12 grid gap-x-16 gap-y-10 md:grid-cols-2">
          {QUESTIONS.map(({ question, answer }) => (
            <div key={question}>
              <dt className="font-title text-xl font-bold text-balance">{question}</dt>
              <dd className="mt-2 text-pretty text-muted-foreground">{answer}</dd>
            </div>
          ))}
        </dl>
      </Section>

      <section className="bg-primary py-20 text-primary-foreground sm:py-28">
        <div className="mx-auto max-w-6xl px-5 sm:px-8">
          <h2 className="max-w-2xl text-3xl font-extrabold tracking-tight text-balance sm:text-5xl">
            Know when prices are ready
          </h2>
          <p className="mt-5 max-w-xl text-lg text-pretty text-gray-300">
            Leave your email and we’ll send launch updates. Or tell us on Discord what you’d run and
            what would feel fair.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <OpenModalButton modalId="betaSignup" size="lg" variant="secondary">
              Get launch updates
            </OpenModalButton>
            <Button
              size="lg"
              variant="outline"
              className="border-gray-600 bg-transparent hover:bg-gray-800 hover:text-white"
              asChild
            >
              <a href={DISCORD_URL}>Join the Discord</a>
            </Button>
          </div>
        </div>
      </section>
    </main>
  )
}

export default PricingPage
