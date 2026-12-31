import { describe, expect, it } from 'vitest'
import { createSerialExecutor } from './serialExecutor'

describe('serialization of the offline vault', () => {
  it('does not lose a concurrent read-modify-write update', async () => {
    const serialize = createSerialExecutor()
    let value = 0

    await Promise.all(
      Array.from({ length: 8 }, () =>
        serialize(async () => {
          const current = value
          await Promise.resolve()
          value = current + 1
        }),
      ),
    )

    expect(value).toBe(8)
  })
})
