import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { refreshAccessToken } from '@/lib/api/client'
import { LIVE_UPDATE, useLiveRefresh, useLiveUpdates } from './useLiveUpdates'

describe('useLiveUpdates', () => {
  let streamController: ReadableStreamDefaultController<Uint8Array> | undefined

  afterEach(() => {
    streamController?.close()
    streamController = undefined
    delete (globalThis as typeof globalThis & { __GIRDRA_LIVE_TEST__?: boolean })
      .__GIRDRA_LIVE_TEST__
    vi.restoreAllMocks()
  })

  function streamResponse() {
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        streamController = controller
      },
    })

    return new Response(stream, {
      status: 200,
      headers: { 'Content-Type': 'text/event-stream' },
    })
  }

  it('utilise le Bearer du client, partage le flux et coalesce les invalidations', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ accessToken: 'access-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
      .mockResolvedValue(streamResponse())
    vi.stubGlobal('fetch', fetchMock)
    await refreshAccessToken()
    ;(globalThis as typeof globalThis & { __GIRDRA_LIVE_TEST__?: boolean }).__GIRDRA_LIVE_TEST__ =
      true

    const wrapper = mount(
      defineComponent({
        setup() {
          useLiveUpdates()
          return () => null
        },
      }),
    )
    await vi.waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith('/api/v1/events', expect.anything()),
    )

    const received = vi.fn()
    const invalidated = vi.fn()
    window.addEventListener(LIVE_UPDATE, received)
    window.addEventListener('girdra:workspace-changed', invalidated)
    streamController?.enqueue(
      new TextEncoder().encode(
        'id: 01\nevent: invalidate\ndata: {"resource":"item","itemId":"item-1","version":2}\n\n',
      ),
    )
    streamController?.enqueue(
      new TextEncoder().encode(
        'id: 02\nevent: invalidate\ndata: {"resource":"list","listId":"list-1"}\n\n',
      ),
    )
    await vi.waitFor(() => expect(received).toHaveBeenCalledTimes(2))

    const liveRequest = fetchMock.mock.calls.at(-1)?.[1] as RequestInit
    expect(liveRequest.credentials).toBe('include')
    expect(new Headers(liveRequest.headers).get('Authorization')).toBe('Bearer access-token')
    expect(received).toHaveBeenCalledTimes(2)
    await new Promise((resolve) => setTimeout(resolve, 100))
    expect(invalidated).toHaveBeenCalledTimes(1)
    window.removeEventListener(LIVE_UPDATE, received)
    window.removeEventListener('girdra:workspace-changed', invalidated)
    wrapper.unmount()
  })

  it('déclenche une resynchronisation sur un événement nommé', async () => {
    const fetchMock = vi.fn().mockResolvedValue(streamResponse())
    vi.stubGlobal('fetch', fetchMock)
    ;(globalThis as typeof globalThis & { __GIRDRA_LIVE_TEST__?: boolean }).__GIRDRA_LIVE_TEST__ =
      true
    const wrapper = mount(
      defineComponent({
        setup() {
          useLiveUpdates()
          return () => null
        },
      }),
    )
    await vi.waitFor(() => expect(streamController).toBeDefined())
    const received = vi.fn()
    window.addEventListener(LIVE_UPDATE, received)

    streamController?.enqueue(new TextEncoder().encode('event: resync\ndata: {"full":true}\n\n'))
    await vi.waitFor(() => expect(received).toHaveBeenCalled())

    expect(received).toHaveBeenCalledWith(
      expect.objectContaining({
        detail: expect.objectContaining({ resource: 'unknown', resync: true }),
      }),
    )
    window.removeEventListener(LIVE_UPDATE, received)
    wrapper.unmount()
  })

  it('réserve GitHub à ses écrans et ne recharge pas l’arborescence sur un item', async () => {
    const fetchMock = vi.fn().mockResolvedValue(streamResponse())
    vi.stubGlobal('fetch', fetchMock)
    ;(globalThis as typeof globalThis & { __GIRDRA_LIVE_TEST__?: boolean }).__GIRDRA_LIVE_TEST__ =
      true
    const ordinary = vi.fn()
    const github = vi.fn()
    const Ordinary = defineComponent({
      setup() {
        useLiveRefresh(ordinary)
        return () => h('span')
      },
    })
    const GitHubOnly = defineComponent({
      setup() {
        useLiveRefresh(github, { only: ['github'] })
        return () => h('span')
      },
    })
    const wrapper = mount(
      defineComponent({
        setup() {
          useLiveUpdates()
          return () => h('div', [h(Ordinary), h(GitHubOnly)])
        },
      }),
      { attachTo: document.body },
    )
    await vi.waitFor(() => expect(streamController).toBeDefined())
    const invalidated = vi.fn()
    window.addEventListener('girdra:workspace-changed', invalidated)

    streamController?.enqueue(
      new TextEncoder().encode('event: invalidate\ndata: {"resource":"github"}\n\n'),
    )
    await vi.waitFor(() => expect(github).toHaveBeenCalledTimes(1))
    streamController?.enqueue(
      new TextEncoder().encode('event: invalidate\ndata: {"resource":"item","itemId":"i"}\n\n'),
    )
    await vi.waitFor(() => expect(ordinary).toHaveBeenCalledTimes(1))
    await new Promise((resolve) => setTimeout(resolve, 100))

    expect(ordinary).toHaveBeenCalledWith(expect.objectContaining({ resource: 'item' }))
    expect(github).toHaveBeenCalledTimes(1)
    expect(invalidated).not.toHaveBeenCalled()
    window.removeEventListener('girdra:workspace-changed', invalidated)
    wrapper.unmount()
  })

  it('keeps live refresh listeners when the legacy stream is disabled', () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const received = vi.fn()
    const Subscriber = defineComponent({
      setup() {
        useLiveRefresh(received)
        return () => h('span')
      },
    })
    const wrapper = mount(
      defineComponent({
        setup() {
          useLiveUpdates({ enabled: () => false })
          return () => h(Subscriber)
        },
      }),
      { attachTo: document.body },
    )

    window.dispatchEvent(
      new CustomEvent(LIVE_UPDATE, {
        detail: { resource: 'item', itemId: 'item-1' },
      }),
    )

    expect(fetchMock).not.toHaveBeenCalled()
    expect(received).toHaveBeenCalledWith(
      expect.objectContaining({ resource: 'item', itemId: 'item-1' }),
    )
    wrapper.unmount()
    document.body.innerHTML = ''
  })
})
