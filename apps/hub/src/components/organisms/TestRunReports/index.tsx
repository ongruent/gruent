'use client'

import useAuth from '@gruent/hub/hooks/useAuth'
import gruentClient from '@gruent/hub/lib/gruent'
import { Alert, AlertDescription, AlertTitle } from '@gruent/libs/frontend/components/core/alert'
import { Button } from '@gruent/libs/frontend/components/core/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@gruent/libs/frontend/components/core/dialog'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@gruent/libs/frontend/components/core/empty'
import { Skeleton } from '@gruent/libs/frontend/components/core/skeleton'
import type { TestRunReport } from '@gruent/libs/gruent-js/src/testRuns/reportTypes'
import { useQuery } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { ChevronLeftIcon, ChevronRightIcon, CircleXIcon, FileTextIcon } from 'lucide-react'
import { FC, useEffect, useState } from 'react'
import ReportView from './ReportView'

type Props = {
  orgId: string
  spaceId: string
  channelId: string
  /** Open directly on one report; omit to browse all stored reports for the channel. */
  runId?: string
  variant?: 'icon' | 'button'
}

const TestRunReports: FC<Props> = ({ orgId, spaceId, channelId, runId, variant = 'button' }) => {
  const { accessToken } = useAuth()
  const [open, setOpen] = useState(false)
  const [selectedRunId, setSelectedRunId] = useState(runId)
  const browsing = !runId && !selectedRunId

  useEffect(() => {
    setSelectedRunId(runId)
  }, [orgId, spaceId, channelId, runId])

  const reportsQuery = useQuery({
    queryKey: ['testRunReports', orgId, spaceId, channelId],
    enabled: open && browsing && !!accessToken,
    queryFn: async () => {
      if (!accessToken) throw new Error('Invalid auth session.')
      const { data, errors } = await gruentClient(accessToken).testRuns.reports.list(
        orgId,
        spaceId,
        channelId,
      )
      if (errors && errors.length > 0) throw new Error(errors[0])
      if (!data) throw new Error('Invalid test report list.')
      return data
    },
  })

  const reportQuery = useQuery({
    queryKey: ['testRunReport', orgId, spaceId, channelId, selectedRunId],
    enabled: open && !!selectedRunId && !!accessToken,
    queryFn: async (): Promise<TestRunReport> => {
      if (!accessToken || !selectedRunId) throw new Error('Invalid report request.')
      const { data, errors } = await gruentClient(accessToken).testRuns.reports.get(
        orgId,
        spaceId,
        channelId,
        selectedRunId,
      )
      if (errors && errors.length > 0) throw new Error(errors[0])
      if (!data?.report) throw new Error('Invalid test report.')
      return data.report
    },
  })

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen)
    if (!nextOpen) setSelectedRunId(runId)
  }

  const reports = reportsQuery.data ?? []
  const activeError = browsing ? reportsQuery.error : reportQuery.error
  const activePending = browsing ? reportsQuery.isPending : reportQuery.isPending

  return (
    <>
      {variant === 'icon' ? (
        <Button
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground"
          aria-label="Test reports"
          title="Test reports"
          onClick={() => setOpen(true)}
        >
          <FileTextIcon />
        </Button>
      ) : (
        <Button variant="outline" onClick={() => setOpen(true)}>
          <FileTextIcon />
          <span>Test reports</span>
        </Button>
      )}

      <Dialog open={open} onOpenChange={handleOpenChange}>
        <DialogContent className="flex max-h-[90vh] flex-col gap-0 overflow-hidden p-0 sm:max-w-5xl">
          <DialogHeader className="shrink-0 border-b px-6 py-5 pr-12">
            {!runId && selectedRunId && (
              <Button
                variant="ghost"
                size="sm"
                className="-ml-2.5 mb-2 w-fit text-muted-foreground"
                onClick={() => setSelectedRunId(undefined)}
              >
                <ChevronLeftIcon /> All test reports
              </Button>
            )}
            <DialogTitle>{browsing ? 'Test reports' : 'Test run report'}</DialogTitle>
            <DialogDescription>
              {browsing ? 'Select a stored test run report to inspect its results.' : selectedRunId}
            </DialogDescription>
          </DialogHeader>

          <div
            className="min-h-0 grow overflow-y-auto p-6"
            tabIndex={0}
            role="region"
            aria-label="Test report content"
          >
            {activeError && (
              <Alert variant="destructive">
                <CircleXIcon />
                <AlertTitle>
                  {browsing
                    ? 'Could not retrieve test reports'
                    : 'Could not retrieve the test report'}
                </AlertTitle>
                <AlertDescription>{activeError.message}</AlertDescription>
              </Alert>
            )}

            {!activeError && activePending && (
              <div className="flex flex-col gap-3" role="status" aria-label="Loading test report">
                <Skeleton className="h-24 w-full" />
                <Skeleton className="h-56 w-full" />
                <Skeleton className="h-32 w-full" />
              </div>
            )}

            {!activeError && !activePending && browsing && reports.length === 0 && (
              <Empty className="border py-12">
                <EmptyHeader>
                  <EmptyMedia variant="icon">
                    <FileTextIcon />
                  </EmptyMedia>
                  <EmptyTitle>No test reports yet</EmptyTitle>
                  <EmptyDescription>Completed test run reports will appear here.</EmptyDescription>
                </EmptyHeader>
              </Empty>
            )}

            {!activeError && !activePending && browsing && reports.length > 0 && (
              <ul className="divide-y overflow-hidden rounded-lg border bg-card">
                {reports.map((report) => (
                  <li key={report.runId}>
                    <button
                      type="button"
                      className="group flex w-full items-center gap-4 px-4 py-4 text-left transition-colors hover:bg-muted/50 focus-visible:bg-muted/50 focus-visible:outline-none"
                      onClick={() => setSelectedRunId(report.runId)}
                      data-testid={`test-report-${report.runId}`}
                    >
                      <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground">
                        <FileTextIcon className="size-4" />
                      </span>
                      <span className="min-w-0 grow">
                        <span className="block truncate font-mono text-sm font-medium">
                          {report.runId}
                        </span>
                        <span className="mt-0.5 block text-xs text-muted-foreground">
                          Stored {dayjs(report.lastModified).format('MMM D, YYYY [at] h:mm A')}
                        </span>
                      </span>
                      <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
                    </button>
                  </li>
                ))}
              </ul>
            )}

            {!activeError && !activePending && !browsing && reportQuery.data && (
              <ReportView report={reportQuery.data} />
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

export default TestRunReports
