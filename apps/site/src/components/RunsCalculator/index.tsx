'use client'

import { useId, useState } from 'react'

const RUNS_PER_MONTH = [
  10_000, 50_000, 100_000, 500_000, 1_000_000, 5_000_000, 10_000_000, 50_000_000, 100_000_000,
]
const ACTION_STEPS = 3
const SECONDS_PER_MONTH = 30 * 24 * 60 * 60

const format = (value: number) => new Intl.NumberFormat('en-US').format(value)

const pace = (runs: number) => {
  const perSecond = runs / SECONDS_PER_MONTH
  if (perSecond >= 1) return `about ${Math.round(perSecond)} a second`
  return `about ${Math.round(perSecond * 60) || 1} a minute`
}

/** Shows what each kind of plan counts as traffic grows. Units only: Gruent's cloud prices aren't set. */
const RunsCalculator = () => {
  const [index, setIndex] = useState(2)
  const id = useId()
  const runs = RUNS_PER_MONTH[index]

  return (
    <div>
      <div className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
        <label htmlFor={id} className="font-medium">
          If your channel runs {format(runs)} times a month
        </label>
        <span className="text-sm text-gray-300">{pace(runs)}, on average</span>
      </div>
      <input
        id={id}
        type="range"
        min={0}
        max={RUNS_PER_MONTH.length - 1}
        value={index}
        aria-valuetext={`${format(runs)} runs a month`}
        onChange={(event) => setIndex(Number(event.target.value))}
        className="mt-5 h-6 w-full cursor-pointer accent-white"
      />
      <dl className="mt-8 grid gap-4 md:grid-cols-3">
        <div className="rounded-xl border border-gray-700 p-5 sm:p-6">
          <dt className="text-gray-300">Zapier counts</dt>
          <dd className="mt-3">
            <span className="block text-3xl font-semibold tracking-tight">
              {format(runs * ACTION_STEPS)}
            </span>
            <span className="mt-1 block text-sm text-gray-300">
              tasks, with {ACTION_STEPS} action steps
            </span>
          </dd>
        </div>
        <div className="rounded-xl border border-gray-700 p-5 sm:p-6">
          <dt className="text-gray-300">n8n’s cloud counts</dt>
          <dd className="mt-3">
            <span className="block text-3xl font-semibold tracking-tight">{format(runs)}</span>
            <span className="mt-1 block text-sm text-gray-300">executions</span>
          </dd>
        </div>
        <div className="rounded-xl bg-background p-5 text-foreground sm:p-6">
          <dt className="text-muted-foreground">Gruent counts</dt>
          <dd className="mt-3">
            <span className="block text-3xl font-semibold tracking-tight">512 MiB</span>
            <span className="mt-1 block text-sm text-muted-foreground">
              of memory, with up to 20 runs at once
            </span>
          </dd>
        </div>
      </dl>
    </div>
  )
}

export default RunsCalculator
