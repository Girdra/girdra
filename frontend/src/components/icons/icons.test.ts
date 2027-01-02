import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { Flag, PanelLeft, PanelRight, Star } from '@/components/icons'

describe('icons', () => {
  it('draw the light weight at rest and keep the classes of the caller', () => {
    const wrapper = mount(Star, { attrs: { class: 'size-4', 'aria-hidden': 'true' } })
    const svg = wrapper.get('svg')
    expect(svg.attributes('data-weight')).toBe('light')
    expect(svg.classes()).toContain('size-4')
    expect(svg.attributes('aria-hidden')).toBe('true')
  })
  it('fill for an active state', () => {
    const wrapper = mount(Flag, { props: { weight: 'fill' } })
    expect(wrapper.get('svg').attributes('data-weight')).toBe('fill')
  })
  it('mirror the right panel from the left one', () => {
    const left = mount(PanelLeft).get('svg').html()
    const right = mount(PanelRight).get('svg').html()
    expect(right).not.toBe(left)
    expect(right).toContain('scale(-1, 1)')
  })
})
