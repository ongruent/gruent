import { ClientConfig } from '../index'
import { createApiCallMock } from '../testHelpers'
import list from './list'

describe('testRuns/list', () => {
  beforeEach(() => jest.resetAllMocks())

  it('lists reports for the channel', async () => {
    const reports = [{ runId: 'run-1', lastModified: '2026-12-24T12:00:00Z' }]
    createApiCallMock(200, { data: reports, errors: null })
    const config: ClientConfig = { url: new URL('https://api.gruent.io') }

    const result = await list('tea_fake', config, 'org-1', 'space-1', 'channel-1')

    expect(global.fetch).toHaveBeenCalledWith(
      'https://api.gruent.io/v1/testruns/reports?orgId=org-1&spaceId=space-1&channelId=channel-1',
      { headers: { Authorization: 'Bearer tea_fake' }, method: 'GET' },
    )
    expect(result.data).toEqual(reports)
  })
})
