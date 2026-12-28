'use client'

import useChannelEditorStore from '@gruent/hub/stores/channelEditorStore'
import { Button } from '@gruent/libs/frontend/components/core/button'
import { HistoryIcon, LoaderCircleIcon } from 'lucide-react'
import { FC } from 'react'
import useChannelVersion from './useChannelVersion'

type Props = {
  spaceId: string
  channelId: string
}

/** Shown above the editor while a saved version is open read-only. */
const VersionBanner: FC<Props> = ({ spaceId, channelId }) => {
  const viewedVersion = useChannelEditorStore((state) => state.viewedVersion)
  const exitVersion = useChannelEditorStore((state) => state.exitVersion)
  const { restore } = useChannelVersion(spaceId, channelId)

  if (viewedVersion === null) return null

  return (
    <div
      className="flex shrink-0 items-center gap-3 border-t border-sidebar-border bg-muted px-4 py-2 text-sm"
      role="status"
      data-testid="channel-version-banner"
    >
      <HistoryIcon className="size-4 shrink-0 text-muted-foreground" />
      <p className="min-w-0 grow">
        <span className="font-medium">Viewing version {viewedVersion}.</span>{' '}
        <span className="text-muted-foreground">
          Restoring it creates a new version. Your current draft stays in the history.
        </span>
      </p>
      <Button variant="outline" size="sm" disabled={restore.isPending} onClick={exitVersion}>
        Back to draft
      </Button>
      <Button size="sm" disabled={restore.isPending} onClick={() => restore.mutate()}>
        {restore.isPending && <LoaderCircleIcon className="animate-spin" />}
        Restore this version
      </Button>
    </div>
  )
}

export default VersionBanner
