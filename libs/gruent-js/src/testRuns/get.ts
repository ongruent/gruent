import { ClientConfig } from '..'
import apiRequest from '../request'
import { ApiResponse } from '../response'
import { TestRunReport } from './reportTypes'

type ResponseData = {
  report: TestRunReport
}

const getTestRunReport = async (
  key: string,
  config: ClientConfig,
  orgId: string,
  spaceId: string,
  channelId: string,
  runId: string,
): Promise<ApiResponse<ResponseData>> => {
  const url = new URL(config.url)
  url.pathname = `v1/testruns/${encodeURIComponent(runId)}/report`
  const query = new URLSearchParams({ orgId, spaceId, channelId })
  return await apiRequest(url, 'GET', null, { authorization: key, query })
}

export default getTestRunReport
