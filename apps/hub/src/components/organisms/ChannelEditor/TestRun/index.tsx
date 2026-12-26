'use client'

import useAuth from '@gruent/hub/hooks/useAuth'
import gruentClient from '@gruent/hub/lib/gruent'
import { Alert, AlertDescription, AlertTitle } from '@gruent/libs/frontend/components/core/alert'
import { Button } from '@gruent/libs/frontend/components/core/button'
import { Input } from '@gruent/libs/frontend/components/core/input'
import { Label } from '@gruent/libs/frontend/components/core/label'
import { Textarea } from '@gruent/libs/frontend/components/core/textarea'
import { addToast } from '@gruent/libs/frontend/hooks/useToast'
import type {
  LifecycleCurve,
  TestRunPayload,
  TestRunStatus,
} from '@gruent/libs/gruent-js/src/channels/testRuns'
import { useQuery } from '@tanstack/react-query'
import { cn } from 'cn'
import {
  ActivityIcon,
  CheckIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  CircleXIcon,
  FlaskConicalIcon,
  LoaderCircleIcon,
  PlusIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  SendIcon,
  Trash2Icon,
} from 'lucide-react'
import { FC, FormEvent, ReactNode, useEffect, useMemo, useRef, useState } from 'react'

type PayloadDraft = TestRunPayload & { key: string }
type DurationUnit = 'seconds' | 'minutes' | 'hours'

type Props = {
  orgId: string
  spaceId: string
  channelId: string
  published: boolean
  runId?: string
  onRunIdChange: (runId?: string) => void
}

const CURVES: { value: LifecycleCurve; name: string; description: string }[] = [
  { value: 'SQUARE', name: 'Square', description: 'Constant maximum rate' },
  { value: 'LINEAR', name: 'Linear', description: 'Steady increase to maximum' },
  { value: 'EASE_IN', name: 'Ease in', description: 'Slow start, accelerating finish' },
  { value: 'EASE_OUT', name: 'Ease out', description: 'Fast start, leveling off' },
]

const TERMINAL_STATUSES: TestRunStatus[] = [
  'RUN_STATUS_COMPLETED',
  'RUN_STATUS_FAILED',
  'RUN_STATUS_CANCELLED',
  'RUN_STATUS_INTERRUPTED',
]

const isTerminal = (status?: TestRunStatus) => !!status && TERMINAL_STATUSES.includes(status)

const formatStatus = (status: TestRunStatus) =>
  ({
    RUN_STATUS_QUEUED: 'Queued',
    RUN_STATUS_CHECKING_READINESS: 'Checking channel',
    RUN_STATUS_RUNNING: 'Running',
    RUN_STATUS_CANCELLING: 'Cancelling',
    RUN_STATUS_COMPLETED: 'Completed',
    RUN_STATUS_FAILED: 'Failed',
    RUN_STATUS_CANCELLED: 'Cancelled',
    RUN_STATUS_INTERRUPTED: 'Interrupted',
  })[status]

const newPayload = (index = 1): PayloadDraft => ({
  key: crypto.randomUUID(),
  id: `Payload ${index}`,
  contentType: 'application/json',
  body: '{}',
})

const plannedInputs = (seconds: number, maximum: number, curve: LifecycleCurve) => {
  if (!Number.isFinite(seconds) || seconds <= 0 || !Number.isFinite(maximum) || maximum < 1)
    return 0
  const meanRate = {
    SQUARE: maximum,
    LINEAR: (maximum + 1) / 2,
    EASE_IN: (maximum + 2) / 3,
    EASE_OUT: (2 * maximum + 1) / 3,
  }[curve]
  return Math.floor(seconds * meanRate)
}

const count = (value?: string | number) => Number(value ?? 0)

const CurvePreview: FC<{ curve: LifecycleCurve; className?: string }> = ({ curve, className }) => {
  const path = {
    SQUARE: 'M2 5 H38',
    LINEAR: 'M2 23 L38 5',
    EASE_IN: 'M2 23 Q3 5 38 5',
    EASE_OUT: 'M2 23 Q37 23 38 5',
  }[curve]
  return (
    <svg viewBox="0 0 40 28" className={cn('h-7 w-10', className)} fill="none" aria-hidden="true">
      <path d="M2 2V25H39" stroke="currentColor" strokeOpacity="0.2" />
      <path d={path} stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    </svg>
  )
}

