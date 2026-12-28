'use client'

import { Button } from '@gruent/libs/frontend/components/core/button'
import { cn } from 'cn'
import { PlayIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { STEP_CATEGORIES } from '../stepCategories'
import { CHANNELS, type ExampleEdge, type ExampleStep } from './channels'
import styles from './styles.module.css'

const STEP_HEIGHT = 64
const ROW_HEIGHT = 120
const TICK_MS = 1100

/** Leaves the bottom of one step and enters the top of the next, in canvas units (percent, px). */
const edgePath = (from: ExampleStep, to: ExampleStep) => {
  const top = from.row * ROW_HEIGHT + STEP_HEIGHT
  const bottom = to.row * ROW_HEIGHT
  if (from.x === to.x) return `M${from.x} ${top} V${bottom}`
  const start = from.x + (to.x < from.x ? -4 : 4)
  return `M${start} ${top} C${start} ${top + 34} ${to.x} ${bottom - 34} ${to.x} ${bottom}`
}

/**
 * Small, working pictures of the hub's channel editor: select a step to see the data that leaves it.
 * With a `channelId` it shows only that channel, in a layout that fits a column of text.
 */
const ExampleChannel = ({ channelId }: { channelId?: string }) => {
  const [channel, setChannel] = useState(
    () => CHANNELS.find(({ id }) => id === channelId) ?? CHANNELS[0],
  )
  const [selectedId, setSelectedId] = useState(channel.run[0])
  // Position in the channel's run while it plays, or null
  const [runIndex, setRunIndex] = useState<number | null>(null)

  useEffect(() => {
    if (runIndex === null) return
    const timer = setTimeout(() => {
      const next = runIndex + 1
      if (next < channel.run.length) {
        setSelectedId(channel.run[next])
        setRunIndex(next)
      } else {
        setRunIndex(null)
      }
    }, TICK_MS)
    return () => clearTimeout(timer)
  }, [runIndex, channel])

  const showChannel = (next: (typeof CHANNELS)[number]) => {
    setRunIndex(null)
    setChannel(next)
    setSelectedId(next.run[0])
  }

  const run = () => {
    setSelectedId(channel.run[0])
    setRunIndex(0)
  }

  const select = (id: string) => {
    setRunIndex(null)
    setSelectedId(id)
  }

  const step = (id: string) => channel.steps.find((s) => s.id === id) ?? channel.steps[0]
  const selected = step(selectedId)
  const isRunning = runIndex !== null
  const isActive = ({ to }: ExampleEdge) => isRunning && channel.run[runIndex] === to

  return (
    <div>
      <div className="overflow-hidden rounded-xl border bg-card shadow-sm">
        <div className="flex h-14 items-center justify-between gap-4 border-b pr-3 pl-4 sm:pl-5">
          <p className="truncate text-sm font-medium text-foreground">{channel.name}</p>
          <Button size="sm" variant="outline" onClick={run} disabled={isRunning}>
            <PlayIcon />
            {isRunning ? 'Running' : 'Run example'}
          </Button>
        </div>
        <div className={cn('grid', !channelId && 'lg:grid-cols-[1fr_22rem]')}>
          <div className={cn('px-2 py-8 sm:px-8', styles.canvas)}>
            <div className="relative mx-auto h-[424px] max-w-[560px]">
              <svg
                aria-hidden
                viewBox="0 0 100 424"
                preserveAspectRatio="none"
                className="absolute inset-0 size-full"
                fill="none"
              >
                {channel.edges.map((edge) => (
                  <path
                    key={`${edge.from}-${edge.to}`}
                    d={edgePath(step(edge.from), step(edge.to))}
                    vectorEffect="non-scaling-stroke"
                    strokeWidth={isActive(edge) ? 2.5 : 1.5}
                    className={cn(
                      'transition-[stroke] duration-300',
                      isActive(edge) ? 'stroke-foreground' : 'stroke-gray-400',
                    )}
                  />
                ))}
              </svg>
              {channel.edges.map(
                ({ to, port }) =>
                  port && (
                    <span
                      key={port}
                      style={{ top: step(to).row * ROW_HEIGHT - 26 }}
                      className={cn(
                        'absolute text-xs text-muted-foreground',
                        port === 'success'
                          ? 'left-[33%] sm:left-[35%]'
                          : 'right-[33%] sm:right-[35%]',
                      )}
                    >
                      {port}
                    </span>
                  ),
              )}
              {channel.steps.map(({ id, name, category, x, row }) => {
                const { Icon, chip, label } = STEP_CATEGORIES[category]
                return (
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
                        {label}
                      </span>
                    </span>
                  </button>
                )
              })}
            </div>
          </div>
          <div
            className={cn('min-h-[21rem] border-t p-5', !channelId && 'lg:border-t-0 lg:border-l')}
          >
            <p className="font-semibold text-foreground">{selected.name}</p>
            <p className="mt-1 text-sm text-muted-foreground">{selected.description}</p>
            <p className="mt-6 text-sm font-medium text-foreground">{selected.outputLabel}</p>
            <pre className={cn('mt-2 rounded-md bg-muted p-4', styles.code)}>{selected.output}</pre>
          </div>
        </div>
      </div>
      {!channelId && (
        <fieldset className="mt-4 flex flex-wrap gap-2">
          <legend className="sr-only">Example channels</legend>
          {CHANNELS.map((c) => (
            <Button
              key={c.id}
              variant={c.id === channel.id ? 'default' : 'outline'}
              aria-pressed={c.id === channel.id}
              className="px-3 sm:px-4"
              onClick={() => showChannel(c)}
            >
              {c.tab}
            </Button>
          ))}
        </fieldset>
      )}
    </div>
  )
}

export default ExampleChannel
