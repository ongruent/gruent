import { ClientConfig } from '../..'
import apiRequest from '../../request'
import { ApiResponse } from '../../response'
import { ChannelVersionWithConfig } from './types'

/** Gets a saved version of a channel with its full configuration. */
const getChannelVersion = async (
  key: string,
  config: ClientConfig,
  spaceId: string,
  channelId: string,
  version: number,
): Promise<ApiResponse<ChannelVersionWithConfig>> => {
  const url = new URL(config.url)
  url.pathname = `v1/channels/${channelId}/versions/${version}`

  const query = new URLSearchParams({ spaceId })
  return await apiRequest<ChannelVersionWithConfig>(url, 'GET', null, { authorization: key, query })
}

export default getChannelVersion
