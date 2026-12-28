import { ClientConfig } from '../..'
import apiRequest, { ListRequestOptions } from '../../request'
import { ApiResponse } from '../../response'
import { ChannelVersion } from './types'

/** Lists the saved versions of a channel, newest first. */
const listChannelVersions = async (
  key: string,
  config: ClientConfig,
  spaceId: string,
  channelId: string,
  options?: Pick<ListRequestOptions, 'page' | 'resultsPerPage'>,
): Promise<ApiResponse<ChannelVersion[]>> => {
  const url = new URL(config.url)
  url.pathname = `v1/channels/${channelId}/versions`

  const query = new URLSearchParams({
    spaceId,
    page: String(options?.page ?? 1),
    resultsPerPage: String(options?.resultsPerPage ?? 10),
  })
  return await apiRequest<ChannelVersion[]>(url, 'GET', null, { authorization: key, query })
}

export default listChannelVersions
