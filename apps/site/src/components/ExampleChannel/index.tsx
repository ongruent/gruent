'use client'

import { Button } from '@gruent/libs/frontend/components/core/button'
import { cn } from 'cn'
import {
  PlayIcon,
  ShapesIcon,
  SquareCodeIcon,
  WebhookIcon,
  WorkflowIcon,
  ZapIcon,
  type LucideIcon,
} from 'lucide-react'
import { useEffect, useState } from 'react'

import styles from './styles.module.css'

type ExampleStep = {
  id: string
  name: string
  category: string
  Icon: LucideIcon
  /** Same category colors as the hub's channel editor */
  chip: string
  /** Center of the step, as a percentage of the canvas width */
  x: number
  row: number
  description: string
  outputLabel: string
  output: string
}

const json = (value: unknown) => JSON.stringify(value, null, 2)

const ORDER = {
  id: 'ord_1042',
  total: 84.5,
  customer: { email: 'ada@example.com' },
}

const STEPS: ExampleStep[] = [
  {
    id: 'source',
    name: 'Order paid',
    category: 'Source',
    Icon: WebhookIcon,
    chip: 'bg-green-100 text-green-800',
    x: 50,
    row: 0,
    description: 'Your app calls this channel’s URL when a customer pays.',
    outputLabel: 'Order',
    output: json(ORDER),
  },
  {
    id: 'compare',
    name: 'Total above 0',
    category: 'Conditional',
    Icon: WorkflowIcon,
    chip: 'bg-orange-100 text-orange-800',
    x: 50,
    row: 1,
    description: 'Free orders don’t need an invoice, so they take the failure branch.',
    outputLabel: 'Order, unchanged',
    output: json(ORDER),
  },
  {
    id: 'transform',
    name: 'Map to invoice',
    category: 'Processing',
    Icon: ShapesIcon,
    chip: 'bg-blue-100 text-blue-700',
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
    category: 'Custom',
    Icon: SquareCodeIcon,
    chip: 'bg-violet-100 text-violet-700',
    x: 25,
    row: 3,
    description: 'A step you write once for the QuickBooks API and reuse in any channel.',
    outputLabel: 'QuickBooks reply',
    output: json({ Invoice: { Id: '310', DocNumber: 'ord_1042' } }),
  },
  {
    id: 'log',
    name: 'Log and skip',
    category: 'Action',
    Icon: ZapIcon,
    chip: 'bg-red-100 text-red-700',
    x: 75,
    row: 2,
    description: 'Records the free order so you can find it later. Sensitive fields are redacted.',
    outputLabel: 'Log entry',
    output: json({
      level: 'info',
      message: 'Free order, no invoice',
      data: { id: 'ord_1043', total: 0, customer: { email: '[REDACTED]' } },
    }),
  },
]

const EDGES = [
  { from: 'source', to: 'compare', d: 'M50 64 V120' },
  { from: 'compare', to: 'transform', d: 'M46 184 C46 218 25 206 25 240' },
  { from: 'compare', to: 'log', d: 'M54 184 C54 218 75 206 75 240' },
  { from: 'transform', to: 'quickbooks', d: 'M25 304 V360' },
]

/** The steps a paid order goes through. */
const RUN = ['source', 'compare', 'transform', 'quickbooks']
const ROW_HEIGHT = 120
const TICK_MS = 1100

