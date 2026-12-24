import { ClientConfig } from '../..'
import apiRequest from '../../request'
import { ApiResponse } from '../../response'
import { TestRun } from './types'

const getTestRun = async (
  key: string,
  config: ClientConfig,
  spaceId: string,
  channelId: string,
  runId: string,
): Promise<ApiResponse<TestRun>> => {
  const url = new URL(config.url)
  url.pathname = `v1/channels/${channelId}/test-runs/${runId}`

  const query = new URLSearchParams({ spaceId })
  return await apiRequest<TestRun>(url, 'GET', null, { authorization: key, query })
}

export default getTestRun
