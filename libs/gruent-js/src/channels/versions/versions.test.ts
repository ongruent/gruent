import { ClientConfig } from '../../index'
import { createApiCallMock } from '../../testHelpers'
import { getChannelVersion, listChannelVersions } from '.'

const config: ClientConfig = { url: new URL('https://api.gruent.io') }
const version = {
  version: 2,
  createdAt: '2026-12-27T00:00:00Z',
  createdBy: 'user-id-fake',
  createdByName: 'Test',
  publishedAt: null,
}

describe('channels/versions', () => {
  beforeEach(() => {
    jest.resetAllMocks()
  })

  it('lists a page of versions', async () => {
    createApiCallMock(200, { data: [version], errors: null, page: 2, totalPages: 3 })

    const result = await listChannelVersions('tea_fake', config, 'space', 'channel', {
      page: 2,
      resultsPerPage: 25,
    })

    expect(global.fetch).toHaveBeenCalledWith(
      'https://api.gruent.io/v1/channels/channel/versions?spaceId=space&page=2&resultsPerPage=25',
      { method: 'GET', headers: { Authorization: 'Bearer tea_fake' } },
    )
    expect(result.data).toEqual([version])
    expect(result.totalPages).toBe(3)
  })

  it('gets a version with its configuration', async () => {
    const data = { ...version, config: { id: 'channel', nodes: [], edges: [] } }
    createApiCallMock(200, { data, errors: null })

    const result = await getChannelVersion('tea_fake', config, 'space', 'channel', 2)

    expect(global.fetch).toHaveBeenCalledWith(
      'https://api.gruent.io/v1/channels/channel/versions/2?spaceId=space',
      { method: 'GET', headers: { Authorization: 'Bearer tea_fake' } },
    )
    expect(result.data).toEqual(data)
  })
})
