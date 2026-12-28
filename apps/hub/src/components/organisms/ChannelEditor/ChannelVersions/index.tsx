'use client'

import RelativeTime from '@gruent/hub/components/atoms/RelativeTime'
import useAuth from '@gruent/hub/hooks/useAuth'
import gruentClient from '@gruent/hub/lib/gruent'
import useChannelEditorStore from '@gruent/hub/stores/channelEditorStore'
import { Badge } from '@gruent/libs/frontend/components/core/badge'
import { Button } from '@gruent/libs/frontend/components/core/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@gruent/libs/frontend/components/core/dropdown-menu'
import { useInfiniteQuery } from '@tanstack/react-query'
import { HistoryIcon, LoaderCircleIcon } from 'lucide-react'
import { FC, useState } from 'react'
import useChannelVersion, { channelVersionsKey } from './useChannelVersion'

const VERSIONS_PER_PAGE = 25

type Props = {
  spaceId: string
  channelId: string
}

/** Dropdown of the channel's saved versions. Selecting one shows it in the editor. */
const ChannelVersions: FC<Props> = ({ spaceId, channelId }) => {
  const { accessToken } = useAuth()
  const [open, setOpen] = useState(false)
  const viewedVersion = useChannelEditorStore((state) => state.viewedVersion)
  const { view } = useChannelVersion(spaceId, channelId)

  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery({
      queryKey: channelVersionsKey(spaceId, channelId),
      enabled: open && !!accessToken,
      initialPageParam: 1,
      queryFn: async ({ pageParam }) => {
        if (!accessToken) throw new Error('Invalid auth session.')
        const response = await gruentClient(accessToken).channels.versions.list(
          spaceId,
          channelId,
          { page: pageParam, resultsPerPage: VERSIONS_PER_PAGE },
        )
        if (response.errors && response.errors.length > 0) throw new Error(response.errors[0])
        return { versions: response.data ?? [], totalPages: response.totalPages ?? 1 }
      },
      getNextPageParam: ({ totalPages }, _pages, page) =>
        page < totalPages ? page + 1 : undefined,
    })

  const versions = data?.pages.flatMap((page) => page.versions) ?? []

  return (
    <DropdownMenu modal={false} open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          className="text-muted-foreground"
          aria-label="Channel versions"
          title="Channel versions"
          disabled={view.isPending}
        >
          {view.isPending ? <LoaderCircleIcon className="animate-spin" /> : <HistoryIcon />}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="max-h-96 w-80" data-testid="channel-versions">
        <DropdownMenuLabel>Versions</DropdownMenuLabel>
        <DropdownMenuSeparator />
        {error && <p className="px-2 py-3 text-sm text-destructive">{error.message}</p>}
        {!error && isPending && (
          <div className="flex justify-center py-4" role="status" aria-label="Loading versions">
            <LoaderCircleIcon className="size-4 animate-spin text-muted-foreground" />
          </div>
        )}
        {!error && !isPending && versions.length === 0 && (
          <p className="px-2 py-3 text-sm text-muted-foreground">
            No versions yet. Save the channel to create one.
          </p>
        )}
        {versions.map(({ version, createdAt, createdByName, publishedAt }, index) => (
          <DropdownMenuItem
            key={version}
            className={version === viewedVersion ? 'bg-accent' : undefined}
            onSelect={() => view.mutate(version)}
          >
            <span className="min-w-0 grow">
              <span className="block font-medium">Version {version}</span>
              <span className="flex gap-1 text-xs text-muted-foreground [&_time]:text-xs">
                <RelativeTime value={createdAt} />
                {createdByName && <span className="truncate">by {createdByName}</span>}
              </span>
            </span>
            {index === 0 && <Badge variant="secondary">Latest</Badge>}
            {publishedAt && (
              <Badge
                variant="outline"
                title={`Last published ${new Date(publishedAt).toLocaleString()}`}
              >
                Deployed
              </Badge>
            )}
          </DropdownMenuItem>
        ))}
        {hasNextPage && (
          <DropdownMenuItem
            className="justify-center text-muted-foreground"
            disabled={isFetchingNextPage}
            onSelect={(e) => {
              e.preventDefault() // keep the menu open
              fetchNextPage()
            }}
          >
            {isFetchingNextPage ? 'Loading…' : 'Show older versions'}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export default ChannelVersions
