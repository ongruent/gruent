import type { ContentBlock } from '../content/types'
import type { DocArticle, DocSection, DocsSource } from './types'

/**
 * Sample docs, kept in memory so the pages have something to show until the content system is ready.
 * An article without blocks is planned but not written.
 */
type SampleArticle = { slug: string; title: string; summary: string; blocks?: ContentBlock[] }
type SampleSection = Omit<DocSection, 'articles'> & { articles: SampleArticle[] }

const p = (text: string): ContentBlock => ({ type: 'paragraph', text })
const h2 = (text: string): ContentBlock => ({ type: 'heading', level: 2, text })
const h3 = (text: string): ContentBlock => ({ type: 'heading', level: 3, text })

const SECTIONS: SampleSection[] = [
  {
    id: 'start',
    title: 'Start here',
    description: 'Learn the basics and get something running.',
    articles: [
      {
        slug: 'what-is-gruent',
        title: 'What is Gruent?',
        summary: 'What it does, how the pieces fit together and when to use it.',
        blocks: [
          p(
            'Gruent is a platform for building backend software visually. You draw the steps your data goes through, and Gruent runs them for you.',
          ),
          h2('The three building blocks'),
          p('Everything you make in Gruent uses these:'),
          {
            type: 'list',
            items: [
              '**[Connections](/docs/connections)** are the systems you work with, such as a database or an API.',
              '**[Models](/docs/models)** describe the shape of your data.',
              '**[Channels](/docs/channels)** are what happens to the data, one step at a time.',
            ],
          },
          { type: 'panel', panel: 'channel' },
          h2('What it’s good at'),
          {
            type: 'list',
            items: [
              'APIs that check, reshape and store data',
              'Keeping two or more systems in sync',
              'Reacting to events, messages and sensors',
              'Jobs that run on a schedule',
            ],
          },
          h2('When to use something else'),
          p(
            'Gruent won’t replace a game engine, a driver or your product’s own interface. Write those yourself, then use Gruent to connect them to everything else.',
          ),
        ],
      },
      {
        slug: 'your-first-channel',
        title: 'Build your first channel',
        summary: 'Make a channel that runs on a timer, publish it and see each run.',
        blocks: [
          p(
            'This channel has two steps: a timer that starts it, and a log that records each run. It doesn’t need any connections, so it’s a quick way to see how everything works.',
          ),
          h2('Add the steps'),
          {
            type: 'list',
            ordered: true,
            items: [
              'Create a channel and open it in the editor.',
              'Add a **Timer** source.',
              'Add a **Log** action and connect the timer to it.',
            ],
          },
          h2('Set the timer'),
          p('Timers use cron expressions. This one runs every minute:'),
          { type: 'code', title: 'Timer schedule', code: '* * * * *' },
          h2('Publish it'),
          p(
            'Turn on **Publish**. Gruent checks the channel, then starts a worker for it. When its status says **Published**, it’s live.',
          ),
          h2('Look at the runs'),
          p(
            'Wait a minute, then open the channel’s executions. Each run is listed with its status and logs.',
          ),
          {
            type: 'callout',
            text: 'The channel keeps running until you turn off **Publish**.',
          },
          h2('Next'),
          p(
            'Try [replacing an API](/docs/replace-an-api) with a channel that answers web requests.',
          ),
        ],
      },
      {
        slug: 'run-locally',
        title: 'Run Gruent on your computer',
        summary: 'Start the whole platform locally with one command.',
        blocks: [
          h2('Before you start'),
          p(
            'You need [Docker](https://docs.docker.com/get-started/get-docker/), [kind](https://kind.sigs.k8s.io/) and [pnpm](https://pnpm.io/installation). Channels run on a small Kubernetes cluster that kind creates for you.',
          ),
          h2('Start the platform'),
          p('Get the code and install its packages:'),
          {
            type: 'code',
            title: 'Terminal',
            code: 'git clone https://github.com/ongruent/gruent.git\ncd gruent\npnpm install',
          },
          p('Then start everything:'),
          { type: 'code', title: 'Terminal', code: 'pnpm nx start platform' },
          p('When it finishes, open the hub at `http://localhost:4200`.'),
          h2('Start only part of it'),
          p('Add `--profile` if you don’t need everything.'),
          {
            type: 'table',
            columns: ['Profile', 'What it starts'],
            rows: [
              ['`backend`', 'The cluster, the API and the services they need'],
              ['`frontend`', 'The hub and this website'],
              ['`e2e`', 'The backend and the channel testing service'],
            ],
          },
          h2('Stop it'),
          { type: 'code', title: 'Terminal', code: 'pnpm nx stop platform' },
          p('This deletes the local cluster but keeps your data.'),
        ],
      },
    ],
  },
  {
    id: 'concepts',
    title: 'Core concepts',
    description: 'The pieces every project is made of.',
    articles: [
      {
        slug: 'connections',
        title: 'Connections',
        summary: 'Set up a system once and use it in any channel.',
        blocks: [
          p(
            'A connection is a system you work with, such as a database, an API, a message queue or a physical device. It holds the details Gruent needs to reach that system.',
          ),
          { type: 'panel', panel: 'connection' },
          h2('Use a connection in a channel'),
          p(
            'Steps that talk to another system ask which connection to use. You can use the same connection in as many channels as you like.',
          ),
          h2('Keep passwords safe'),
          p(
            'Save passwords and keys as secrets, then choose the secret by name in the connection. Secrets are stored in a vault, and a channel only reads the ones its connections use.',
          ),
          {
            type: 'callout',
            text: 'If you change a secret, restart the channels that use it. A running channel keeps the old value until then.',
          },
        ],
      },
      {
        slug: 'models',
        title: 'Models',
        summary: 'Describe your data so mistakes are caught early.',
        blocks: [
          p(
            'A model describes your data: its fields, what type each one is, and which ones are required.',
          ),
          { type: 'panel', panel: 'model' },
          h2('What models are for'),
          h3('Catching mistakes'),
          p(
            'Gruent checks your steps against the model before you publish. If a step uses a field that isn’t in the model, publishing stops and tells you which one.',
          ),
          h3('Hiding sensitive data'),
          p(
            'Mark a field as sensitive and its value is removed before the data is written to your logs.',
          ),
          h2('Use a field in a step'),
          p('Refer to a field with `{{input.field}}`. Use dots for fields inside other fields:'),
          { type: 'code', title: 'Example', code: '{{input.customer.email}}' },
        ],
      },
      {
        slug: 'channels',
        title: 'Channels',
        summary: 'How steps connect, and what happens when a channel runs.',
        blocks: [
          p(
            'A channel is what happens to your data. Something starts it, then each step checks the data, changes it or sends it somewhere.',
          ),
          h2('Kinds of steps'),
          {
            type: 'table',
            columns: ['Kind', 'What it does', 'Example'],
            rows: [
              ['Source', 'Starts the channel', 'A web request or a timer'],
              ['Conditional', 'Sends data down one of two paths', 'Is the total above 0?'],
              ['Processing', 'Changes the data', 'Turn an order into an invoice'],
              ['Action', 'Does something with the data', 'Save it to a database'],
            ],
          },
          h2('Runs'),
          p(
            'Each time a channel starts, that’s a run. The hub calls these executions. A channel can handle many runs at the same time, up to [the limit you set](/docs/resources).',
          ),
          h2('Branches'),
          p(
            'You can connect a step to more than one other step. The branches run side by side. A conditional step has two outputs, `success` and `failure`, and only one of them gets the data.',
          ),
          h2('When a step fails'),
          p('The rest of that run stops. Other runs carry on as normal.'),
        ],
      },
      {
        slug: 'secrets',
        title: 'Secrets',
        summary: 'Store passwords and keys, and change them safely.',
      },
    ],
  },
  {
    id: 'guides',
    title: 'Guides',
    description: 'Complete examples you can copy and change.',
    articles: [
      {
        slug: 'replace-an-api',
        title: 'Replace an API',
        summary: 'Check an order, save it to Postgres and reply.',
        blocks: [
          p(
            'A lot of APIs do the same thing: check some data, save it and reply. This channel does that for new orders. Select a step to see what it does, or run the example.',
          ),
          { type: 'exampleChannel', channelId: 'api' },
          h2('What you need'),
          {
            type: 'list',
            items: [
              'A [connection](/docs/connections) to your Postgres database',
              'A [model](/docs/models) for the order',
            ],
          },
          h2('Accept the request'),
          p(
            'Add an **HTTP** source and choose `POST`. This gives the channel its own URL. Leave the response mode on `sync` so the caller waits for a reply.',
          ),
          h2('Check the data'),
          p(
            'Add an **Existence** step and choose the email field. Orders with an email go to `success`, and the rest go to `failure`.',
          ),
          h2('Save the order'),
          p('Connect `success` to a **Relational database** step and write the SQL:'),
          {
            type: 'code',
            title: 'Statement',
            code: 'INSERT INTO orders (id, total, email)\nVALUES (\n  {{input.id}},\n  {{input.total}},\n  {{input.customer.email}}\n)',
          },
          {
            type: 'callout',
            text: 'Don’t put quotes around the fields. Gruent sends the values separately from the SQL, so they can’t change what it does.',
          },
          h2('Send the reply'),
          p(
            'Add an **HTTP response** step after each path: `201` when the order is saved, and `400` when the email is missing. Then publish the channel and send it an order.',
          ),
        ],
      },
      {
        slug: 'sync-two-apps',
        title: 'Sync two apps',
        summary: 'Create an invoice in QuickBooks when an order is paid.',
      },
      {
        slug: 'react-in-real-time',
        title: 'React in real time',
        summary: 'Watch a motor’s temperature and stop it when it gets too hot.',
      },
    ],
  },
  {
    id: 'running',
    title: 'Running channels',
    description: 'Get ready for real traffic and see what’s going on.',
    articles: [
      {
        slug: 'resources',
        title: 'Memory and runs at once',
        summary: 'Choose what a channel gets and what happens when it’s full.',
        blocks: [
          p(
            'Every channel has its own worker. You choose how much memory it gets and how many runs it can handle at once.',
          ),
          {
            type: 'table',
            columns: ['Setting', 'Lowest', 'Highest'],
            rows: [
              ['Memory', '64 MiB', '16,384 MiB'],
              ['Runs at once', '1', '1,000'],
            ],
          },
          h2('Choose a limit'),
          p(
            'Multiply the runs that start each second by how many seconds each one takes. For example, 50 runs a second that take 0.25 seconds each means about 13 at once. Add some room for spikes.',
          ),
          h2('When a channel is full'),
          {
            type: 'list',
            items: [
              'Web requests get a `429` reply, so the caller can try again.',
              'Timers skip that run and try again at the next scheduled time.',
            ],
          },
          h2('Change the settings'),
          p(
            'Change either setting in the channel’s options, then publish it again. Runs already in progress get 30 seconds to finish.',
          ),
        ],
      },
      {
        slug: 'testing',
        title: 'Test a channel',
        summary: 'Send generated traffic and read the report.',
      },
      {
        slug: 'monitoring',
        title: 'Find out what went wrong',
        summary: 'Use logs and traces to find the step that failed.',
      },
    ],
  },
  {
    id: 'reference',
    title: 'Reference',
    description: 'The details, for when you need to look something up.',
    articles: [
      {
        slug: 'http-replies',
        title: 'HTTP replies',
        summary: 'Every status code a channel can send back, and why.',
        blocks: [
          p(
            'A channel with an **HTTP** source replies with whatever its **HTTP response** step says. Gruent sends a reply itself in these cases:',
          ),
          {
            type: 'table',
            columns: ['Status', 'What happened'],
            rows: [
              ['`200`', 'The run finished, and the channel has no response step.'],
              ['`202`', 'The run started. Channels in `async` mode reply right away.'],
              ['`404`', 'No published channel uses this path.'],
              ['`405`', 'The channel doesn’t accept this method.'],
              ['`429`', 'The channel is at its [limit](/docs/resources). Try again soon.'],
              ['`500`', 'A step failed.'],
              ['`502`', 'The run couldn’t be completed for another reason.'],
              ['`503`', 'The channel isn’t ready, for example because it’s still starting.'],
              ['`504`', 'The run took longer than the source’s response timeout.'],
            ],
          },
          h2('Async replies'),
          p('A `202` reply includes an ID for the run:'),
          { type: 'code', title: 'Reply', code: '{\n  "invocationId": "…"\n}' },
        ],
      },
      { slug: 'steps', title: 'Steps', summary: 'Every built-in step and its settings.' },
      { slug: 'api', title: 'Gruent API', summary: 'Manage your projects from your own code.' },
    ],
  },
]

export const sampleSource: DocsSource = {
  getSections: async () =>
    SECTIONS.map(({ articles, ...section }) => ({
      ...section,
      articles: articles.map(({ blocks, ...article }) => ({ ...article, isPlanned: !blocks })),
    })),
  getArticle: async (slug): Promise<DocArticle | null> => {
    const article = SECTIONS.flatMap(({ articles }) => articles).find((a) => a.slug === slug)
    if (!article?.blocks) return null
    return { ...article, blocks: article.blocks }
  },
}
