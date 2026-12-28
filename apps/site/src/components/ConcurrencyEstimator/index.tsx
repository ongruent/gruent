'use client'

import { useId, useState } from 'react'

const RUNS_PER_SECOND = [1, 5, 10, 25, 50, 100, 250, 500]
/** Stops at two seconds so the largest estimate is the 1,000 runs a channel can be set to. */
const RUN_MS = [10, 50, 100, 250, 500, 1000, 2000]

const format = (value: number) => new Intl.NumberFormat('en-US').format(value)

const formatDuration = (ms: number) => {
  if (ms < 1000) return `${ms} ms`
  return ms === 1000 ? '1 second' : `${ms / 1000} seconds`
}

const StopSlider = ({
  label,
  stops,
  index,
  onChange,
  formatStop,
}: {
  label: string
  stops: number[]
  index: number
  onChange: (index: number) => void
  formatStop: (value: number) => string
}) => {
  const id = useId()

  return (
    <div>
      <div className="flex items-baseline justify-between gap-4">
        <label htmlFor={id}>{label}</label>
        <span className="font-medium">{formatStop(stops[index])}</span>
      </div>
      <input
        id={id}
        type="range"
        min={0}
        max={stops.length - 1}
        value={index}
        aria-valuetext={formatStop(stops[index])}
        onChange={(event) => onChange(Number(event.target.value))}
        className="mt-2 h-6 w-full cursor-pointer accent-primary"
      />
    </div>
  )
}

/** Average runs in progress: arrivals per second multiplied by how long each one takes. */
const ConcurrencyEstimator = () => {
  const [rate, setRate] = useState(4)
  const [duration, setDuration] = useState(3)
  const runs = Math.ceil((RUNS_PER_SECOND[rate] * RUN_MS[duration]) / 1000)

  return (
    <div className="grid overflow-hidden rounded-xl border bg-card md:grid-cols-[3fr_2fr]">
      <div className="flex flex-col gap-8 p-6 sm:p-8">
        <StopSlider
          label="Runs that start each second"
          stops={RUNS_PER_SECOND}
          index={rate}
          onChange={setRate}
          formatStop={format}
        />
        <StopSlider
          label="Time each run takes"
          stops={RUN_MS}
          index={duration}
          onChange={setDuration}
          formatStop={formatDuration}
        />
      </div>
      <output className="flex flex-col justify-center border-t bg-muted p-6 sm:p-8 md:border-t-0 md:border-l">
        <span className="font-title text-5xl font-extrabold tracking-tight">{format(runs)}</span>
        <span className="mt-2 text-muted-foreground">
          {runs === 1 ? 'run' : 'runs'} at once, on average
        </span>
      </output>
    </div>
  )
}

export default ConcurrencyEstimator
