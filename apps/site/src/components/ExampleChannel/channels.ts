import type { StepCategory } from '../stepCategories'

export type ExampleStep = {
  id: string
  name: string
  category: StepCategory
  /** Center of the step, as a percentage of the canvas width */
  x: number
  row: number
  description: string
  outputLabel: string
  output: string
}

export type ExampleEdge = { from: string; to: string; port?: 'success' | 'failure' }

export type ExampleChannelData = {
  id: string
  tab: string
  name: string
  steps: ExampleStep[]
  edges: ExampleEdge[]
  /** The steps the example run goes through, in order */
  run: string[]
}

const json = (value: unknown) => JSON.stringify(value, null, 2)

const ORDER = { id: 'ord_1042', total: 84.5, customer: { email: 'ada@example.com' } }

export const CHANNELS: ExampleChannelData[] = [
  {
    id: 'sync',
    tab: 'Sync two apps',
    name: 'Order to QuickBooks',
    steps: [
      {
        id: 'source',
        name: 'Order paid',
        category: 'source',
        x: 50,
        row: 0,
        description: 'Your app calls this channel’s URL when a customer pays.',
        outputLabel: 'Order',
        output: json(ORDER),
      },
      {
        id: 'compare',
        name: 'Total above 0',
        category: 'conditional',
        x: 50,
        row: 1,
        description: 'Free orders don’t need an invoice, so they take the failure branch.',
        outputLabel: 'Order, unchanged',
        output: json(ORDER),
      },
      {
        id: 'transform',
        name: 'Map to invoice',
        category: 'processing',
        x: 25,
        row: 2,
        description: 'Maps your order fields to the shape QuickBooks expects.',
        outputLabel: 'Invoice',
        output: json({
          DocNumber: 'ord_1042',
          BillEmail: { Address: 'ada@example.com' },
          Line: [{ Amount: 84.5 }],
        }),
      },
      {
        id: 'quickbooks',
        name: 'Create invoice',
        category: 'custom',
        x: 25,
        row: 3,
        description: 'A step you write once for the QuickBooks API and reuse in any channel.',
        outputLabel: 'QuickBooks reply',
        output: json({ Invoice: { Id: '310', DocNumber: 'ord_1042' } }),
      },
      {
        id: 'log',
        name: 'Log and skip',
        category: 'action',
        x: 75,
        row: 2,
        description:
          'Records the free order so you can find it later. Sensitive fields are redacted.',
        outputLabel: 'Log entry',
        output: json({
          level: 'info',
          message: 'Free order, no invoice',
          data: { id: 'ord_1043', total: 0, customer: { email: '[REDACTED]' } },
        }),
      },
    ],
    edges: [
      { from: 'source', to: 'compare' },
      { from: 'compare', to: 'transform', port: 'success' },
      { from: 'compare', to: 'log', port: 'failure' },
      { from: 'transform', to: 'quickbooks' },
    ],
    run: ['source', 'compare', 'transform', 'quickbooks'],
  },
  {
    id: 'api',
    tab: 'Replace an API',
    name: 'Create order endpoint',
    steps: [
      {
        id: 'request',
        name: 'POST request',
        category: 'source',
        x: 50,
        row: 0,
        description: 'Gives you a URL to call, and waits for the channel to answer.',
        outputLabel: 'Request body',
        output: json(ORDER),
      },
      {
        id: 'existence',
        name: 'Has an email',
        category: 'conditional',
        x: 50,
        row: 1,
        description: 'Checks that the fields you need are there before anything is saved.',
        outputLabel: 'Request body, unchanged',
        output: json(ORDER),
      },
      {
        id: 'save',
        name: 'Save order',
        category: 'action',
        x: 25,
        row: 2,
        description:
          'Runs your SQL against Postgres. Values are sent as parameters, never pasted into the query.',
        outputLabel: 'Statement',
        output:
          'INSERT INTO orders (id, total, email)\nVALUES (\n  {{input.id}},\n  {{input.total}},\n  {{input.customer.email}}\n)',
      },
      {
        id: 'ok',
        name: 'Reply 201',
        category: 'action',
        x: 25,
        row: 3,
        description: 'Answers the request that started the run.',
        outputLabel: 'Response',
        output: 'HTTP 201 Created',
      },
      {
        id: 'bad',
        name: 'Reply 400',
        category: 'action',
        x: 75,
        row: 2,
        description: 'Tells the caller something was missing. Nothing gets saved.',
        outputLabel: 'Response',
        output: 'HTTP 400 Bad Request',
      },
    ],
    edges: [
      { from: 'request', to: 'existence' },
      { from: 'existence', to: 'save', port: 'success' },
      { from: 'existence', to: 'bad', port: 'failure' },
      { from: 'save', to: 'ok' },
    ],
    run: ['request', 'existence', 'save', 'ok'],
  },
  {
    id: 'realtime',
    tab: 'React in real time',
    name: 'Motor monitor',
    steps: [
      {
        id: 'reading',
        name: 'Motor reading',
        category: 'source',
        x: 50,
        row: 0,
        description: 'Starts a run for every message a machine sends to your queue.',
        outputLabel: 'Reading',
        output: json({ motor: 'press-4', tempF: 203 }),
      },
      {
        id: 'convert',
        name: 'Convert to °C',
        category: 'custom',
        x: 50,
        row: 1,
        description: 'A few lines of your own code, for the part that’s specific to you.',
        outputLabel: 'Reading in °C',
        output: json({ motor: 'press-4', tempC: 95 }),
      },
      {
        id: 'store',
        name: 'Save reading',
        category: 'action',
        x: 25,
        row: 2,
        description: 'Keeps every reading in your own database. Both branches run side by side.',
        outputLabel: 'Saved row',
        output: json({ motor: 'press-4', tempC: 95 }),
      },
      {
        id: 'hot',
        name: 'Above 90 °C',
        category: 'conditional',
        x: 75,
        row: 2,
        description: 'Only readings over the limit carry on.',
        outputLabel: 'Reading, unchanged',
        output: json({ motor: 'press-4', tempC: 95 }),
      },
      {
        id: 'stop',
        name: 'Stop motor',
        category: 'custom',
        x: 75,
        row: 3,
        description: 'Tells the controller on your network to shut the motor down.',
        outputLabel: 'Command',
        output: json({ motor: 'press-4', command: 'stop' }),
      },
    ],
    edges: [
      { from: 'reading', to: 'convert' },
      { from: 'convert', to: 'store' },
      { from: 'convert', to: 'hot' },
      { from: 'hot', to: 'stop' },
    ],
    run: ['reading', 'convert', 'store', 'hot', 'stop'],
  },
]
