import { describe, expect, it } from 'vitest'
import { ORDER_STEP, byRank, planOrder } from './itemOrder'

const column = (...orders: number[]) => orders.map((order, index) => ({ id: `i${index}`, order }))

describe('planOrder', () => {
  it('places an item in an empty column at the starting rank', () => {
    expect(planOrder([], 0)).toEqual({ order: ORDER_STEP, rebalance: [] })
  })

  it('places an item after the last one with a margin', () => {
    expect(planOrder(column(1024, 2048), 2)).toEqual({ order: 3072, rebalance: [] })
  })

  it('places an item before the first one, halfway to zero', () => {
    expect(planOrder(column(1024, 2048), 0)).toEqual({ order: 512, rebalance: [] })
  })

  it('places an item midway between two neighbours, without touching them', () => {
    expect(planOrder(column(1024, 2048, 4096), 2)).toEqual({ order: 3072, rebalance: [] })
  })

  it('renumbers the column when there is no room left between two neighbours', () => {
    const plan = planOrder(column(10, 11, 12), 1)
    expect(plan.rebalance).toEqual([
      { id: 'i0', order: 1024 },
      { id: 'i1', order: 3072 },
      { id: 'i2', order: 4096 },
    ])
    expect(plan.order).toBe(2048)
  })

  it('renumbers ranks that are all equal, like the older data', () => {
    const plan = planOrder(column(0, 0, 0), 2)
    expect(plan.rebalance.map((entry) => entry.order)).toEqual([1024, 2048, 4096])
    expect(plan.order).toBe(3072)
  })

  it('renumbers when there is no room left before the first one', () => {
    const plan = planOrder(column(1, 2), 0)
    expect(plan.order).toBe(1024)
    expect(plan.rebalance).toEqual([
      { id: 'i0', order: 2048 },
      { id: 'i1', order: 3072 },
    ])
  })

  it('keeps the display order after the renumbering', () => {
    for (const index of [0, 1, 2, 3]) {
      const siblings = column(5, 5, 5)
      const plan = planOrder(siblings, index)
      const ranks = siblings.map((sibling) => ({
        id: sibling.id,
        order: plan.rebalance.find((entry) => entry.id === sibling.id)?.order ?? sibling.order,
      }))
      ranks.splice(index, 0, { id: 'moved', order: plan.order })
      const sorted = [...ranks].sort((a, b) => a.order - b.order).map((entry) => entry.id)
      expect(sorted).toEqual(ranks.map((entry) => entry.id))
      expect(new Set(ranks.map((entry) => entry.order)).size).toBe(ranks.length)
    }
  })

  it('limits an index out of bounds', () => {
    expect(planOrder(column(1024), 9).order).toBe(2048)
    expect(planOrder(column(1024), -3).order).toBe(512)
  })
})

describe('byRank', () => {
  it('sorts by rank and keeps the arrival order when equal', () => {
    const items = [{ id: 'a', order: 2 }, { id: 'b', order: 1 }, { id: 'c', order: 1 }, { id: 'd' }]
    expect(byRank(items).map((item) => item.id)).toEqual(['d', 'b', 'c', 'a'])
  })
})
