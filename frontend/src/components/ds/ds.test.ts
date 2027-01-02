import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { initials } from '@/lib/people'
import { toneOf } from '@/lib/tones'
import EmptyState from '@/components/ui/EmptyState.vue'
import AvatarStack from './AvatarStack.vue'
import CountBadge from './CountBadge.vue'
import InlineAlert from './InlineAlert.vue'
import PriorityFlag from './PriorityFlag.vue'
import PropertyRow from './PropertyRow.vue'
import SkeletonRow from './SkeletonRow.vue'
import StatusIcon from './StatusIcon.vue'
import TypeChip from './TypeChip.vue'

describe('TypeChip', () => {
  it('stays readable for a screen reader in compact mode', () => {
    const wrapper = mount(TypeChip, { props: { name: 'Task', compact: true } })
    expect(wrapper.get('.sr-only').text()).toBe('Task')
  })
})

describe('StatusIcon', () => {
  const kinds = ['todo', 'doing', 'review', 'done', 'blocked', 'later'] as const

  it('draws a different shape for each status', () => {
    const shapes = kinds.map((kind) => {
      const svg = mount(StatusIcon, { props: { kind } }).get('svg')
      return svg.element.innerHTML
    })
    expect(new Set(shapes).size).toBe(kinds.length)
  })

  it('has an accessible name, except when it is decorative', () => {
    expect(
      mount(StatusIcon, { props: { kind: 'blocked' } })
        .get('svg')
        .attributes('aria-label'),
    ).toBe('Blocked')
    const decorative = mount(StatusIcon, { props: { kind: 'blocked', decorative: true } }).get(
      'svg',
    )
    expect(decorative.attributes('aria-label')).toBeUndefined()
    expect(decorative.attributes('aria-hidden')).toBe('true')
  })
})

describe('toneOf', () => {
  it('recognizes the tones and the old names of the palette', () => {
    expect(toneOf('green')).toBe('green')
    expect(toneOf('gray')).toBe('slate')
    expect(toneOf('yellow')).toBe('amber')
    expect(toneOf('purple')).toBe('brand')
    expect(toneOf('#ff0000')).toBeUndefined()
    expect(toneOf()).toBeUndefined()
  })
})

describe('PriorityFlag', () => {
  it('writes the label of the list in full', () => {
    for (const label of ['Urgent', 'Urgente', 'P0'])
      expect(mount(PriorityFlag, { props: { label, level: 'urgent' } }).text()).toBe(label)
  })

  it('takes the tone and the solid flag from the level, not from the label', () => {
    const urgent = mount(PriorityFlag, { props: { label: 'Low', level: 'urgent' } })
    expect(urgent.get('svg').attributes('data-weight')).toBe('fill')
    const unknown = mount(PriorityFlag, { props: { label: 'Urgent' } })
    expect(unknown.get('svg').attributes('data-weight')).toBe('light')
  })

  it('keeps an accessible name in compact mode', () => {
    const wrapper = mount(PriorityFlag, { props: { label: 'High', level: 'high', compact: true } })
    expect(wrapper.get('.sr-only').text()).toBe('Priority: high')
  })
})

describe('AvatarStack', () => {
  it('limits the avatars and counts the others', () => {
    const people = [
      'Ada Lovelace',
      'Alan Turing',
      'Grace Hopper',
      'Linus Torvalds',
      'Margaret H',
    ].map((name) => ({ name }))
    const wrapper = mount(AvatarStack, { props: { people, max: 3 } })
    expect(wrapper.text()).toContain('+2')
    expect(wrapper.attributes('aria-label')).toBe(people.map((p) => p.name).join(', '))
  })

  it('renders nothing without anyone', () => {
    expect(mount(AvatarStack, { props: { people: [] } }).html()).toBe('<!--v-if-->')
  })

  it('computes the initials', () => {
    expect(initials('Ada Lovelace')).toBe('AL')
    expect(initials('  grace ')).toBe('G')
    expect(initials('')).toBe('?')
  })
})

describe('CountBadge', () => {
  it('caps the display and hides zero by default', () => {
    expect(mount(CountBadge, { props: { count: 250 } }).text()).toBe('99+')
    expect(mount(CountBadge, { props: { count: 7 } }).text()).toBe('7')
    expect(mount(CountBadge, { props: { count: 0 } }).html()).toBe('<!--v-if-->')
    expect(mount(CountBadge, { props: { count: 0, showZero: true } }).text()).toBe('0')
  })
})

