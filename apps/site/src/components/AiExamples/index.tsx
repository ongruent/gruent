'use client'

import { cn } from 'cn'
import { SquareCodeIcon } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import exampleStyles from '../ExampleChannel/styles.module.css'
import { ChannelPanel, ModelPanel } from '../ProductPanels'

const SCRIPT = `def run(order):
    totals = {}
    for item in order["items"]:
        rate = item["tax_rate"]
        totals[rate] = totals.get(rate, 0) + item["amount"]
    return {"totals_by_rate": totals}`

const EXAMPLES: { ask: string; result: string; panel: ReactNode }[] = [
  {
    ask: 'When an order is paid, create an invoice in QuickBooks.',
    result: 'A channel, with its steps already connected',
    panel: (
      <ChannelPanel
        title="Order to QuickBooks"
        steps={[
          { name: 'Order paid', category: 'source' },
          { name: 'Total above 0', category: 'conditional' },
          { name: 'Map to invoice', category: 'processing' },
          { name: 'Create invoice', category: 'custom' },
        ]}
      />
    ),
  },
  {
    ask: 'Here are the docs for our supplier’s API.',
    result: 'A model for the data it sends',
    panel: (
      <ModelPanel
        title="Shipment"
        fields={[
          { name: 'tracking_number', type: 'text', note: 'Required' },
          { name: 'status', type: 'text', note: 'Required' },
          { name: 'delivered', type: 'boolean' },
          { name: 'recipient', type: 'object' },
          { name: 'phone', type: 'text', note: 'Sensitive', nested: true },
        ]}
      />
    ),
  },
  {
    ask: 'Add up these line items by tax rate.',
    result: 'A script step you can read and change',
    panel: (
      <div className="flex h-full flex-col overflow-hidden rounded-xl border bg-card shadow-xs">
        <p className="flex items-center gap-2.5 border-b px-4 py-3 text-sm font-medium text-foreground">
          <SquareCodeIcon className="size-4 text-muted-foreground" />
          Total by tax rate
        </p>
        <pre className={cn('p-4', exampleStyles.code)}>{SCRIPT}</pre>
      </div>
    ),
  },
]

/** Pick a request to see the kind of thing it would create. */
const AiExamples = () => {
  const [index, setIndex] = useState(0)
  const { result, panel } = EXAMPLES[index]

  return (
    <div className="grid gap-6 lg:grid-cols-2 lg:gap-10">
      <ul className="flex flex-col gap-3">
        {EXAMPLES.map(({ ask }, i) => (
          <li key={ask}>
            <button
              type="button"
              aria-pressed={i === index}
              onClick={() => setIndex(i)}
              className={cn(
                'w-full cursor-pointer rounded-xl border px-5 py-5 text-left text-lg font-medium text-pretty transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring',
                i === index
                  ? 'border-foreground bg-card ring-1 ring-foreground'
                  : 'text-muted-foreground hover:bg-card hover:text-foreground',
              )}
            >
              “{ask}”
            </button>
          </li>
        ))}
      </ul>
      <div aria-live="polite" className="flex min-h-[19rem] flex-col">
        <p className="mb-3 text-muted-foreground">{result}</p>
        <div className="grow">{panel}</div>
      </div>
    </div>
  )
}

export default AiExamples