/** A small, working picture of the hub's channel editor: select a step to see the data that leaves it. */
const ExampleChannel = () => {
  const [selectedId, setSelectedId] = useState('source')
  // Position in RUN while a run plays, or null
  const [runIndex, setRunIndex] = useState<number | null>(null)

  useEffect(() => {
    if (runIndex === null) return
    const timer = setTimeout(() => {
      const next = runIndex + 1
      if (next < RUN.length) {
        setSelectedId(RUN[next])
        setRunIndex(next)
      } else {
        setRunIndex(null)
      }
    }, TICK_MS)
    return () => clearTimeout(timer)
  }, [runIndex])

  const run = () => {
    setSelectedId(RUN[0])
    setRunIndex(0)
  }

  const select = (id: string) => {
    setRunIndex(null)
    setSelectedId(id)
  }

  const selected = STEPS.find((step) => step.id === selectedId) ?? STEPS[0]
  const isRunning = runIndex !== null
  const isActiveEdge = (from: string, to: string) =>
    runIndex !== null && RUN.indexOf(to) === runIndex && RUN.indexOf(from) === runIndex - 1

  return (
    <div className="overflow-hidden rounded-xl border bg-card shadow-sm">
      <div className="flex h-14 items-center justify-between gap-4 border-b pr-3 pl-4 sm:pl-5">
        <p className="truncate text-sm font-medium text-foreground">Order to QuickBooks</p>
        <Button size="sm" variant="outline" onClick={run} disabled={isRunning}>
          <PlayIcon />
          {isRunning ? 'Running' : 'Run example'}
        </Button>
      </div>
      <div className="grid lg:grid-cols-[1fr_22rem]">
        <div className={cn('px-2 py-8 sm:px-8', styles.canvas)}>
          <div className="relative mx-auto h-[424px] max-w-[560px]">
            <svg
              aria-hidden
              viewBox="0 0 100 424"
              preserveAspectRatio="none"
              className="absolute inset-0 size-full"
              fill="none"
            >
              {EDGES.map(({ from, to, d }) => (
                <path
                  key={d}
                  d={d}
                  vectorEffect="non-scaling-stroke"
                  strokeWidth={isActiveEdge(from, to) ? 2.5 : 1.5}
                  className={cn(
                    'transition-[stroke] duration-300',
                    isActiveEdge(from, to) ? 'stroke-foreground' : 'stroke-gray-400',
                  )}
                />
              ))}
            </svg>
            <span className="absolute top-[214px] left-[33%] text-xs sm:left-[35%] text-muted-foreground">
              success
            </span>
            <span className="absolute top-[214px] right-[33%] text-xs sm:right-[35%] text-muted-foreground">
              failure
            </span>
            {STEPS.map(({ id, name, category, Icon, chip, x, row }) => (
              <button
                key={id}
                type="button"
                aria-pressed={id === selectedId}
                onClick={() => select(id)}
                style={{ left: `${x}%`, top: row * ROW_HEIGHT }}
                className={cn(
                  'absolute flex h-16 w-[152px] -translate-x-1/2 cursor-pointer items-center gap-2 rounded-lg border bg-card px-2 text-left shadow-xs transition-shadow outline-none hover:shadow-md focus-visible:ring-[3px] focus-visible:ring-ring sm:w-48 sm:gap-3 sm:px-3',
                  id === selectedId && 'border-foreground ring-1 ring-foreground',
                )}
              >
                <span
                  className={cn(
                    'flex size-8 shrink-0 items-center justify-center rounded-md sm:size-9',
                    chip,
                  )}
                >
                  <Icon className="size-[18px]" />
                </span>
                <span className="min-w-0">
                  <span className="block truncate text-[13px] leading-5 font-medium sm:text-sm">
                    {name}
                  </span>
                  <span className="block truncate text-xs leading-4 text-muted-foreground">
                    {category}
                  </span>
                </span>
              </button>
            ))}
          </div>
        </div>
        <div className="min-h-[21rem] border-t p-5 lg:border-t-0 lg:border-l">
          <h2 className="font-sans text-base font-semibold">{selected.name}</h2>
          <p className="mt-1 text-sm text-muted-foreground">{selected.description}</p>
          <p className="mt-6 text-sm font-medium text-foreground">{selected.outputLabel}</p>
          <pre className={cn('mt-2 rounded-md bg-muted p-4', styles.code)}>{selected.output}</pre>
        </div>
      </div>
    </div>
  )
}

export default ExampleChannel
