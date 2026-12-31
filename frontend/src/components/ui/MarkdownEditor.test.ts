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
  it('shows the rendered Markdown in an accessible input area', async () => {
    await mountEditor({ modelValue: '## Steps\n\n- [ ] Quote\n\nSee **urgent**' })
    expect(field().getAttribute('role')).toBe('textbox')
    expect(field().getAttribute('aria-label')).toBe('Description')
    expect(field().getAttribute('contenteditable')).toBe('true')
    expect(field().querySelector('h2')?.textContent).toBe('Steps')
    expect(field().querySelector('input[type="checkbox"]')).not.toBeNull()
    expect(field().querySelector('strong')?.textContent).toBe('urgent')
  })

  it('emits Markdown when a box is checked', async () => {
    const editor = await mountEditor({ modelValue: '- [ ] Quote' })
    const box = field().querySelector<HTMLInputElement>('input[type="checkbox"]')!
    box.checked = true
    box.dispatchEvent(new Event('change'))
    await nextTick()
    expect(editor.emitted('update:modelValue')?.at(-1)).toEqual(['- [x] Quote'])
  })

  it('follows a new value from the parent without emitting again', async () => {
    const editor = await mountEditor({ modelValue: 'Before' })
    await editor.setProps({ modelValue: '# After' })
    expect(field().querySelector('h1')?.textContent).toBe('After')
    expect(editor.emitted('update:modelValue')).toBeUndefined()
  })

  it('becomes read-only without letting the boxes be checked', async () => {
    const editor = await mountEditor({ modelValue: '- [ ] Quote', readonly: true })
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

  it('normalizes a line with two trailing spaces in an idempotent way', () => {
    const original = 'Context  \nNext'
    const first = createMarkdownEditor(original)
    const serialized = editorMarkdown(first)
    first.destroy()

    expect(serialized).toBe(original)
    const second = createMarkdownEditor(serialized)
    expect(editorMarkdown(second)).toBe(serialized)
    second.destroy()
  })
})
