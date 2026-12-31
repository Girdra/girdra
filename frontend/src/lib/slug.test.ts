import { describe, expect, it } from 'vitest'
import { findBySegment, proposeSlug, segmentOf, slugError, uniqueSlug } from '@/lib/slug'

describe('slugs des adresses', () => {
  it('propose un slug lisible depuis un nom', () => {
    expect(proposeSlug('Achats & devis 2026')).toBe('achats-devis-2026')
    expect(proposeSlug('  Été à la Maison  ')).toBe('ete-a-la-maison')
    expect(proposeSlug('Œuvres d’art')).toBe('oeuvres-d-art')
    expect(proposeSlug('!!!')).toBe('')
    const long = proposeSlug('mot '.repeat(30))
    expect(long.length).toBeLessThanOrEqual(60)
    expect(long.endsWith('-')).toBe(false)
  })

  it('rend un slug unique à son niveau', () => {
    expect(uniqueSlug('courses', [])).toBe('courses')
    expect(uniqueSlug('courses', ['courses', 'courses-2'])).toBe('courses-3')
    expect(uniqueSlug('', ['x'])).toBe('')
  })

  it('valide le format comme le serveur', () => {
    expect(slugError('')).toBe('')
    expect(slugError('dev-girdra')).toBe('')
    expect(slugError('Dev Girdra')).not.toBe('')
    expect(slugError('a--b')).not.toBe('')
    expect(slugError('01a2268e-5113-7355-99fe-5f78b4c04037')).not.toBe('')
  })

  it('retombe sur l’identifiant sans slug', () => {
    expect(segmentOf({ id: 'abc' })).toBe('abc')
    expect(segmentOf({ id: 'abc', slug: '' })).toBe('abc')
    expect(segmentOf({ id: 'abc', slug: 'maison' })).toBe('maison')
    const nodes = [{ id: 'maison' }, { id: 'b', slug: 'maison' }]
    expect(findBySegment(nodes, 'maison')?.id).toBe('b')
    expect(findBySegment(nodes, 'nope')).toBeUndefined()
  })
})
