import { afterEach, describe, expect, it } from 'vitest'
import type { Editor } from '@tiptap/core'
import { createMarkdownEditor, editorMarkdown } from '@/lib/markdownEditor'

let editor: Editor | undefined
const open = (markdown: string) => (editor = createMarkdownEditor(markdown))

/** Simule une frappe caractère par caractère, comme au clavier (règles de saisie comprises). */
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
  it('rend le markdown stocké en éléments riches', () => {
    const html = open(
      [
        '# Titre',
        '',
        'Du **gras**, de l’*italique*, du `code` et un [lien](https://exemple.fr).',
        '',
        '- un',
        '- deux',
        '',
        '1. premier',
        '',
        '- [ ] à faire',
        '- [x] fait',
        '',
        '> citation',
        '',
        '```',
        'const a = 1',
        '```',
      ].join('\n'),
    ).getHTML()
    expect(html).toContain('<h1>Titre</h1>')
    expect(html).toContain('<strong>gras</strong>')
    expect(html).toContain('<em>italique</em>')
    expect(html).toContain('<code>code</code>')
    expect(html).toMatch(/<a [^>]*href="https:\/\/exemple\.fr"[^>]*>lien<\/a>/)
    expect(html).toContain('<ol>')
    expect(html).toContain('data-type="taskList"')
    expect(html).toMatch(/data-checked="true"/)
    expect(html).toContain('<blockquote>')
    expect(html).toContain('<pre>')
  })

  it('garde du markdown comme format de stockage', () => {
    const source = [
      '## Plan',
      '',
      'Texte **important** et *nuancé*.',
      '',
      '- [ ] Appeler le plombier',
      '- [x] Couper l’eau',
      '',
      '> À vérifier',
    ].join('\n')
    expect(editorMarkdown(open(source))).toBe(source)
  })

  it('renvoie une chaîne vide pour une description vide', () => {
    expect(editorMarkdown(open(''))).toBe('')
  })

  it('transforme les raccourcis markdown pendant la saisie', () => {
    const current = open('')
    current.commands.focus()
    type(current, '# Titre')
    expect(current.getHTML()).toContain('<h1>Titre</h1>')

    current.commands.setContent('', { emitUpdate: false })
    type(current, '[ ] tâche')
    expect(current.getHTML()).toContain('data-type="taskList"')
    expect(editorMarkdown(current)).toBe('- [ ] tâche')

    current.commands.setContent('', { emitUpdate: false })
    type(current, 'du **gras** ')
    expect(current.getHTML()).toContain('<strong>gras</strong>')
    expect(editorMarkdown(current)).toBe('du **gras**')
  })

  it('n’interprète pas l’HTML brut comme du contenu actif', () => {
    const html = open('<script>alert(1)</script>\n\n[x](javascript:alert(1))').getHTML()
    expect(html).not.toContain('<script')
    expect(html).not.toContain('javascript:')
  })
})
