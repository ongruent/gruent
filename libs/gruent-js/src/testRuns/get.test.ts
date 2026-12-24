import { ClientConfig } from '../index'
import { createApiCallMock } from '../testHelpers'
import get from './get'

describe('testRuns/get', () => {
  beforeEach(() => jest.resetAllMocks())

  it('returns the API error for a missing report', async () => {
    createApiCallMock(404, { data: null, errors: ['Test report not found'] })
    const config: ClientConfig = { url: new URL('https://api.gruent.io') }

    const result = await get('tea_fake', config, 'org-1', 'space-1', 'channel-1', 'missing-run')

    expect(result).toEqual({ data: null, errors: ['Test report not found'] })
  })

  it('gets a report by run ID', async () => {
    const response = { report: { run: { runId: 'run-1' } } }
    createApiCallMock(200, { data: response, errors: null })
    const config: ClientConfig = { url: new URL('https://api.gruent.io') }

    const result = await get('tea_fake', config, 'org-1', 'space-1', 'channel-1', 'run/1')

    expect(global.fetch).toHaveBeenCalledWith(
      'https://api.gruent.io/v1/testruns/run%2F1/report?orgId=org-1&spaceId=space-1&channelId=channel-1',
      { headers: { Authorization: 'Bearer tea_fake' }, method: 'GET' },
    )
    expect(result.data).toEqual(response)
  })
})
