import { ClientConfig } from '..'
import apiRequest from '../request'
import { ApiResponse } from '../response'
import { TestRunReportListItem } from './reportTypes'

const listTestRunReports = async (
  key: string,
  config: ClientConfig,
  orgId: string,
  spaceId: string,
  channelId: string,
): Promise<ApiResponse<TestRunReportListItem[]>> => {
  const url = new URL(config.url)
  url.pathname = 'v1/testruns/reports'
  const query = new URLSearchParams({ orgId, spaceId, channelId })
  return await apiRequest(url, 'GET', null, { authorization: key, query })
}

export default listTestRunReports
