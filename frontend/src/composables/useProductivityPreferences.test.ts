import { beforeEach, describe, expect, it, vi } from 'vitest'

describe('useProductivityPreferences server migration', () => {
  beforeEach(() => {
    vi.resetModules()
    localStorage.clear()
  })

  it('migrates a legacy localStorage view to the server then reads the persisted view', async () => {
    localStorage.setItem(
      'girdra-productivity-preferences',
      JSON.stringify({
        savedViews: {
          purchases: [{ name: 'My purchases', state: '{"status":"todo"}' }],
        },
      }),
    )
    const fetchMock = vi.fn().mockImplementation((path: string, init?: RequestInit) => {
      if (path === '/api/v1/saved-views') {
        return Promise.resolve(
          new Response(
            JSON.stringify([
              {
                id: 'view-1',
                ownerId: 'owner-1',
                name: 'Server view',
                domain: 'purchases',
                filters: {},
                sort: 'name',
                groupBy: '',
                density: 'compact',
                version: 1,
              },
            ]),
            { status: 200 },
          ),
        )
      }
      expect(init?.method).toBe('POST')
      return Promise.resolve(new Response(JSON.stringify({}), { status: 200 }))
    })
    vi.stubGlobal('fetch', fetchMock)

    const { useProductivityPreferences } = await import('./useProductivityPreferences')
    await new Promise((resolve) => setTimeout(resolve, 0))

    expect(useProductivityPreferences().savedViews('purchases')).toEqual([
      { name: 'Server view', state: expect.stringContaining('"id":"view-1"') },
    ])
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/saved-views',
      expect.objectContaining({ credentials: 'include' }),
    )
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/saved-views',
      expect.objectContaining({ method: 'POST' }),
    )
  })

  it('shares and keeps the choice of the activity display globally', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('[]', { status: 200 })))
    const { useProductivityPreferences } = await import('./useProductivityPreferences')
    await new Promise((resolve) => setTimeout(resolve, 0))

    useProductivityPreferences().setActivityVisible(false)

    expect(useProductivityPreferences().preferences.value.activityVisible).toBe(false)
    expect(
      JSON.parse(localStorage.getItem('girdra-productivity-preferences') ?? '{}'),
    ).toMatchObject({
      activityVisible: false,
    })

    vi.resetModules()
    const reloaded = await import('./useProductivityPreferences')
    expect(reloaded.useProductivityPreferences().preferences.value.activityVisible).toBe(false)
  })
})