describe('InlineAlert', () => {
  it.each([
    ['info', 'status'],
    ['success', 'status'],
    ['warning', 'status'],
    ['error', 'alert'],
    ['conflict', 'alert'],
  ] as const)('announces the %s variant with the %s role', (variant, role) => {
    const wrapper = mount(InlineAlert, {
      props: { variant, title: 'Title' },
      slots: { default: 'Text' },
    })
    expect(wrapper.attributes('role')).toBe(role)
    expect(wrapper.text()).toContain('Title')
  })

  it('offers an action and closes', async () => {
    const wrapper = mount(InlineAlert, {
      props: { variant: 'conflict', dismissible: true },
      slots: { default: 'Changed elsewhere', action: '<button>Reload</button>' },
    })
    expect(wrapper.text()).toContain('Reload')
    await wrapper.get('button[aria-label="Close the message"]').trigger('click')
    expect(wrapper.emitted('dismiss')).toHaveLength(1)
  })
})

describe('EmptyState', () => {
  it('announces the error, not the other cases', () => {
    expect(
      mount(EmptyState, { props: { kind: 'error', title: 'T', description: 'D' } }).attributes(
        'role',
      ),
    ).toBe('alert')
    expect(
      mount(EmptyState, { props: { title: 'T', description: 'D' } }).attributes('role'),
    ).toBeUndefined()
  })
})

describe('SkeletonRow', () => {
  it('announces the loading and hides the shapes', () => {
    const wrapper = mount(SkeletonRow, { props: { count: 3 } })
    expect(wrapper.attributes('aria-busy')).toBe('true')
    expect(wrapper.text()).toContain('Loading…')
    expect(wrapper.findAll('[aria-hidden="true"]')).toHaveLength(3)
  })
})

describe('PropertyRow', () => {
  it('shows the value, or the replacement text when it is empty', () => {
    const filled = mount(PropertyRow, {
      props: { label: 'Due date' },
      slots: { default: '12 mars' },
    })
    expect(filled.text()).toContain('12 mars')
    const empty = mount(PropertyRow, {
      props: { label: 'Due date', empty: true, placeholder: 'None' },
    })
    expect(empty.text()).toContain('None')
  })

  it('becomes editable on click and goes back with Escape', async () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Title' },
      slots: { default: 'Before', editor: '<input aria-label="Title" value="Before" />' },
    })
    await wrapper.get('button[aria-label="Edit Title"]').trigger('click')
    expect(wrapper.find('input').exists()).toBe(true)
    await wrapper.get('input').trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.emitted('cancel')).toHaveLength(1)
  })

  it('cannot be edited when read-only', async () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Title', readonly: true },
      slots: { default: 'Value' },
    })
    expect(wrapper.find('button').exists()).toBe(false)
    await wrapper.get('div div div').trigger('click')
    expect(wrapper.emitted('update:editing')).toBeUndefined()
  })

  it('tells the error in text, in an accessible way', () => {
    const wrapper = mount(PropertyRow, {
      props: { label: 'Amount', error: 'Invalid amount' },
      slots: { default: 'abc' },
    })
    expect(wrapper.get('[role="alert"]').text()).toBe('Invalid amount')
    const button = wrapper.get('button')
    expect(button.attributes('aria-invalid')).toBe('true')
    expect(button.attributes('aria-describedby')).toBe(
      wrapper.get('[role="alert"]').attributes('id'),
    )
  })
})

vi.mock('vue-sonner', () => ({
  toast: {
    loading: vi.fn(() => 'id-1'),
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

describe('useToast', () => {
  it('follows a save that succeeds then fails', async () => {
    const { toast } = await import('vue-sonner')
    const { useToast } = await import('@/composables/useToast')
    const { trackSave } = useToast()

    await expect(trackSave(Promise.resolve(42))).resolves.toBe(42)
    expect(toast.loading).toHaveBeenCalledWith('Saving…')
    expect(toast.success).toHaveBeenCalledWith('Saved', { id: 'id-1' })

    await expect(
      trackSave(Promise.reject(new Error('non')), { error: 'Missed' }),
    ).resolves.toBeUndefined()
    expect(toast.error).toHaveBeenCalledWith('Missed', { id: 'id-1', duration: 8000 })
  })
})
