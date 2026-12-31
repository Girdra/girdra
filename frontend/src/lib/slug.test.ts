import { describe, expect, it } from 'vitest'
import { findBySegment, proposeSlug, segmentOf, slugError, uniqueSlug } from '@/lib/slug'

describe('slugs of the addresses', () => {
  it('offers a readable slug from a name', () => {
    expect(proposeSlug('Purchases & quotes 2026')).toBe('purchases-quotes-2026')
    expect(proposeSlug('  Été à la Maison  ')).toBe('ete-a-la-maison')
    expect(proposeSlug('Œuvres d’art')).toBe('oeuvres-d-art')
    expect(proposeSlug('!!!')).toBe('')
    const long = proposeSlug('mot '.repeat(30))
    expect(long.length).toBeLessThanOrEqual(60)
    expect(long.endsWith('-')).toBe(false)
  })

  it('makes a slug unique at its level', () => {
    expect(uniqueSlug('groceries', [])).toBe('groceries')
    expect(uniqueSlug('groceries', ['groceries', 'groceries-2'])).toBe('groceries-3')
    expect(uniqueSlug('', ['x'])).toBe('')
  })

  it('checks the format like the server', () => {
    expect(slugError('')).toBe('')
    expect(slugError('dev-girdra')).toBe('')
    expect(slugError('Dev Girdra')).not.toBe('')
    expect(slugError('a--b')).not.toBe('')
    expect(slugError('01a2268e-5113-7355-99fe-5f78b4c04037')).not.toBe('')
  })

  it('falls back to the id without a slug', () => {
    expect(segmentOf({ id: 'abc' })).toBe('abc')
    expect(segmentOf({ id: 'abc', slug: '' })).toBe('abc')
    expect(segmentOf({ id: 'abc', slug: 'home' })).toBe('home')
    const nodes = [{ id: 'home' }, { id: 'b', slug: 'home' }]
    expect(findBySegment(nodes, 'home')?.id).toBe('b')
    expect(findBySegment(nodes, 'nope')).toBeUndefined()
  })
})
