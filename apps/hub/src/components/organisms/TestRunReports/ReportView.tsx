import { Badge } from '@gruent/libs/frontend/components/core/badge'
import type { TestRunReport } from '@gruent/libs/gruent-js/src/testRuns/reportTypes'
import { FC, ReactNode } from 'react'
import {
  formatCount,
  formatCurve,
  formatDuration,
  formatMilliseconds,
  numericValue,
} from './format'

const Metric: FC<{ label: string; value: ReactNode; hint?: string; tone?: string }> = ({
  label,
  value,
  hint,
  tone,
}) => (
  <div className="rounded-lg border bg-card p-4">
    <p className="text-xs font-medium text-muted-foreground">{label}</p>
    <p className={`mt-1 text-2xl font-semibold tabular-nums ${tone ?? ''}`}>{value}</p>
    {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
  </div>
)

const Section: FC<{ title: string; description?: string; children: ReactNode }> = ({
  title,
  description,
  children,
}) => (
  <section>
    <div className="mb-3">
      <h3 className="text-sm font-semibold">{title}</h3>
      {description && <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>}
    </div>
    {children}
  </section>
)

const Detail: FC<{ label: string; children: ReactNode; className?: string }> = ({
  label,
  children,
  className,
}) => (
  <div className={`min-w-0 ${className ?? ''}`}>
    <dt className="text-xs text-muted-foreground">{label}</dt>
    <dd
      className="mt-0.5 truncate text-sm"
      title={typeof children === 'string' ? children : undefined}
    >
      {children}
    </dd>
  </div>
)

const ThroughputChart: FC<{ report: TestRunReport }> = ({ report }) => {
  const buckets = report.buckets ?? []
  if (buckets.length === 0) return null

  const width = 720
  const height = 210
  const left = 42
  const right = 16
  const top = 16
  const bottom = 34
  const chartWidth = width - left - right
  const chartHeight = height - top - bottom
  const maximum = Math.max(
    1,
    ...buckets.map((bucket) =>
      Math.max(numericValue(bucket.targetRequestsPerSecond), numericValue(bucket.acceptedInputs)),
    ),
  )
  const x = (index: number) =>
    left + (buckets.length === 1 ? chartWidth / 2 : (index / (buckets.length - 1)) * chartWidth)
  const y = (value: number) => top + chartHeight - (value / maximum) * chartHeight
  const targetPoints = buckets
    .map((bucket, index) => `${x(index)},${y(numericValue(bucket.targetRequestsPerSecond))}`)
    .join(' ')
  const acceptedPoints = buckets
    .map((bucket, index) => `${x(index)},${y(numericValue(bucket.acceptedInputs))}`)
    .join(' ')
  const gridValues = [0, maximum / 2, maximum]

  return (
    <div className="rounded-lg border bg-card p-4">
      <div className="mb-3 flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-0.5 w-4 bg-emerald-500" /> Accepted inputs/s
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-0.5 w-4 border-t-2 border-dashed border-slate-400" /> Target requests/s
        </span>
      </div>
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="h-auto w-full"
        role="img"
        aria-label="Accepted inputs and target request rate over the test run"
      >
        {gridValues.map((value) => (
          <g key={value}>
            <line
              x1={left}
              x2={width - right}
              y1={y(value)}
              y2={y(value)}
              className="stroke-border"
              strokeWidth="1"
            />
            <text
              x={left - 8}
              y={y(value) + 4}
              textAnchor="end"
              className="fill-foreground text-[10px]"
            >
              {formatCount(value)}
            </text>
          </g>
        ))}
        <polyline
          points={targetPoints}
          fill="none"
          className="stroke-slate-400"
          strokeWidth="2"
          strokeDasharray="5 4"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
        <polyline
          points={acceptedPoints}
          fill="none"
          className="stroke-emerald-500"
          strokeWidth="2.5"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
        {buckets.map((bucket, index) => (
          <circle
            key={index}
            cx={x(index)}
            cy={y(numericValue(bucket.acceptedInputs))}
            r="2.5"
            className="fill-emerald-500"
          />
        ))}
        <text x={left} y={height - 8} className="fill-foreground text-[10px]">
          {buckets[0].offset ?? '0s'}
        </text>
        <text
          x={width - right}
          y={height - 8}
          textAnchor="end"
          className="fill-foreground text-[10px]"
        >
          {buckets[buckets.length - 1].offset ?? '0s'}
        </text>
      </svg>
    </div>
  )
}

const ReportView: FC<{ report: TestRunReport }> = ({ report }) => {
  const { run } = report
  const { configuration, summary } = run
  const statusCounts = Object.entries(summary.httpStatusCounts ?? {}).sort(
    ([left], [right]) => Number(left) - Number(right),
  )
  const errors = report.errors ?? []

  return (
    <div className="flex flex-col gap-6" data-testid="test-run-report">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Metric
          label="Attempted inputs"
          value={formatCount(summary.attemptedInputs)}
          hint={`${formatCount(summary.scheduledInputs)} scheduled of ${formatCount(summary.plannedInputs)} planned`}
        />
        <Metric
          label="Accepted"
          value={formatCount(summary.acceptedInputs)}
          hint="HTTP 2xx responses"
          tone="text-emerald-600 dark:text-emerald-500"
        />
        <Metric
          label="Rejected"
          value={formatCount(summary.rejectedInputs)}
          hint="Non-2xx responses"
          tone={numericValue(summary.rejectedInputs) > 0 ? 'text-destructive' : undefined}
        />
        <Metric
          label="Submission errors"
          value={formatCount(summary.submissionErrors)}
          hint="Transport failures or missing responses"
          tone={numericValue(summary.submissionErrors) > 0 ? 'text-destructive' : undefined}
        />
      </div>

      <div className="rounded-lg border border-blue-200 bg-blue-50 px-4 py-3 text-xs text-blue-900 dark:border-blue-900 dark:bg-blue-950/40 dark:text-blue-200">
        Accepted inputs were admitted by the channel trigger. This report does not verify downstream
        execution.
      </div>

      <Section
        title="Throughput"
        description={`${formatCount(summary.achievedRequestsPerSecond)} attempted requests/s · ${formatCount(summary.acceptedRequestsPerSecond)} accepted inputs/s · ${formatDuration(summary.elapsed)} elapsed`}
      >
        {(report.buckets?.length ?? 0) > 0 ? (
          <ThroughputChart report={report} />
        ) : (
          <div className="rounded-lg border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
            This report does not contain per-second throughput buckets.
          </div>
        )}
      </Section>

      <Section
        title="Submission latency"
        description="HTTP round-trip time, including time until transport errors."
      >
        <div className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border bg-border sm:grid-cols-3 lg:grid-cols-6">
          {(
            [
              ['Mean', report.latencyMs.mean],
              ['p50', report.latencyMs.p50],
              ['p90', report.latencyMs.p90],
              ['p95', report.latencyMs.p95],
              ['p99', report.latencyMs.p99],
              ['Max', report.latencyMs.max],
            ] as Array<[string, number | undefined]>
          ).map(([label, value]) => (
            <div key={label} className="bg-card px-4 py-3">
              <p className="text-xs text-muted-foreground">{label}</p>
              <p className="mt-1 text-sm font-medium tabular-nums">{formatMilliseconds(value)}</p>
            </div>
          ))}
        </div>
      </Section>

      <div className="grid gap-6 lg:grid-cols-2">
        <Section title="HTTP responses">
          {statusCounts.length === 0 ? (
            <p className="rounded-lg border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
              No HTTP responses recorded.
            </p>
          ) : (
            <div className="flex flex-wrap gap-2 rounded-lg border bg-card p-4">
              {statusCounts.map(([status, count]) => (
                <Badge
                  key={status}
                  variant={status.startsWith('2') ? 'secondary' : 'destructive'}
                  className="px-3 py-1 font-mono"
                >
                  {status} <span className="ml-1 tabular-nums">{formatCount(count)}</span>
                </Badge>
              ))}
            </div>
          )}
        </Section>

        <Section title="Run configuration">
          <dl className="grid grid-cols-2 gap-x-4 gap-y-3 rounded-lg border bg-card p-4">
            <Detail label="Duration">{formatDuration(configuration.duration)}</Detail>
            <Detail label="Maximum rate">
              {formatCount(configuration.maxRequestsPerSecond)} requests/s
            </Detail>
            <Detail label="Lifecycle curve">{formatCurve(configuration.lifecycleCurve)}</Detail>
            <Detail label="Payloads">{formatCount(configuration.payloads?.length ?? 0)}</Detail>
            <Detail label="Plan fingerprint" className="col-span-2">
              <span className="font-mono text-xs">{configuration.planFingerprint}</span>
            </Detail>
          </dl>
        </Section>
      </div>

      <Section title={`Aggregated errors${errors.length ? ` (${errors.length})` : ''}`}>
        {errors.length === 0 ? (
          <p className="rounded-lg border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
            No aggregated errors recorded.
          </p>
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <table className="w-full text-sm">
              <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
                <tr>
                  <th className="px-4 py-2 font-medium">Code</th>
                  <th className="px-4 py-2 font-medium">Message</th>
                  <th className="px-4 py-2 text-right font-medium">Count</th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {errors.map((error, index) => (
                  <tr key={`${error.code}-${index}`}>
                    <td className="px-4 py-3 align-top font-mono text-xs">{error.code}</td>
                    <td className="max-w-lg px-4 py-3 align-top">{error.message}</td>
                    <td className="px-4 py-3 text-right align-top tabular-nums">
                      {formatCount(error.count)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>
    </div>
  )
}

export default ReportView
