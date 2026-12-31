import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import AttachmentPanel from './AttachmentPanel.vue'

const attachment = {
  id: 'attachment-1',
  ownerType: 'item',
  itemId: 'item-1',
  originalFilename: 'photo.jpg',
  contentType: 'image/jpeg',
  sizeBytes: 16,
  sha256: 'digest',
  version: 1,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

function responseForAttachment(url: string) {
  if (url.includes('/preview')) {
    return new Response('image bytes', {
      status: 200,
      headers: { 'Content-Type': 'image/jpeg' },
    })
  }
  return new Response(JSON.stringify([attachment]), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('AttachmentPanel', () => {
  it('charge aperçu et téléchargement avec les octets authentifiés, sans navigation non authentifiée', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) =>
      responseForAttachment(String(input)),
    )
    vi.stubGlobal('fetch', fetchMock)
    Object.defineProperty(URL, 'createObjectURL', {
      configurable: true,
      value: vi.fn().mockReturnValue('blob:attachment-preview'),
    })
    Object.defineProperty(URL, 'revokeObjectURL', {
      configurable: true,
      value: vi.fn(),
    })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const wrapper = mount(AttachmentPanel, {
      attachTo: document.body,
      props: {
        owner: { ownerType: 'item', itemId: 'item-1' },
        parentVersion: 3,
      },
    })
    await flushPromises()

    document
      .querySelector<HTMLButtonElement>('button[aria-label="Prévisualiser photo.jpg"]')
      ?.click()
    await flushPromises()
    expect(document.querySelector('img[alt="photo.jpg"]')?.getAttribute('src')).toBe(
      'blob:attachment-preview',
    )

    document.querySelector<HTMLButtonElement>('button[aria-label="Télécharger photo.jpg"]')?.click()
    await flushPromises()

    const previewCalls = fetchMock.mock.calls.filter(([url]) => String(url).includes('/preview'))
    expect(previewCalls).toHaveLength(2)
    expect(click).toHaveBeenCalledTimes(1)
    expect(URL.createObjectURL).toHaveBeenCalledTimes(2)
    wrapper.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:attachment-preview')
  })

  it('laisse le navigateur mobile proposer le choix de source du fichier', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => responseForAttachment(String(input))),
    )
    const wrapper = mount(AttachmentPanel, {
      props: {
        owner: { ownerType: 'item', itemId: 'item-1' },
        parentVersion: 3,
      },
    })
    await flushPromises()

    const input = wrapper.get('input[type="file"]')
    expect(input.attributes('accept')).toContain('image/jpeg')
    expect(input.attributes('capture')).toBeUndefined()
    wrapper.unmount()
  })
})
