import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import HierarchyDialog from './HierarchyDialog.vue'

type Props = InstanceType<typeof HierarchyDialog>['$props']
let wrapper: ReturnType<typeof mount<typeof HierarchyDialog>> | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})
const mountDialog = (props: Partial<Props> = {}) => {
  wrapper = mount(HierarchyDialog, {
    props: { open: true, mode: 'create', kind: 'space', ...props },
    attachTo: document.body,
  })
  return wrapper
}
const $ = <T extends Element>(selector: string) => document.body.querySelector<T>(selector)!
const type = async (selector: string, value: string) => {
  const input = $<HTMLInputElement>(selector)
  input.value = value
  input.dispatchEvent(new Event('input'))
  await wrapper!.vm.$nextTick()
}
const submit = async () => {
  $('form').dispatchEvent(new Event('submit', { cancelable: true }))
  await wrapper!.vm.$nextTick()
}

describe('HierarchyDialog', () => {
  it.each([
    ['space', 'create', 'Nouvel espace'],
    ['folder', 'create', 'Nouveau dossier'],
    ['list', 'create', 'Nouvelle liste'],
    ['space', 'edit', 'Modifier l’espace'],
    ['folder', 'edit', 'Modifier le dossier'],
    ['list', 'edit', 'Modifier la liste'],
  ] as const)('titre pour %s en mode %s', (kind, mode, title) => {
    mountDialog({ kind, mode })
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe(title)
  })

  it('focalise le nom à l’ouverture', async () => {
    const dialog = mountDialog()
    await dialog.vm.$nextTick()
    expect(document.activeElement).toBe($('input[maxlength="80"]'))
  })

  it('n’offre pas de description pour un dossier', () => {
    mountDialog({ kind: 'folder' })
    expect(document.body.querySelector('textarea')).toBeNull()
    expect(document.body.textContent).toContain('Nom du dossier')
  })

  it('affiche le contexte sous le titre', () => {
    mountDialog({ kind: 'list', context: 'Dans Maison / Finances' })
    expect(document.body.textContent).toContain('Dans Maison / Finances')
  })

  it('préremplit en édition et sélectionne l’icône et la couleur actuelles', () => {
    mountDialog({
      mode: 'edit',
      initial: { name: 'Maison', description: 'Chez nous', icon: 'home', color: 'green' },
    })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Maison')
    expect($<HTMLTextAreaElement>('textarea').value).toBe('Chez nous')
    expect($<HTMLInputElement>('input[name="hierarchy-icon"][value="home"]').checked).toBe(true)
    expect($<HTMLInputElement>('input[name="hierarchy-color"][value="green"]').checked).toBe(true)
  })

  it('émet les détails normalisés', async () => {
    const dialog = mountDialog()
    await type('input[maxlength="80"]', '  Dev Hello asso ')
    await type('textarea', '  Projet associatif ')
    $<HTMLInputElement>('input[name="hierarchy-icon"][value="code"]').click()
    $<HTMLInputElement>('input[name="hierarchy-color"][value="blue"]').click()
    await dialog.vm.$nextTick()
    await submit()
    expect(dialog.emitted('submit')).toEqual([
      [
        {
          name: 'Dev Hello asso',
          description: 'Projet associatif',
          icon: 'code',
          color: 'blue',
          itemOpenMode: 'panel',
          // proposé depuis le nom tant que l'adresse n'a pas été modifiée
          slug: 'dev-hello-asso',
        },
      ],
    ])
  })

  it('propose une adresse libre à ce niveau et signale un doublon', async () => {
    const dialog = mountDialog({
      kind: 'list',
      takenSlugs: ['courses'],
      addressPrefix: '/espaces/maison/',
    })
    await type('input[maxlength="80"]', 'Courses')
    const slug = () => $<HTMLInputElement>('#hierarchy-slug')
    expect(slug().value).toBe('courses-2')
    expect(document.body.textContent).toContain('/espaces/maison/')
    await type('#hierarchy-slug', 'courses')
    expect(document.body.textContent).toContain('déjà utilisée à ce niveau')
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
    await type('#hierarchy-slug', '')
    expect(document.body.textContent).toContain('l’adresse utilise l’identifiant')
    await submit()
    expect(dialog.emitted('submit')?.[0]?.[0]).toMatchObject({ name: 'Courses', slug: '' })
  })

  it('garde l’adresse actuelle en édition et propose celle du nom sur demande', async () => {
    const dialog = mountDialog({ mode: 'edit', initial: { name: 'Maison' } })
    const slug = () => $<HTMLInputElement>('#hierarchy-slug')
    expect(slug().value).toBe('')
    const propose = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Proposer « maison »'),
    )!
    propose.click()
    await dialog.vm.$nextTick()
    expect(slug().value).toBe('maison')
    await submit()
    expect(dialog.emitted('submit')?.[0]?.[0]).toMatchObject({ slug: 'maison' })
  })

  it('n’émet aucune description pour un dossier', async () => {
    const dialog = mountDialog({ kind: 'folder', initial: { description: 'ignorée' } })
    await type('input[maxlength="80"]', 'Achats')
    await submit()
    expect(dialog.emitted('submit')![0]![0]).toMatchObject({ name: 'Achats', description: '' })
  })

  it('refuse un nom vide et désactive le bouton', async () => {
    const dialog = mountDialog()
    await type('input[maxlength="80"]', '   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
  })

  it('indique l’enregistrement en cours', () => {
    mountDialog({ busy: true, initial: { name: 'X' } })
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    expect(document.body.textContent).toContain('Enregistrement…')
  })

  it('se réinitialise à chaque ouverture', async () => {
    const dialog = mountDialog({ initial: { name: 'Premier' } })
    await type('input[maxlength="80"]', 'Brouillon')
    await dialog.setProps({ open: false })
    await dialog.setProps({ open: true, initial: { name: 'Second' } })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Second')
  })

  it('émet la fermeture', async () => {
    const dialog = mountDialog()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Annuler')!
      .click()
    await dialog.vm.$nextTick()
    expect(dialog.emitted('close')).toHaveLength(1)
  })
})
