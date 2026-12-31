import { flushPromises } from '@vue/test-utils'
import { effectScope } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetWorkspaceScopeForTests, setActiveWorkspace } from '@/lib/workspaceScope'
import { workspaceCollection } from './workspaceCollection'

/** Each request waits for its own answer. */
function setup() {
  const requests: Array<{ answer: (values: string[]) => void; fail: () => void }> = []
  const list = vi.fn(
    () =>
      new Promise<string[]>((resolve, reject) => {
        requests.push({ answer: resolve, fail: () => reject(new Error('offline')) })
      }),
  )
  const collection = workspaceCollection(list, 'Could not load.')
  // Two screens follow the workspace at the same time.
  scope.run(() => {
    collection.followWorkspace()
    collection.followWorkspace()
  })
  return { collection, list, requests }
}

let scope = effectScope()

beforeEach(() => {
  resetWorkspaceScopeForTests()
  scope = effectScope()
})
afterEach(() => scope.stop())

describe('workspaceCollection', () => {
  it('loads once for several screens', async () => {
    const { collection, list, requests } = setup()
    const both = Promise.all([collection.load(), collection.load()])
    requests[0]!.answer(['a'])
    await both
    await collection.load()
    expect(list).toHaveBeenCalledOnce()
    expect(collection.all.value).toEqual(['a'])
    expect(collection.loading.value).toBe(false)
  })

  it('keeps the entries in place until those of the new workspace arrive', async () => {
    const { collection, list, requests } = setup()
    const first = collection.load()
    requests[0]!.answer(['a'])
    await first

    setActiveWorkspace('space-2')
    await flushPromises()
    expect(list).toHaveBeenCalledTimes(2)
    expect(collection.all.value).toEqual(['a'])
    expect(collection.loaded.value).toBe(false)

    requests[1]!.answer(['b'])
    await flushPromises()
    expect(collection.all.value).toEqual(['b'])
    expect(collection.loaded.value).toBe(true)
  })

  it.each([
    ['before', [0, 1]],
    ['after', [1, 0]],
  ])('ignores the answer of the former workspace received %s the new one', async (_, order) => {
    const { collection, list, requests } = setup()
    const first = collection.load()
    setActiveWorkspace('space-2')
    await flushPromises()

    for (const index of order) {
      requests[index]!.answer([index === 0 ? 'former' : 'new'])
      await flushPromises()
      expect(collection.all.value).not.toContain('former')
    }
    await first
    expect(collection.all.value).toEqual(['new'])
    expect(collection.loading.value).toBe(false)
    expect(list).toHaveBeenCalledTimes(2)
  })

  it('shows nothing from another workspace after a failure, then loads again', async () => {
    const { collection, requests } = setup()
    const first = collection.load()
    requests[0]!.answer(['a'])
    await first
    setActiveWorkspace('space-2')
    await flushPromises()
    requests[1]!.fail()
    await flushPromises()
    expect(collection.all.value).toEqual([])
    expect(collection.error.value).toBe('Could not load.')

    const again = collection.load()
    expect(collection.error.value).toBe('')
    requests[2]!.answer(['b'])
    await again
    expect(collection.all.value).toEqual(['b'])
  })
})
