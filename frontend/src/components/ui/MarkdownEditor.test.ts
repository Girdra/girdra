import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { createMarkdownEditor, editorMarkdown } from '@/lib/markdownEditor'
import MarkdownEditor from './MarkdownEditor.vue'

let wrapper: VueWrapper | undefined
afterEach(() => {
  wrapper?.unmount()
  wrapper = undefined
  document.body.innerHTML = ''
})

async function mountEditor(props: { modelValue: string; readonly?: boolean }) {
  wrapper = mount(MarkdownEditor, {
    props: { label: 'Description', id: 'description', ...props },
    attachTo: document.body,
  })
  await nextTick()
  await nextTick()
  return wrapper
}
const field = () => document.getElementById('description')!

describe('MarkdownEditor', () => {
  it('affiche le markdown rendu dans une zone de saisie accessible', async () => {
    await mountEditor({ modelValue: '## Étapes\n\n- [ ] Devis\n\nVoir **urgent**' })
    expect(field().getAttribute('role')).toBe('textbox')
    expect(field().getAttribute('aria-label')).toBe('Description')
    expect(field().getAttribute('contenteditable')).toBe('true')
    expect(field().querySelector('h2')?.textContent).toBe('Étapes')
    expect(field().querySelector('input[type="checkbox"]')).not.toBeNull()
    expect(field().querySelector('strong')?.textContent).toBe('urgent')
  })

  it('émet du markdown quand une case est cochée', async () => {
    const editor = await mountEditor({ modelValue: '- [ ] Devis' })
    const box = field().querySelector<HTMLInputElement>('input[type="checkbox"]')!
    box.checked = true
    box.dispatchEvent(new Event('change'))
    await nextTick()
    expect(editor.emitted('update:modelValue')?.at(-1)).toEqual(['- [x] Devis'])
  })

  it('suit une nouvelle valeur venue du parent sans réémettre', async () => {
    const editor = await mountEditor({ modelValue: 'Avant' })
    await editor.setProps({ modelValue: '# Après' })
    expect(field().querySelector('h1')?.textContent).toBe('Après')
    expect(editor.emitted('update:modelValue')).toBeUndefined()
  })

  it('passe en lecture seule sans permettre de cocher', async () => {
    const editor = await mountEditor({ modelValue: '- [ ] Devis', readonly: true })
    expect(field().getAttribute('contenteditable')).toBe('false')
    expect(field().getAttribute('aria-readonly')).toBe('true')
    const box = field().querySelector<HTMLInputElement>('input[type="checkbox"]')!
    box.checked = true
    box.dispatchEvent(new Event('change'))
    await nextTick()
    expect(editor.emitted('update:modelValue')).toBeUndefined()

    await editor.setProps({ readonly: false })
    expect(field().getAttribute('contenteditable')).toBe('true')
    expect(field().getAttribute('aria-readonly')).toBe('false')
  })

  it('normalise de façon idempotente une ligne avec deux espaces finaux', () => {
    const original = 'Contexte  \nSuite'
    const first = createMarkdownEditor(original)
    const serialized = editorMarkdown(first)
    first.destroy()

    expect(serialized).toBe(original)
    const second = createMarkdownEditor(serialized)
    expect(editorMarkdown(second)).toBe(serialized)
    second.destroy()
  })
})
