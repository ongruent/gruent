import useAuth from '@gruent/hub/hooks/useAuth'
import gruentClient from '@gruent/hub/lib/gruent'
import useChannelEditorStore from '@gruent/hub/stores/channelEditorStore'
import { toChannelConfig } from '@gruent/libs/frontend/hooks/useChannelConfig'
import { addToast } from '@gruent/libs/frontend/hooks/useToast'
import type { ChannelConfig } from '@gruent/libs/legacy/engine/channels/index'
import type { Channel } from '@prisma/client'
import { useMutation, useQueryClient } from '@tanstack/react-query'

export const channelVersionsKey = (spaceId: string, channelId: string) => [
  'channelVersions',
  spaceId,
  channelId,
]

/** Shows a saved version in the editor, and restores the version that is shown. */
const useChannelVersion = (spaceId: string, channelId: string) => {
  const { accessToken } = useAuth()
  const queryClient = useQueryClient()

  const view = useMutation({
    mutationFn: async (version: number) => {
      if (!accessToken) throw new Error('Invalid auth session.')
      const { data, errors } = await gruentClient(accessToken).channels.versions.get(
        spaceId,
        channelId,
        version,
      )
      if (errors && errors.length > 0) throw new Error(errors[0])
      if (!data) throw new Error('Invalid channel version.')
      return data
    },
    onSuccess: ({ version, config }) =>
      useChannelEditorStore.getState().viewVersion(version, config),
    onError: (error) =>
      addToast({ title: 'Could not open the version', body: error.message, level: 'error' }),
  })

  const restore = useMutation({
    mutationFn: async () => {
      if (!accessToken) throw new Error('Invalid auth session.')
      const { channelName, draft, viewedVersion, steps, edges, notes, runtime } =
        useChannelEditorStore.getState()
      if (!draft || viewedVersion === null) throw new Error('No version is open.')

      const save = async (config: ChannelConfig) => {
        const { errors } = await gruentClient(accessToken).channels.updateConfig(
          spaceId,
          channelId,
          config,
        )
        if (errors && errors.length > 0) throw new Error(errors[0])
      }

      // Save the draft first so that restoring never discards unsaved changes. The API ignores this if the
      // draft has none.
      await save(
        toChannelConfig(
          channelId,
          channelName,
          draft.runtime,
          draft.steps,
          draft.edges,
          draft.notes,
        ),
      )
      const config = toChannelConfig(channelId, channelName, runtime, steps, edges, notes)
      await save(config)
      return { config, version: viewedVersion }
    },
    onSuccess: ({ config, version }) => {
      useChannelEditorStore.getState().adoptVersion()
      // Keep the cached channel in step, or reopening the editor would load the old draft first
      queryClient.setQueryData<Channel>(
        ['channels', spaceId, channelId],
        (channel) => channel && { ...channel, config },
      )
      addToast({
        title: `Restored version ${version}`,
        body: 'It is now the draft. Publish the channel to deploy it.',
        level: 'success',
      })
    },
    onError: (error) =>
      addToast({ title: 'Could not restore the version', body: error.message, level: 'error' }),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: channelVersionsKey(spaceId, channelId) }),
  })

  return { view, restore }
}

export default useChannelVersion
