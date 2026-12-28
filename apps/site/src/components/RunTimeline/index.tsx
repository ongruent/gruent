import { cn } from 'cn'
import { STEP_CATEGORIES, type StepCategory } from '../stepCategories'

type Segment = [category: StepCategory, width: number]

/** Runs in one worker, as [start, segments] in percent of the timeline. Shapes only, not measurements. */
const RUNS: [start: number, segments: Segment[]][] = [
  [
    0,
    [
      ['source', 7],
      ['conditional', 9],
      ['processing', 13],
      ['action', 24],
    ],
  ],
  [
    6,
    [
      ['source', 7],
      ['conditional', 9],
      ['action', 15],
    ],
  ],
  [
    15,
    [
      ['source', 7],
      ['conditional', 9],
      ['processing', 16],
      ['action', 30],
    ],
  ],
  [
    21,
    [
      ['source', 7],
      ['conditional', 9],
      ['processing', 12],
      ['action', 19],
    ],
  ],
  [
    34,
    [
      ['source', 7],
      ['conditional', 9],
      ['action', 17],
    ],
  ],
  [
    39,
    [
      ['source', 7],
      ['conditional', 9],
      ['processing', 14],
      ['action', 27],
    ],
  ],
]

const LEGEND: StepCategory[] = ['source', 'conditional', 'processing', 'action']

/** Shows that runs overlap: a slow action in one doesn't hold up the others. */
const RunTimeline = () => (
  <figure>
    <div aria-hidden className="flex flex-col gap-2.5">
      {RUNS.map(([start, segments]) => (
        <div key={start} className="flex h-6 rounded-md bg-muted">
          <span style={{ width: `${start}%` }} />
          {segments.map(([category, width]) => (
            <span
              key={category}
              style={{ width: `${width}%` }}
              className={cn(
                'border-r-2 border-muted last:rounded-r-md last:border-r-0',
                STEP_CATEGORIES[category].bar,
              )}
            />
          ))}
        </div>
      ))}
    </div>
    <figcaption className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-1.5 text-sm text-muted-foreground">
      <span className="text-foreground">Each row is one run</span>
      {LEGEND.map((category) => (
        <span key={category} className="flex items-center gap-1.5">
          <span className={cn('size-2.5 rounded-sm', STEP_CATEGORIES[category].bar)} />
          {STEP_CATEGORIES[category].label}
        </span>
      ))}
    </figcaption>
  </figure>
)

export default RunTimeline
