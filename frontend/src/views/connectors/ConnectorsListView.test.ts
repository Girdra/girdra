import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import ConnectorsListView from './ConnectorsListView.vue'

const mocks = vi.hoisted(() => ({ connectors: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: mocks }))

const mountView = async () => {
  const wrapper = mount(ConnectorsListView, {
    global: {
      stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => mocks.connectors.mockReset())

describe('ConnectorsListView', () => {
  it('liste les connecteurs avec leur statut et ouvre l’écran dédié', async () => {
    mocks.connectors.mockResolvedValue([
      { id: 'c1', provider: 'github', status: 'active', config: {} },
    ])
    const wrapper = await mountView()
    const rows = wrapper.findAll('ul[aria-label="Connecteurs"] li')
    expect(rows).toHaveLength(1)
    expect(rows[0]!.text()).toContain('GitHub')
    expect(rows[0]!.text()).toContain('1 connecteur')
    expect(rows[0]!.text()).toContain('Connecté')
    expect(rows[0]!.find('a').attributes('href')).toBe('/apps/github/connecteur')
  })

  it('laisse le nom accessible du lien dériver de son texte visible', async () => {
    mocks.connectors.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.get('ul[aria-label="Connecteurs"] a').attributes('aria-label')).toBeUndefined()
  })

  it('affiche un fournisseur non configuré', async () => {
    mocks.connectors.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('Aucun connecteur')
    expect(wrapper.text()).toContain('Non configuré')
  })

  it('propose de réessayer après une erreur de chargement', async () => {
    mocks.connectors.mockRejectedValueOnce(new Error('Serveur indisponible'))
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('Serveur indisponible')
    mocks.connectors.mockResolvedValue([])
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Réessayer')!
      .trigger('click')
    await flushPromises()
    expect(mocks.connectors).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).not.toContain('Serveur indisponible')
  })
})
