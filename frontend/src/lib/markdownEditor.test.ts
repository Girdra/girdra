import { afterEach, describe, expect, it } from 'vitest'
import type { Editor } from '@tiptap/core'
import { createMarkdownEditor, editorMarkdown } from '@/lib/markdownEditor'

let editor: Editor | undefined
const open = (markdown: string) => (editor = createMarkdownEditor(markdown))

/** Simulates typing one character at a time, like on a keyboard (input rules included). */
function type(current: Editor, text: string) {
  for (const char of text) {
    const { from, to } = current.state.selection
    const handled = current.view.someProp('handleTextInput', (f) =>
      f(current.view, from, to, char, () => current.state.tr.insertText(char, from, to)),
    )
    if (!handled) current.view.dispatch(current.state.tr.insertText(char, from, to))
  }
}

afterEach(() => {
  editor?.destroy()
  editor = undefined
})

describe('markdownEditor', () => {
  it('renders the stored Markdown as rich elements', () => {
    const html = open(
      [
        '# Title',
        '',
        'Some **bold**, some *italic*, some `code` and a [link](https://example.com).',
        '',
        '- one',
        '- two',
        '',
        '1. premier',
        '',
        '- [ ] to do',
        '- [x] done',
        '',
        '> citation',
        '',
        '```',
        'const a = 1',
        '```',
      ].join('\n'),
    ).getHTML()
    expect(html).toContain('<h1>Title</h1>')
    expect(html).toContain('<strong>bold</strong>')
    expect(html).toContain('<em>italic</em>')
    expect(html).toContain('<code>code</code>')
    expect(html).toMatch(/<a [^>]*href="https:\/\/example\.com"[^>]*>link<\/a>/)
    expect(html).toContain('<ol>')
    expect(html).toContain('data-type="taskList"')
    expect(html).toMatch(/data-checked="true"/)
    expect(html).toContain('<blockquote>')
    expect(html).toContain('<pre>')
  })

  it('keeps Markdown as the storage format', () => {
    const source = [
      '## Plan',
      '',
      '**Important** and *subtle* text.',
      '',
      '- [ ] Call the plumber',
      '- [x] Turn off the water',
      '',
      '> To check',
    ].join('\n')
    expect(editorMarkdown(open(source))).toBe(source)
  })

  it('returns an empty string for an empty description', () => {
    expect(editorMarkdown(open(''))).toBe('')
  })

  it('converts the Markdown shortcuts while typing', () => {
    const current = open('')
    current.commands.focus()
    type(current, '# Title')
    expect(current.getHTML()).toContain('<h1>Title</h1>')

    current.commands.setContent('', { emitUpdate: false })
    type(current, '[ ] task')
    expect(current.getHTML()).toContain('data-type="taskList"')
    expect(editorMarkdown(current)).toBe('- [ ] task')

    current.commands.setContent('', { emitUpdate: false })
    type(current, 'some **bold** ')
    expect(current.getHTML()).toContain('<strong>bold</strong>')
    expect(editorMarkdown(current)).toBe('some **bold**')
  })

  it('does not run raw HTML as active content', () => {
    const html = open('<script>alert(1)</script>\n\n[x](javascript:alert(1))').getHTML()
    expect(html).not.toContain('<script')
    expect(html).not.toContain('javascript:')
  })
})
