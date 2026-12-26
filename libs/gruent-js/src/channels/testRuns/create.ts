import { ClientConfig } from '../..'
import apiRequest from '../../request'
import { ApiResponse } from '../../response'
import { CreateTestRunInput } from './types'

const createTestRun = async (
  key: string,
  config: ClientConfig,
  orgId: string,
  spaceId: string,
  channelId: string,
  input: CreateTestRunInput,
): Promise<ApiResponse<{ id: string }>> => {
  const url = new URL(config.url)
  url.pathname = `v1/channels/${channelId}/test-runs`

  const query = new URLSearchParams({ orgId, spaceId })
  return await apiRequest<{ id: string }>(url, 'POST', input, {
    authorization: key,
    headers: { 'Content-Type': 'application/json' },
    query,
  })
}

export default createTestRun
