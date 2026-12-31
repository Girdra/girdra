import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ViewTab } from '@/lib/listViews'
import ViewsBar from './ViewsBar.vue'

const tab = (id: string, extra: Partial<ViewTab> = {}): ViewTab => ({
  id,
  name: id,
  kind: 'table',
  icon: '',
  pinned: false,
  protected: false,
  isDefault: false,
  builtin: false,
  ...extra,
})
const tabs = [
  tab('builtin:list:l', { name: 'Liste', kind: 'list', builtin: true, pinned: true }),
  tab('builtin:table:l', { name: 'Tableau', builtin: true, pinned: true }),
  tab('a', { name: 'Suivi', pinned: true, isDefault: true }),
  tab('b', { name: 'Archives' }),
  tab('c', { name: 'Gardée', protected: true }),
]

let wrapper: ReturnType<typeof mount<typeof ViewsBar>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountBar = (activeId = 'a') => {
  wrapper = mount(ViewsBar, { props: { tabs, activeId }, attachTo: document.body })
  return wrapper
}
// Menus reka-ui : contenu dans un portail du body, après un cycle de rendu.
const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}
const openMenu = async (name: string) => {
  // le menu d'actions est celui de la vue active : on l'active d'abord
  await wrapper!.setProps({ activeId: tabs.find((entry) => entry.name === name)!.id })
  await wrapper!.get(`button[aria-label="Actions de la vue ${name}"]`).trigger('click')
  await settle()
}
const menuEntry = (label: string) =>
  [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((item) =>
    item.textContent?.includes(label),
  )!
const choose = async (label: string) => {
  menuEntry(label).click()
  await settle()
}
const isDisabled = (label: string) => menuEntry(label).getAttribute('data-disabled') !== null

describe('ViewsBar', () => {
  it('expose les vues en onglets accessibles avec la vue active sélectionnée', () => {
    const bar = mountBar()
    expect(bar.get('[role="tablist"]').attributes('aria-label')).toBe('Vues de la liste')
    const entries = bar.findAll('[role="tab"]')
    expect(entries.map((entry) => entry.text())).toEqual([
      'Liste',
      'Tableau',
      'Suivi',
      'Archives',
      'Gardée',
    ])
    expect(entries.map((entry) => entry.attributes('aria-selected'))).toEqual([
      'false',
      'false',
      'true',
      'false',
      'false',
    ])
    expect(entries.map((entry) => entry.attributes('tabindex'))).toEqual([
      '-1',
      '-1',
      '0',
      '-1',
      '-1',
    ])
    expect(bar.find('[aria-label="Vue par défaut"]').exists()).toBe(true)
    expect(bar.find('[aria-label="Vue protégée"]').exists()).toBe(true)
  })

  it('sélectionne une vue au clic', async () => {
    const bar = mountBar()
    await bar.findAll('[role="tab"]')[3]!.trigger('click')
    expect(bar.emitted('select')).toEqual([['b']])
  })

  it('réordonne les vues personnalisées par glisser-déposer, sans déplacer les intégrées', async () => {
    const bar = mountBar()
    const entries = bar.findAll('[role="tab"]')
    await entries[3]!.trigger('dragstart')
    await entries[4]!.trigger('drop')
    expect(bar.emitted('move')).toEqual([['b', 1]])
    await entries[0]!.trigger('dragstart')
    await entries[3]!.trigger('drop')
    expect(bar.emitted('move')).toHaveLength(1)
  })

  describe('glisser-déposer : moitié gauche = avant, moitié droite = après', () => {
    const many = [
      tab('builtin:list:l', { name: 'Liste', kind: 'list', builtin: true, pinned: true }),
      tab('b'),
      tab('c'),
      tab('d'),
      tab('e'),
    ]
    const drag = async (from: string, to: string, x: number) => {
      wrapper = mount(ViewsBar, { props: { tabs: many, activeId: 'b' }, attachTo: document.body })
      const entries = wrapper.findAll('[role="tab"]')
      const target = entries[many.findIndex((entry) => entry.id === to)]!
      target.element.getBoundingClientRect = () => ({ left: 0, width: 100 }) as DOMRect
      await entries[many.findIndex((entry) => entry.id === from)]!.trigger('dragstart')
      const over = new Event('dragover', { bubbles: true, cancelable: true })
      Object.defineProperty(over, 'clientX', { value: x })
      target.element.dispatchEvent(over)
      await wrapper.vm.$nextTick()
      const hint = target.classes().join(' ')
      await target.trigger('drop', { clientX: x })
      return { hint, accepted: over.defaultPrevented }
    }

    it('place la vue avant la vue visée sur sa moitié gauche, avec un trait de 2 px', async () => {
      const { hint, accepted } = await drag('b', 'd', 20)
      expect(accepted).toBe(true)
      expect(hint).toContain('shadow-[inset_2px_0_0_var(--color-border-brand)]')
      expect(wrapper!.emitted('move')).toEqual([['b', 1]])
    })

    it('place la vue après la vue visée sur sa moitié droite', async () => {
      const { hint } = await drag('b', 'd', 80)
      expect(hint).toContain('shadow-[inset_-2px_0_0_var(--color-border-brand)]')
      expect(wrapper!.emitted('move')).toEqual([['b', 2]])
    })

    it('déplace vers le début par plusieurs places en une fois', async () => {
      await drag('e', 'b', 20)
      expect(wrapper!.emitted('move')).toEqual([['e', -3]])
    })

    it('refuse un dépôt qui ne change rien', async () => {
      const { accepted } = await drag('b', 'c', 20) // avant c : déjà juste avant
      expect(accepted).toBe(false)
      expect(wrapper!.emitted('move')).toBeUndefined()
    })

    it('estompe l’onglet saisi à 0,4 d’opacité', async () => {
      wrapper = mount(ViewsBar, { props: { tabs: many, activeId: 'b' }, attachTo: document.body })
      const entries = wrapper.findAll('[role="tab"]')
      await entries[2]!.trigger('dragstart')
      expect(entries[2]!.classes()).toContain('opacity-40')
      await entries[2]!.trigger('dragend')
      expect(entries[2]!.classes()).not.toContain('opacity-40')
    })
  })

  it('déplace une vue personnalisée en première position quand elle est déposée sur une vue intégrée', async () => {
    const bar = mountBar()
    const entries = bar.findAll('[role="tab"]')
    await entries[4]!.trigger('dragstart')
    await entries[0]!.trigger('drop')
    expect(bar.emitted('move-to-start')).toEqual([['c']])
  })

  it('navigue aux flèches, avec retour au début et saut à la fin', async () => {
    const bar = mountBar()
    const entries = () => bar.findAll('[role="tab"]')
    await entries()[2]!.trigger('keydown', { key: 'ArrowRight' })
    await entries()[4]!.trigger('keydown', { key: 'ArrowRight' })
    await entries()[0]!.trigger('keydown', { key: 'ArrowLeft' })
    await entries()[2]!.trigger('keydown', { key: 'Home' })
    await entries()[2]!.trigger('keydown', { key: 'End' })
    expect(bar.emitted('select')).toEqual([
      ['b'],
      ['builtin:list:l'],
      ['c'],
      ['builtin:list:l'],
      ['c'],
    ])
  })

  it('ajoute une vue depuis le bouton « Vue »', async () => {
    const bar = mountBar()
    await bar
      .findAll('button')
      .find((button) => button.text() === 'Vue')!
      .trigger('click')
    expect(bar.emitted('add')).toHaveLength(1)
  })

  it('offre uniquement l’export CSV dans le menu de la vue intégrée active', async () => {
    const bar = mountBar('builtin:list:l')
    const menu = bar.find('button[aria-label="Actions de la vue Liste"]')
    expect(menu.exists()).toBe(true)
    await menu.trigger('click')
    await settle()
    expect(document.body.textContent).toContain('Exporter la vue en CSV')
    expect(document.body.textContent).not.toContain('Renommer')
    expect(bar.find('[role="tablist"] button[aria-haspopup]').exists()).toBe(false)
    const custom = mountBar('a')
    expect(custom.find('button[aria-label="Actions de la vue Suivi"]').exists()).toBe(true)
    // un onglet ne contient que son bouton : le menu est hors de la liste d'onglets
    expect(custom.find('[role="tablist"] button[aria-haspopup]').exists()).toBe(false)
  })

  it('offre un menu aux vues standards persistées', async () => {
    const standard = tab('house:install:l:list', {
      name: 'Liste',
      kind: 'list',
      pinned: true,
      standard: true,
    })
    wrapper = mount(ViewsBar, { props: { tabs: [standard], activeId: standard.id } })
    expect(wrapper.find('button[aria-label="Actions de la vue Liste"]').exists()).toBe(true)
    await wrapper.get('button[aria-label="Actions de la vue Liste"]').trigger('click')
    await settle()
    expect(isDisabled('Supprimer')).toBe(true)
  })

  it('émet chaque action du menu d’une vue', async () => {
    const bar = mountBar()
    await openMenu('Archives')
    expect(document.body.querySelector('[role="menu"]')?.getAttribute('aria-label')).toBe(
      'Actions de la vue Archives',
    )
    for (const label of [
      'Épingler',
      'Ouvrir par défaut',
      'Dupliquer',
      'Copier le lien',
      'Protéger la vue',
      'Déplacer à droite',
    ]) {
      await choose(label)
      await openMenu('Archives')
    }
    expect(bar.emitted('toggle-pin')).toEqual([['b']])
    expect(bar.emitted('toggle-default')).toEqual([['b']])
    expect(bar.emitted('duplicate')).toEqual([['b']])
    expect(bar.emitted('copy-link')).toEqual([['b']])
    expect(bar.emitted('toggle-protected')).toEqual([['b']])
    expect(bar.emitted('move')).toEqual([['b', 1]])
  })

  it('libellés selon l’état : épinglée, par défaut, protégée', async () => {
    mountBar()
    await openMenu('Suivi')
    expect(menuEntry('Désépingler')).toBeTruthy()
    expect(menuEntry('Ne plus ouvrir par défaut')).toBeTruthy()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await settle()
  })

  it('désactive avec sa raison les modifications d’une vue protégée', async () => {
    mountBar()
    await openMenu('Gardée')
    expect(menuEntry('Retirer la protection')).toBeTruthy()
    for (const label of [
      'Renommer',
      'Ouvrir par défaut',
      'Changer l’icône',
      'Supprimer',
      'Déplacer',
    ])
      expect(isDisabled(label), label).toBe(true)
    expect(menuEntry('Renommer').textContent).toContain('Vue protégée')
    expect(isDisabled('Dupliquer')).toBe(false)
    expect(isDisabled('Retirer la protection')).toBe(false)
  })

  it('désactive le déplacement aux extrémités de son groupe', async () => {
    mountBar()
    await openMenu('Suivi')
    expect(isDisabled('Déplacer à gauche')).toBe(true)
    expect(isDisabled('Déplacer à droite')).toBe(true)
    expect(menuEntry('Déplacer à gauche').textContent).toContain('première position')
  })

  it('ouvre le même menu au clic droit sur un onglet', async () => {
    mountBar()
    wrapper!
      .findAll('[role="tab"]')[3]!
      .element.dispatchEvent(
        new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 4, clientY: 4 }),
      )
    await settle()
    expect(document.body.querySelector('[role="menu"]')).not.toBeNull()
    expect(menuEntry('Dupliquer')).toBeTruthy()
  })

  it('marque la vue active comme modifiée', () => {
    wrapper = mount(ViewsBar, {
      props: { tabs, activeId: 'a', modified: true },
      attachTo: document.body,
    })
    const entries = wrapper.findAll('[role="tab"]')
    expect(entries[2]!.text()).toContain('(modifiée)')
    expect(entries[3]!.text()).not.toContain('(modifiée)')
  })

  it('marque aussi une vue non ouverte qui garde des modifications', () => {
    wrapper = mount(ViewsBar, {
      props: { tabs, activeId: 'a', modifiedIds: [tabs[3]!.id] },
      attachTo: document.body,
    })
    const entries = wrapper.findAll('[role="tab"]')
    expect(entries[2]!.text()).not.toContain('(modifiée)')
    expect(entries[3]!.text()).toContain('(modifiée)')
  })

  it('montre qu’une vue est épinglée sans le dire par la couleur seule', () => {
    const bar = mountBar()
    expect(bar.findAll('[aria-label="Vue épinglée"]')).toHaveLength(1)
  })

  it('renomme après saisie dans la boîte de dialogue', async () => {
    const bar = mountBar()
    await openMenu('Archives')
    await choose('Renommer')
    const input = document.body.querySelector<HTMLInputElement>('input[maxlength="80"]')!
    expect(input.value).toBe('Archives')
    input.value = '  Anciennes '
    input.dispatchEvent(new Event('input'))
    document.body.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await bar.vm.$nextTick()
    expect(bar.emitted('rename')).toEqual([['b', 'Anciennes']])
  })

  it('demande confirmation avant de supprimer', async () => {
    const bar = mountBar()
    await openMenu('Archives')
    await choose('Supprimer')
    expect(document.body.textContent).toContain('sera archivée')
    expect(bar.emitted('remove')).toBeUndefined()
    const confirm = [...document.body.querySelectorAll('button')].find(
      (button) => button.textContent === 'Supprimer la vue',
    )!
    confirm.click()
    await bar.vm.$nextTick()
    expect(bar.emitted('remove')).toEqual([['b']])
  })

  it('choisit une icône ou revient à celle du type', async () => {
    const bar = mountBar()
    await openMenu('Archives')
    await choose('Changer l’icône')
    document.body.querySelector<HTMLElement>('button[aria-label="Étoile"]')!.click()
    await settle()
    await openMenu('Archives')
    await choose('Changer l’icône')
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent?.includes('Icône du type'))!
      .click()
    await bar.vm.$nextTick()
    expect(bar.emitted('icon')).toEqual([
      ['b', 'star'],
      ['b', ''],
    ])
  })
})
