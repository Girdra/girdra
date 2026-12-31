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
    ['space', 'create', 'New space'],
    ['folder', 'create', 'New folder'],
    ['list', 'create', 'New list'],
    ['space', 'edit', 'Edit the space'],
    ['folder', 'edit', 'Edit the folder'],
    ['list', 'edit', 'Edit the list'],
  ] as const)('title for %s in %s mode', (kind, mode, title) => {
    mountDialog({ kind, mode })
    expect($('[role="dialog"]').getAttribute('aria-label')).toBe(title)
  })

  it('focuses the name when it opens', async () => {
    const dialog = mountDialog()
    await dialog.vm.$nextTick()
    expect(document.activeElement).toBe($('input[maxlength="80"]'))
  })

  it('offers no description for a folder', () => {
    mountDialog({ kind: 'folder' })
    expect(document.body.querySelector('textarea')).toBeNull()
    expect(document.body.textContent).toContain('Folder name')
  })

  it('shows the context under the title', () => {
    mountDialog({ kind: 'list', context: 'In Home / Finances' })
    expect(document.body.textContent).toContain('In Home / Finances')
  })

  it('fills the form when editing and selects the current icon and color', () => {
    mountDialog({
      mode: 'edit',
      initial: { name: 'Home', description: 'Our place', icon: 'home', color: 'green' },
    })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Home')
    expect($<HTMLTextAreaElement>('textarea').value).toBe('Our place')
    expect($<HTMLInputElement>('input[name="hierarchy-icon"][value="home"]').checked).toBe(true)
    expect($<HTMLInputElement>('input[name="hierarchy-color"][value="green"]').checked).toBe(true)
  })

  it('emits the normalized details', async () => {
    const dialog = mountDialog()
    await type('input[maxlength="80"]', '  Dev Hello asso ')
    await type('textarea', '  Community project ')
    $<HTMLInputElement>('input[name="hierarchy-icon"][value="code"]').click()
    $<HTMLInputElement>('input[name="hierarchy-color"][value="blue"]').click()
    await dialog.vm.$nextTick()
    await submit()
    expect(dialog.emitted('submit')).toEqual([
      [
        {
          name: 'Dev Hello asso',
          description: 'Community project',
          icon: 'code',
          color: 'blue',
          itemOpenMode: 'panel',
          // suggested from the name as long as the address has not been edited
          slug: 'dev-hello-asso',
        },
      ],
    ])
  })

  it('offers an address that is free at this level and reports a duplicate', async () => {
    const dialog = mountDialog({
      kind: 'list',
      takenSlugs: ['groceries'],
      addressPrefix: '/spaces/home/',
    })
    await type('input[maxlength="80"]', 'Groceries')
    const slug = () => $<HTMLInputElement>('#hierarchy-slug')
    expect(slug().value).toBe('groceries-2')
    expect(document.body.textContent).toContain('/spaces/home/')
    await type('#hierarchy-slug', 'groceries')
    expect(document.body.textContent).toContain('already used at this level')
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
    await type('#hierarchy-slug', '')
    expect(document.body.textContent).toContain('use the identifier in the address')
    await submit()
    expect(dialog.emitted('submit')?.[0]?.[0]).toMatchObject({ name: 'Groceries', slug: '' })
  })

  it('keeps the current address when editing and offers the one of the name on demand', async () => {
    const dialog = mountDialog({ mode: 'edit', initial: { name: 'Home' } })
    const slug = () => $<HTMLInputElement>('#hierarchy-slug')
    expect(slug().value).toBe('')
    const propose = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('Use “home”'),
    )!
    propose.click()
    await dialog.vm.$nextTick()
    expect(slug().value).toBe('home')
    await submit()
    expect(dialog.emitted('submit')?.[0]?.[0]).toMatchObject({ slug: 'home' })
  })

  it('emits no description for a folder', async () => {
    const dialog = mountDialog({ kind: 'folder', initial: { description: 'ignored' } })
    await type('input[maxlength="80"]', 'Purchases')
    await submit()
    expect(dialog.emitted('submit')![0]![0]).toMatchObject({ name: 'Purchases', description: '' })
  })

  it('refuses an empty name and disables the button', async () => {
    const dialog = mountDialog()
    await type('input[maxlength="80"]', '   ')
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    await submit()
    expect(dialog.emitted('submit')).toBeUndefined()
  })

  it('shows that the save is in progress', () => {
    mountDialog({ busy: true, initial: { name: 'X' } })
    expect($<HTMLButtonElement>('button[type="submit"]').disabled).toBe(true)
    expect(document.body.textContent).toContain('Saving…')
  })

  it('resets each time it opens', async () => {
    const dialog = mountDialog({ initial: { name: 'Premier' } })
    await type('input[maxlength="80"]', 'Draft')
    await dialog.setProps({ open: false })
    await dialog.setProps({ open: true, initial: { name: 'Second' } })
    expect($<HTMLInputElement>('input[maxlength="80"]').value).toBe('Second')
  })

  it('emits the closing', async () => {
    const dialog = mountDialog()
    ;[...document.body.querySelectorAll('button')]
      .find((button) => button.textContent === 'Cancel')!
      .click()
    await dialog.vm.$nextTick()
    expect(dialog.emitted('close')).toHaveLength(1)
  })
})
