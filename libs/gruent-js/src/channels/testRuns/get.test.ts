import { ClientConfig } from '../../index'
import { createApiCallMock } from '../../testHelpers'
import get from './get'
import { TestRun } from './types'

describe('channels/testRuns/get', () => {
  it('gets a test run for its channel', async () => {
    const run: TestRun = {
      runId: 'run-id-fake',
      status: 'RUN_STATUS_RUNNING',
      configuration: { plannedInputs: '120' },
      summary: { attemptedInputs: '4', acceptedInputs: '4' },
    }
    createApiCallMock(200, { data: run, errors: null })
    const config: ClientConfig = { url: new URL('https://api.gruent.io') }

    const result = await get('tea_fake', config, 'space-id-fake', 'channel-id-fake', 'run-id-fake')

    const expectedUrl = new URL(
      'https://api.gruent.io/v1/channels/channel-id-fake/test-runs/run-id-fake',
    )
    expectedUrl.searchParams.set('spaceId', 'space-id-fake')
    expect(global.fetch).toHaveBeenCalledWith(expectedUrl.toString(), {
      headers: { Authorization: 'Bearer tea_fake' },
      method: 'GET',
    })
    expect(result.data).toEqual(run)
  })
})
