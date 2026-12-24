import { ClientConfig } from '../../index'
import { createApiCallMock } from '../../testHelpers'
import create from './create'
import { CreateTestRunInput } from './types'

describe('channels/testRuns/create', () => {
  it('returns test service failures', async () => {
    global.fetch = jest.fn(() =>
      Promise.resolve({
        status: 503,
        json: () => Promise.reject(new Error('not JSON')),
        text: () => Promise.resolve('channel testing is unavailable'),
        headers: new Headers(),
      }),
    ) as jest.Mock
    const input: CreateTestRunInput = {
      payloads: [{ id: 'Payload 1', contentType: 'application/json', body: '{}' }],
      durationSeconds: 1,
      maxRequestsPerSecond: 1,
      lifecycleCurve: 'SQUARE',
    }
    const config: ClientConfig = { url: new URL('https://api.gruent.io') }

    const result = await create('tea_fake', config, 'space-id-fake', 'channel-id-fake', input)

    expect(result.errors).toEqual(['channel testing is unavailable'])
  })

  it('starts a test run using the service defaults', async () => {
    createApiCallMock(201, { data: { id: 'run-id-fake' }, errors: null })
    const input: CreateTestRunInput = {
      payloads: [{ id: 'Payload 1', contentType: 'application/json', body: '{}' }],
      durationSeconds: 120,
      maxRequestsPerSecond: 10,
      lifecycleCurve: 'EASE_IN',
    }

    const config: ClientConfig = { url: new URL('https://api.gruent.io') }
    const result = await create('tea_fake', config, 'space-id-fake', 'channel-id-fake', input)

    const expectedUrl = new URL('https://api.gruent.io/v1/channels/channel-id-fake/test-runs')
    expectedUrl.searchParams.set('spaceId', 'space-id-fake')
    expect(global.fetch).toHaveBeenCalledWith(expectedUrl.toString(), {
      body: JSON.stringify(input),
      headers: {
        Authorization: 'Bearer tea_fake',
        'Content-Type': 'application/json',
      },
      method: 'POST',
    })
    expect(result.data).toEqual({ id: 'run-id-fake' })
  })
})
