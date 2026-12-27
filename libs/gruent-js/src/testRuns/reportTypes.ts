export type TestRunReportListItem = {
  runId: string
  lastModified: string
}

export type TestRunSummary = {
  plannedInputs?: string
  scheduledInputs?: string
  attemptedInputs?: string
  acceptedInputs?: string
  rejectedInputs?: string
  submissionErrors?: string
  elapsed?: string
  achievedRequestsPerSecond?: number
  acceptedRequestsPerSecond?: number
  httpStatusCounts?: Record<string, string>
}

export type TestRunConfiguration = {
  orgId: string
  spaceId: string
  channelId: string
  planFingerprint?: string
  payloads?: Array<{
    id: string
    contentType: string
    sizeBytes: string
    sha256: string
  }>
  duration: string
  maxRequestsPerSecond?: number
  lifecycleCurve: string
  maxTotalInputs?: string
  plannedInputs?: string
}

export type TestRun = {
  runId: string
  configuration: TestRunConfiguration
  status: string
  createdAt?: string
  startedAt?: string
  finishedAt?: string
  summary: TestRunSummary
}

export type LatencyMetrics = {
  count?: string
  min?: number
  mean?: number
  p50?: number
  p90?: number
  p95?: number
  p99?: number
  max?: number
}

export type TestRunReport = {
  apiVersion: 'gruent.com/v1'
  kind: 'ChannelTestReport'
  run: TestRun
  latencyMs: LatencyMetrics
  buckets?: Array<{
    offset?: string
    targetRequestsPerSecond?: number
    attemptedInputs?: string
    acceptedInputs?: string
    rejectedInputs?: string
    submissionErrors?: string
    latencyMs: LatencyMetrics
  }>
  errors?: Array<{
    code: string
    message: string
    count?: string
    firstOccurredAt?: string
    lastOccurredAt?: string
  }>
  downstreamValidationStatus: string
}
