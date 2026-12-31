import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import Modal from './Modal.vue'

const settle = async (wrapper: { vm: { $nextTick: () => Promise<void> } }, ticks = 3) => {
  for (let i = 0; i < ticks; i++) await wrapper.vm.$nextTick()
  // les fenêtres empilées sont montées un cycle plus tard (voir Modal.vue)
  await new Promise((resolve) => setTimeout(resolve, 5))
}

describe('Modal', () => {
  afterEach(() => {
    document.body.style.overflow = ''
  })

  it('conserve le verrou tant qu’une modale empilée reste ouverte', async () => {
    const first = mount(Modal, {
      props: { open: true, title: 'Première' },
      attachTo: document.body,
    })
    const second = mount(Modal, {
      props: { open: true, title: 'Seconde', stacked: true },
      attachTo: document.body,
    })

    await settle(second)
    expect(document.body.style.overflow).toBe('hidden')
    await first.setProps({ open: false })
    await settle(first)
    expect(document.body.style.overflow).toBe('hidden')
    await second.setProps({ open: false })
    await settle(second)
    expect(document.body.style.overflow).toBe('')

    first.unmount()
    second.unmount()
  })

  it('bloque la page et fournit une zone de contenu scrollable', async () => {
    const wrapper = mount(Modal, {
      props: { open: true, title: 'Modifier' },
      slots: { default: '<div data-test="content">Contenu</div>' },
      attachTo: document.body,
    })

    await settle(wrapper)
    expect(document.body.style.overflow).toBe('hidden')
    expect(document.body.querySelector('[role="dialog"] .overflow-y-auto')).not.toBeNull()

    await wrapper.setProps({ open: false })
    await settle(wrapper)
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })

  describe('clavier et focus', () => {
    const mountModal = (
      props: Record<string, unknown> = {},
      body = '<input data-test="a" /><button data-test="b">Ok</button>',
    ) =>
      mount(Modal, {
        props: { open: true, title: 'Fenêtre', ...props },
        slots: { default: body },
        attachTo: document.body,
      })
    const press = (key: string, init: KeyboardEventInit = {}) => {
      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })
      ;(document.activeElement ?? document.body).dispatchEvent(event)

      return event
    }

    afterEach(() => {
      document.body.innerHTML = ''
    })

    it('se ferme avec Échap', async () => {
      const wrapper = mountModal()
      await wrapper.vm.$nextTick()
      press('Escape')
      expect(wrapper.emitted('close')).toHaveLength(1)
      wrapper.unmount()
    })

    it('met le focus sur le champ marqué autofocus, sinon sur le premier contrôle du contenu', async () => {
      const marked = mountModal({}, '<input data-test="a" /><input data-test="b" autofocus />')
      await marked.vm.$nextTick()
      await marked.vm.$nextTick()
      expect((document.activeElement as HTMLElement).dataset.test).toBe('b')
      marked.unmount()

      const plain = mountModal()
      await plain.vm.$nextTick()
      await plain.vm.$nextTick()
      expect((document.activeElement as HTMLElement).dataset.test).toBe('a')
      plain.unmount()
    })

    it('ne laisse pas le focus quitter la fenêtre avec Tab et Maj+Tab', async () => {
      const wrapper = mountModal()
      await wrapper.vm.$nextTick()
      await wrapper.vm.$nextTick()
      const first = document.body.querySelector<HTMLElement>('[data-test="a"]')!
      const last = document.body.querySelector<HTMLElement>('[data-test="b"]')!
      const close = document.body.querySelector<HTMLElement>('button[aria-label="Fermer"]')!
      last.focus()
      expect(press('Tab').defaultPrevented).toBe(true)
      expect(document.activeElement).toBe(close)
      close.focus()
      expect(press('Tab', { shiftKey: true }).defaultPrevented).toBe(true)
      expect(document.activeElement).toBe(last)
      first.focus()
      expect(press('Tab').defaultPrevented).toBe(false)
      wrapper.unmount()
    })

    it('ramène le focus dans la fenêtre si il est sorti', async () => {
      const wrapper = mountModal()
      await wrapper.vm.$nextTick()
      await wrapper.vm.$nextTick()
      const outside = document.createElement('button')
      document.body.append(outside)
      outside.focus()
      await settle(wrapper)
      expect(document.body.querySelector('[role="dialog"]')!.contains(document.activeElement)).toBe(
        true,
      )
      wrapper.unmount()
    })

    it('rend le focus au déclencheur à la fermeture', async () => {
      const trigger = document.createElement('button')
      document.body.append(trigger)
      trigger.focus()
      const wrapper = mountModal({ open: false })
      await wrapper.setProps({ open: true })
      await settle(wrapper)
      expect(document.activeElement).not.toBe(trigger)
      await wrapper.setProps({ open: false })
      await settle(wrapper)
      expect(document.activeElement).toBe(trigger)
      wrapper.unmount()
    })

    it('libère le voile et le verrou de défilement après plusieurs ouvertures', async () => {
      const wrapper = mountModal()
      await settle(wrapper)
      expect(document.body.style.overflow).toBe('hidden')

      await wrapper.setProps({ open: false })
      await settle(wrapper)
      expect(document.body.style.overflow).toBe('')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(document.body.querySelector('[data-state="open"].fixed')).toBeNull()

      await wrapper.setProps({ open: true })
      await settle(wrapper)
      expect(document.body.style.overflow).toBe('hidden')
      expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()

      await wrapper.setProps({ open: false })
      await settle(wrapper)
      expect(document.body.style.overflow).toBe('')
      expect(document.body.querySelector('[role="dialog"]')).toBeNull()
      expect(document.body.querySelector('[data-state="open"].fixed')).toBeNull()
      wrapper.unmount()
    })

    it('seule la fenêtre du dessus réagit à Échap', async () => {
      const lower = mountModal({ title: 'Dessous' })
      const upper = mountModal({ title: 'Dessus', stacked: true })
      await settle(upper)
      press('Escape')
      expect(upper.emitted('close')).toHaveLength(1)
      expect(lower.emitted('close')).toBeUndefined()
      await upper.setProps({ open: false })
      await settle(upper)
      press('Escape')
      expect(lower.emitted('close')).toHaveLength(1)
      lower.unmount()
      upper.unmount()
    })

    it('ne réagit plus au clavier une fois fermée', async () => {
      const wrapper = mountModal()
      await settle(wrapper)
      await wrapper.setProps({ open: false })
      await settle(wrapper)
      press('Escape')
      expect(wrapper.emitted('close')).toBeUndefined()
      wrapper.unmount()
    })
  })
})