const FieldError: FC<{ children: ReactNode }> = ({ children }) => (
  <Alert variant="destructive" role="alert">
    <CircleAlertIcon />
    <AlertDescription>{children}</AlertDescription>
  </Alert>
)

const Metric: FC<{ label: string; value: ReactNode; tone?: 'green' | 'red' | 'amber' }> = ({
  label,
  value,
  tone,
}) => (
  <div className="rounded-lg border bg-background px-4 py-3">
    <dt className="text-xs text-muted-foreground">{label}</dt>
    <dd
      className={cn(
        'mt-1 text-xl font-semibold tabular-nums',
        tone === 'green' && 'text-green-700 dark:text-green-400',
        tone === 'red' && 'text-red-600 dark:text-red-400',
        tone === 'amber' && 'text-amber-600 dark:text-amber-400',
      )}
    >
      {value}
    </dd>
  </div>
)

const TestRun: FC<Props> = ({ orgId, spaceId, channelId, published, runId, onRunIdChange }) => {
  const { accessToken } = useAuth()
  const [payloads, setPayloads] = useState<PayloadDraft[]>(() => [
    { ...newPayload(), key: 'payload-1' },
  ])
  const [duration, setDuration] = useState('2')
  const [durationUnit, setDurationUnit] = useState<DurationUnit>('minutes')
  const [maximumRate, setMaximumRate] = useState('10')
  const [curve, setCurve] = useState<LifecycleCurve>('SQUARE')
  const [starting, setStarting] = useState(false)
  const [formError, setFormError] = useState<string>()
  const notifiedRun = useRef<string | undefined>(undefined)
  const notifiedError = useRef<string | undefined>(undefined)

  const durationSeconds = useMemo(() => {
    const multiplier = { seconds: 1, minutes: 60, hours: 3600 }[durationUnit]
    return Number(duration) * multiplier
  }, [duration, durationUnit])
  const estimatedInputs = plannedInputs(durationSeconds, Number(maximumRate), curve)

  const {
    data: run,
    error,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: ['channelTestRun', spaceId, channelId, runId],
    enabled: !!runId && !!accessToken,
    refetchInterval: (query) => {
      if (query.state.error?.message === 'API route not found') return false
      return isTerminal(query.state.data?.status) ? false : 2000
    },
    queryFn: async () => {
      if (!accessToken || !runId) throw new Error('Your session is not available.')
      const { data, errors } = await gruentClient(accessToken).channels.testRuns.get(
        spaceId,
        channelId,
        runId,
      )
      if (errors?.length) throw new Error(errors.join(' '))
      if (!data) throw new Error('The test service did not return this run.')
      return data
    },
  })

  useEffect(() => {
    if (!error || notifiedError.current === error.message) return
    notifiedError.current = error.message
    addToast({ title: 'Could not refresh test run', body: error.message, level: 'error' })
  }, [error])

  useEffect(() => {
    if (!run || !isTerminal(run.status) || notifiedRun.current === run.runId) return
    notifiedRun.current = run.runId
    const success = run.status === 'RUN_STATUS_COMPLETED'
    addToast({
      title: success ? 'Test run completed' : 'Test run stopped',
      body: success
        ? 'All scheduled inputs have been processed.'
        : (run.error?.message ?? formatStatus(run.status)),
      level: success ? 'success' : 'error',
    })
  }, [run])

  const updatePayload = (key: string, field: keyof TestRunPayload, value: string) => {
    setPayloads((current) =>
      current.map((payload) => (payload.key === key ? { ...payload, [field]: value } : payload)),
    )
    setFormError(undefined)
  }

  const startRun = async (event: FormEvent) => {
    event.preventDefault()
    setFormError(undefined)
    if (!accessToken || !published || starting) return

    const payloadIds = payloads.map((payload) => payload.id.trim())
    if (payloadIds.some((id) => !id) || new Set(payloadIds).size !== payloadIds.length) {
      setFormError('Each payload needs a unique name.')
      return
    }
    if (payloads.some((payload) => !payload.contentType.trim())) {
      setFormError('Each payload needs a content type.')
      return
    }
    try {
      for (const payload of payloads) {
        if (/(^|\/)json$|\+json$/i.test(payload.contentType.trim()) && payload.body.trim()) {
          JSON.parse(payload.body)
        }
        if (new TextEncoder().encode(payload.body).length > 512 * 1024) {
          throw new Error('Payload bodies must be 512 KiB or smaller.')
        }
      }
    } catch (validationError) {
      setFormError(
        validationError instanceof Error && validationError.message.includes('512 KiB')
          ? validationError.message
          : 'JSON payloads must contain valid JSON.',
      )
      return
    }
    if (!Number.isFinite(durationSeconds) || durationSeconds <= 0) {
      setFormError('Enter a test duration greater than zero.')
      return
    }
    if (!Number.isFinite(Number(maximumRate)) || Number(maximumRate) < 1) {
      setFormError('Maximum requests per second must be at least 1.')
      return
    }

    setStarting(true)
    try {
      const { data, errors } = await gruentClient(accessToken).channels.testRuns.create(
        orgId,
        spaceId,
        channelId,
        {
          payloads: payloads.map(({ id, contentType, body }) => ({
            id: id.trim(),
            contentType: contentType.trim(),
            body,
          })),
          durationSeconds,
          maxRequestsPerSecond: Number(maximumRate),
          lifecycleCurve: curve,
        },
      )
      if (errors?.length) throw new Error(errors.join(' '))
      if (!data?.id) throw new Error('The test service did not return a run ID.')
      notifiedError.current = undefined
      onRunIdChange(data.id)
      addToast({
        title: 'Test run started',
        body: `${estimatedInputs.toLocaleString()} inputs planned over ${durationSeconds} seconds.`,
        level: 'success',
      })
    } catch (startError) {
      const message =
        startError instanceof Error
          ? startError.message
          : 'The test service is unavailable. Try again later.'
      setFormError(message)
      addToast({ title: 'Could not start test run', body: message, level: 'error' })
    } finally {
      setStarting(false)
    }
  }

  if (runId) {
    const status = run?.status
    const planned = count(run?.summary?.plannedInputs ?? run?.configuration?.plannedInputs)
    const attempted = count(run?.summary?.attemptedInputs)
    const progress = planned > 0 ? Math.min(100, (attempted / planned) * 100) : 0
    const failed = status === 'RUN_STATUS_FAILED' || status === 'RUN_STATUS_INTERRUPTED'

    return (
      <div className="space-y-6" data-testid="test-run-progress">
        <div className="rounded-xl border bg-muted/20 p-5">
          <div className="flex items-center gap-3">
            <span
              className={cn(
                'flex size-10 items-center justify-center rounded-full bg-primary/10 text-primary',
                status === 'RUN_STATUS_COMPLETED' && 'bg-green-500/10 text-green-600',
                failed && 'bg-destructive/10 text-destructive',
              )}
            >
              {status === 'RUN_STATUS_COMPLETED' ? (
                <CircleCheckIcon className="size-5" />
              ) : failed ? (
                <CircleXIcon className="size-5" />
              ) : (
                <ActivityIcon className={cn('size-5', !isTerminal(status) && 'animate-pulse')} />
              )}
            </span>
            <div className="min-w-0 grow">
              <h3 className="font-semibold">
                {status ? formatStatus(status) : 'Starting test run'}
              </h3>
              <p className="truncate font-mono text-xs text-muted-foreground">{runId}</p>
            </div>
            {!isTerminal(status) && !error && (
              <span className="text-xs text-muted-foreground">Live</span>
            )}
          </div>

          <div className="mt-6 flex items-end justify-between gap-4">
            <div>
              <p className="text-3xl font-semibold tracking-tight tabular-nums">
                {attempted.toLocaleString()}
                <span className="ml-1 text-base font-normal text-muted-foreground">
                  / {planned.toLocaleString()}
                </span>
              </p>
              <p className="mt-1 text-xs text-muted-foreground">Inputs attempted</p>
            </div>
            <span className="text-sm font-medium tabular-nums">{Math.round(progress)}%</span>
          </div>
          <div
            className="mt-3 h-2 overflow-hidden rounded-full bg-muted"
            role="progressbar"
            aria-label="Test run progress"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(progress)}
          >
            <div
              className={cn(
                'h-full rounded-full bg-primary transition-[width] duration-500',
                status === 'RUN_STATUS_COMPLETED' && 'bg-green-500',
                failed && 'bg-destructive',
              )}
              style={{ width: `${progress}%` }}
            />
          </div>
        </div>

        {error && (
          <div className="space-y-3">
            <FieldError>{error.message}</FieldError>
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={() => refetch()} disabled={isFetching}>
                <RefreshCwIcon className={cn(isFetching && 'animate-spin')} /> Try again
              </Button>
              <Button variant="outline" size="sm" onClick={() => onRunIdChange(undefined)}>
                <RotateCcwIcon /> New test run
              </Button>
            </div>
          </div>
        )}

        {run?.error && (
          <Alert variant="destructive">
            <CircleXIcon />
            <AlertTitle>{run.error.code || 'The test run did not complete'}</AlertTitle>
            <AlertDescription>{run.error.message}</AlertDescription>
          </Alert>
        )}

        <dl className="grid grid-cols-2 gap-3">
          <Metric
            label="Accepted"
            value={count(run?.summary?.acceptedInputs).toLocaleString()}
            tone="green"
          />
          <Metric
            label="Rejected"
            value={count(run?.summary?.rejectedInputs).toLocaleString()}
            tone="red"
          />
          <Metric
            label="Submission errors"
            value={count(run?.summary?.submissionErrors).toLocaleString()}
            tone="amber"
          />
          <Metric
            label="Achieved rate"
            value={`${(run?.summary?.achievedRequestsPerSecond ?? 0).toFixed(1)} /s`}
          />
        </dl>

        <div className="flex items-center justify-between gap-4 text-xs text-muted-foreground">
          <span>Elapsed: {run?.summary?.elapsed ?? '0s'}</span>
          {isTerminal(status) ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                onRunIdChange(undefined)
                setFormError(undefined)
              }}
            >
              <RotateCcwIcon /> New test run
            </Button>
          ) : (
            <span>Updates every 2 seconds</span>
          )}
        </div>
      </div>
    )
  }

  return (
    <form className="space-y-7" onSubmit={startRun} data-testid="test-run-form">
      <section>
        <div className="flex items-center justify-between gap-4">
          <div>
            <h3 className="text-sm font-semibold">Payloads</h3>
            <p className="mt-1 text-xs text-muted-foreground">
              Sent in round-robin order during the test.
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setPayloads((current) => [...current, newPayload(current.length + 1)])}
          >
            <PlusIcon /> Add payload
          </Button>
        </div>
        <div className="mt-4 space-y-3">
          {payloads.map((payload, index) => (
            <div key={payload.key} className="rounded-lg border bg-muted/10 p-4">
              <div className="flex items-center gap-3">
                <span className="flex size-6 items-center justify-center rounded-md bg-muted text-xs font-medium">
                  {index + 1}
                </span>
                <h4 className="grow text-sm font-medium">Input payload</h4>
                {payloads.length > 1 && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Remove payload ${index + 1}`}
                    onClick={() =>
                      setPayloads((current) => current.filter(({ key }) => key !== payload.key))
                    }
                  >
                    <Trash2Icon />
                  </Button>
                )}
              </div>
              <div className="mt-4 grid grid-cols-2 gap-3">
                <div className="space-y-2">
                  <Label htmlFor={`payload-name-${payload.key}`}>Name</Label>
                  <Input
                    id={`payload-name-${payload.key}`}
                    value={payload.id}
                    onChange={(event) => updatePayload(payload.key, 'id', event.target.value)}
                    placeholder="Payload name"
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor={`payload-type-${payload.key}`}>Content type</Label>
                  <Input
                    id={`payload-type-${payload.key}`}
                    value={payload.contentType}
                    onChange={(event) =>
                      updatePayload(payload.key, 'contentType', event.target.value)
                    }
                    placeholder="application/json"
                  />
                </div>
              </div>
              <div className="mt-3 space-y-2">
                <Label htmlFor={`payload-body-${payload.key}`}>Body</Label>
                <Textarea
                  id={`payload-body-${payload.key}`}
                  className="max-h-64 min-h-28 resize-y font-mono text-xs"
                  value={payload.body}
                  onChange={(event) => updatePayload(payload.key, 'body', event.target.value)}
                  spellCheck={false}
                  placeholder='{"message":"Hello"}'
                />
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="space-y-4">
        <div>
          <h3 className="text-sm font-semibold">Load profile</h3>
          <p className="mt-1 text-xs text-muted-foreground">
            Control how long the test runs and how quickly requests are sent.
          </p>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div className="space-y-2">
            <Label htmlFor="test-duration">Duration</Label>
            <div className="flex gap-2">
              <Input
                id="test-duration"
                type="number"
                min="0"
                step="any"
                value={duration}
                onChange={(event) => {
                  setDuration(event.target.value)
                  setFormError(undefined)
                }}
              />
              <div
                className="flex h-9 shrink-0 items-center rounded-md border bg-muted/50 p-0.5"
                role="group"
                aria-label="Duration unit"
              >
                {(['seconds', 'minutes', 'hours'] as DurationUnit[]).map((unit) => (
                  <button
                    key={unit}
                    type="button"
                    aria-label={unit[0].toUpperCase() + unit.slice(1)}
                    aria-pressed={durationUnit === unit}
                    className={cn(
                      'h-full rounded px-2 text-xs text-muted-foreground transition-colors hover:text-foreground',
                      durationUnit === unit && 'bg-background text-foreground shadow-xs',
                    )}
                    onClick={() => setDurationUnit(unit)}
                  >
                    {{ seconds: 'sec', minutes: 'min', hours: 'hr' }[unit]}
                  </button>
                ))}
              </div>
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="test-max-rate">Maximum requests / second</Label>
            <Input
              id="test-max-rate"
              type="number"
              min="1"
              step="any"
              value={maximumRate}
              onChange={(event) => {
                setMaximumRate(event.target.value)
                setFormError(undefined)
              }}
            />
          </div>
        </div>
        <div className="grid grid-cols-2 gap-2" role="group" aria-label="Lifecycle curve">
          {CURVES.map((option) => (
            <button
              key={option.value}
              type="button"
              aria-pressed={curve === option.value}
              onClick={() => setCurve(option.value)}
              className={cn(
                'relative flex items-center gap-2 rounded-lg border p-3 text-left transition-colors hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                curve === option.value && 'border-primary bg-primary/5',
              )}
            >
              <CurvePreview
                curve={option.value}
                className={cn(
                  'shrink-0 text-muted-foreground',
                  curve === option.value && 'text-primary',
                )}
              />
              <span className="min-w-0">
                <span className="block text-sm font-medium">{option.name}</span>
                <span className="mt-0.5 block text-[11px] leading-4 text-muted-foreground">
                  {option.description}
                </span>
              </span>
              {curve === option.value && (
                <CheckIcon className="absolute top-2 right-2 size-3.5 text-primary" />
              )}
            </button>
          ))}
        </div>
        <div className="flex items-center gap-3 rounded-lg bg-muted/50 px-4 py-3">
          <ActivityIcon className="size-4 shrink-0 text-muted-foreground" />
          <p className="grow text-xs text-muted-foreground">
            Approximately{' '}
            <strong className="font-medium text-foreground">
              {estimatedInputs.toLocaleString()} inputs
            </strong>{' '}
            planned for this run
          </p>
        </div>
      </section>

      {formError && <FieldError>{formError}</FieldError>}
      {!published && (
        <p className="flex items-start gap-2 rounded-lg border border-dashed p-3 text-xs text-muted-foreground">
          <CircleAlertIcon className="mt-0.5 size-3.5 shrink-0" />
          Publish the channel before starting a test run.
        </p>
      )}

      <Button type="submit" className="w-full" disabled={!published || starting || !accessToken}>
        {starting ? <LoaderCircleIcon className="animate-spin" /> : <SendIcon />}
        {starting ? 'Starting test…' : 'Start test run'}
      </Button>
      <p className="flex items-start gap-2 text-xs leading-5 text-muted-foreground">
        <FlaskConicalIcon className="mt-0.5 size-3.5 shrink-0" />
        Tests run against the currently published channel. Usage is based on compute and memory, not
        invocation count.
      </p>
    </form>
  )
}

export default TestRun
