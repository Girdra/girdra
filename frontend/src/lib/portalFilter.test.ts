import { beforeEach, describe, expect, it } from 'vitest'
import { readPortalFilter, writePortalFilter } from './portalFilter'

describe('portalFilter', () => {
  beforeEach(() => {
    localStorage.clear()
    window.history.replaceState(null, '', '/portal')
  })

  it('reads nothing when nothing was chosen', () => {
    expect(readPortalFilter('')).toEqual({ list: '', status: '', view: '' })
  })

  it('writes the filter in the browser and in the address, keeping other parameters', () => {
    window.history.replaceState(null, '', '/portal?ref=x')
    writePortalFilter({ list: 'l1', status: 's1' })
    expect(window.location.search).toBe('?ref=x&list=l1&status=s1')
    expect(readPortalFilter('')).toEqual({ list: 'l1', status: 's1', view: '' })
  })

  it('drops an empty status from the address', () => {
    writePortalFilter({ list: 'l1', status: 's1' })
    writePortalFilter({ list: 'l1', status: '' })
    expect(window.location.search).toBe('?list=l1')
  })

  it('prefers the address to the browser', () => {
    writePortalFilter({ list: 'l1', status: 's1' })
    expect(readPortalFilter('?list=l2&status=s2')).toEqual({ list: 'l2', status: 's2', view: '' })
  })

  it('keeps the shared view in the address and in the browser', () => {
    writePortalFilter({ list: 'l1', status: '', view: 'v1' })
    expect(window.location.search).toBe('?list=l1&view=v1')
    expect(readPortalFilter('')).toEqual({ list: 'l1', status: '', view: 'v1' })
    expect(readPortalFilter('?list=l1&view=v2').view).toBe('v2')
  })

  it('ignores a damaged storage', () => {
    localStorage.setItem('girdra-portal-filter', '{broken')
    expect(readPortalFilter('')).toEqual({ list: '', status: '', view: '' })
  })
})
