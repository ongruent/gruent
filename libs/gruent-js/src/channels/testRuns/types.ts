export type TestRunPayload = {
  id: string
  contentType: string
  body: string
}

export type LifecycleCurve = 'SQUARE' | 'LINEAR' | 'EASE_IN' | 'EASE_OUT'

export type CreateTestRunInput = {
  payloads: TestRunPayload[]
  durationSeconds: number
  maxRequestsPerSecond: number
  lifecycleCurve: LifecycleCurve
  planFingerprint?: string
  maxTotalInputs?: number
}

export type TestRunStatus =
  | 'RUN_STATUS_QUEUED'
  | 'RUN_STATUS_CHECKING_READINESS'
  | 'RUN_STATUS_RUNNING'
  | 'RUN_STATUS_CANCELLING'
  | 'RUN_STATUS_COMPLETED'
  | 'RUN_STATUS_FAILED'
  | 'RUN_STATUS_CANCELLED'
  | 'RUN_STATUS_INTERRUPTED'

type Count = string | number

export type TestRun = {
  runId: string
  status: TestRunStatus
  configuration?: {
    plannedInputs?: Count
    duration?: string
    maxRequestsPerSecond?: number
    lifecycleCurve?: string
  }
  summary?: {
    plannedInputs?: Count
    scheduledInputs?: Count
    attemptedInputs?: Count
    acceptedInputs?: Count
    rejectedInputs?: Count
    submissionErrors?: Count
    elapsed?: string
    achievedRequestsPerSecond?: number
    acceptedRequestsPerSecond?: number
    httpStatusCounts?: Record<string, Count>
  }
  error?: {
    code?: string
    message?: string
  }
}
