import type { ContentBlock, ListItem } from '../../content/types'

const IMAGES = '/img/blog/how-to-choose-a-database-for-your-next-project'

const p = (text: string): ContentBlock => ({ type: 'paragraph', text })
const h2 = (text: string): ContentBlock => ({ type: 'heading', level: 2, text })
const h3 = (text: string): ContentBlock => ({ type: 'heading', level: 3, text })
const list = (...items: ListItem[]): ContentBlock => ({ type: 'list', items })

export const startWithPostgres: ContentBlock[] = [
  p(
    'Whatever your next project is, it probably needs to store data. Search for how to do that and you’ll find dozens of databases, each with a chart showing why it’s the best one.',
  ),
  p(
    'So here’s the short answer: **use Postgres, unless you have a specific reason not to.** It’s free, it’s open source, almost every tool and host supports it, and it can do much more than most projects will ever ask of it.',
  ),
  p(
    'The rest of this guide covers what those specific reasons are, where to run your database, and what to ignore while you decide.',
  ),
  h2('Do you even need a database?'),
  p(
    'Maybe not. My first IT job involved overseeing a treasure trove of spreadsheets for financial projections, inventory and performance metrics. They got the job done - until they didn\'t. If a few people are updating a few hundred rows, a shared spreadsheet is a fine answer. Keep it simple.',
  ),
  p('You’ve outgrown it when:'),
  list(
    'An app or another system needs to read or change the data',
    'Several people or programs need to update it at the same time',
    'Different people should see different things',
    'It’s getting slow, or you’re worried about someone breaking it',
  ),
  p('Databases were created to solve exactly these problems.'),
  h2('Why Postgres is a good default'),
  p(
    'Postgres is a **relational database**. If you know spreadsheets, you already know the basic idea: a table is like a sheet, with rows and columns. The difference is that each column has a type, so a number column won’t accept text, and tables can refer to each other. An order belongs to a customer, for example, so you store the customer once and point to them from every order.',
  ),
  p('That suits most of what people build: customers, orders, bookings, inventory, posts.'),
  p(
    'It also stretches a long way. Postgres can store flexible `JSON` documents, search text, and handle sensor readings or AI searches with extensions such as TimescaleDB and pgvector. A specialized database may do any one of those better, but you can put off that decision until you know you need it.',
  ),
  {
    type: 'callout',
    text: 'Does your team already know MySQL? Use MySQL. It’s also a great relational database, and experience beats almost any difference between the two.',
  },
  h2('When to pick something else'),
  p('Look for the row that sounds like the *main* job of your project, not just one part of it.'),
  {
    type: 'table',
    columns: ['If you mostly need to…', 'Look at', 'For example'],
    rows: [
      ['Store data inside one app or device', 'An embedded database', 'SQLite'],
      ['Look up simple values as fast as possible', 'A key-value store', 'Redis'],
      [
        'Record readings over time, at high volume',
        'A time-series database',
        'InfluxDB, TimescaleDB',
      ],
      ['Store records that all look different', 'A document database', 'MongoDB'],
      ['Search through lots of text', 'A search engine', 'Elasticsearch, Typesense'],
      ['Follow connections between things', 'A graph database', 'Neo4j'],
      ['Run reports over billions of rows', 'A columnar database', 'ClickHouse, BigQuery'],
      ['Find things with a similar meaning, for AI', 'A vector database', 'Pinecone, Qdrant'],
    ],
  },
  p(
    'If two rows fit, that’s normal. There’s no “team relational” or “team time-series”. These are tools, and plenty of projects use Postgres for the important records and something else alongside it, such as Redis to make common lookups faster.',
  ),
  p('Just don’t start with three databases because you might need them later.'),
  h2('Where should it run?'),
  p(
    'This choice will probably affect your week-to-week life more than which database you pick. You have three options.',
  ),
  h3('Host it yourself'),
  p(
    'You install the database on your own server. You get full control, your data stays where you put it, and it can be the cheapest option if you already have servers. You’re also the one who handles updates, security, backups and the 2 a.m. outage.',
  ),
  h3('Use a managed database'),
  p(
    'A company runs the database, and you connect to it. Neon, MongoDB Atlas and Redis Cloud all work this way, and so do the database services from AWS, Google and Microsoft. You pay more, but updates and backups are mostly someone else’s job.',
  ),
  h3('Use a backend-as-a-service'),
  p(
    'Services like Supabase and Firebase bundle a database with sign-in, file storage and other things apps need. It’s often the fastest way to launch a web or mobile app. The tradeoff is that the more of those extras you use, the harder it is to leave.',
  ),
  {
    type: 'table',
    columns: ['', 'Your server', 'Managed', 'Backend-as-a-service'],
    rows: [
      ['**Time to set up**', 'Slowest', 'Fast', 'Fastest'],
      ['**Ongoing work**', 'Most', 'Some', 'Least'],
      ['**Control**', 'Full', 'Some limits', 'Most limits'],
      ['**Cost**', 'Steady, plus your time', 'Often grows with use', 'Often grows with use'],
      ['**Moving away**', 'Easiest', 'Usually manageable', 'Can be hard'],
    ],
  },
  p('Not sure which one is you? Follow the arrows:'),
  {
    type: 'image',
    src: `${IMAGES}/hosting-decision-tree.webp`,
    alt: 'A decision tree for hosting. Without a technical team, use a backend-as-a-service. Without someone who can manage a server, use a managed database or backend-as-a-service. Otherwise it depends on your focus, budget, compliance needs and whether you run on-premises.',
  },
  p('Two things to check before you commit:'),
  list(
    '**How you’ll be charged.** Paying for what you use is cheap at the start, but it’s harder to predict. Work out what you’d pay if things go well and you have ten times the traffic.',
    '**The rules you have to follow.** If you handle health records, payments or government data, ask about compliance first. Some providers only offer it on their most expensive plans.',
  ),
  h2('Don’t choose by benchmark'),
  p(
    'Hot take: comparing performance charts is usually a trap. A bigger bar makes a great first impression, but it was measured on someone else’s data, doing someone else’s work.',
  ),
  p(
    'Most projects won’t get anywhere near the limits of a well-known database. These questions matter more:',
  ),
  list(
    'Does it fit the kind of data you have?',
    'Does anyone on your team already know it?',
    'Can you afford it, both now and if you grow?',
    'Will you find help when you get stuck at midnight?',
    'How will you back it up, and have you tried restoring it?',
  ),
  p('Your project isn’t launching if you’re spending your time worrying about benchmarks.'),
  h2('What if you choose wrong?'),
  p(
    'You might, and it’s rarely a disaster. Moving to a new database takes real work, but people do it all the time. You can make it easier on yourself:',
  ),
  list(
    'Start with something popular, so there are tools and guides for moving away from it.',
    'Keep the code that talks to your database in one place, instead of spread all over your project.',
    'Export your data regularly, in a format that something else can read.',
  ),
  h2('Now put your data to work'),
  p(
    'Choosing a database is only half of the job. Something still has to check the data, save it and reply to whoever sent it. Traditionally, that means building and hosting an API.',
  ),
  p(
    'That’s the part we’re building Gruent for. This **channel** takes an order, makes sure it has an email address, saves it to Postgres and sends a reply. Select a step to see what it does, or run the example.',
  ),
  { type: 'exampleChannel', channelId: 'api' },
  p(
    'You bring the Postgres database, whether it’s on your own server or a managed one. Gruent is still pre-alpha, but you can [follow the guide](/docs/replace-an-api) to see how each step is set up.',
  ),
  h2('The short version'),
  {
    type: 'list',
    ordered: true,
    items: [
      'If a spreadsheet still works, keep using it.',
      'Otherwise, start with Postgres, or MySQL if that’s what your team knows.',
      'Add a specialized database when you have a problem that needs one.',
      'If nobody wants to look after a server, pay someone to do it.',
      'Ignore the bar charts and go build your thing.',
    ],
  },
]
